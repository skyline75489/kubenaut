package kube

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skyline75489/kubenaut/internal/brand"

	"gopkg.in/yaml.v3"
)

func buildPodLogsPath(namespace, pod, container string, tail int, previous, timestamps, follow bool) string {
	q := url.Values{}
	if tail > 0 {
		q.Set("tailLines", fmt.Sprintf("%d", tail))
	}
	if container != "" {
		q.Set("container", container)
	}
	if previous {
		q.Set("previous", "true")
	}
	if timestamps {
		q.Set("timestamps", "true")
	}
	if follow {
		q.Set("follow", "true")
	}
	return fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/log?%s", url.PathEscape(namespace), url.PathEscape(pod), q.Encode())
}

const MaxFetchLogBytes = 1024 * 1024 // 1 MB rolling cap for non-streaming pod log fetches

func (c *Client) FetchPodLogs(ctx context.Context, namespace, pod, container string, tail int, previous bool) (string, error) {
	return c.FetchPodLogsWithOpts(ctx, namespace, pod, container, tail, previous, false)
}

func (c *Client) FetchPodLogsWithOpts(ctx context.Context, namespace, pod, container string, tail int, previous, timestamps bool) (string, error) {
	path := buildPodLogsPath(namespace, pod, container, tail, previous, timestamps, false)
	body, err := c.openStream(ctx, path, "text/plain, */*")
	if err != nil {
		return "", err
	}
	defer body.Close()

	// O(N) circular byte ring buffer capped at MaxFetchLogBytes (avoids O(N^2) string copying).
	ring := make([]byte, MaxFetchLogBytes)
	writePos := 0
	wrapped := false
	buf := make([]byte, 32*1024)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(chunk) >= MaxFetchLogBytes {
				copy(ring, chunk[len(chunk)-MaxFetchLogBytes:])
				writePos = 0
				wrapped = true
			} else {
				rem := MaxFetchLogBytes - writePos
				if len(chunk) <= rem {
					copy(ring[writePos:], chunk)
					writePos += len(chunk)
					if writePos == MaxFetchLogBytes {
						writePos = 0
						wrapped = true
					}
				} else {
					copy(ring[writePos:], chunk[:rem])
					copy(ring, chunk[rem:])
					writePos = len(chunk) - rem
					wrapped = true
				}
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return "", rerr
		}
	}
	if !wrapped {
		return string(ring[:writePos]), nil
	}
	// Linearize from oldest byte, trimming any partial leading line.
	out := make([]byte, MaxFetchLogBytes)
	n1 := copy(out, ring[writePos:])
	copy(out[n1:], ring[:writePos])
	if nl := bytes.IndexByte(out, '\n'); nl >= 0 && nl+1 < len(out) {
		out = out[nl+1:]
	}
	return string(out), nil
}

