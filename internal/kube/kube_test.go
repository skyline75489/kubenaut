package kube

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMultiKubeconfigAndAPIClient(t *testing.T) {
	var (
		mu            sync.Mutex
		scaledTo      int
		scaledStsTo   int
		restarted     bool
		restartedDS   bool
		cronSuspended bool
		triggeredJob  string
		deletedCustom string
		appliedYAML   string
		deletedPod    string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token-alpha" {
			http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/nodes":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"node-1","labels":{"node-role.kubernetes.io/control-plane":""},"creationTimestamp":"2026-12-01T00:00:00Z"},"status":{"capacity":{"cpu":"8","memory":"16777216Ki"},"conditions":[{"type":"Ready","status":"True"}],"addresses":[{"type":"InternalIP","address":"10.0.0.10"}],"nodeInfo":{"kubeletVersion":"v1.32.0","osImage":"Ubuntu 24.04"}}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"default"}},{"metadata":{"name":"kube-system"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/pods":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"web-0","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"nodeName":"node-1","initContainers":[{"name":"init-db"}],"containers":[{"name":"nginx"},{"name":"sidecar"}]},"status":{"phase":"Running","podIP":"10.244.0.5","containerStatuses":[{"name":"nginx","ready":true,"restartCount":1},{"name":"sidecar","ready":true,"restartCount":0}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/apps/v1/deployments":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"web","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"replicas":3},"status":{"readyReplicas":3,"updatedReplicas":3,"availableReplicas":3}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/apps/v1/statefulsets":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"pg","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"replicas":2},"status":{"readyReplicas":2}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/apps/v1/daemonsets":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"fluentbit","namespace":"kube-system","creationTimestamp":"2026-12-01T00:00:00Z"},"spec":{"template":{"spec":{"nodeSelector":{"kubernetes.io/os":"linux"}}}},"status":{"desiredNumberScheduled":3,"currentNumberScheduled":3,"numberReady":3,"updatedNumberScheduled":3,"numberAvailable":3}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/batch/v1/jobs":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"migrate-1","namespace":"default","creationTimestamp":"2026-12-11T00:00:00Z"},"spec":{"completions":1},"status":{"succeeded":1,"startTime":"2026-12-11T00:00:00Z","completionTime":"2026-12-11T00:00:12Z","conditions":[{"type":"Complete","status":"True"}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/batch/v1/cronjobs":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"nightly-backup","namespace":"default","creationTimestamp":"2026-12-01T00:00:00Z"},"spec":{"schedule":"0 2 * * *","suspend":false},"status":{"active":[]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/batch/v1/namespaces/default/cronjobs/nightly-backup":
			_, _ = w.Write([]byte(`{"metadata":{"name":"nightly-backup","uid":"cj-123"},"spec":{"jobTemplate":{"metadata":{"labels":{"app":"backup"}},"spec":{"template":{"spec":{"restartPolicy":"Never"}}}}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/apis/batch/v1/namespaces/default/jobs":
			var job map[string]any
			_ = json.NewDecoder(r.Body).Decode(&job)
			if meta, ok := job["metadata"].(map[string]any); ok {
				mu.Lock()
				triggeredJob, _ = meta["name"].(string)
				mu.Unlock()
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/batch/v1/namespaces/default/cronjobs/nightly-backup":
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), `"suspend":true`) {
				mu.Lock()
				cronSuspended = true
				mu.Unlock()
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/services":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"web-svc","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"type":"LoadBalancer","clusterIP":"10.96.0.10","ports":[{"port":80,"nodePort":30080,"protocol":"TCP"}]},"status":{"loadBalancer":{"ingress":[{"ip":"203.0.113.10"}]}}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/networking.k8s.io/v1/ingresses":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"web-ing","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"ingressClassName":"nginx","tls":[{}],"rules":[{"host":"app.example.com"}]},"status":{"loadBalancer":{"ingress":[{"ip":"203.0.113.10"}]}}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/persistentvolumeclaims":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"pg-data","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"spec":{"volumeName":"pv-001","storageClassName":"fast-ssd","accessModes":["ReadWriteOnce"]},"status":{"phase":"Bound","capacity":{"storage":"50Gi"}}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/configmaps":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"app-cfg","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"data":{"ENV":"prod","LOG":"info"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/secrets":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"db-creds","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"type":"Opaque","data":{"password":"` + base64.StdEncoding.EncodeToString([]byte("s3cr3t")) + `"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/apiextensions.k8s.io/v1/customresourcedefinitions":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"certificates.cert-manager.io","creationTimestamp":"2026-12-01T00:00:00Z"},"spec":{"group":"cert-manager.io","scope":"Namespaced","names":{"kind":"Certificate","plural":"certificates"},"versions":[{"name":"v1","served":true,"storage":true}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/cert-manager.io/v1/certificates":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"uid":"cert-1","name":"tls-app","namespace":"default","creationTimestamp":"2026-12-10T00:00:00Z"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/apis/cert-manager.io/v1/namespaces/default/certificates/tls-app":
			mu.Lock()
			deletedCustom = "default/tls-app"
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/events"):
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"uid":"ev-1","namespace":"default","creationTimestamp":"2026-12-12T00:00:00Z"},"type":"Warning","reason":"BackOff","count":4,"message":"Back-off restarting failed container","involvedObject":{"kind":"Pod","name":"web-0"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces/default/pods/web-0/log":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("container=" + r.URL.Query().Get("container") + " prev=" + r.URL.Query().Get("previous")))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/apps/v1/namespaces/default/deployments/web/scale":
			var body struct {
				Spec struct {
					Replicas int `json:"replicas"`
				} `json:"spec"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			scaledTo = body.Spec.Replicas
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/apps/v1/namespaces/default/statefulsets/pg/scale":
			var body struct {
				Spec struct {
					Replicas int `json:"replicas"`
				} `json:"spec"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			scaledStsTo = body.Spec.Replicas
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/apps/v1/namespaces/kube-system/daemonsets/fluentbit":
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), "restartedAt") {
				mu.Lock()
				restartedDS = true
				mu.Unlock()
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/apps/v1/namespaces/default/deployments/web":
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			if strings.Contains(string(b), "restartedAt") {
				restarted = true
			}
			if r.Header.Get("Content-Type") == "application/apply-patch+yaml" {
				appliedYAML = string(b)
			}
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/namespaces/default/pods/web-0":
			mu.Lock()
			deletedPod = "default/web-0"
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	kc1 := filepath.Join(tmp, "config-a.yaml")
	kc2 := filepath.Join(tmp, "config-b.yaml")
	tokFile := filepath.Join(tmp, "token.txt")
	_ = os.WriteFile(tokFile, []byte("test-token-alpha\n"), 0o600)

	_ = os.WriteFile(kc1, []byte("apiVersion: v1\ncurrent-context: ctx-alpha\ncontexts:\n  - name: ctx-alpha\n    context:\n      cluster: cl-alpha\n      user: usr-alpha\nclusters:\n  - name: cl-alpha\n    cluster:\n      server: "+srv.URL+"\nusers:\n  - name: usr-alpha\n    user:\n      tokenFile: token.txt\n"), 0o600)
	_ = os.WriteFile(kc2, []byte("apiVersion: v1\ncontexts:\n  - name: ctx-beta\n    context:\n      cluster: cl-beta\n      user: usr-beta\nclusters:\n  - name: cl-beta\n    cluster:\n      server: http://127.0.0.1:1\nusers:\n  - name: usr-beta\n    user:\n      token: token-beta\n"), 0o600)

	client, err := NewClient(kc1 + string(filepath.ListSeparator) + kc2)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if len(client.Contexts) != 2 {
		t.Fatalf("expected 2 merged contexts, got %v", client.Contexts)
	}

	ctx := context.Background()
	snap := client.FetchSnapshot(ctx)
	if snap.Err != "" {
		t.Fatalf("FetchSnapshot error: %s", snap.Err)
	}
	if len(snap.Nodes) != 1 || snap.Nodes[0].Memory != "16.0 Gi" {
		t.Fatalf("unexpected nodes: %+v", snap.Nodes)
	}
	if len(snap.StatefulSets) != 1 || len(snap.DaemonSets) != 1 || len(snap.Jobs) != 1 || len(snap.CronJobs) != 1 {
		t.Fatalf("expected workloads populated")
	}

	insts, err := client.FetchCRDInstances(ctx, snap.CRDs[0])
	if err != nil || len(insts) != 1 || insts[0].Status != "Ready" {
		t.Fatalf("unexpected CRD instances: %+v (err=%v)", insts, err)
	}
	if err := client.DeleteCRDInstance(ctx, insts[0]); err != nil {
		t.Fatalf("DeleteCRDInstance failed: %v", err)
	}
	if err := client.ScaleDeployment(ctx, "default", "web", 5); err != nil {
		t.Fatalf("ScaleDeployment failed: %v", err)
	}
	if err := client.ScaleWorkload(ctx, "StatefulSet", "default", "pg", 4); err != nil {
		t.Fatalf("ScaleWorkload StatefulSet failed: %v", err)
	}
	if err := client.RestartDeployment(ctx, "default", "web"); err != nil {
		t.Fatalf("RestartDeployment failed: %v", err)
	}
	if err := client.RestartWorkload(ctx, "DaemonSet", "kube-system", "fluentbit"); err != nil {
		t.Fatalf("RestartWorkload DaemonSet failed: %v", err)
	}
	if err := client.SetCronJobSuspend(ctx, "default", "nightly-backup", true); err != nil {
		t.Fatalf("SetCronJobSuspend failed: %v", err)
	}
	if _, err := client.TriggerCronJob(ctx, "default", "nightly-backup"); err != nil {
		t.Fatalf("TriggerCronJob failed: %v", err)
	}
	if err := client.ApplyYAML(ctx, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  namespace: default\n"); err != nil {
		t.Fatalf("ApplyYAML failed: %v", err)
	}
	if err := client.DeleteResource(ctx, "Pod", "default", "web-0"); err != nil {
		t.Fatalf("DeleteResource failed: %v", err)
	}

	mu.Lock()
	if scaledTo != 5 || scaledStsTo != 4 || !restarted || !restartedDS || !cronSuspended || triggeredJob == "" || deletedCustom != "default/tls-app" || deletedPod != "default/web-0" || !strings.Contains(appliedYAML, "kind: Deployment") {
		t.Fatalf("unexpected mutation state")
	}
	mu.Unlock()
}

func TestSecretConfigMapStreamWatchAndPortForwardHelpers(t *testing.T) {
	secJSON := `{"type":"Opaque","data":{"api_key":"` + base64.StdEncoding.EncodeToString([]byte("super-secret-value")) + `"}}`
	if strings.Contains(FormatSecretData(secJSON, false), "super-secret-value") {
		t.Fatalf("expected secret masked")
	}
	if !strings.Contains(FormatSecretData(secJSON, true), "api_key: super-secret-value") {
		t.Fatalf("expected secret revealed")
	}
	if strings.Contains(JSONToYAML(`{"metadata":{"name":"demo","managedFields":[{}]}}`, true), "managedFields") {
		t.Fatalf("expected managedFields stripped")
	}

	buf := AppendRollingLog("", "first-line-0123456789\nsecond-line-0123456789\nthird-line-0123456789\n", 45)
	if strings.Contains(buf, "first-line") || !strings.Contains(buf, "third-line") {
		t.Fatalf("unexpected rolling log buffer:\n%s", buf)
	}

	ports := ExtractTargetPorts(`{"kind":"Pod","spec":{"containers":[{"ports":[{"containerPort":8080},{"containerPort":9090}]}]}}`)
	if len(ports) != 2 || ports[0] != 8080 || ports[1] != 9090 {
		t.Fatalf("unexpected extracted ports: %v", ports)
	}

	done := make(chan struct{})
	sq := newTermSizeQueue(done)
	sq.Push(132, 42)
	if sz := sq.Next(); sz == nil || sz.Width != 132 || sz.Height != 42 {
		t.Fatalf("unexpected TerminalSizeQueue Next(): %+v", sz)
	}
	close(done)
	if sq.Next() != nil {
		t.Fatalf("expected nil after done channel closed")
	}

	// Test WatchHub live informers + 410 recovery
	var (
		mu          sync.Mutex
		podWatchCnt int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		isWatch := r.URL.Query().Get("watch") == "true"
		if r.URL.Path == "/api/v1/pods" {
			if !isWatch {
				_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"10"},"items":[{"metadata":{"name":"initial-pod","namespace":"default","resourceVersion":"10"},"spec":{"containers":[{"name":"app"}]},"status":{"phase":"Pending"}}]}`))
				return
			}
			flusher, _ := w.(http.Flusher)
			mu.Lock()
			podWatchCnt++
			attempt := podWatchCnt
			mu.Unlock()

			if attempt == 1 {
				_, _ = w.Write([]byte(`{"type":"MODIFIED","object":{"metadata":{"name":"initial-pod","namespace":"default","resourceVersion":"12"},"spec":{"containers":[{"name":"app"}]},"status":{"phase":"Running","podIP":"10.244.1.9"}}}` + "\n"))
				_, _ = w.Write([]byte(`{"type":"ERROR","object":{"code":410,"message":"too old resource version"}}` + "\n"))
				if flusher != nil {
					flusher.Flush()
				}
				return
			}
			_, _ = w.Write([]byte(`{"type":"DELETED","object":{"metadata":{"name":"initial-pod","namespace":"default","resourceVersion":"13"}}}` + "\n"))
			if flusher != nil {
				flusher.Flush()
			}
			<-r.Context().Done()
			return
		}
		if isWatch {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	kc := filepath.Join(tmp, "kubeconfig")
	_ = os.WriteFile(kc, []byte("apiVersion: v1\ncurrent-context: c\ncontexts:\n- name: c\n  context:\n    cluster: cl\nclusters:\n- name: cl\n  cluster:\n    server: "+srv.URL+"\n"), 0o600)
	client, err := NewClient(kc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	var (
		latestMu   sync.Mutex
		latestSnap *ClusterSnapshot
		modPodIP   string
	)
	hub := NewWatchHub(
		client,
		func(s *ClusterSnapshot) {
			latestMu.Lock()
			latestSnap = s
			latestMu.Unlock()
		},
		func(kind, ns, name, rawJSON string) {
			if kind == "Pod" && ns == "default" && name == "initial-pod" && strings.Contains(rawJSON, "10.244.1.9") {
				latestMu.Lock()
				modPodIP = "10.244.1.9"
				latestMu.Unlock()
			}
		},
		nil,
	)

	ctx, cancel := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		hub.Run(ctx)
	}()

	deadline := time.Now().Add(4 * time.Second)
	recovered := false
	for time.Now().Before(deadline) {
		latestMu.Lock()
		gotMod := modPodIP == "10.244.1.9"
		snap := latestSnap
		latestMu.Unlock()
		mu.Lock()
		watches := podWatchCnt
		mu.Unlock()
		if gotMod && watches >= 2 && snap != nil && len(snap.Pods) == 0 {
			recovered = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	<-hubDone
	if !recovered {
		t.Fatalf("WatchHub did not complete live MODIFIED + 410 relist + DELETED cycle")
	}
}

func TestNodeCordonUncordon(t *testing.T) {
	var (
		mu      sync.Mutex
		patches []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch && r.URL.Path == "/api/v1/nodes/worker-1" {
			if ct := r.Header.Get("Content-Type"); ct != "application/strategic-merge-patch+json" {
				t.Errorf("unexpected Content-Type: %q", ct)
			}
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			patches = append(patches, string(body))
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"kind":"Node","metadata":{"name":"worker-1"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := &Client{
		Server:      srv.URL,
		httpClient:  srv.Client(),
		ContextName: "test",
	}

	if err := client.SetNodeUnschedulable(context.Background(), "worker-1", true); err != nil {
		t.Fatalf("cordon failed: %v", err)
	}
	if err := client.SetNodeUnschedulable(context.Background(), "worker-1", false); err != nil {
		t.Fatalf("uncordon failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(patches) != 2 || patches[0] != `{"spec":{"unschedulable":true}}` || patches[1] != `{"spec":{"unschedulable":false}}` {
		t.Fatalf("unexpected cordon/uncordon patches: %v", patches)
	}
	if !IsNodeUnschedulable(`{"spec":{"unschedulable":true}}`) || IsNodeUnschedulable(`{"spec":{"unschedulable":false}}`) {
		t.Fatalf("IsNodeUnschedulable returned wrong value")
	}
}

func TestGatewayAPIDiscoveryFetchWatchAndMutations(t *testing.T) {
	// 1. Cluster without Gateway API CRDs (404 on /apis/gateway.networking.k8s.io) must not error.
	noGWSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/apis/gateway.networking.k8s.io") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer noGWSrv.Close()

	noGWClient := &Client{Server: noGWSrv.URL, httpClient: noGWSrv.Client(), ContextName: "no-gw"}
	snapNoGW := noGWClient.FetchSnapshot(context.Background())
	if snapNoGW.Err != "" || snapNoGW.GatewayAPIInstalled {
		t.Fatalf("expected clean snapshot without Gateway API, err=%q installed=%v", snapNoGW.Err, snapNoGW.GatewayAPIInstalled)
	}

	// 2. Cluster with mixed v1 + v1alpha2 Gateway API CRDs + Watch + Apply + Delete.
	var (
		mu          sync.Mutex
		applied     []string
		deletedPath []string
	)
	gwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		isWatch := r.URL.Query().Get("watch") == "true"

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io":
			_, _ = w.Write([]byte(`{"name":"gateway.networking.k8s.io","versions":[{"groupVersion":"gateway.networking.k8s.io/v1","version":"v1"},{"groupVersion":"gateway.networking.k8s.io/v1alpha2","version":"v1alpha2"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1":
			_, _ = w.Write([]byte(`{"resources":[{"name":"gatewayclasses"},{"name":"gateways"},{"name":"gateways/status"},{"name":"httproutes"},{"name":"grpcroutes"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1alpha2":
			_, _ = w.Write([]byte(`{"resources":[{"name":"tlsroutes"},{"name":"tcproutes"},{"name":"grpcroutes"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1/gatewayclasses":
			if isWatch {
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"20"},"items":[{"metadata":{"name":"envoy","creationTimestamp":"2026-12-01T00:00:00Z"},"spec":{"controllerName":"gateway.envoyproxy.io/gatewayclass-controller","description":"Envoy Gateway"},"status":{"conditions":[{"type":"Accepted","status":"True"}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1/gateways":
			if isWatch {
				flusher, _ := w.(http.Flusher)
				_, _ = w.Write([]byte(`{"type":"MODIFIED","object":{"metadata":{"name":"prod-gw","namespace":"infra","resourceVersion":"25","creationTimestamp":"2026-12-05T00:00:00Z"},"spec":{"gatewayClassName":"envoy","listeners":[{"name":"http","port":80,"protocol":"HTTP"},{"name":"https","port":443,"protocol":"HTTPS","hostname":"api.example.com"}]},"status":{"addresses":[{"type":"IPAddress","value":"203.0.113.99"}],"conditions":[{"type":"Accepted","status":"True"},{"type":"Programmed","status":"True"}],"listeners":[{"name":"http","attachedRoutes":2},{"name":"https","attachedRoutes":3}]}}}` + "\n"))
				if flusher != nil {
					flusher.Flush()
				}
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"21"},"items":[{"metadata":{"name":"prod-gw","namespace":"infra","creationTimestamp":"2026-12-05T00:00:00Z"},"spec":{"gatewayClassName":"envoy","listeners":[{"name":"http","port":80,"protocol":"HTTP"},{"name":"https","port":443,"protocol":"HTTPS","hostname":"api.example.com"}]},"status":{"addresses":[{"type":"IPAddress","value":"203.0.113.50"}],"conditions":[{"type":"Accepted","status":"True"},{"type":"Programmed","status":"True"}],"listeners":[{"name":"http","attachedRoutes":1},{"name":"https","attachedRoutes":2}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1/httproutes":
			if isWatch {
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"22"},"items":[{"metadata":{"name":"web-route","namespace":"default","creationTimestamp":"2026-12-06T00:00:00Z"},"spec":{"parentRefs":[{"namespace":"infra","name":"prod-gw","sectionName":"https"}],"hostnames":["api.example.com"],"rules":[{"backendRefs":[{"name":"api-svc","port":8080}]}]},"status":{"parents":[{"conditions":[{"type":"Accepted","status":"True"},{"type":"ResolvedRefs","status":"True"}]}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1/grpcroutes":
			if isWatch {
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"23"},"items":[{"metadata":{"name":"rpc-route","namespace":"default","creationTimestamp":"2026-12-06T00:00:00Z"},"spec":{"parentRefs":[{"name":"prod-gw"}],"hostnames":["grpc.example.com"],"rules":[{"backendRefs":[{"name":"missing-svc","port":9090}]}]},"status":{"parents":[{"conditions":[{"type":"Accepted","status":"True"},{"type":"ResolvedRefs","status":"False","reason":"BackendNotFound"}]}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1alpha2/tlsroutes":
			if isWatch {
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"24"},"items":[]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1alpha2/tcproutes":
			if isWatch {
				<-r.Context().Done()
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"24"},"items":[{"metadata":{"name":"db-tcp","namespace":"default","creationTimestamp":"2026-12-06T00:00:00Z"},"spec":{"parentRefs":[{"namespace":"infra","name":"prod-gw","port":5432}],"rules":[{"backendRefs":[{"name":"pg-svc","port":5432}]}]},"status":{"parents":[{"conditions":[{"type":"Accepted","status":"True"}]}]}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/gateway.networking.k8s.io/v1/gatewayclasses/envoy":
			_, _ = w.Write([]byte(`{"metadata":{"name":"envoy","creationTimestamp":"2026-12-01T00:00:00Z"},"spec":{"controllerName":"io.envoyproxy/gatewayclass-controller"}}`))
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/apis/gateway.networking.k8s.io/"):
			mu.Lock()
			applied = append(applied, r.URL.Path)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/apis/gateway.networking.k8s.io/"):
			mu.Lock()
			deletedPath = append(deletedPath, r.URL.Path)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			if isWatch {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
		}
	}))
	defer gwSrv.Close()

	client := &Client{Server: gwSrv.URL, httpClient: gwSrv.Client(), ContextName: "gw-test"}
	ctx := context.Background()
	snap := client.FetchSnapshot(ctx)
	if snap.Err != "" || !snap.GatewayAPIInstalled {
		t.Fatalf("expected Gateway API snapshot, err=%q installed=%v", snap.Err, snap.GatewayAPIInstalled)
	}
	if snap.GatewayAPIVersions["grpcroutes"] != "v1" || snap.GatewayAPIVersions["tcproutes"] != "v1alpha2" {
		t.Fatalf("expected v1 preferred over v1alpha2 for grpcroutes and v1alpha2 for tcproutes, got %v", snap.GatewayAPIVersions)
	}
	if len(snap.GatewayClasses) != 1 || snap.GatewayClasses[0].Status != "Accepted" || snap.GatewayClasses[0].RawJSON != "" {
		t.Fatalf("unexpected GatewayClasses (expected empty RawJSON on LIST): %+v", snap.GatewayClasses)
	}
	gcRaw, err := client.FetchResourceJSON(ctx, snap.GatewayClasses[0].APIVersion, "GatewayClass", "", "envoy")
	if err != nil || !strings.Contains(gcRaw, `"kind":"GatewayClass"`) {
		t.Fatalf("expected FetchResourceJSON to return GatewayClass JSON with GVK, err=%v raw=%q", err, gcRaw)
	}
	if len(snap.Gateways) != 1 || snap.Gateways[0].Status != "Programmed" || snap.Gateways[0].AttachedRoutes != 3 || snap.Gateways[0].Addresses != "203.0.113.50" || !strings.Contains(snap.Gateways[0].Listeners, "443/HTTPS (api.example.com)") {
		t.Fatalf("unexpected Gateways: %+v", snap.Gateways)
	}
	if len(snap.GatewayRoutes) != 3 {
		t.Fatalf("expected 3 GatewayRoutes (GRPCRoute, HTTPRoute, TCPRoute), got %d: %+v", len(snap.GatewayRoutes), snap.GatewayRoutes)
	}
	byKind := map[string]GatewayRouteItem{}
	for _, r := range snap.GatewayRoutes {
		byKind[r.Kind] = r
	}
	if byKind["HTTPRoute"].ParentRefs != "infra/prod-gw:https" || byKind["HTTPRoute"].Backends != "api-svc:8080" || byKind["HTTPRoute"].Status != "Accepted" {
		t.Fatalf("unexpected HTTPRoute: %+v", byKind["HTTPRoute"])
	}
	if byKind["GRPCRoute"].Status != "BackendNotFound" {
		t.Fatalf("expected GRPCRoute BackendNotFound status, got %+v", byKind["GRPCRoute"])
	}
	if byKind["TCPRoute"].Hostnames != "-" || byKind["TCPRoute"].APIVersion != "gateway.networking.k8s.io/v1alpha2" {
		t.Fatalf("unexpected TCPRoute: %+v", byKind["TCPRoute"])
	}

	// Verify Server-Side Apply for cluster-scoped GatewayClass & namespaced Gateway (omitted namespace -> default)
	if err := client.ApplyYAML(ctx, "apiVersion: gateway.networking.k8s.io/v1\nkind: GatewayClass\nmetadata:\n  name: envoy\n"); err != nil {
		t.Fatalf("ApplyYAML GatewayClass failed: %v", err)
	}
	if err := client.ApplyYAML(ctx, "apiVersion: gateway.networking.k8s.io/v1\nkind: Gateway\nmetadata:\n  name: edge-gw\n"); err != nil {
		t.Fatalf("ApplyYAML Gateway failed: %v", err)
	}
	if err := client.DeleteResourceByAPIVersion(ctx, "gateway.networking.k8s.io/v1alpha2", "TCPRoute", "default", "db-tcp"); err != nil {
		t.Fatalf("DeleteResourceByAPIVersion TCPRoute failed: %v", err)
	}
	if err := client.DeleteResourceByAPIVersion(ctx, "gateway.networking.k8s.io/v1", "GatewayClass", "", "envoy"); err != nil {
		t.Fatalf("DeleteResourceByAPIVersion GatewayClass failed: %v", err)
	}

	mu.Lock()
	if len(applied) != 2 || applied[0] != "/apis/gateway.networking.k8s.io/v1/gatewayclasses/envoy" || applied[1] != "/apis/gateway.networking.k8s.io/v1/namespaces/default/gateways/edge-gw" {
		t.Fatalf("unexpected applied paths: %v", applied)
	}
	if len(deletedPath) != 2 || deletedPath[0] != "/apis/gateway.networking.k8s.io/v1alpha2/namespaces/default/tcproutes/db-tcp" || deletedPath[1] != "/apis/gateway.networking.k8s.io/v1/gatewayclasses/envoy" {
		t.Fatalf("unexpected deleted paths: %v", deletedPath)
	}
	mu.Unlock()

	// Verify WatchHub live MODIFIED update for Gateway
	var (
		watchMu   sync.Mutex
		updatedIP string
		gotModCB  bool
	)
	hub := NewWatchHub(
		client,
		func(s *ClusterSnapshot) {
			watchMu.Lock()
			if len(s.Gateways) == 1 && s.Gateways[0].Addresses == "203.0.113.99" && s.Gateways[0].AttachedRoutes == 5 {
				updatedIP = s.Gateways[0].Addresses
			}
			watchMu.Unlock()
		},
		func(kind, ns, name, rawJSON string) {
			if kind == "Gateway" && ns == "infra" && name == "prod-gw" && strings.Contains(rawJSON, "203.0.113.99") {
				watchMu.Lock()
				gotModCB = true
				watchMu.Unlock()
			}
		},
		nil,
	)
	wctx, wcancel := context.WithCancel(context.Background())
	wdone := make(chan struct{})
	go func() {
		defer close(wdone)
		hub.Run(wctx)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		watchMu.Lock()
		ok := updatedIP == "203.0.113.99" && gotModCB
		watchMu.Unlock()
		if ok {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	wcancel()
	<-wdone
	watchMu.Lock()
	if updatedIP != "203.0.113.99" || !gotModCB {
		t.Fatalf("expected WatchHub live Gateway update, ip=%q cb=%v", updatedIP, gotModCB)
	}
	watchMu.Unlock()
}

func TestMultiContextMetadataValidationAndProgressiveFetch(t *testing.T) {
	// 1. ValidateKubeconfigYAML accepts valid configs and rejects empty / clusterless YAML
	if _, err := ValidateKubeconfigYAML([]byte("")); err == nil {
		t.Fatalf("expected error for empty kubeconfig YAML")
	}
	if _, err := ValidateKubeconfigYAML([]byte("apiVersion: v1\nkind: Config\n")); err == nil {
		t.Fatalf("expected error for kubeconfig without clusters")
	}
	ctxs, err := ValidateKubeconfigYAML([]byte(`
apiVersion: v1
kind: Config
clusters:
  - name: prod
    cluster:
      server: https://prod.example.com:6443
contexts:
  - name: prod-ctx
    context:
      cluster: prod
      user: admin
      namespace: payments
`))
	if err != nil || len(ctxs) != 1 || ctxs[0].Name != "prod-ctx" || ctxs[0].Namespace != "payments" || ctxs[0].Server != "https://prod.example.com:6443" {
		t.Fatalf("unexpected ValidateKubeconfigYAML result: %+v err=%v", ctxs, err)
	}

	// 2. Multi-file NewClientWithPaths + ContextInfos metadata + PrettyJSON
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/nodes":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[{"metadata":{"name":"fast-node"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`))
		case "/api/v1/secrets":
			// Simulate a slow remote secrets download
			time.Sleep(320 * time.Millisecond)
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"2"},"items":[{"metadata":{"name":"slow-sec","namespace":"default"},"type":"Opaque","data":{"k":"dg=="}}]}`))
		case "/apis/gateway.networking.k8s.io":
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
		}
	}))
	defer slowSrv.Close()

	tmp := t.TempDir()
	kcA := filepath.Join(tmp, "alpha.yaml")
	kcB := filepath.Join(tmp, "beta.yaml")
	_ = os.WriteFile(kcA, []byte("apiVersion: v1\ncurrent-context: ctx-a\nclusters:\n- name: cl-a\n  cluster:\n    server: "+slowSrv.URL+"\ncontexts:\n- name: ctx-a\n  context:\n    cluster: cl-a\n    namespace: app-a\n"), 0o600)
	_ = os.WriteFile(kcB, []byte("apiVersion: v1\nclusters:\n- name: cl-b\n  cluster:\n    server: https://beta.example.com:6443\ncontexts:\n- name: ctx-b\n  context:\n    cluster: cl-b\n    namespace: staging\n"), 0o600)

	client, err := NewClientWithPaths([]string{kcA, kcB, kcA})
	if err != nil {
		t.Fatalf("NewClientWithPaths failed: %v", err)
	}
	infos := client.ContextInfos()
	if len(infos) != 2 || infos[0].Name != "ctx-a" || infos[0].SourceFile != kcA || infos[0].Namespace != "app-a" || infos[1].Name != "ctx-b" || infos[1].SourceFile != kcB || infos[1].Namespace != "staging" {
		t.Fatalf("unexpected ContextInfos: %+v", infos)
	}
	if client.DefaultNamespace() != "app-a" {
		t.Fatalf("expected DefaultNamespace app-a, got %q", client.DefaultNamespace())
	}

	// 3. Progressive fetch emits partial snapshot with fast-node before slow secrets finish
	var (
		progMu        sync.Mutex
		sawPartial    bool
		partialHadNod bool
	)
	finalSnap := client.FetchSnapshotProgressive(context.Background(), func(partial ClusterSnapshot) {
		progMu.Lock()
		if partial.Syncing {
			sawPartial = true
			if len(partial.Nodes) == 1 && partial.Nodes[0].Name == "fast-node" && len(partial.Secrets) == 0 {
				partialHadNod = true
			}
		}
		progMu.Unlock()
	})
	progMu.Lock()
	if !sawPartial || !partialHadNod {
		t.Fatalf("expected progressive partial snapshot containing fast-node before slow secrets completed (sawPartial=%v partialHadNod=%v)", sawPartial, partialHadNod)
	}
	progMu.Unlock()
	if finalSnap.Syncing || len(finalSnap.Nodes) != 1 || len(finalSnap.Secrets) != 1 || finalSnap.SyncDone != finalSnap.SyncTotal {
		t.Fatalf("unexpected final progressive snapshot: syncing=%v done=%d/%d nodes=%d secrets=%d", finalSnap.Syncing, finalSnap.SyncDone, finalSnap.SyncTotal, len(finalSnap.Nodes), len(finalSnap.Secrets))
	}

	// 4. Lazy PrettyJSON formatting
	pretty := PrettyJSON(`{"kind":"Pod","metadata":{"name":"p1"}}`)
	if !strings.Contains(pretty, "\n  \"kind\": \"Pod\"") {
		t.Fatalf("expected PrettyJSON to indent JSON cleanly, got:\n%s", pretty)
	}
}

func TestResourceEventsMatchingAndFetch(t *testing.T) {
	var seenSelectors []string
	var seenPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		seenPaths = append(seenPaths, r.URL.Path)
		seenSelectors = append(seenSelectors, r.URL.Query().Get("fieldSelector"))
		switch r.URL.Path {
		case "/api/v1/namespaces/prod/events":
			_, _ = w.Write([]byte(`{"items":[
				{"metadata":{"uid":"ev-1","namespace":"prod","creationTimestamp":"2026-12-13T10:00:00Z"},"type":"Warning","reason":"BackOff","message":"Back-off restarting failed container","reportingComponent":"kubelet","series":{"count":6,"lastObservedTime":"2026-12-13T10:05:00Z"},"involvedObject":{"kind":"Pod","namespace":"prod","name":"api-0","uid":"pod-uid-1"}},
				{"metadata":{"uid":"ev-2","namespace":"prod","creationTimestamp":"2026-12-13T10:01:00Z"},"type":"Normal","reason":"Pulled","message":"Successfully pulled image","source":{"component":"kubelet"},"count":1,"lastTimestamp":"2026-12-13T10:01:00Z","involvedObject":{"kind":"Pod","namespace":"prod","name":"api-0"}}
			]}`))
		case "/api/v1/events":
			_, _ = w.Write([]byte(`{"items":[
				{"metadata":{"uid":"ev-node","namespace":"default","creationTimestamp":"2026-12-13T09:00:00Z"},"type":"Normal","reason":"NodeReady","message":"Node worker-1 status is now: NodeReady","source":{"component":"kubelet"},"count":1,"lastTimestamp":"2026-12-13T09:00:00Z","involvedObject":{"kind":"Node","name":"worker-1"}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	kc := filepath.Join(t.TempDir(), "config")
	yaml := "apiVersion: v1\nkind: Config\ncurrent-context: test\nclusters:\n- name: c\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: test\n  context:\n    cluster: c\n"
	if err := os.WriteFile(kc, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cli, err := NewClient(kc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	// Namespaced Pod fetch + series.count / reportingComponent / ordering check
	podEvts, err := cli.FetchResourceEvents(context.Background(), "Pod", "prod", "api-0")
	if err != nil {
		t.Fatalf("FetchResourceEvents(Pod): %v", err)
	}
	if len(podEvts) != 2 {
		t.Fatalf("expected 2 Pod events, got %d", len(podEvts))
	}
	if podEvts[0].Reason != "BackOff" || podEvts[0].Count != 6 || podEvts[0].Source != "kubelet" {
		t.Fatalf("unexpected newest Pod event: %+v", podEvts[0])
	}
	if seenPaths[0] != "/api/v1/namespaces/prod/events" || seenSelectors[0] != "involvedObject.name=api-0,involvedObject.kind=Pod" {
		t.Fatalf("unexpected Pod event request path=%q selector=%q", seenPaths[0], seenSelectors[0])
	}

	// Cluster-scoped Node fetch (Event metadata.namespace="default", involvedObject.namespace="")
	nodeEvts, err := cli.FetchResourceEvents(context.Background(), "Node", "", "worker-1")
	if err != nil {
		t.Fatalf("FetchResourceEvents(Node): %v", err)
	}
	if len(nodeEvts) != 1 || nodeEvts[0].Reason != "NodeReady" {
		t.Fatalf("expected 1 Node event, got %+v", nodeEvts)
	}
	if seenPaths[1] != "/api/v1/events" || seenSelectors[1] != "involvedObject.name=worker-1,involvedObject.kind=Node" {
		t.Fatalf("unexpected Node event request path=%q selector=%q", seenPaths[1], seenSelectors[1])
	}

	// PVC shorthand normalization & cross-namespace isolation
	pvcEv := EventItem{Key: "ev-pvc", Namespace: "prod", InvolvedKind: "PersistentVolumeClaim", InvolvedName: "pg-data", InvolvedNS: "prod", Reason: "ProvisioningSucceeded"}
	if !EventMatchesResource(pvcEv, "PVC", "prod", "pg-data") {
		t.Fatalf("expected PVC shorthand to match PersistentVolumeClaim event")
	}
	if EventMatchesResource(pvcEv, "PVC", "staging", "pg-data") {
		t.Fatalf("expected PVC event not to match different namespace")
	}

	// MergeResourceEvents deduplicates by Key keeping fresher Timestamp / higher Count
	older := EventItem{Key: "ev-1", Reason: "BackOff", Count: 2, Timestamp: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)}
	newer := EventItem{Key: "ev-1", Reason: "BackOff", Count: 6, Timestamp: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC)}
	other := EventItem{Key: "ev-2", Reason: "Pulled", Count: 1, Timestamp: time.Date(2026, 12, 13, 10, 1, 0, 0, time.UTC)}
	merged := MergeResourceEvents([]EventItem{older}, []EventItem{newer, other})
	if len(merged) != 2 || merged[0].Key != "ev-1" || merged[0].Count != 6 {
		t.Fatalf("unexpected merged events: %+v", merged)
	}
}

func TestRelationshipMetadataParsing(t *testing.T) {
	podRaw := json.RawMessage(`{
		"metadata": {
			"name": "api-7f8d9-abc",
			"namespace": "prod",
			"labels": {"app": "api", "tier": "backend", "app.kubernetes.io/instance": "api-rel"},
			"ownerReferences": [{"kind": "ReplicaSet", "name": "api-7f8d9", "controller": true}]
		},
		"spec": {
			"nodeName": "worker-1",
			"imagePullSecrets": [{"name": "ghcr-pull"}],
			"containers": [{
				"name": "app",
				"envFrom": [{"configMapRef": {"name": "env-cm"}}, {"secretRef": {"name": "env-sec"}}],
				"env": [{"valueFrom": {"configMapKeyRef": {"name": "key-cm"}}}, {"valueFrom": {"secretKeyRef": {"name": "key-sec"}}}]
			}],
			"volumes": [
				{"persistentVolumeClaim": {"claimName": "data-pvc"}},
				{"configMap": {"name": "vol-cm"}},
				{"secret": {"secretName": "vol-sec"}}
			]
		},
		"status": {"phase": "Running"}
	}`)
	pod, ok := parsePodItem(podRaw)
	if !ok {
		t.Fatalf("parsePodItem failed")
	}
	if pod.OwnerKind != "ReplicaSet" || pod.OwnerName != "api-7f8d9" || pod.HelmRelease != "api-rel" {
		t.Fatalf("unexpected pod owner/helm: %+v", pod)
	}
	for _, wantCM := range []string{"env-cm", "key-cm", "vol-cm"} {
		if !CSVContains(pod.ConfigMapsCSV, wantCM) {
			t.Fatalf("expected ConfigMap %q in %q", wantCM, pod.ConfigMapsCSV)
		}
	}
	for _, wantSec := range []string{"env-sec", "key-sec", "vol-sec", "ghcr-pull"} {
		if !CSVContains(pod.SecretsCSV, wantSec) {
			t.Fatalf("expected Secret %q in %q", wantSec, pod.SecretsCSV)
		}
	}
	if !CSVContains(pod.PVCsCSV, "data-pvc") {
		t.Fatalf("expected PVC data-pvc in %q", pod.PVCsCSV)
	}

	dep, ok := parseDeploymentItem(json.RawMessage(`{"metadata":{"name":"api","namespace":"prod","annotations":{"meta.helm.sh/release-name":"api-rel"}},"spec":{"selector":{"matchLabels":{"app":"api","tier":"backend"}}}}`))
	if !ok || !LabelsMatchSelector(pod.LabelsKV, dep.SelectorKV) || dep.HelmRelease != "api-rel" {
		t.Fatalf("expected Deployment selector to match Pod labels: dep=%+v podLabels=%q", dep, pod.LabelsKV)
	}
	if LabelsMatchSelector(pod.LabelsKV, EncodeLabelMap(map[string]string{"app": "api", "tier": "canary"})) {
		t.Fatalf("expected mismatched selector not to match pod labels")
	}

	ing, ok := parseIngressItem(json.RawMessage(`{"metadata":{"name":"web-ing","namespace":"prod"},"spec":{"rules":[{"host":"example.com","http":{"paths":[{"backend":{"service":{"name":"api-svc"}}}]}}]}}`))
	if !ok || !CSVContains(ing.BackendsCSV, "api-svc") {
		t.Fatalf("expected Ingress BackendsCSV to contain api-svc, got %q", ing.BackendsCSV)
	}
}

func TestWatchHubCoWGenerationsAndSmartAgeRefresh(t *testing.T) {
	oldTS := time.Now().Add(-5 * 24 * time.Hour)
	oldAge := FormatAge(oldTS)

	pods := make([]PodItem, 500)
	for i := range pods {
		pods[i] = PodItem{
			Namespace: "prod",
			Name:      fmt.Sprintf("pod-%03d", i),
			Status:    "Running",
			CreatedAt: oldTS,
			Age:       oldAge,
		}
	}
	deps := []DeploymentItem{
		{Namespace: "prod", Name: "api", CreatedAt: oldTS, Age: oldAge},
	}

	var latest *ClusterSnapshot
	hub := NewWatchHub(nil, func(s *ClusterSnapshot) { latest = s }, nil, nil)
	hub.SyncSnapshot(ClusterSnapshot{
		Namespaces:  []string{"All Namespaces", "prod"},
		Pods:        pods,
		Deployments: deps,
	})
	snap1 := latest
	if snap1 == nil || snap1.Gens.Pods == 0 || snap1.Gens.Deployments == 0 {
		t.Fatalf("expected SyncSnapshot to initialize non-zero slice generations")
	}

	// 1. Applying an Event must NOT copy Pods or Deployments slices or bump their generations
	hub.applyKubeEvent("ADDED", json.RawMessage(`{"metadata":{"uid":"ev-1","namespace":"prod","name":"ev-1","creationTimestamp":"2026-01-01T00:00:00Z"},"type":"Normal","reason":"Started","involvedObject":{"kind":"Pod","namespace":"prod","name":"pod-000"},"message":"started"}`))
	hub.mu.Lock()
	snap2, _ := hub.cloneLocked(false)
	hub.mu.Unlock()

	if snap2.Gens.Events <= snap1.Gens.Events {
		t.Fatalf("expected Events generation to increase")
	}
	if snap2.Gens.Pods != snap1.Gens.Pods || snap2.Gens.Deployments != snap1.Gens.Deployments {
		t.Fatalf("expected Pods/Deployments generations unchanged on Event watch")
	}
	if &snap2.Pods[0] != &snap1.Pods[0] || &snap2.Deployments[0] != &snap1.Deployments[0] {
		t.Fatalf("expected unchanged slices to share backing arrays (CoW zero-copy)")
	}

	// 2. Modifying & deleting a Pod triggers CoW on Pods ONLY without mutating snap2.Pods
	hub.applyPodEvent("MODIFIED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"pod-000"},"status":{"phase":"Succeeded"}}`))
	hub.applyPodEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"pod-001"}}`))
	hub.mu.Lock()
	snap3, _ := hub.cloneLocked(false)
	hub.mu.Unlock()

	if snap3.Gens.Pods <= snap2.Gens.Pods || snap3.Gens.Deployments != snap2.Gens.Deployments {
		t.Fatalf("expected only Pods gen to increment: pods %d->%d deps %d->%d", snap2.Gens.Pods, snap3.Gens.Pods, snap2.Gens.Deployments, snap3.Gens.Deployments)
	}
	if &snap3.Pods[0] == &snap2.Pods[0] {
		t.Fatalf("expected CoW clone for mutated Pods slice")
	}
	if len(snap2.Pods) != 500 || snap2.Pods[0].Status != "Running" {
		t.Fatalf("expected previous published snapshot snap2.Pods to remain immutable")
	}
	if len(snap3.Pods) != 499 {
		t.Fatalf("expected 499 pods after delete, got %d", len(snap3.Pods))
	}
	if &snap3.Deployments[0] != &snap2.Deployments[0] {
		t.Fatalf("expected untouched Deployments slice to remain shared")
	}

	// 3. Steady-state 15s age refresh must skip copying when no formatted Age changed
	hub.mu.Lock()
	_, changed := hub.cloneLocked(true)
	hub.mu.Unlock()
	if changed {
		t.Fatalf("expected steady-state 5d resources to report zero age changes")
	}

	// 4. Stale age on a young Pod triggers CoW ONLY on Pods, leaving Deployments untouched
	hub.mu.Lock()
	hub.pods.ensureWritable()
	hub.pods.items[0].CreatedAt = time.Now().Add(-20 * time.Second)
	hub.pods.items[0].Age = "1s"
	hub.pods.shared = true
	snap4, changed := hub.cloneLocked(true)
	hub.mu.Unlock()
	if !changed || snap4.Gens.Pods <= snap3.Gens.Pods || snap4.Gens.Deployments != snap3.Gens.Deployments {
		t.Fatalf("expected smart age refresh to update only Pods, changed=%v", changed)
	}
	if &snap4.Deployments[0] != &snap3.Deployments[0] {
		t.Fatalf("expected Deployments slice to stay shared during Pod-only age refresh")
	}
	if hub.cur.Pods != nil || hub.cur.Deployments != nil {
		t.Fatalf("expected WatchHub.cur not to retain duplicate resource slice references")
	}

	// 5. SetInspectedTarget suppresses RawJSON conversions/callbacks for non-inspected resources
	notified := 0
	hub2 := NewWatchHub(nil, nil, func(kind, ns, name, rawJSON string) {
		notified++
	}, nil)
	hub2.SetInspectedTarget("Pod", "prod", "pod-042")
	hub2.applyPodEvent("MODIFIED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"pod-000"},"status":{"phase":"Running"}}`))
	if notified != 0 {
		t.Fatalf("expected non-inspected MODIFIED event to skip callback, got %d", notified)
	}
	hub2.applyPodEvent("MODIFIED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"pod-042"},"status":{"phase":"Running"}}`))
	if notified != 1 {
		t.Fatalf("expected inspected MODIFIED event to invoke callback once, got %d", notified)
	}
	hub2.SetInspectedTarget("", "", "")
	hub2.applyPodEvent("MODIFIED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"pod-042"},"status":{"phase":"Running"}}`))
	if notified != 1 {
		t.Fatalf("expected closed Inspector target to suppress callback, got %d", notified)
	}
}

func TestStartPodExecRejectsNonRunningPods(t *testing.T) {
	pods := map[string]string{
		"done-job":    `{"metadata":{"name":"done-job","namespace":"prod"},"status":{"phase":"Succeeded","containerStatuses":[{"name":"job","state":{"terminated":{"reason":"Completed"}}}]}}`,
		"pending-pod": `{"metadata":{"name":"pending-pod","namespace":"prod"},"status":{"phase":"Pending"}}`,
		"failed-pod":  `{"metadata":{"name":"failed-pod","namespace":"prod"},"status":{"phase":"Failed","reason":"Evicted"}}`,
		"term-pod":    `{"metadata":{"name":"term-pod","namespace":"prod","deletionTimestamp":"2026-12-14T10:00:00Z"},"status":{"phase":"Running"}}`,
		"crash-pod":   `{"metadata":{"name":"crash-pod","namespace":"prod"},"status":{"phase":"Running","containerStatuses":[{"name":"app","state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}}`,
	}
	var execCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/exec") {
			execCalls++
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		for name, body := range pods {
			if r.URL.Path == "/api/v1/namespaces/prod/pods/"+name {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := &Client{Server: srv.URL, httpClient: srv.Client(), ContextName: "test"}
	cases := []struct {
		pod, container, wantSubstr string
	}{
		{"done-job", "job", "Completed"},
		{"pending-pod", "", "Pending"},
		{"failed-pod", "", "Evicted"},
		{"term-pod", "", "Terminating"},
		{"crash-pod", "app", "CrashLoopBackOff"},
	}
	for _, tc := range cases {
		conn, err := StartPodExec(context.Background(), client, "prod", tc.pod, tc.container, "Auto (bash/sh)", nil)
		if conn != nil {
			_ = conn.Close()
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantSubstr) {
			t.Fatalf("StartPodExec(%s): expected rejection containing %q, got err=%v", tc.pod, tc.wantSubstr, err)
		}
	}
	if execCalls != 0 {
		t.Fatalf("expected 0 /exec requests for non-running pods, got %d", execCalls)
	}

	if !(PodItem{Status: "Running"}).CanExec() {
		t.Fatalf("expected Running pod to allow exec")
	}
	for _, st := range []string{"Pending", "Completed", "Succeeded", "Failed", "CrashLoopBackOff", "Terminating", ""} {
		if (PodItem{Status: st}).CanExec() {
			t.Fatalf("expected pod with status %q not to allow exec", st)
		}
	}
}

func TestPodLogFetchRingBufferAndStreaming(t *testing.T) {
	// 1. Verify buildPodLogsPath options
	p := buildPodLogsPath("prod", "web-0", "app", 200, false, true, true)
	if !strings.Contains(p, "/api/v1/namespaces/prod/pods/web-0/log?") ||
		!strings.Contains(p, "container=app") ||
		!strings.Contains(p, "tailLines=200") ||
		!strings.Contains(p, "timestamps=true") ||
		!strings.Contains(p, "follow=true") {
		t.Fatalf("unexpected pod log path: %s", p)
	}
	pPrev := buildPodLogsPath("prod", "web-0", "", 50, true, false, false)
	if !strings.Contains(pPrev, "previous=true") || strings.Contains(pPrev, "follow=true") {
		t.Fatalf("unexpected previous pod log path: %s", pPrev)
	}

	// 2. FetchPodLogsWithOpts circular ring buffer (> MaxFetchLogBytes)
	bigLine := "2026-12-14 INFO payload=" + strings.Repeat("a", 990) + "\n" // ~1015 bytes
	tailMarker := "FINAL-TAIL-LINE-OK\n"
	bigBody := strings.Repeat(bigLine, (MaxFetchLogBytes/len(bigLine))+80) + tailMarker

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/namespaces/prod/pods/big-0/log":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(bigBody))
		case "/api/v1/namespaces/prod/pods/stream-0/log":
			w.Header().Set("Content-Type", "text/plain")
			fl, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("chunk-1\n"))
			if fl != nil {
				fl.Flush()
			}
			time.Sleep(80 * time.Millisecond)
			_, _ = w.Write([]byte("chunk-2\n"))
			if fl != nil {
				fl.Flush()
			}
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{Server: srv.URL, httpClient: srv.Client(), ContextName: "test"}

	gotBig, err := client.FetchPodLogsWithOpts(context.Background(), "prod", "big-0", "app", 5000, false, false)
	if err != nil {
		t.Fatalf("FetchPodLogsWithOpts(big): %v", err)
	}
	if len(gotBig) > MaxFetchLogBytes {
		t.Fatalf("expected ring-capped logs <= %d bytes, got %d", MaxFetchLogBytes, len(gotBig))
	}
	if !strings.HasSuffix(gotBig, tailMarker) {
		t.Fatalf("expected ring-capped logs to preserve tail marker")
	}
	if !strings.HasPrefix(gotBig, "2026-12-14 INFO payload=") {
		t.Fatalf("expected partial leading line to be trimmed, got prefix %q", gotBig[:min(40, len(gotBig))])
	}

	// 3. StreamPodLogs coalesced delivery + clean cancellation
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var streamed strings.Builder
	done := make(chan error, 1)
	go func() {
		done <- client.StreamPodLogs(ctx, "prod", "stream-0", "app", 100, false, false, func(chunk string) {
			mu.Lock()
			streamed.WriteString(chunk)
			s := streamed.String()
			mu.Unlock()
			if strings.Contains(s, "chunk-2") {
				cancel()
			}
		})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("StreamPodLogs returned error on cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatalf("StreamPodLogs did not exit promptly after context cancel")
	}
	mu.Lock()
	gotStream := streamed.String()
	mu.Unlock()
	if !strings.Contains(gotStream, "chunk-1") || !strings.Contains(gotStream, "chunk-2") {
		t.Fatalf("expected both streamed chunks, got %q", gotStream)
	}
}

func TestOnDemandJSONFormattersAndExecHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/cert-manager.io/v1/namespaces/prod/certificates/tls-cert":
			_, _ = w.Write([]byte(`{"apiVersion":"cert-manager.io/v1","kind":"Certificate","metadata":{"name":"tls-cert","namespace":"prod"}}`))
		case "/apis/example.io/v1/clusterthings/global-1":
			_, _ = w.Write([]byte(`{"apiVersion":"example.io/v1","kind":"ClusterThing","metadata":{"name":"global-1"}}`))
		case "/api/v1/namespaces/prod/pods/ok-pod":
			_, _ = w.Write([]byte(`{"metadata":{"name":"ok-pod","namespace":"prod"},"status":{"phase":"Running","containerStatuses":[{"name":"app","state":{"running":{}}}]}}`))
		case "/api/v1/namespaces/prod/pods/rbac-pod":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"forbidden"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{Server: srv.URL, httpClient: srv.Client(), ContextName: "test"}

	nsJSON, err := client.FetchCRInstanceJSON(context.Background(), CRInstanceItem{
		Group: "cert-manager.io", Version: "v1", Plural: "certificates", Scope: "Namespaced", Namespace: "prod", Name: "tls-cert",
	})
	if err != nil || !strings.Contains(nsJSON, "tls-cert") {
		t.Fatalf("FetchCRInstanceJSON(namespaced) failed: %v %q", err, nsJSON)
	}
	clJSON, err := client.FetchCRInstanceJSON(context.Background(), CRInstanceItem{
		Group: "example.io", Version: "v1", Plural: "clusterthings", Scope: "Cluster", Name: "global-1",
	})
	if err != nil || !strings.Contains(clJSON, "global-1") {
		t.Fatalf("FetchCRInstanceJSON(cluster) failed: %v %q", err, clJSON)
	}

	evJSON := SynthesizeEventJSON(EventItem{
		Name: "ev-1", Namespace: "prod", Type: "Warning", Reason: "OOMKilled",
		Object: "Pod/api-0", InvolvedKind: "Pod", InvolvedName: "api-0", InvolvedNS: "prod",
		Source: "kubelet", Count: 3, Message: "Container killed", Timestamp: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
	})
	if !strings.Contains(evJSON, `"reason":"OOMKilled"`) || !strings.Contains(evJSON, `"kind":"Event"`) {
		t.Fatalf("unexpected SynthesizeEventJSON: %s", evJSON)
	}

	cmText := FormatConfigMapData(`{"data":{"APP_ENV":"prod"},"binaryData":{"cert.der":"AQID"}}`)
	if !strings.Contains(cmText, "APP_ENV") || !strings.Contains(cmText, "prod") || !strings.Contains(cmText, "cert.der") {
		t.Fatalf("unexpected FormatConfigMapData: %s", cmText)
	}

	// Exec helper coverage
	for _, prof := range []string{"Auto (bash/sh)", "/bin/bash", "/bin/sh", "/bin/ash", "pwsh", "cmd.exe"} {
		if args := shellCommandArgs(prof); len(args) == 0 {
			t.Fatalf("shellCommandArgs(%q) returned empty", prof)
		}
	}
	execURL, err := buildExecURL("https://127.0.0.1:6443/", "prod", "web-0", "app", []string{"/bin/sh"})
	if err != nil || !strings.Contains(execURL.String(), "/pods/web-0/exec?") || !strings.Contains(execURL.String(), "container=app") {
		t.Fatalf("unexpected buildExecURL: %v %v", execURL, err)
	}
	doneCh := make(chan struct{})
	sq := newTermSizeQueue(doneCh)
	sq.Push(120, 40)
	if sz := sq.Next(); sz == nil || sz.Width != 120 || sz.Height != 40 {
		t.Fatalf("unexpected termSizeQueue Next: %+v", sz)
	}
	close(doneCh)
	if sz := sq.Next(); sz != nil {
		t.Fatalf("expected nil after doneCh close, got %+v", sz)
	}

	if err := validatePodRunningForExec(context.Background(), client, "prod", "ok-pod", "app"); err != nil {
		t.Fatalf("expected ok-pod to pass validation, got %v", err)
	}
	if err := validatePodRunningForExec(context.Background(), client, "prod", "rbac-pod", "app"); err != nil {
		t.Fatalf("expected HTTP 403 to fall through to apiserver, got %v", err)
	}
	if err := validatePodRunningForExec(context.Background(), client, "prod", "missing-pod", "app"); err == nil {
		t.Fatalf("expected 404 missing-pod to fail validation")
	}
}

func TestWatchHubApplyAllResourceEvents(t *testing.T) {
	hub := NewWatchHub(nil, nil, nil, nil)
	hub.SyncSnapshot(ClusterSnapshot{Namespaces: []string{"All Namespaces", "default"}})

	hub.applyNamespaceEvent("ADDED", json.RawMessage(`{"metadata":{"name":"staging"}}`))
	hub.applyNamespaceEvent("DELETED", json.RawMessage(`{"metadata":{"name":"staging"}}`))
	hub.applyNodeEvent("ADDED", json.RawMessage(`{"metadata":{"name":"n1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`))
	hub.applyNodeEvent("DELETED", json.RawMessage(`{"metadata":{"name":"n1"}}`))
	hub.applyDeploymentEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"d1"},"spec":{"replicas":2}}`))
	hub.applyDeploymentEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"d1"}}`))
	hub.applyStatefulSetEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"s1"},"spec":{"replicas":1}}`))
	hub.applyStatefulSetEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"s1"}}`))
	hub.applyDaemonSetEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"ds1"}}`))
	hub.applyDaemonSetEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"ds1"}}`))
	hub.applyJobEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"j1"}}`))
	hub.applyJobEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"j1"}}`))
	hub.applyCronJobEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"cj1"},"spec":{"schedule":"* * * * *"}}`))
	hub.applyCronJobEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"cj1"}}`))
	hub.applyServiceEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"svc1"},"spec":{"type":"ClusterIP"}}`))
	hub.applyServiceEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"svc1"}}`))
	hub.applyIngressEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"ing1"}}`))
	hub.applyIngressEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"ing1"}}`))
	hub.applyGatewayClassEvent("v1", "ADDED", json.RawMessage(`{"metadata":{"name":"envoy"},"spec":{"controllerName":"envoy.io/gw"}}`))
	hub.applyGatewayClassEvent("v1", "DELETED", json.RawMessage(`{"metadata":{"name":"envoy"}}`))
	hub.applyGatewayRouteEvent("HTTPRoute", "v1", "ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"r1"}}`))
	hub.applyGatewayRouteEvent("HTTPRoute", "v1", "DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"r1"}}`))
	hub.applyPVCEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"pvc1"}}`))
	hub.applyPVCEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"pvc1"}}`))
	hub.applyConfigMapEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"cm1"},"data":{"k":"v"}}`))
	hub.applyConfigMapEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"cm1"}}`))
	hub.applySecretEvent("ADDED", json.RawMessage(`{"metadata":{"namespace":"default","name":"sec1"},"type":"Opaque","data":{"k":"dg=="}}`))
	hub.applySecretEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"default","name":"sec1"}}`))
	hub.applyCRDEvent("ADDED", json.RawMessage(`{"metadata":{"name":"foos.example.io"},"spec":{"group":"example.io","names":{"kind":"Foo","plural":"foos"},"scope":"Namespaced","versions":[{"name":"v1","served":true}]}}`))
	hub.applyCRDEvent("DELETED", json.RawMessage(`{"metadata":{"name":"foos.example.io"}}`))

	hub.mu.Lock()
	snap, _ := hub.cloneLocked(false)
	hub.mu.Unlock()
	if snap.Gens.Nodes < 2 || snap.Gens.Deployments < 2 || snap.Gens.Secrets < 2 || snap.Gens.CRDs < 2 || snap.Gens.GatewayRoutes < 2 {
		t.Fatalf("expected CoW generations to advance for all watched resource types: %+v", snap.Gens)
	}
}

func TestMetricsParsingAndFetch(t *testing.T) {
	if got := ParseCPUQuantity("250m"); got != 250 {
		t.Fatalf("ParseCPUQuantity(250m) = %d", got)
	}
	if got := ParseCPUQuantity("125000000n"); got != 125 {
		t.Fatalf("ParseCPUQuantity(125000000n) = %d", got)
	}
	if got := ParseCPUQuantity("50000u"); got != 50 {
		t.Fatalf("ParseCPUQuantity(50000u) = %d", got)
	}
	if got := ParseCPUQuantity("4"); got != 4000 {
		t.Fatalf("ParseCPUQuantity(4) = %d", got)
	}
	if got := ParseCPUQuantity("0.5"); got != 500 {
		t.Fatalf("ParseCPUQuantity(0.5) = %d", got)
	}
	if got := FormatCPUMilli(245); got != "245m" {
		t.Fatalf("FormatCPUMilli(245) = %q", got)
	}
	if got := FormatCPUMilli(1500); got != "1.50" {
		t.Fatalf("FormatCPUMilli(1500) = %q", got)
	}

	if got := ParseMemoryQuantity("512Mi"); got != 512*1024*1024 {
		t.Fatalf("ParseMemoryQuantity(512Mi) = %d", got)
	}
	if got := ParseMemoryQuantity("2Gi"); got != 2*1024*1024*1024 {
		t.Fatalf("ParseMemoryQuantity(2Gi) = %d", got)
	}
	if got := ParseMemoryQuantity("16.0 Gi"); got != 16*1024*1024*1024 {
		t.Fatalf("ParseMemoryQuantity(16.0 Gi) = %d", got)
	}
	if got := FormatMemoryBytes(2 * 1024 * 1024 * 1024); got != "2.0 Gi" {
		t.Fatalf("FormatMemoryBytes(2Gi) = %q", got)
	}

	// 1. Live metrics-server mock serving GA metrics.k8s.io/v1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/metrics.k8s.io/v1/nodes":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"node-1"},"usage":{"cpu":"500m","memory":"2048Mi"}}]}`))
		case "/apis/metrics.k8s.io/v1/pods":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"web-0","namespace":"prod"},"containers":[{"usage":{"cpu":"100m","memory":"128Mi"}},{"usage":{"cpu":"50m","memory":"64Mi"}}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	ms := cli.FetchMetrics(context.Background())
	if !ms.Available || ms.Unsupported || cli.metricsAPIVer != "v1" {
		t.Fatalf("expected Available=true with v1 cached, got %+v (ver=%q)", ms, cli.metricsAPIVer)
	}
	if nm := ms.Nodes["node-1"]; nm.CPUMilli != 500 || nm.CPUDisplay != "500m" || nm.MemDisplay != "2.0 Gi" {
		t.Fatalf("unexpected node metric: %+v", nm)
	}
	if pm := ms.Pods["prod/web-0"]; pm.CPUMilli != 150 || pm.CPUDisplay != "150m" || pm.MemDisplay != "192 Mi" {
		t.Fatalf("unexpected aggregated pod metric: %+v", pm)
	}
	if ms.TotalCPU != 500 || ms.TotalMem != 2048*1024*1024 {
		t.Fatalf("unexpected totals: cpu=%d mem=%d", ms.TotalCPU, ms.TotalMem)
	}

	// 2. Older cluster serving only metrics.k8s.io/v1beta1 falls back & caches v1beta1
	srvBeta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/metrics.k8s.io/v1beta1/nodes":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"legacy-1"},"usage":{"cpu":"250m","memory":"1024Mi"}}]}`))
		case "/apis/metrics.k8s.io/v1beta1/pods":
			_, _ = w.Write([]byte(`{"items":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvBeta.Close()
	cliBeta := &Client{Server: srvBeta.URL, httpClient: srvBeta.Client()}
	msBeta := cliBeta.FetchMetrics(context.Background())
	if !msBeta.Available || cliBeta.metricsAPIVer != "v1beta1" || msBeta.TotalCPU != 250 {
		t.Fatalf("expected v1beta1 fallback to succeed, got %+v (ver=%q)", msBeta, cliBeta.metricsAPIVer)
	}

	// 3. Missing metrics-server (404 on both v1 and v1beta1) sets Unsupported=true for clean backoff
	srv404 := httptest.NewServer(http.NotFoundHandler())
	defer srv404.Close()
	cli404 := &Client{Server: srv404.URL, httpClient: srv404.Client()}
	ms404 := cli404.FetchMetrics(context.Background())
	if ms404.Available || !ms404.Unsupported {
		t.Fatalf("expected Available=false Unsupported=true on 404, got %+v", ms404)
	}
}

func TestExtraResourcesDecodeAndWatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/apps/v1/replicasets":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"10"},"items":[{"metadata":{"name":"web-abc","namespace":"prod","ownerReferences":[{"kind":"Deployment","name":"web","controller":true}]},"spec":{"replicas":3,"selector":{"matchLabels":{"app":"web"}}},"status":{"replicas":3,"readyReplicas":2}}]}`))
		case "/apis/autoscaling/v2/horizontalpodautoscalers":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"11"},"items":[{"metadata":{"name":"web-hpa","namespace":"prod"},"spec":{"scaleTargetRef":{"kind":"Deployment","name":"web"},"minReplicas":2,"maxReplicas":10,"metrics":[{"type":"Resource","resource":{"name":"cpu","target":{"type":"Utilization","averageUtilization":80}}}]},"status":{"currentReplicas":3,"currentMetrics":[{"type":"Resource","resource":{"name":"cpu","current":{"averageUtilization":45}}}]}}]}`))
		case "/apis/policy/v1/poddisruptionbudgets":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"12"},"items":[{"metadata":{"name":"web-pdb","namespace":"prod"},"spec":{"minAvailable":2,"selector":{"matchLabels":{"app":"web"}}},"status":{"disruptionsAllowed":1,"currentHealthy":3,"desiredHealthy":2,"expectedPods":3}}]}`))
		case "/api/v1/persistentvolumes":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"13"},"items":[{"metadata":{"name":"pv-data-0"},"spec":{"capacity":{"storage":"20Gi"},"accessModes":["ReadWriteOnce"],"persistentVolumeReclaimPolicy":"Retain","storageClassName":"fast-ssd","claimRef":{"namespace":"prod","name":"data-pvc"}},"status":{"phase":"Bound"}}]}`))
		case "/apis/storage.k8s.io/v1/storageclasses":
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"14"},"items":[{"metadata":{"name":"fast-ssd","annotations":{"storageclass.kubernetes.io/is-default-class":"true"}},"provisioner":"rancher.io/local-path","reclaimPolicy":"Delete","volumeBindingMode":"WaitForFirstConsumer","allowVolumeExpansion":true}]}`))
		default:
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
		}
	}))
	defer srv.Close()

	cli := &Client{Server: srv.URL, httpClient: srv.Client()}
	snap := cli.FetchSnapshot(context.Background())

	if len(snap.ReplicaSets) != 1 || snap.ReplicaSets[0].Ready != "2/3" || snap.ReplicaSets[0].OwnerName != "web" {
		t.Fatalf("unexpected ReplicaSets: %+v", snap.ReplicaSets)
	}
	if len(snap.HPAs) != 1 || snap.HPAs[0].Target != "Deployment/web" || snap.HPAs[0].Targets != "cpu: 45%/80%" {
		t.Fatalf("unexpected HPAs: %+v", snap.HPAs)
	}
	if len(snap.PDBs) != 1 || snap.PDBs[0].MinAvailable != "2" || snap.PDBs[0].AllowedDisruptions != 1 {
		t.Fatalf("unexpected PDBs: %+v", snap.PDBs)
	}
	if len(snap.PVs) != 1 || snap.PVs[0].AccessModes != "RWO" || snap.PVs[0].Claim != "prod/data-pvc" {
		t.Fatalf("unexpected PVs: %+v", snap.PVs)
	}
	if len(snap.StorageClasses) != 1 || !snap.StorageClasses[0].IsDefault || !snap.StorageClasses[0].AllowVolumeExpansion {
		t.Fatalf("unexpected StorageClasses: %+v", snap.StorageClasses)
	}

	// Verify WatchHub apply + delete + CoW generations
	hub := NewWatchHub(cli, nil, nil, nil)
	hub.SyncSnapshot(snap)
	hub.applyReplicaSetEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"web-abc"}}`))
	hub.applyHPAEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"web-hpa"}}`))
	hub.applyPDBEvent("DELETED", json.RawMessage(`{"metadata":{"namespace":"prod","name":"web-pdb"}}`))
	hub.applyPVEvent("DELETED", json.RawMessage(`{"metadata":{"name":"pv-data-0"}}`))
	hub.applyStorageClassEvent("DELETED", json.RawMessage(`{"metadata":{"name":"fast-ssd"}}`))
	hub.mu.Lock()
	after, _ := hub.cloneLocked(false)
	hub.mu.Unlock()
	if len(after.ReplicaSets) != 0 || len(after.HPAs) != 0 || len(after.PDBs) != 0 || len(after.PVs) != 0 {
		t.Fatalf("expected watch deletions to clear extra resources")
	}

	// Verify resourceAPIPath for all 5 kinds
	for _, tc := range []struct {
		kind, ns, name, want string
	}{
		{"ReplicaSet", "prod", "rs1", "/apis/apps/v1/namespaces/prod/replicasets/rs1"},
		{"HorizontalPodAutoscaler", "prod", "hpa1", "/apis/autoscaling/v2/namespaces/prod/horizontalpodautoscalers/hpa1"},
		{"PodDisruptionBudget", "prod", "pdb1", "/apis/policy/v1/namespaces/prod/poddisruptionbudgets/pdb1"},
		{"PersistentVolume", "", "pv1", "/api/v1/persistentvolumes/pv1"},
		{"StorageClass", "", "sc1", "/apis/storage.k8s.io/v1/storageclasses/sc1"},
	} {
		got, err := resourceAPIPath(tc.kind, tc.ns, tc.name)
		if err != nil || got != tc.want {
			t.Fatalf("resourceAPIPath(%s) = %q, %v (want %q)", tc.kind, got, err, tc.want)
		}
	}
}