// StreamPodLogs streams live pod logs (follow=true) and invokes onBatch with coalesced log chunks
// (~65ms window) until EOF or ctx cancellation.
func (c *Client) StreamPodLogs(ctx context.Context, namespace, pod, container string, tail int, previous, timestamps bool, onBatch func(chunk string)) error {
	path := buildPodLogsPath(namespace, pod, container, tail, previous, timestamps, !previous)
	body, err := c.openStream(ctx, path, "text/plain, */*")
	if err != nil {
		return err
	}
	defer body.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		defer recoverGoroutine("pod-log-stream-close")
		select {
		case <-ctx.Done():
			// Best-effort close to unblock the log stream reader on cancellation.
			_ = body.Close()
		case <-done:
		}
	}()

	type readRes struct {
		chunk string
		err   error
	}
	ch := make(chan readRes, 32)
	go func() {
		defer close(ch)
		defer recoverGoroutine("pod-log-stream-reader")
		reader := bufio.NewReaderSize(body, 32*1024)
		buf := make([]byte, 8192)
		for {
			n, rerr := reader.Read(buf)
			if n > 0 {
				select {
				case ch <- readRes{chunk: string(buf[:n])}:
				case <-done:
					return
				}
			}
			if rerr != nil {
				select {
				case ch <- readRes{err: rerr}:
				case <-done:
				}
				return
			}
		}
	}()

	ticker := time.NewTicker(65 * time.Millisecond)
	defer ticker.Stop()

	var pending strings.Builder
	flush := func() {
		if pending.Len() > 0 {
			s := pending.String()
			pending.Reset()
			onBatch(s)
		}
	}

	for {
		select {
		case <-ctx.Done():
			flush()
			return nil
		case res, ok := <-ch:
			if !ok {
				flush()
				return nil
			}
			if res.chunk != "" {
				pending.WriteString(res.chunk)
				if pending.Len() >= 64*1024 {
					flush()
				}
			}
			if res.err != nil {
				flush()
				if errors.Is(res.err, io.EOF) || ctx.Err() != nil {
					return nil
				}
				return res.err
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (c *Client) DeletePod(ctx context.Context, namespace, pod string) error {
	return c.DeleteResource(ctx, "Pod", namespace, pod)
}

func (c *Client) DeleteResource(ctx context.Context, kind, namespace, name string) error {
	path, err := resourceAPIPath(kind, namespace, name)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodDelete, path)
	return err
}

func (c *Client) DeleteResourceByAPIVersion(ctx context.Context, apiVersion, kind, namespace, name string) error {
	if strings.TrimSpace(apiVersion) == "" {
		return c.DeleteResource(ctx, kind, namespace, name)
	}
	path, err := gvkResourcePath(apiVersion, kind, namespace, name)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodDelete, path)
	return err
}

func (c *Client) ScaleDeployment(ctx context.Context, namespace, name string, replicas int) error {
	return c.ScaleWorkload(ctx, "Deployment", namespace, name, replicas)
}

func (c *Client) ScaleWorkload(ctx context.Context, kind, namespace, name string, replicas int) error {
	if replicas < 0 {
		replicas = 0
	}
	plural := "deployments"
	switch kind {
	case "Deployment":
		plural = "deployments"
	case "ReplicaSet":
		plural = "replicasets"
	case "StatefulSet":
		plural = "statefulsets"
	default:
		return fmt.Errorf("scaling is not supported for %s", kind)
	}
	payload := fmt.Sprintf(`{"spec":{"replicas":%d}}`, replicas)
	path := fmt.Sprintf("/apis/apps/v1/namespaces/%s/%s/%s/scale", url.PathEscape(namespace), plural, url.PathEscape(name))
	_, err := c.doRequest(ctx, http.MethodPatch, path, "application/merge-patch+json", strings.NewReader(payload))
	return err
}

func (c *Client) RestartDeployment(ctx context.Context, namespace, name string) error {
	return c.RestartWorkload(ctx, "Deployment", namespace, name)
}

func (c *Client) RestartWorkload(ctx context.Context, kind, namespace, name string) error {
	var plural string
	switch kind {
	case "Deployment":
		plural = "deployments"
	case "StatefulSet":
		plural = "statefulsets"
	case "DaemonSet":
		plural = "daemonsets"
	default:
		return fmt.Errorf("rollout restart is not supported for %s", kind)
	}
	ts := time.Now().UTC().Format(time.RFC3339)
	payload := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`, ts)
	path := fmt.Sprintf("/apis/apps/v1/namespaces/%s/%s/%s", url.PathEscape(namespace), plural, url.PathEscape(name))
	_, err := c.doRequest(ctx, http.MethodPatch, path, "application/strategic-merge-patch+json", strings.NewReader(payload))
	return err
}

func (c *Client) SetNodeUnschedulable(ctx context.Context, nodeName string, unschedulable bool) error {
	payload := fmt.Sprintf(`{"spec":{"unschedulable":%t}}`, unschedulable)
	path := fmt.Sprintf("/api/v1/nodes/%s", url.PathEscape(nodeName))
	_, err := c.doRequest(ctx, http.MethodPatch, path, "application/strategic-merge-patch+json", strings.NewReader(payload))
	return err
}

func (c *Client) SetCronJobSuspend(ctx context.Context, namespace, name string, suspend bool) error {
	payload := fmt.Sprintf(`{"spec":{"suspend":%t}}`, suspend)
	path := fmt.Sprintf("/apis/batch/v1/namespaces/%s/cronjobs/%s", url.PathEscape(namespace), url.PathEscape(name))
	_, err := c.doRequest(ctx, http.MethodPatch, path, "application/strategic-merge-patch+json", strings.NewReader(payload))
	return err
}

func (c *Client) TriggerCronJob(ctx context.Context, namespace, cronJobName string) (string, error) {
	cjPath := fmt.Sprintf("/apis/batch/v1/namespaces/%s/cronjobs/%s", url.PathEscape(namespace), url.PathEscape(cronJobName))
	raw, err := c.do(ctx, http.MethodGet, cjPath)
	if err != nil {
		return "", err
	}
	var cj struct {
		Metadata struct {
			Name string `json:"name"`
			UID  string `json:"uid"`
		} `json:"metadata"`
		Spec struct {
			JobTemplate struct {
				Metadata struct {
					Labels      map[string]string `json:"labels"`
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
				Spec json.RawMessage `json:"spec"`
			} `json:"jobTemplate"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(raw, &cj); err != nil {
		return "", fmt.Errorf("parse cronjob: %w", err)
	}
	if len(cj.Spec.JobTemplate.Spec) == 0 {
		return "", fmt.Errorf("cronjob %s has empty jobTemplate.spec", cronJobName)
	}

	suffix := fmt.Sprintf("%d", time.Now().Unix()%100000)
	baseName := cronJobName + "-manual-"
	if len(baseName)+len(suffix) > 63 {
		baseName = baseName[:63-len(suffix)]
	}
	jobName := strings.TrimRight(baseName, "-") + "-" + suffix

	ann := map[string]string{
		"cronjob.kubernetes.io/instantiate": "manual",
	}
	for k, v := range cj.Spec.JobTemplate.Metadata.Annotations {
		ann[k] = v
	}

	jobObj := map[string]any{
		"apiVersion": "batch/v1",
		"kind":       "Job",
		"metadata": map[string]any{
			"name":        jobName,
			"namespace":   namespace,
			"labels":      cj.Spec.JobTemplate.Metadata.Labels,
			"annotations": ann,
		},
		"spec": cj.Spec.JobTemplate.Spec,
	}
	if cj.Metadata.UID != "" {
		jobObj["metadata"].(map[string]any)["ownerReferences"] = []map[string]any{
			{
				"apiVersion":         "batch/v1",
				"kind":               "CronJob",
				"name":               cj.Metadata.Name,
				"uid":                cj.Metadata.UID,
				"controller":         true,
				"blockOwnerDeletion": true,
			},
		}
	}

	body, err := json.Marshal(jobObj)
	if err != nil {
		return "", err
	}
	postPath := fmt.Sprintf("/apis/batch/v1/namespaces/%s/jobs", url.PathEscape(namespace))
	if _, err := c.doRequest(ctx, http.MethodPost, postPath, "application/json", bytes.NewReader(body)); err != nil {
		return "", err
	}
	return jobName, nil
}

func (c *Client) DeleteCRDInstance(ctx context.Context, inst CRInstanceItem) error {
	var path string
	if strings.EqualFold(inst.Scope, "Cluster") || inst.Namespace == "" {
		path = fmt.Sprintf("/apis/%s/%s/%s/%s",
			url.PathEscape(inst.Group), url.PathEscape(inst.Version), url.PathEscape(inst.Plural), url.PathEscape(inst.Name))
	} else {
		path = fmt.Sprintf("/apis/%s/%s/namespaces/%s/%s/%s",
			url.PathEscape(inst.Group), url.PathEscape(inst.Version), url.PathEscape(inst.Namespace), url.PathEscape(inst.Plural), url.PathEscape(inst.Name))
	}
	_, err := c.do(ctx, http.MethodDelete, path)
	return err
}

func (c *Client) applyYAML(ctx context.Context, rawYAML string, dryRun bool) error {
	var meta struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name      string `yaml:"name"`
			Namespace string `yaml:"namespace"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(rawYAML), &meta); err != nil {
		return fmt.Errorf("invalid YAML: %w", err)
	}
	if meta.Kind == "" || meta.Metadata.Name == "" {
		return fmt.Errorf("YAML must include kind and metadata.name")
	}
	path, err := gvkResourcePath(meta.APIVersion, meta.Kind, meta.Metadata.Namespace, meta.Metadata.Name)
	if err != nil {
		return err
	}
	q := url.Values{}
	q.Set("fieldManager", brand.FieldManager)
	q.Set("force", "true")
	if dryRun {
		q.Set("dryRun", "All")
	}
	query := "?" + q.Encode()
	_, err = c.doRequest(ctx, http.MethodPatch, path+query, "application/apply-patch+yaml", strings.NewReader(rawYAML))
	return err
}

// ApplyYAML creates or updates resources via server-side apply (non-dry-run).
func (c *Client) ApplyYAML(ctx context.Context, rawYAML string) error {
	return c.applyYAML(ctx, rawYAML, false)
}

// ApplyYAMLDryRun validates a manifest server-side with ?dryRun=All without
// persisting any changes.
func (c *Client) ApplyYAMLDryRun(ctx context.Context, rawYAML string) error {
	return c.applyYAML(ctx, rawYAML, true)
}

// selfSubjectAccessReviewRequest is the authorization.k8s.io/v1
// SelfSubjectAccessReview request body.
type selfSubjectAccessReviewRequest struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Spec       struct {
		ResourceAttributes struct {
			Group     string `json:"group"`
			Resource  string `json:"resource"`
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
			Verb      string `json:"verb"`
			Version   string `json:"version"`
		} `json:"resourceAttributes"`
	} `json:"spec"`
}

// selfSubjectAccessReviewResponse is the authorization.k8s.io/v1
// SelfSubjectAccessReview response body.
type selfSubjectAccessReviewResponse struct {
	Status struct {
		Allowed bool   `json:"allowed"`
		Reason  string `json:"reason"`
	} `json:"status"`
}

// CanI queries the Kubernetes authorization API via a
// SelfSubjectAccessReview to determine whether the active user can perform
// verb on group/resource (namespace/name). It returns the allowed flag, the
// server-provided reason (empty when allowed), and any request error.
func (c *Client) CanI(ctx context.Context, verb, group, resource, namespace, name string) (allowed bool, reason string, err error) {
	req := selfSubjectAccessReviewRequest{
		APIVersion: "authorization.k8s.io/v1",
		Kind:       "SelfSubjectAccessReview",
	}
	req.Spec.ResourceAttributes.Group = group
	req.Spec.ResourceAttributes.Resource = resource
	req.Spec.ResourceAttributes.Namespace = namespace
	req.Spec.ResourceAttributes.Name = name
	req.Spec.ResourceAttributes.Verb = verb
	req.Spec.ResourceAttributes.Version = "v1"

	body, err := json.Marshal(req)
	if err != nil {
		return false, "", err
	}
	resp, err := c.doRequest(ctx, http.MethodPost, "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", "application/json", bytes.NewReader(body))
	if err != nil {
		return false, "", err
	}
	var review selfSubjectAccessReviewResponse
	if err := json.Unmarshal(resp, &review); err != nil {
		return false, "", err
	}
	return review.Status.Allowed, review.Status.Reason, nil
}

func resourceAPIPath(kind, namespace, name string) (string, error) {
	switch kind {
	case "Pod":
		return fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Deployment":
		return fmt.Sprintf("/apis/apps/v1/namespaces/%s/deployments/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "ReplicaSet":
		return fmt.Sprintf("/apis/apps/v1/namespaces/%s/replicasets/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "StatefulSet":
		return fmt.Sprintf("/apis/apps/v1/namespaces/%s/statefulsets/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "DaemonSet":
		return fmt.Sprintf("/apis/apps/v1/namespaces/%s/daemonsets/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Job":
		return fmt.Sprintf("/apis/batch/v1/namespaces/%s/jobs/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "CronJob":
		return fmt.Sprintf("/apis/batch/v1/namespaces/%s/cronjobs/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "HPA", "HorizontalPodAutoscaler":
		return fmt.Sprintf("/apis/autoscaling/v2/namespaces/%s/horizontalpodautoscalers/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "PDB", "PodDisruptionBudget":
		return fmt.Sprintf("/apis/policy/v1/namespaces/%s/poddisruptionbudgets/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Service":
		return fmt.Sprintf("/api/v1/namespaces/%s/services/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Ingress":
		return fmt.Sprintf("/apis/networking.k8s.io/v1/namespaces/%s/ingresses/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Gateway":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1/namespaces/%s/gateways/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "GatewayClass":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1/gatewayclasses/%s", url.PathEscape(name)), nil
	case "HTTPRoute":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1/namespaces/%s/httproutes/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "GRPCRoute":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1/namespaces/%s/grpcroutes/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "TLSRoute":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1alpha2/namespaces/%s/tlsroutes/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "TCPRoute":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1alpha2/namespaces/%s/tcproutes/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "UDPRoute":
		return fmt.Sprintf("/apis/gateway.networking.k8s.io/v1alpha2/namespaces/%s/udproutes/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "PVC", "PersistentVolumeClaim":
		return fmt.Sprintf("/api/v1/namespaces/%s/persistentvolumeclaims/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "PV", "PersistentVolume":
		return fmt.Sprintf("/api/v1/persistentvolumes/%s", url.PathEscape(name)), nil
	case "StorageClass":
		return fmt.Sprintf("/apis/storage.k8s.io/v1/storageclasses/%s", url.PathEscape(name)), nil
	case "ConfigMap":
		return fmt.Sprintf("/api/v1/namespaces/%s/configmaps/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "Secret":
		return fmt.Sprintf("/api/v1/namespaces/%s/secrets/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	case "CRD", "CustomResourceDefinition":
		return fmt.Sprintf("/apis/apiextensions.k8s.io/v1/customresourcedefinitions/%s", url.PathEscape(name)), nil
	case "Node":
		return fmt.Sprintf("/api/v1/nodes/%s", url.PathEscape(name)), nil
	case "Event":
		if namespace == "" {
			namespace = "default"
		}
		return fmt.Sprintf("/api/v1/namespaces/%s/events/%s", url.PathEscape(namespace), url.PathEscape(name)), nil
	default:
		return "", fmt.Errorf("unsupported resource kind %q", kind)
	}
}

// FetchResourceJSON fetches the live raw JSON representation of a single Kubernetes
// resource on demand (for Inspector YAML/JSON/Data views or Edit & Apply YAML),
// avoiding retaining multi-megabyte RawJSON blobs on every listed/watched item.
func (c *Client) FetchResourceJSON(ctx context.Context, apiVersion, kind, namespace, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("resource name is required")
	}
	var (
		path string
		err  error
	)
	if strings.TrimSpace(apiVersion) != "" {
		path, err = gvkResourcePath(apiVersion, kind, namespace, name)
	} else {
		path, err = resourceAPIPath(kind, namespace, name)
	}
	if err != nil {
		return "", err
	}
	raw, err := c.do(ctx, http.MethodGet, path)
	if err != nil {
		return "", err
	}
	if apiVersion != "" {
		return ensureGVKJSON(json.RawMessage(raw), apiVersion, kind), nil
	}
	return string(raw), nil
}

// FetchCRInstanceJSON fetches the live raw JSON of a Custom Resource instance on demand.
func (c *Client) FetchCRInstanceJSON(ctx context.Context, cr CRInstanceItem) (string, error) {
	if cr.Group == "" || cr.Version == "" || cr.Plural == "" || cr.Name == "" {
		return "", fmt.Errorf("incomplete custom resource coordinates")
	}
	var path string
	if cr.Namespace != "" && !strings.EqualFold(cr.Scope, "Cluster") {
		path = fmt.Sprintf("/apis/%s/%s/namespaces/%s/%s/%s",
			url.PathEscape(cr.Group), url.PathEscape(cr.Version),
			url.PathEscape(cr.Namespace), url.PathEscape(cr.Plural), url.PathEscape(cr.Name))
	} else {
		path = fmt.Sprintf("/apis/%s/%s/%s/%s",
			url.PathEscape(cr.Group), url.PathEscape(cr.Version),
			url.PathEscape(cr.Plural), url.PathEscape(cr.Name))
	}
	raw, err := c.do(ctx, http.MethodGet, path)
	if err != nil {
		return "", err
	}
	return ensureGVKJSON(json.RawMessage(raw), cr.Group+"/"+cr.Version, cr.Kind), nil
}

// SynthesizeEventJSON builds a fallback Kubernetes Event JSON document from an
// EventItem when an ephemeral Event has already expired from the API server (404).
func SynthesizeEventJSON(ev EventItem) string {
	obj := map[string]any{
		"apiVersion": "v1",
		"kind":       "Event",
		"metadata": map[string]any{
			"name":      ev.Name,
			"namespace": ev.Namespace,
			"uid":       ev.Key,
		},
		"type":    ev.Type,
		"reason":  ev.Reason,
		"count":   ev.Count,
		"message": ev.Message,
		"involvedObject": map[string]any{
			"kind":      ev.InvolvedKind,
			"name":      ev.InvolvedName,
			"namespace": ev.InvolvedNS,
			"uid":       ev.InvolvedUID,
		},
	}
	if ev.Source != "" {
		obj["reportingComponent"] = ev.Source
	}
	if !ev.Timestamp.IsZero() {
		obj["lastTimestamp"] = ev.Timestamp.UTC().Format(time.RFC3339)
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func pluralizeKind(kind string) string {
	low := strings.ToLower(kind)
	switch low {
	case "endpoints":
		return "endpoints"
	case "ingress":
		return "ingresses"
	case "ingressclass":
		return "ingressclasses"
	case "gatewayclass":
		return "gatewayclasses"
	case "networkpolicy":
		return "networkpolicies"
	case "storageclass":
		return "storageclasses"
	case "runtimeclass":
		return "runtimeclasses"
	case "priorityclass":
		return "priorityclasses"
	default:
		if strings.HasSuffix(low, "y") && !strings.HasSuffix(low, "ay") && !strings.HasSuffix(low, "ey") && !strings.HasSuffix(low, "oy") && !strings.HasSuffix(low, "uy") {
			return low[:len(low)-1] + "ies"
		}
		if strings.HasSuffix(low, "s") || strings.HasSuffix(low, "x") || strings.HasSuffix(low, "ch") || strings.HasSuffix(low, "sh") {
			return low + "es"
		}
		return low + "s"
	}
}

func gvkResourcePath(apiVersion, kind, namespace, name string) (string, error) {
	plural := pluralizeKind(kind)
	clusterScoped := map[string]bool{
		"node": true, "namespace": true, "persistentvolume": true,
		"clusterrole": true, "clusterrolebinding": true, "storageclass": true,
		"ingressclass": true, "gatewayclass": true, "customresourcedefinition": true, "priorityclass": true,
	}[strings.ToLower(kind)]

	ns := namespace
	if ns == "" && !clusterScoped {
		if apiVersion == "" || apiVersion == "v1" || strings.HasPrefix(apiVersion, "apps/") || strings.HasPrefix(apiVersion, "batch/") || strings.HasPrefix(apiVersion, "networking.k8s.io/") || strings.HasPrefix(apiVersion, "gateway.networking.k8s.io/") {
			ns = "default"
		} else {
			clusterScoped = true
		}
	}

	if apiVersion == "" || apiVersion == "v1" {
		if clusterScoped {
			return fmt.Sprintf("/api/v1/%s/%s", plural, url.PathEscape(name)), nil
		}
		return fmt.Sprintf("/api/v1/namespaces/%s/%s/%s", url.PathEscape(ns), plural, url.PathEscape(name)), nil
	}
	if clusterScoped {
		return fmt.Sprintf("/apis/%s/%s/%s", apiVersion, plural, url.PathEscape(name)), nil
	}
	return fmt.Sprintf("/apis/%s/namespaces/%s/%s/%s", apiVersion, url.PathEscape(ns), plural, url.PathEscape(name)), nil
}

// prettyJSON stores raw JSON compactly during LIST/WATCH to avoid indenting
// hundreds of unopened objects on every sync; PrettyJSON formats lazily when inspected.
func prettyJSON(raw json.RawMessage) string {
	return string(raw)
}

// PrettyJSON formats a raw JSON string with 2-space indentation on demand.
func PrettyJSON(rawJSON string) string {
	if strings.TrimSpace(rawJSON) == "" {
		return ""
	}
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(rawJSON), "", "  ") != nil {
		return rawJSON
	}
	return buf.String()
}

func JSONToYAML(rawJSON string, stripManagedFields bool) string {
	if strings.TrimSpace(rawJSON) == "" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		return rawJSON
	}
	if stripManagedFields {
		if meta, ok := obj["metadata"].(map[string]any); ok {
			delete(meta, "managedFields")
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(obj); err != nil {
		return rawJSON
	}
	// yaml.Encoder.Close only releases encoder state for in-memory buffers;
	// the encoded document is already complete in buf.
	_ = enc.Close()
	return buf.String()
}

// ConfigMapEntry represents one key-value pair extracted from a ConfigMap's data or binaryData.
type ConfigMapEntry struct {
	Key    string
	Value  string // text value for data; base64 string for binaryData
	Binary bool
	Size   int
}

// ExtractConfigMapEntries extracts all data and binaryData entries from a ConfigMap JSON
// document, sorted alphabetically by key.
func ExtractConfigMapEntries(rawJSON string) []ConfigMapEntry {
	if strings.TrimSpace(rawJSON) == "" {
		return nil
	}
	var cm struct {
		Data       map[string]string `json:"data"`
		BinaryData map[string]string `json:"binaryData"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &cm); err != nil {
		return nil
	}
	out := make([]ConfigMapEntry, 0, len(cm.Data)+len(cm.BinaryData))
	for k, v := range cm.Data {
		out = append(out, ConfigMapEntry{
			Key:    k,
			Value:  v,
			Binary: false,
			Size:   len(v),
		})
	}
	for k, b64 := range cm.BinaryData {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		sz := len(raw)
		if err != nil {
			sz = len(b64)
		}
		out = append(out, ConfigMapEntry{
			Key:    k,
			Value:  b64,
			Binary: true,
			Size:   sz,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return !out[i].Binary && out[j].Binary
	})
	return out
}

func FormatConfigMapData(rawJSON string) string {
	var cm struct {
		Data       map[string]string `json:"data"`
		BinaryData map[string]string `json:"binaryData"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &cm); err != nil {
		return rawJSON
	}
	if len(cm.Data) == 0 && len(cm.BinaryData) == 0 {
		return "(ConfigMap has no data keys)"
	}
	var keys []string
	for k := range cm.Data {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteString("\n")
		}
		val := cm.Data[k]
		if strings.Contains(val, "\n") {
			fmt.Fprintf(&sb, "=== %s ===\n%s\n", k, strings.TrimRight(val, "\n"))
		} else {
			fmt.Fprintf(&sb, "%s: %s\n", k, val)
		}
	}
	if len(cm.BinaryData) > 0 {
		var bkeys []string
		for k := range cm.BinaryData {
			bkeys = append(bkeys, k)
		}
		sort.Strings(bkeys)
		for _, k := range bkeys {
			raw, _ := base64.StdEncoding.DecodeString(cm.BinaryData[k])
			fmt.Fprintf(&sb, "%s: <binaryData: %d bytes>\n", k, len(raw))
		}
	}
	return sb.String()
}

func FormatSecretData(rawJSON string, reveal bool) string {
	var sec struct {
		Type       string            `json:"type"`
		Data       map[string]string `json:"data"`
		StringData map[string]string `json:"stringData"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &sec); err != nil {
		return rawJSON
	}
	if len(sec.Data) == 0 && len(sec.StringData) == 0 {
		return fmt.Sprintf("Type: %s\n\n(Secret has no data keys)", sec.Type)
	}

	var keys []string
	for k := range sec.Data {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	if sec.Type != "" {
		fmt.Fprintf(&sb, "# Type: %s\n", sec.Type)
	}
	if !reveal {
		sb.WriteString("# Values are masked. Toggle 'Reveal Values' above to base64-decode.\n\n")
	} else {
		sb.WriteString("# Decoded secret values:\n\n")
	}

	for _, k := range keys {
		b64 := sec.Data[k]
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if !reveal {
			if err == nil {
				fmt.Fprintf(&sb, "%s: •••••••••••• (%d bytes)\n", k, len(decoded))
			} else {
				fmt.Fprintf(&sb, "%s: ••••••••••••\n", k)
			}
			continue
		}
		if err != nil {
			fmt.Fprintf(&sb, "%s: <invalid base64: %v>\n", k, err)
			continue
		}
		if !utf8.Valid(decoded) {
			fmt.Fprintf(&sb, "%s: <binary: %d bytes, base64=%s>\n", k, len(decoded), b64)
			continue
		}
		str := string(decoded)
		if strings.Contains(str, "\n") {
			fmt.Fprintf(&sb, "=== %s (%d bytes) ===\n%s\n\n", k, len(decoded), strings.TrimRight(str, "\n"))
		} else {
			fmt.Fprintf(&sb, "%s: %s\n", k, str)
		}
	}
	return sb.String()
}