func TestDecodePodResourcesAggregation(t *testing.T) {
	raw := json.RawMessage(`{
		"metadata": {"name": "api-0", "namespace": "prod"},
		"spec": {
			"initContainers": [
				{"name": "init-db", "resources": {"requests": {"cpu": "400m", "memory": "128Mi"}, "limits": {"cpu": "1", "memory": "256Mi"}}}
			],
			"containers": [
				{"name": "app", "resources": {"requests": {"cpu": "150m", "memory": "256Mi"}, "limits": {"cpu": "500m", "memory": "512Mi"}}},
				{"name": "sidecar", "resources": {"requests": {"cpu": "100m", "memory": "128Mi"}, "limits": {"cpu": "250m", "memory": "256Mi"}}}
			]
		},
		"status": {"phase": "Running"}
	}`)
	pod, ok := parsePodItem(raw)
	if !ok {
		t.Fatalf("expected parsePodItem to succeed")
	}
	// Containers sum: cpuReq=250m, cpuLim=750m, memReq=384Mi, memLim=768Mi
	// InitContainer max raises cpuReq to 400m and cpuLim to 1000m; memory stays at 384Mi / 768Mi.
	if pod.CPUReqMillis != 400 || pod.CPULimMillis != 1000 {
		t.Fatalf("unexpected CPU req/lim: %d / %d", pod.CPUReqMillis, pod.CPULimMillis)
	}
	const mi = int64(1024 * 1024)
	if pod.MemReqBytes != 384*mi || pod.MemLimBytes != 768*mi {
		t.Fatalf("unexpected Mem req/lim: %d / %d", pod.MemReqBytes, pod.MemLimBytes)
	}
	if got := FormatCPUMilliCompact(1000); got != "1" {
		t.Fatalf("FormatCPUMilliCompact(1000) = %q", got)
	}
	if got := FormatMemoryBytesCompact(512 * mi); got != "512Mi" {
		t.Fatalf("FormatMemoryBytesCompact(512Mi) = %q", got)
	}
}

func TestGPUAndDRAClaimDecoding(t *testing.T) {
	nodeRaw := json.RawMessage(`{
		"metadata": {"name": "gpu-node-1"},
		"status": {
			"capacity": {"cpu": "32", "memory": "128Gi", "nvidia.com/gpu": "8"},
			"allocatable": {"cpu": "31", "memory": "120Gi", "nvidia.com/gpu": "8"},
			"conditions": [{"type": "Ready", "status": "True"}]
		}
	}`)
	node, ok := parseNodeItem(nodeRaw)
	if !ok || node.GPUCount != 8 || !strings.Contains(node.GPUDetail, "nvidia.com/gpu: 8 allocatable / 8 capacity") {
		t.Fatalf("unexpected GPU node decode: %+v", node)
	}

	podRaw := json.RawMessage(`{
		"metadata": {"name": "train-0", "namespace": "ml"},
		"spec": {
			"containers": [
				{"name": "trainer", "resources": {"limits": {"nvidia.com/gpu": "2"}}}
			],
			"resourceClaims": [
				{"name": "gpu", "resourceClaimTemplateName": "h100-template"}
			]
		},
		"status": {"phase": "Running"}
	}`)
	pod, ok := parsePodItem(podRaw)
	if !ok || pod.GPUCount != 2 || pod.DRAClaimCount != 1 || pod.GPUDisplay != "2+1DRA" {
		t.Fatalf("unexpected GPU+DRA pod decode: %+v", pod)
	}
	if !strings.Contains(pod.GPUDetail, "nvidia.com/gpu: 2") || !strings.Contains(pod.GPUDetail, "h100-template") {
		t.Fatalf("unexpected GPUDetail: %q", pod.GPUDetail)
	}

	migPodRaw := json.RawMessage(`{
		"metadata": {"name": "infer-0", "namespace": "ml"},
		"spec": {
			"containers": [
				{"name": "serve", "resources": {"limits": {"nvidia.com/mig-1g.5gb": "1"}}}
			]
		},
		"status": {"phase": "Running"}
	}`)
	migPod, ok := parsePodItem(migPodRaw)
	if !ok || migPod.GPUCount != 1 || migPod.GPUDisplay != "1 MIG" {
		t.Fatalf("unexpected MIG pod decode: %+v", migPod)
	}
}
func TestCloneForContext(t *testing.T) {
	dir := t.TempDir()
	kcPath := filepath.Join(dir, "kubeconfig")
	kc := "apiVersion: v1\n" +
		"current-context: ctx-a\n" +
		"clusters:\n" +
		"- name: cl-a\n  cluster:\n    server: https://a.example.invalid:6443\n" +
		"- name: cl-b\n  cluster:\n    server: https://b.example.invalid:8443\n" +
		"contexts:\n" +
		"- name: ctx-a\n  context:\n    cluster: cl-a\n    user: u-a\n    namespace: ns-a\n" +
		"- name: ctx-b\n  context:\n    cluster: cl-b\n    user: u-b\n    namespace: ns-b\n" +
		"users:\n" +
		"- name: u-a\n  user:\n    token: tok-a\n" +
		"- name: u-b\n  user:\n    token: tok-b\n"
	if err := os.WriteFile(kcPath, []byte(kc), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}

	orig, err := NewClientWithPaths([]string{kcPath})
	if err != nil {
		t.Fatalf("NewClientWithPaths: %v", err)
	}
	origCtx, origSrv := orig.ActiveContext()
	if origCtx != "ctx-a" || origSrv != "https://a.example.invalid:6443" {
		t.Fatalf("unexpected original context: ctx=%q srv=%q", origCtx, origSrv)
	}
	if orig.DefaultNamespace() != "ns-a" {
		t.Fatalf("unexpected original default ns: %q", orig.DefaultNamespace())
	}

	clone, err := orig.CloneForContext("ctx-b")
	if err != nil {
		t.Fatalf("CloneForContext(ctx-b): %v", err)
	}
	if clone == orig {
		t.Fatalf("expected independent client pointer")
	}
	if clone.transport == nil || orig.transport == nil || clone.transport == orig.transport {
		t.Fatalf("expected independent transports")
	}
	if clone.httpClient == nil || orig.httpClient == nil || clone.httpClient == orig.httpClient {
		t.Fatalf("expected independent http clients")
	}

	cloneCtx, cloneSrv := clone.ActiveContext()
	if cloneCtx != "ctx-b" || cloneSrv != "https://b.example.invalid:8443" {
		t.Fatalf("unexpected clone context: ctx=%q srv=%q", cloneCtx, cloneSrv)
	}
	if clone.DefaultNamespace() != "ns-b" {
		t.Fatalf("unexpected clone default ns: %q", clone.DefaultNamespace())
	}

	// Receiver must remain unchanged.
	origCtx2, origSrv2 := orig.ActiveContext()
	if origCtx2 != "ctx-a" || origSrv2 != "https://a.example.invalid:6443" {
		t.Fatalf("original context mutated: ctx=%q srv=%q", origCtx2, origSrv2)
	}
	if orig.DefaultNamespace() != "ns-a" {
		t.Fatalf("original default ns mutated: %q", orig.DefaultNamespace())
	}

	// Clone back/forth works and remains independent.
	cloneA, err := orig.CloneForContext("ctx-a")
	if err != nil {
		t.Fatalf("CloneForContext(ctx-a): %v", err)
	}
	ctxA, srvA := cloneA.ActiveContext()
	if ctxA != "ctx-a" || srvA != "https://a.example.invalid:6443" {
		t.Fatalf("unexpected cloneA context: ctx=%q srv=%q", ctxA, srvA)
	}
	if cloneA.transport == orig.transport {
		t.Fatalf("expected cloneA to have independent transport")
	}

	cloneB2, err := clone.CloneForContext("ctx-a")
	if err != nil {
		t.Fatalf("CloneForContext from clone: %v", err)
	}
	ctxB2, srvB2 := cloneB2.ActiveContext()
	if ctxB2 != "ctx-a" || srvB2 != "https://a.example.invalid:6443" {
		t.Fatalf("unexpected cloneB2 context: ctx=%q srv=%q", ctxB2, srvB2)
	}
	if cloneB2.transport == clone.transport {
		t.Fatalf("expected cloned-from-clone to have independent transport")
	}
	// Original clone remains on ctx-b.
	cloneCtx2, cloneSrv2 := clone.ActiveContext()
	if cloneCtx2 != "ctx-b" || cloneSrv2 != "https://b.example.invalid:8443" {
		t.Fatalf("clone mutated after cloning from it: ctx=%q srv=%q", cloneCtx2, cloneSrv2)
	}
}

func TestCloneForContextValidationErrorLeavesOriginalUntouched(t *testing.T) {
	dir := t.TempDir()
	kcPath := filepath.Join(dir, "kubeconfig")
	kc := "apiVersion: v1\n" +
		"current-context: ctx-good\n" +
		"clusters:\n" +
		"- name: cl\n  cluster:\n    server: https://good.example.invalid:6443\n" +
		"contexts:\n" +
		"- name: ctx-good\n  context:\n    cluster: cl\n    user: u-good\n" +
		"- name: ctx-bad\n  context:\n    cluster: cl\n    user: u-bad\n" +
		"users:\n" +
		"- name: u-good\n  user:\n    token: good-token\n" +
		"- name: u-bad\n  user:\n    tokenFile: missing-token-file\n"
	if err := os.WriteFile(kcPath, []byte(kc), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}

	orig, err := NewClientWithPaths([]string{kcPath})
	if err != nil {
		t.Fatalf("NewClientWithPaths: %v", err)
	}
	beforeCtx, beforeSrv := orig.ActiveContext()
	beforeNS := orig.DefaultNamespace()
	beforeTransport := orig.transport
	beforeHTTP := orig.httpClient

	clone, err := orig.CloneForContext("ctx-bad")
	if err == nil {
		t.Fatalf("expected CloneForContext to fail for missing tokenFile")
	}
	if clone != nil {
		t.Fatalf("expected nil clone on error")
	}

	afterCtx, afterSrv := orig.ActiveContext()
	if afterCtx != beforeCtx || afterSrv != beforeSrv || orig.DefaultNamespace() != beforeNS {
		t.Fatalf("original client mutated on clone error: ctx=%q srv=%q ns=%q", afterCtx, afterSrv, orig.DefaultNamespace())
	}
	if orig.transport != beforeTransport || orig.httpClient != beforeHTTP {
		t.Fatalf("original transport/http client mutated on clone error")
	}
}

// ExecPluginUnsupportedErrorOnMobile checks that execPluginUnsupportedError
// returns the expected error on mobile OSes and nil on desktop OSes.
func TestExecPluginUnsupportedErrorOnMobile(t *testing.T) {
	tests := []struct {
		goos    string
		command string
		wantErr bool
	}{
		{"android", "kubectl", true},
		{"ios", "kubectl", true},
		{"windows", "kubectl", false},
		{"linux", "kubectl", false},
		{"darwin", "kubectl", false},
	}
	for _, tt := range tests {
		err := execPluginUnsupportedError(tt.goos, tt.command)
		if tt.wantErr {
			if err == nil {
				t.Errorf("execPluginUnsupportedError(%q, %q) expected error, got nil", tt.goos, tt.command)
			}
		} else {
			if err != nil {
				t.Errorf("execPluginUnsupportedError(%q, %q) unexpected error: %v", tt.goos, tt.command, err)
			}
		}
	}
}
