package kube

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxConcurrentListFetches = 6

type stringInterner map[string]string

func (in stringInterner) get(s string) string {
	if s == "" || in == nil {
		return s
	}
	if v, ok := in[s]; ok {
		return v
	}
	in[s] = s
	return s
}

type jsonDiscard struct{}

func (*jsonDiscard) UnmarshalJSON([]byte) error { return nil }

func isFatalDecodeErr(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx.Err() != nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var syn *json.SyntaxError
	return errors.As(err, &syn)
}

// streamKubeList streams a Kubernetes List HTTP response token-by-token without
// buffering the entire JSON payload in memory via io.ReadAll or []json.RawMessage.
func (c *Client) streamKubeList(ctx context.Context, path string, onItem func(dec *json.Decoder, intern stringInterner) error) (string, error) {
	body, err := c.openStream(ctx, path, "application/json")
	if err != nil {
		return "", err
	}
	defer body.Close()

	dec := json.NewDecoder(bufio.NewReaderSize(body, 32*1024))
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return "", fmt.Errorf("expected JSON object for list %s", path)
	}

	var rv string
	intern := make(stringInterner, 64)

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return "", err
		}
		key, _ := keyTok.(string)
		switch key {
		case "metadata":
			var meta struct {
				ResourceVersion string `json:"resourceVersion"`
			}
			if err := dec.Decode(&meta); err != nil && isFatalDecodeErr(ctx, err) {
				return "", err
			}
			rv = meta.ResourceVersion
		case "items":
			arrTok, err := dec.Token()
			if err != nil {
				return "", err
			}
			if arrTok == nil {
				continue
			}
			if delim, ok := arrTok.(json.Delim); !ok || delim != '[' {
				return "", fmt.Errorf("expected items array in %s", path)
			}
			for dec.More() {
				if err := onItem(dec, intern); err != nil {
					return "", err
				}
			}
			if _, err := dec.Token(); err != nil {
				return "", err
			}
		default:
			var skip jsonDiscard
			if err := dec.Decode(&skip); err != nil && isFatalDecodeErr(ctx, err) {
				return "", err
			}
		}
	}
	return rv, nil
}

func formatPortsCSV(ports map[int]struct{}) string {
	if len(ports) == 0 {
		return ""
	}
	nums := make([]int, 0, len(ports))
	for p := range ports {
		if p > 0 {
			nums = append(nums, p)
		}
	}
	if len(nums) == 0 {
		return ""
	}
	sort.Ints(nums)
	var sb strings.Builder
	for i, p := range nums {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(p))
	}
	return sb.String()
}

func (c *Client) FetchSnapshot(ctx context.Context) ClusterSnapshot {
	return c.FetchSnapshotProgressive(ctx, nil)
}

// fetchServerVersion queries GET /version for the API server's semantic
// version. It prefers the trimmed gitVersion (e.g. "v1.32.2") and falls back
// to major.minor with any trailing "+" stripped from minor (e.g. major "1"
// with minor "32+" yields "v1.32"). A payload that cannot be parsed yields an
// empty string without an error; transport/HTTP failures are returned as-is.
func (c *Client) fetchServerVersion(ctx context.Context) (string, error) {
	body, err := c.do(ctx, http.MethodGet, "/version")
	if err != nil {
		return "", err
	}
	var v struct {
		GitVersion string `json:"gitVersion"`
		Major      string `json:"major"`
		Minor      string `json:"minor"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return "", nil
	}
	if gv := strings.TrimSpace(v.GitVersion); gv != "" {
		return gv, nil
	}
	if v.Major != "" && v.Minor != "" {
		return "v" + v.Major + "." + strings.TrimSuffix(v.Minor, "+"), nil
	}
	return "", nil
}

func cloneSnapshotForEmit(src *ClusterSnapshot, nsSet map[string]struct{}, syncing bool, done, total int) ClusterSnapshot {
	// Resource slices on src are assigned once per fetcher and never mutated in place,
	// so sharing slice headers avoids redundant deep copies every 120ms during sync.
	out := ClusterSnapshot{
		Nodes:               src.Nodes,
		Pods:                src.Pods,
		Deployments:         src.Deployments,
		ReplicaSets:         src.ReplicaSets,
		StatefulSets:        src.StatefulSets,
		DaemonSets:          src.DaemonSets,
		Jobs:                src.Jobs,
		CronJobs:            src.CronJobs,
		HPAs:                src.HPAs,
		PDBs:                src.PDBs,
		Services:            src.Services,
		Ingresses:           src.Ingresses,
		Gateways:            src.Gateways,
		GatewayRoutes:       src.GatewayRoutes,
		GatewayClasses:      src.GatewayClasses,
		GatewayAPIInstalled: src.GatewayAPIInstalled,
		PVCs:                src.PVCs,
		PVs:                 src.PVs,
		StorageClasses:      src.StorageClasses,
		ConfigMaps:          src.ConfigMaps,
		Secrets:             src.Secrets,
		CRDs:                src.CRDs,
		Events:              src.Events,
		ServerVersion:       src.ServerVersion,
		ResourceVersions:    make(map[string]string, len(src.ResourceVersions)),
		SyncDone:            done,
		SyncTotal:           total,
		Syncing:             syncing,
		FetchedAt:           time.Now(),
		PartialErr:          src.PartialErr,
		ResourceErrors:      src.ResourceErrors,
	}
	for k, v := range src.ResourceVersions {
		out.ResourceVersions[k] = v
	}
	if src.GatewayAPIVersions != nil {
		out.GatewayAPIVersions = make(map[string]string, len(src.GatewayAPIVersions))
		for k, v := range src.GatewayAPIVersions {
			out.GatewayAPIVersions[k] = v
		}
	}
	nss := make([]string, 0, len(nsSet)+1)
	for k := range nsSet {
		nss = append(nss, k)
	}
	sort.Strings(nss)
	out.Namespaces = append([]string{"All Namespaces"}, nss...)
	return out
}

// FetchSnapshotProgressive fetches all cluster resources concurrently and invokes
// onProgress (if non-nil) with coalesced partial snapshots as fast resources finish,
// keeping the UI responsive on slow or high-latency remote clusters.
func (c *Client) FetchSnapshotProgressive(ctx context.Context, onProgress func(ClusterSnapshot)) ClusterSnapshot {
	snap := ClusterSnapshot{
		FetchedAt:        time.Now(),
		ResourceVersions: make(map[string]string),
	}

	var (
		mu           sync.Mutex
		wg           sync.WaitGroup
		nsSet        = map[string]struct{}{}
		errs         []error
		resourceErrs = make(map[string]string)
		okCount      int
		doneCount    int
		dirty        bool
	)

	addNS := func(ns string) {
		if ns != "" {
			nsSet[ns] = struct{}{}
		}
	}
	recordOK := func() {
		mu.Lock()
		okCount++
		dirty = true
		mu.Unlock()
	}
	recordErr := func(label string, err error) {
		mu.Lock()
		errs = append(errs, fmt.Errorf("%s: %w", label, err))
		resourceErrs[label] = err.Error()
		mu.Unlock()
	}

	tasks := []func(){
		func() {
			nodes, rv, err := c.fetchNodes(ctx)
			if err != nil {
				recordErr("nodes", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Nodes = nodes
			snap.ResourceVersions["nodes"] = rv
			mu.Unlock()
		},
		func() {
			nss, rv, err := c.fetchNamespaces(ctx)
			if err != nil {
				recordErr("namespaces", err)
				return
			}
			recordOK()
			mu.Lock()
			for _, n := range nss {
				addNS(n)
			}
			snap.ResourceVersions["namespaces"] = rv
			mu.Unlock()
		},
		func() {
			pods, rv, err := c.fetchPods(ctx)
			if err != nil {
				recordErr("pods", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Pods = pods
			snap.ResourceVersions["pods"] = rv
			for _, p := range pods {
				addNS(p.Namespace)
			}
			mu.Unlock()
		},
		func() {
			deps, rv, err := c.fetchDeployments(ctx)
			if err != nil {
				recordErr("deployments", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Deployments = deps
			snap.ResourceVersions["deployments"] = rv
			for _, d := range deps {
				addNS(d.Namespace)
			}
			mu.Unlock()
		},
		func() {
			sts, rv, err := c.fetchStatefulSets(ctx)
			if err != nil {
				recordErr("statefulsets", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.StatefulSets = sts
			snap.ResourceVersions["statefulsets"] = rv
			for _, st := range sts {
				addNS(st.Namespace)
			}
			mu.Unlock()
		},
		func() {
			dss, rv, err := c.fetchDaemonSets(ctx)
			if err != nil {
				recordErr("daemonsets", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.DaemonSets = dss
			snap.ResourceVersions["daemonsets"] = rv
			for _, ds := range dss {
				addNS(ds.Namespace)
			}
			mu.Unlock()
		},
		func() {
			jobs, rv, err := c.fetchJobs(ctx)
			if err != nil {
				recordErr("jobs", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Jobs = jobs
			snap.ResourceVersions["jobs"] = rv
			for _, j := range jobs {
				addNS(j.Namespace)
			}
			mu.Unlock()
		},
		func() {
			cjs, rv, err := c.fetchCronJobs(ctx)
			if err != nil {
				recordErr("cronjobs", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.CronJobs = cjs
			snap.ResourceVersions["cronjobs"] = rv
			for _, cj := range cjs {
				addNS(cj.Namespace)
			}
			mu.Unlock()
		},
		func() {
			svcs, rv, err := c.fetchServices(ctx)
			if err != nil {
				recordErr("services", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Services = svcs
			snap.ResourceVersions["services"] = rv
			for _, sv := range svcs {
				addNS(sv.Namespace)
			}
			mu.Unlock()
		},
		func() {
			ings, rv, err := c.fetchIngresses(ctx)
			if err != nil {
				recordErr("ingresses", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Ingresses = ings
			snap.ResourceVersions["ingresses"] = rv
			for _, ing := range ings {
				addNS(ing.Namespace)
			}
			mu.Unlock()
		},
		func() {
			gwRes := c.fetchGatewaySnapshot(ctx)
			if !gwRes.installed {
				return
			}
			recordOK()
			mu.Lock()
			snap.GatewayAPIInstalled = true
			snap.GatewayAPIVersions = gwRes.versions
			snap.GatewayClasses = gwRes.classes
			snap.Gateways = gwRes.gateways
			snap.GatewayRoutes = gwRes.routes
			for k, rv := range gwRes.rvs {
				snap.ResourceVersions[k] = rv
			}
			for _, gw := range gwRes.gateways {
				addNS(gw.Namespace)
			}
			for _, rt := range gwRes.routes {
				addNS(rt.Namespace)
			}
			mu.Unlock()
		},
		func() {
			pvcs, rv, err := c.fetchPVCs(ctx)
			if err != nil {
				recordErr("pvcs", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.PVCs = pvcs
			snap.ResourceVersions["pvcs"] = rv
			for _, pvc := range pvcs {
				addNS(pvc.Namespace)
			}
			mu.Unlock()
		},
		func() {
			cms, rv, err := c.fetchConfigMaps(ctx)
			if err != nil {
				recordErr("configmaps", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.ConfigMaps = cms
			snap.ResourceVersions["configmaps"] = rv
			for _, cm := range cms {
				addNS(cm.Namespace)
			}
			mu.Unlock()
		},
		func() {
			secs, rv, err := c.fetchSecrets(ctx)
			if err != nil {
				recordErr("secrets", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Secrets = secs
			snap.ResourceVersions["secrets"] = rv
			for _, sec := range secs {
				addNS(sec.Namespace)
			}
			mu.Unlock()
		},
		func() {
			crds, rv, err := c.fetchCRDs(ctx)
			if err != nil {
				recordErr("crds", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.CRDs = crds
			snap.ResourceVersions["crds"] = rv
			mu.Unlock()
		},
		func() {
			evts, rv, err := c.fetchEvents(ctx)
			if err != nil {
				recordErr("events", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.Events = evts
			snap.ResourceVersions["events"] = rv
			mu.Unlock()
		},
		func() {
			rss, rv, err := c.fetchReplicaSets(ctx)
			if err != nil {
				recordErr("replicasets", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.ReplicaSets = rss
			snap.ResourceVersions["replicasets"] = rv
			for _, rs := range rss {
				addNS(rs.Namespace)
			}
			mu.Unlock()
		},
		func() {
			hpas, rv, err := c.fetchHPAs(ctx)
			if err != nil {
				recordErr("hpas", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.HPAs = hpas
			snap.ResourceVersions["hpas"] = rv
			for _, h := range hpas {
				addNS(h.Namespace)
			}
			mu.Unlock()
		},
		func() {
			pdbs, rv, err := c.fetchPDBs(ctx)
			if err != nil {
				recordErr("pdbs", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.PDBs = pdbs
			snap.ResourceVersions["pdbs"] = rv
			for _, p := range pdbs {
				addNS(p.Namespace)
			}
			mu.Unlock()
		},
		func() {
			pvs, rv, err := c.fetchPVs(ctx)
			if err != nil {
				recordErr("pvs", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.PVs = pvs
			snap.ResourceVersions["pvs"] = rv
			mu.Unlock()
		},
		func() {
			scs, rv, err := c.fetchStorageClasses(ctx)
			if err != nil {
				recordErr("storageclasses", err)
				return
			}
			recordOK()
			mu.Lock()
			snap.StorageClasses = scs
			snap.ResourceVersions["storageclasses"] = rv
			mu.Unlock()
		},
		func() {
			// Best-effort /version probe: failures (403/500/proxy stripping)
			// are intentionally silent — no recordErr/recordOK — so restricted
			// clusters never surface a spurious error for the version pill.
			ver, _ := c.fetchServerVersion(ctx)
			if ver == "" {
				return
			}
			mu.Lock()
			snap.ServerVersion = ver
			dirty = true
			mu.Unlock()
		},
	}

	totalTasks := len(tasks)
	var (
		progressStop chan struct{}
		progressDone chan struct{}
	)
	if onProgress != nil {
		progressStop = make(chan struct{})
		progressDone = make(chan struct{})
		go func() {
			defer close(progressDone)
			defer recoverGoroutine("fetch-snapshot-progress")
			ticker := time.NewTicker(120 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-progressStop:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					mu.Lock()
					if !dirty || okCount == 0 {
						mu.Unlock()
						continue
					}
					dirty = false
					partial := cloneSnapshotForEmit(&snap, nsSet, true, doneCount, totalTasks)
					mu.Unlock()
					onProgress(partial)
				}
			}
		}()
	}

	sem := make(chan struct{}, maxConcurrentListFetches)
	wg.Add(totalTasks)
	for _, fn := range tasks {
		go func(f func()) {
			defer recoverGoroutine("fetch-snapshot-task")
			defer func() {
				mu.Lock()
				doneCount++
				dirty = true
				mu.Unlock()
				wg.Done()
			}()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			f()
		}(fn)
	}
	wg.Wait()

	if progressStop != nil {
		close(progressStop)
		<-progressDone
	}

	snap.SyncDone = totalTasks
	snap.SyncTotal = totalTasks
	snap.Syncing = false
	snap.FetchedAt = time.Now()

	if len(errs) > 0 {
		sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
		joined := errors.Join(errs...).Error()
		if len(resourceErrs) > 0 {
			snap.ResourceErrors = make(map[string]string, len(resourceErrs))
			for k, v := range resourceErrs {
				snap.ResourceErrors[k] = v
			}
		}
		if okCount == 0 {
			snap.Err = joined
		} else {
			snap.PartialErr = joined
		}
	}

	nss := make([]string, 0, len(nsSet)+1)
	for k := range nsSet {
		nss = append(nss, k)
	}
	sort.Strings(nss)
	snap.Namespaces = append([]string{"All Namespaces"}, nss...)
	return snap
}

func (c *Client) FetchCRDInstances(ctx context.Context, crd CRDItem) ([]CRInstanceItem, error) {
	if crd.Group == "" || crd.Version == "" || crd.Plural == "" {
		return nil, fmt.Errorf("incomplete CRD coordinates")
	}
	path := fmt.Sprintf("/apis/%s/%s/%s", url.PathEscape(crd.Group), url.PathEscape(crd.Version), url.PathEscape(crd.Plural))
	var out []CRInstanceItem
	idx := 0
	_, err := c.streamKubeList(ctx, path, func(dec *json.Decoder, intern stringInterner) error {
		var item struct {
			Metadata struct {
				UID               string    `json:"uid"`
				Name              string    `json:"name"`
				Namespace         string    `json:"namespace"`
				CreationTimestamp time.Time `json:"creationTimestamp"`
			} `json:"metadata"`
			Status struct {
				Phase      string `json:"phase"`
				State      string `json:"state"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
					Reason string `json:"reason"`
				} `json:"conditions"`
			} `json:"status"`
		}
		if err := dec.Decode(&item); err != nil {
			if isFatalDecodeErr(ctx, err) {
				return err
			}
			return nil
		}
		if item.Metadata.Name == "" {
			return nil
		}
		status := item.Status.Phase
		if status == "" {
			status = item.Status.State
		}
		if status == "" {
			for _, cond := range item.Status.Conditions {
				if cond.Type == "Ready" || cond.Type == "Available" || cond.Type == "Synced" {
					if cond.Status == "True" {
						status = cond.Type
					} else if cond.Reason != "" {
						status = cond.Reason
					} else {
						status = "Not" + cond.Type
					}
					break
				}
			}
		}
		if status == "" {
			status = "-"
		}
		key := item.Metadata.UID
		if key == "" {
			key = fmt.Sprintf("%s/%s-%d", item.Metadata.Namespace, item.Metadata.Name, idx)
		}
		idx++
		out = append(out, CRInstanceItem{
			Key:       key,
			Name:      item.Metadata.Name,
			Namespace: intern.get(item.Metadata.Namespace),
			Group:     crd.Group,
			Version:   crd.Version,
			Kind:      crd.Kind,
			Plural:    crd.Plural,
			Scope:     crd.Scope,
			Status:    intern.get(status),
			CreatedAt: item.Metadata.CreationTimestamp,
			Age:       intern.get(FormatAge(item.Metadata.CreationTimestamp)),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// --- Pure Resource Item Parsers (shared by streaming LIST and WATCH) ---

func decodeNamespaceName(dec *json.Decoder) (string, bool, error) {
	var ns struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if err := dec.Decode(&ns); err != nil {
		return "", false, err
	}
	if ns.Metadata.Name == "" {
		return "", false, nil
	}
	return ns.Metadata.Name, true, nil
}

func parseNamespaceName(raw json.RawMessage) (string, bool) {
	name, ok, _ := decodeNamespaceName(json.NewDecoder(bytes.NewReader(raw)))
	return name, ok
}

func formatKubeMemory(mem string) string {
	s := strings.TrimSpace(mem)
	if strings.HasSuffix(s, "Ki") {
		numStr := strings.TrimSuffix(s, "Ki")
		var ki float64
		if _, err := fmt.Sscanf(numStr, "%f", &ki); err == nil && ki > 0 {
			gi := ki / (1024 * 1024)
			if gi >= 1 {
				return fmt.Sprintf("%.1f Gi", gi)
			}
			return fmt.Sprintf("%.0f Mi", ki/1024)
		}
	}
	if strings.HasSuffix(s, "Mi") {
		numStr := strings.TrimSuffix(s, "Mi")
		var mi float64
		if _, err := fmt.Sscanf(numStr, "%f", &mi); err == nil && mi >= 1024 {
			return fmt.Sprintf("%.1f Gi", mi/1024)
		}
	}
	return s
}

func formatDurationShort(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		m := int(d.Minutes())
		s := int(d.Seconds()) % 60
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm%ds", m, s)
	default:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		return fmt.Sprintf("%dh%dm", h, m)
	}
}

func summarizeKeyMap(keys []string) string {
	sort.Strings(keys)
	if len(keys) == 0 {
		return "<empty>"
	}
	if len(keys) <= 4 {
		return strings.Join(keys, ", ")
	}
	return strings.Join(keys[:4], ", ") + fmt.Sprintf(" (+%d)", len(keys)-4)
}

func decodeNodeItem(dec *json.Decoder, intern stringInterner) (NodeItem, bool, error) {
	var n struct {
		Metadata struct {
			Name              string            `json:"name"`
			Labels            map[string]string `json:"labels"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Unschedulable bool   `json:"unschedulable"`
			ProviderID    string `json:"providerID"`
		} `json:"spec"`
		Status struct {
			Capacity    map[string]string `json:"capacity"`
			Allocatable map[string]string `json:"allocatable"`
			Conditions  []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
			Addresses []struct {
				Type    string `json:"type"`
				Address string `json:"address"`
			} `json:"addresses"`
			NodeInfo struct {
				KubeletVersion string `json:"kubeletVersion"`
				OSImage        string `json:"osImage"`
			} `json:"nodeInfo"`
		} `json:"status"`
	}
	if err := dec.Decode(&n); err != nil {
		return NodeItem{}, false, err
	}
	if n.Metadata.Name == "" {
		return NodeItem{}, false, nil
	}
	status := "NotReady"
	for _, cond := range n.Status.Conditions {
		if cond.Type == "Ready" && cond.Status == "True" {
			status = "Ready"
		}
	}
	if n.Spec.Unschedulable {
		status += ",SchedulingDisabled"
	}
	var roles []string
	for k := range n.Metadata.Labels {
		if strings.HasPrefix(k, "node-role.kubernetes.io/") {
			r := strings.TrimPrefix(k, "node-role.kubernetes.io/")
			if r != "" {
				roles = append(roles, r)
			}
		}
	}
	if len(roles) == 0 {
		roles = []string{"<none>"}
	} else {
		sort.Strings(roles)
	}
	ip := ""
	for _, a := range n.Status.Addresses {
		if a.Type == "InternalIP" {
			ip = a.Address
			break
		}
	}
	gpuCount, gpuDetail := summarizeNodeGPU(n.Status.Capacity, n.Status.Allocatable)
	return NodeItem{
		Name:          n.Metadata.Name,
		Status:        intern.get(status),
		Unschedulable: n.Spec.Unschedulable,
		Roles:         intern.get(strings.Join(roles, ",")),
		Version:       intern.get(n.Status.NodeInfo.KubeletVersion),
		ProviderID:    intern.get(n.Spec.ProviderID),
		InternalIP:    ip,
		CPU:           intern.get(n.Status.Capacity["cpu"]),
		Memory:        intern.get(formatKubeMemory(n.Status.Capacity["memory"])),
		GPUCount:      gpuCount,
		GPUDetail:     intern.get(gpuDetail),
		OSImage:       intern.get(n.Status.NodeInfo.OSImage),
		CreatedAt:     n.Metadata.CreationTimestamp,
		Age:           intern.get(FormatAge(n.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseNodeItem(raw json.RawMessage) (NodeItem, bool) {
	it, ok, _ := decodeNodeItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

// IsNodeUnschedulable reports whether a Node JSON document has spec.unschedulable=true.
func IsNodeUnschedulable(rawJSON string) bool {
	var n struct {
		Spec struct {
			Unschedulable bool `json:"unschedulable"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &n); err != nil {
		return false
	}
	return n.Spec.Unschedulable
}

type ownerRefMeta struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Controller *bool  `json:"controller"`
}

func primaryOwner(refs []ownerRefMeta) (kind, name string) {
	for _, r := range refs {
		if r.Controller != nil && *r.Controller && r.Kind != "" && r.Name != "" {
			return r.Kind, r.Name
		}
	}
	for _, r := range refs {
		if r.Kind != "" && r.Name != "" {
			return r.Kind, r.Name
		}
	}
	return "", ""
}

// EncodeLabelMap encodes a label or selector map into a comparable sorted
// newline-delimited "k=v" string for fast exact matching without allocations.
func EncodeLabelMap(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	pairs := make([]string, 0, len(m))
	for k, v := range m {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "\n")
}

// LabelsMatchSelector reports whether every "k=v" entry in selectorKV is present
// in labelsKV (both encoded via EncodeLabelMap). Zero allocations.
func LabelsMatchSelector(labelsKV, selectorKV string) bool {
	if selectorKV == "" || labelsKV == "" {
		return false
	}
	selRest := selectorKV
	for selRest != "" {
		var want string
		if nl := strings.IndexByte(selRest, '\n'); nl >= 0 {
			want = selRest[:nl]
			selRest = selRest[nl+1:]
		} else {
			want = selRest
			selRest = ""
		}
		if want == "" {
			continue
		}
		found := false
		lblRest := labelsKV
		for lblRest != "" {
			var got string
			if nl := strings.IndexByte(lblRest, '\n'); nl >= 0 {
				got = lblRest[:nl]
				lblRest = lblRest[nl+1:]
			} else {
				got = lblRest
				lblRest = ""
			}
			if got == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// CSVContains reports whether a comma-separated list contains target as an exact element.
// Zero allocations.
func CSVContains(csv, target string) bool {
	if csv == "" || target == "" {
		return false
	}
	rest := csv
	for {
		var part string
		comma := strings.IndexByte(rest, ',')
		if comma >= 0 {
			part = rest[:comma]
			rest = rest[comma+1:]
		} else {
			part = rest
		}
		if part == target {
			return true
		}
		if comma < 0 {
			return false
		}
	}
}

func sortedUniqueCSV(set map[string]struct{}) string {
	if len(set) == 0 {
		return ""
	}
	out := make([]string, 0, len(set))
	for k := range set {
		if k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func extractHelmRelease(labels, annotations map[string]string) string {
	if annotations != nil {
		if rel := strings.TrimSpace(annotations["meta.helm.sh/release-name"]); rel != "" {
			return rel
		}
	}
	if labels != nil {
		if rel := strings.TrimSpace(labels["app.kubernetes.io/instance"]); rel != "" {
			return rel
		}
		if rel := strings.TrimSpace(labels["release"]); rel != "" {
			return rel
		}
	}
	return ""
}

func decodePodItem(dec *json.Decoder, intern stringInterner) (PodItem, bool, error) {
	type containerRef struct {
		Name  string `json:"name"`
		Ports []struct {
			ContainerPort int `json:"containerPort"`
		} `json:"ports"`
		Resources struct {
			Requests map[string]string `json:"requests"`
			Limits   map[string]string `json:"limits"`
		} `json:"resources"`
		EnvFrom []struct {
			ConfigMapRef *struct {
				Name string `json:"name"`
			} `json:"configMapRef"`
			SecretRef *struct {
				Name string `json:"name"`
			} `json:"secretRef"`
		} `json:"envFrom"`
		Env []struct {
			ValueFrom *struct {
				ConfigMapKeyRef *struct {
					Name string `json:"name"`
				} `json:"configMapKeyRef"`
				SecretKeyRef *struct {
					Name string `json:"name"`
				} `json:"secretKeyRef"`
			} `json:"valueFrom"`
		} `json:"env"`
	}
	var p struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			OwnerReferences   []ownerRefMeta    `json:"ownerReferences"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			DeletionTimestamp *time.Time        `json:"deletionTimestamp"`
		} `json:"metadata"`
		Spec struct {
			NodeName         string           `json:"nodeName"`
			InitContainers   []containerRef   `json:"initContainers"`
			Containers       []containerRef   `json:"containers"`
			ResourceClaims   []podDRAClaimRef `json:"resourceClaims"`
			ImagePullSecrets []struct {
				Name string `json:"name"`
			} `json:"imagePullSecrets"`
			Volumes []struct {
				PersistentVolumeClaim *struct {
					ClaimName string `json:"claimName"`
				} `json:"persistentVolumeClaim"`
				ConfigMap *struct {
					Name string `json:"name"`
				} `json:"configMap"`
				Secret *struct {
					SecretName string `json:"secretName"`
				} `json:"secret"`
				Projected *struct {
					Sources []struct {
						ConfigMap *struct {
							Name string `json:"name"`
						} `json:"configMap"`
						Secret *struct {
							Name string `json:"name"`
						} `json:"secret"`
					} `json:"sources"`
				} `json:"projected"`
			} `json:"volumes"`
		} `json:"spec"`
		Status struct {
			Phase             string `json:"phase"`
			Reason            string `json:"reason"`
			PodIP             string `json:"podIP"`
			ContainerStatuses []struct {
				Name         string `json:"name"`
				Ready        bool   `json:"ready"`
				RestartCount int    `json:"restartCount"`
				State        struct {
					Waiting *struct {
						Reason string `json:"reason"`
					} `json:"waiting"`
					Terminated *struct {
						Reason string `json:"reason"`
					} `json:"terminated"`
				} `json:"state"`
			} `json:"containerStatuses"`
		} `json:"status"`
	}
	if err := dec.Decode(&p); err != nil {
		return PodItem{}, false, err
	}
	if p.Metadata.Name == "" {
		return PodItem{}, false, nil
	}
	readyCount := 0
	restarts := 0
	status := p.Status.Phase
	if p.Status.Reason != "" {
		status = p.Status.Reason
	}
	for _, cs := range p.Status.ContainerStatuses {
		if cs.Ready {
			readyCount++
		}
		restarts += cs.RestartCount
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			status = cs.State.Waiting.Reason
		} else if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" && p.Status.Phase != "Running" {
			status = cs.State.Terminated.Reason
		}
	}
	if p.Metadata.DeletionTimestamp != nil {
		status = "Terminating"
	}

	cmSet := map[string]struct{}{}
	secSet := map[string]struct{}{}
	pvcSet := map[string]struct{}{}
	var portSet map[int]struct{}
	collectContainerRefs := func(ctrs []containerRef, includePorts bool) {
		for _, ctr := range ctrs {
			if includePorts {
				for _, cp := range ctr.Ports {
					if cp.ContainerPort > 0 {
						if portSet == nil {
							portSet = make(map[int]struct{}, len(ctr.Ports))
						}
						portSet[cp.ContainerPort] = struct{}{}
					}
				}
			}
			for _, ef := range ctr.EnvFrom {
				if ef.ConfigMapRef != nil && ef.ConfigMapRef.Name != "" {
					cmSet[ef.ConfigMapRef.Name] = struct{}{}
				}
				if ef.SecretRef != nil && ef.SecretRef.Name != "" {
					secSet[ef.SecretRef.Name] = struct{}{}
				}
			}
			for _, env := range ctr.Env {
				if env.ValueFrom == nil {
					continue
				}
				if env.ValueFrom.ConfigMapKeyRef != nil && env.ValueFrom.ConfigMapKeyRef.Name != "" {
					cmSet[env.ValueFrom.ConfigMapKeyRef.Name] = struct{}{}
				}
				if env.ValueFrom.SecretKeyRef != nil && env.ValueFrom.SecretKeyRef.Name != "" {
					secSet[env.ValueFrom.SecretKeyRef.Name] = struct{}{}
				}
			}
		}
	}
	collectContainerRefs(p.Spec.Containers, true)
	collectContainerRefs(p.Spec.InitContainers, false)
	for _, ips := range p.Spec.ImagePullSecrets {
		if ips.Name != "" {
			secSet[ips.Name] = struct{}{}
		}
	}
	for _, v := range p.Spec.Volumes {
		if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName != "" {
			pvcSet[v.PersistentVolumeClaim.ClaimName] = struct{}{}
		}
		if v.ConfigMap != nil && v.ConfigMap.Name != "" {
			cmSet[v.ConfigMap.Name] = struct{}{}
		}
		if v.Secret != nil && v.Secret.SecretName != "" {
			secSet[v.Secret.SecretName] = struct{}{}
		}
		if v.Projected != nil {
			for _, src := range v.Projected.Sources {
				if src.ConfigMap != nil && src.ConfigMap.Name != "" {
					cmSet[src.ConfigMap.Name] = struct{}{}
				}
				if src.Secret != nil && src.Secret.Name != "" {
					secSet[src.Secret.Name] = struct{}{}
				}
			}
		}
	}

	containers := make([]string, 0, len(p.Spec.Containers)+len(p.Spec.InitContainers))
	var cpuReq, cpuLim, memReq, memLim int64
	var gpuReqMap, gpuLimMap map[string]int64
	for _, ctr := range p.Spec.Containers {
		containers = append(containers, ctr.Name)
		cpuReq += ParseCPUQuantity(ctr.Resources.Requests["cpu"])
		cpuLim += ParseCPUQuantity(ctr.Resources.Limits["cpu"])
		memReq += ParseMemoryQuantity(ctr.Resources.Requests["memory"])
		memLim += ParseMemoryQuantity(ctr.Resources.Limits["memory"])
		for k, v := range ctr.Resources.Requests {
			if IsGPUResourceName(k) {
				if n := ParseIntQuantity(v); n > 0 {
					if gpuReqMap == nil {
						gpuReqMap = make(map[string]int64, 2)
					}
					gpuReqMap[k] += n
				}
			}
		}
		for k, v := range ctr.Resources.Limits {
			if IsGPUResourceName(k) {
				if n := ParseIntQuantity(v); n > 0 {
					if gpuLimMap == nil {
						gpuLimMap = make(map[string]int64, 2)
					}
					gpuLimMap[k] += n
				}
			}
		}
	}
	for _, ic := range p.Spec.InitContainers {
		containers = append(containers, ic.Name)
		if v := ParseCPUQuantity(ic.Resources.Requests["cpu"]); v > cpuReq {
			cpuReq = v
		}
		if v := ParseCPUQuantity(ic.Resources.Limits["cpu"]); v > cpuLim {
			cpuLim = v
		}
		if v := ParseMemoryQuantity(ic.Resources.Requests["memory"]); v > memReq {
			memReq = v
		}
		if v := ParseMemoryQuantity(ic.Resources.Limits["memory"]); v > memLim {
			memLim = v
		}
		for k, v := range ic.Resources.Requests {
			if IsGPUResourceName(k) {
				if n := ParseIntQuantity(v); n > gpuReqMap[k] {
					if gpuReqMap == nil {
						gpuReqMap = make(map[string]int64, 2)
					}
					gpuReqMap[k] = n
				}
			}
		}
		for k, v := range ic.Resources.Limits {
			if IsGPUResourceName(k) {
				if n := ParseIntQuantity(v); n > gpuLimMap[k] {
					if gpuLimMap == nil {
						gpuLimMap = make(map[string]int64, 2)
					}
					gpuLimMap[k] = n
				}
			}
		}
	}
	gpuCount, gpuDisplay, gpuDetail := summarizePodGPU(gpuReqMap, gpuLimMap, p.Spec.ResourceClaims)
	ownerKind, ownerName := primaryOwner(p.Metadata.OwnerReferences)
	totalCount := len(p.Spec.Containers)
	return PodItem{
		Name:           p.Metadata.Name,
		Namespace:      intern.get(p.Metadata.Namespace),
		Status:         intern.get(status),
		Ready:          intern.get(fmt.Sprintf("%d/%d", readyCount, totalCount)),
		ReadyCount:     readyCount,
		TotalCount:     totalCount,
		Restarts:       restarts,
		NodeName:       intern.get(p.Spec.NodeName),
		PodIP:          p.Status.PodIP,
		CreatedAt:      p.Metadata.CreationTimestamp,
		Age:            intern.get(FormatAge(p.Metadata.CreationTimestamp)),
		ContainersCSV:  intern.get(strings.Join(containers, ",")),
		TargetPortsCSV: intern.get(formatPortsCSV(portSet)),
		OwnerKind:      intern.get(ownerKind),
		OwnerName:      intern.get(ownerName),
		LabelsKV:       intern.get(EncodeLabelMap(p.Metadata.Labels)),
		HelmRelease:    intern.get(extractHelmRelease(p.Metadata.Labels, p.Metadata.Annotations)),
		ConfigMapsCSV:  intern.get(sortedUniqueCSV(cmSet)),
		SecretsCSV:     intern.get(sortedUniqueCSV(secSet)),
		PVCsCSV:        intern.get(sortedUniqueCSV(pvcSet)),
		CPUReqMillis:   cpuReq,
		CPULimMillis:   cpuLim,
		MemReqBytes:    memReq,
		MemLimBytes:    memLim,
		GPUCount:       gpuCount,
		DRAClaimCount:  len(p.Spec.ResourceClaims),
		GPUDisplay:     intern.get(gpuDisplay),
		GPUDetail:      intern.get(gpuDetail),
	}, true, nil
}

func parsePodItem(raw json.RawMessage) (PodItem, bool) {
	it, ok, _ := decodePodItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeDeploymentItem(dec *json.Decoder, intern stringInterner) (DeploymentItem, bool, error) {
	var d struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Replicas *int `json:"replicas"`
			Selector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
		} `json:"spec"`
		Status struct {
			ReadyReplicas     int `json:"readyReplicas"`
			UpdatedReplicas   int `json:"updatedReplicas"`
			AvailableReplicas int `json:"availableReplicas"`
		} `json:"status"`
	}
	if err := dec.Decode(&d); err != nil {
		return DeploymentItem{}, false, err
	}
	if d.Metadata.Name == "" {
		return DeploymentItem{}, false, nil
	}
	desired := 1
	if d.Spec.Replicas != nil {
		desired = *d.Spec.Replicas
	}
	return DeploymentItem{
		Name:            d.Metadata.Name,
		Namespace:       intern.get(d.Metadata.Namespace),
		Ready:           intern.get(fmt.Sprintf("%d/%d", d.Status.ReadyReplicas, desired)),
		ReadyReplicas:   d.Status.ReadyReplicas,
		DesiredReplicas: desired,
		UpToDate:        d.Status.UpdatedReplicas,
		Available:       d.Status.AvailableReplicas,
		SelectorKV:      intern.get(EncodeLabelMap(d.Spec.Selector.MatchLabels)),
		HelmRelease:     intern.get(extractHelmRelease(d.Metadata.Labels, d.Metadata.Annotations)),
		CreatedAt:       d.Metadata.CreationTimestamp,
		Age:             intern.get(FormatAge(d.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseDeploymentItem(raw json.RawMessage) (DeploymentItem, bool) {
	it, ok, _ := decodeDeploymentItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeStatefulSetItem(dec *json.Decoder, intern stringInterner) (StatefulSetItem, bool, error) {
	var st struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Replicas *int `json:"replicas"`
			Selector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
		} `json:"spec"`
		Status struct {
			ReadyReplicas int `json:"readyReplicas"`
		} `json:"status"`
	}
	if err := dec.Decode(&st); err != nil {
		return StatefulSetItem{}, false, err
	}
	if st.Metadata.Name == "" {
		return StatefulSetItem{}, false, nil
	}
	desired := 1
	if st.Spec.Replicas != nil {
		desired = *st.Spec.Replicas
	}
	return StatefulSetItem{
		Name:            st.Metadata.Name,
		Namespace:       intern.get(st.Metadata.Namespace),
		Ready:           intern.get(fmt.Sprintf("%d/%d", st.Status.ReadyReplicas, desired)),
		ReadyReplicas:   st.Status.ReadyReplicas,
		DesiredReplicas: desired,
		SelectorKV:      intern.get(EncodeLabelMap(st.Spec.Selector.MatchLabels)),
		HelmRelease:     intern.get(extractHelmRelease(st.Metadata.Labels, st.Metadata.Annotations)),
		CreatedAt:       st.Metadata.CreationTimestamp,
		Age:             intern.get(FormatAge(st.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseStatefulSetItem(raw json.RawMessage) (StatefulSetItem, bool) {
	it, ok, _ := decodeStatefulSetItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeDaemonSetItem(dec *json.Decoder, intern stringInterner) (DaemonSetItem, bool, error) {
	var ds struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Selector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
			Template struct {
				Spec struct {
					NodeSelector map[string]string `json:"nodeSelector"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
		Status struct {
			DesiredNumberScheduled int `json:"desiredNumberScheduled"`
			CurrentNumberScheduled int `json:"currentNumberScheduled"`
			NumberReady            int `json:"numberReady"`
			UpdatedNumberScheduled int `json:"updatedNumberScheduled"`
			NumberAvailable        int `json:"numberAvailable"`
		} `json:"status"`
	}
	if err := dec.Decode(&ds); err != nil {
		return DaemonSetItem{}, false, err
	}
	if ds.Metadata.Name == "" {
		return DaemonSetItem{}, false, nil
	}
	var sels []string
	for k, v := range ds.Spec.Template.Spec.NodeSelector {
		sels = append(sels, k+"="+v)
	}
	sort.Strings(sels)
	nodeSel := "<none>"
	if len(sels) > 0 {
		nodeSel = strings.Join(sels, ",")
	}
	return DaemonSetItem{
		Name:         ds.Metadata.Name,
		Namespace:    intern.get(ds.Metadata.Namespace),
		Desired:      ds.Status.DesiredNumberScheduled,
		Current:      ds.Status.CurrentNumberScheduled,
		Ready:        ds.Status.NumberReady,
		UpToDate:     ds.Status.UpdatedNumberScheduled,
		Available:    ds.Status.NumberAvailable,
		NodeSelector: intern.get(nodeSel),
		SelectorKV:   intern.get(EncodeLabelMap(ds.Spec.Selector.MatchLabels)),
		HelmRelease:  intern.get(extractHelmRelease(ds.Metadata.Labels, ds.Metadata.Annotations)),
		CreatedAt:    ds.Metadata.CreationTimestamp,
		Age:          intern.get(FormatAge(ds.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseDaemonSetItem(raw json.RawMessage) (DaemonSetItem, bool) {
	it, ok, _ := decodeDaemonSetItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeJobItem(dec *json.Decoder, intern stringInterner) (JobItem, bool, error) {
	var j struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			OwnerReferences   []ownerRefMeta    `json:"ownerReferences"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Completions *int  `json:"completions"`
			Suspend     *bool `json:"suspend"`
			Selector    struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"selector"`
		} `json:"spec"`
		Status struct {
			Active         int       `json:"active"`
			Succeeded      int       `json:"succeeded"`
			Failed         int       `json:"failed"`
			StartTime      time.Time `json:"startTime"`
			CompletionTime time.Time `json:"completionTime"`
			Conditions     []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
		} `json:"status"`
	}
	if err := dec.Decode(&j); err != nil {
		return JobItem{}, false, err
	}
	if j.Metadata.Name == "" {
		return JobItem{}, false, nil
	}
	target := 1
	if j.Spec.Completions != nil {
		target = *j.Spec.Completions
	}
	status := "Running"
	if j.Spec.Suspend != nil && *j.Spec.Suspend {
		status = "Suspended"
	}
	for _, cond := range j.Status.Conditions {
		if cond.Type == "Complete" && cond.Status == "True" {
			status = "Complete"
			break
		}
		if cond.Type == "Failed" && cond.Status == "True" {
			status = "Failed"
			break
		}
	}
	if status == "Running" && j.Status.Active == 0 && j.Status.Succeeded >= target {
		status = "Complete"
	} else if status == "Running" && j.Status.Active == 0 && j.Status.Failed > 0 {
		status = "Failed"
	}

	dur := "-"
	if !j.Status.StartTime.IsZero() {
		end := j.Status.CompletionTime
		if end.IsZero() {
			end = time.Now()
		}
		if d := end.Sub(j.Status.StartTime); d >= 0 {
			dur = formatDurationShort(d)
		}
	}
	ownerKind, ownerName := primaryOwner(j.Metadata.OwnerReferences)
	return JobItem{
		Name:              j.Metadata.Name,
		Namespace:         intern.get(j.Metadata.Namespace),
		Status:            intern.get(status),
		Completions:       intern.get(fmt.Sprintf("%d/%d", j.Status.Succeeded, target)),
		Succeeded:         j.Status.Succeeded,
		TargetCompletions: target,
		Duration:          intern.get(dur),
		OwnerKind:         intern.get(ownerKind),
		OwnerName:         intern.get(ownerName),
		SelectorKV:        intern.get(EncodeLabelMap(j.Spec.Selector.MatchLabels)),
		HelmRelease:       intern.get(extractHelmRelease(j.Metadata.Labels, j.Metadata.Annotations)),
		CreatedAt:         j.Metadata.CreationTimestamp,
		Age:               intern.get(FormatAge(j.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseJobItem(raw json.RawMessage) (JobItem, bool) {
	it, ok, _ := decodeJobItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeCronJobItem(dec *json.Decoder, intern stringInterner) (CronJobItem, bool, error) {
	var cj struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Schedule string `json:"schedule"`
			Suspend  bool   `json:"suspend"`
		} `json:"spec"`
		Status struct {
			Active           []jsonDiscard `json:"active"`
			LastScheduleTime time.Time     `json:"lastScheduleTime"`
		} `json:"status"`
	}
	if err := dec.Decode(&cj); err != nil {
		return CronJobItem{}, false, err
	}
	if cj.Metadata.Name == "" {
		return CronJobItem{}, false, nil
	}
	lastSched := "<none>"
	if !cj.Status.LastScheduleTime.IsZero() {
		lastSched = FormatAge(cj.Status.LastScheduleTime)
	}
	return CronJobItem{
		Name:         cj.Metadata.Name,
		Namespace:    intern.get(cj.Metadata.Namespace),
		Schedule:     intern.get(cj.Spec.Schedule),
		Suspend:      cj.Spec.Suspend,
		Active:       len(cj.Status.Active),
		LastSchedule: intern.get(lastSched),
		HelmRelease:  intern.get(extractHelmRelease(cj.Metadata.Labels, cj.Metadata.Annotations)),
		CreatedAt:    cj.Metadata.CreationTimestamp,
		Age:          intern.get(FormatAge(cj.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseCronJobItem(raw json.RawMessage) (CronJobItem, bool) {
	it, ok, _ := decodeCronJobItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeServiceItem(dec *json.Decoder, intern stringInterner) (ServiceItem, bool, error) {
	var svc struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Type        string            `json:"type"`
			ClusterIP   string            `json:"clusterIP"`
			ExternalIPs []string          `json:"externalIPs"`
			Selector    map[string]string `json:"selector"`
			Ports       []struct {
				Port     int    `json:"port"`
				Protocol string `json:"protocol"`
				NodePort int    `json:"nodePort"`
			} `json:"ports"`
		} `json:"spec"`
		Status struct {
			LoadBalancer struct {
				Ingress []struct {
					IP       string `json:"ip"`
					Hostname string `json:"hostname"`
				} `json:"ingress"`
			} `json:"loadBalancer"`
		} `json:"status"`
	}
	if err := dec.Decode(&svc); err != nil {
		return ServiceItem{}, false, err
	}
	if svc.Metadata.Name == "" {
		return ServiceItem{}, false, nil
	}
	var ports []string
	var portSet map[int]struct{}
	for _, pt := range svc.Spec.Ports {
		if pt.Port > 0 {
			if portSet == nil {
				portSet = make(map[int]struct{}, len(svc.Spec.Ports))
			}
			portSet[pt.Port] = struct{}{}
		}
		proto := pt.Protocol
		if proto == "" {
			proto = "TCP"
		}
		if pt.NodePort > 0 {
			ports = append(ports, fmt.Sprintf("%d:%d/%s", pt.Port, pt.NodePort, proto))
		} else {
			ports = append(ports, fmt.Sprintf("%d/%s", pt.Port, proto))
		}
	}
	extIPs := append([]string(nil), svc.Spec.ExternalIPs...)
	for _, ing := range svc.Status.LoadBalancer.Ingress {
		if ing.IP != "" {
			extIPs = append(extIPs, ing.IP)
		} else if ing.Hostname != "" {
			extIPs = append(extIPs, ing.Hostname)
		}
	}
	extIP := "<none>"
	if len(extIPs) > 0 {
		extIP = strings.Join(extIPs, ",")
	} else if svc.Spec.Type == "LoadBalancer" {
		extIP = "<pending>"
	}
	return ServiceItem{
		Name:           svc.Metadata.Name,
		Namespace:      intern.get(svc.Metadata.Namespace),
		Type:           intern.get(svc.Spec.Type),
		ClusterIP:      intern.get(svc.Spec.ClusterIP),
		ExternalIP:     intern.get(extIP),
		Ports:          intern.get(strings.Join(ports, ", ")),
		TargetPortsCSV: intern.get(formatPortsCSV(portSet)),
		SelectorKV:     intern.get(EncodeLabelMap(svc.Spec.Selector)),
		HelmRelease:    intern.get(extractHelmRelease(svc.Metadata.Labels, svc.Metadata.Annotations)),
		CreatedAt:      svc.Metadata.CreationTimestamp,
		Age:            intern.get(FormatAge(svc.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseServiceItem(raw json.RawMessage) (ServiceItem, bool) {
	it, ok, _ := decodeServiceItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeIngressItem(dec *json.Decoder, intern stringInterner) (IngressItem, bool, error) {
	var ing struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			IngressClassName string        `json:"ingressClassName"`
			TLS              []jsonDiscard `json:"tls"`
			DefaultBackend   *struct {
				Service *struct {
					Name string `json:"name"`
				} `json:"service"`
			} `json:"defaultBackend"`
			Rules []struct {
				Host string `json:"host"`
				HTTP *struct {
					Paths []struct {
						Backend struct {
							Service *struct {
								Name string `json:"name"`
							} `json:"service"`
						} `json:"backend"`
					} `json:"paths"`
				} `json:"http"`
			} `json:"rules"`
		} `json:"spec"`
		Status struct {
			LoadBalancer struct {
				Ingress []struct {
					IP       string `json:"ip"`
					Hostname string `json:"hostname"`
				} `json:"ingress"`
			} `json:"loadBalancer"`
		} `json:"status"`
	}
	if err := dec.Decode(&ing); err != nil {
		return IngressItem{}, false, err
	}
	if ing.Metadata.Name == "" {
		return IngressItem{}, false, nil
	}
	cls := ing.Spec.IngressClassName
	if cls == "" && ing.Metadata.Annotations != nil {
		cls = ing.Metadata.Annotations["kubernetes.io/ingress.class"]
	}
	if cls == "" {
		cls = "<none>"
	}
	var hosts []string
	backends := map[string]struct{}{}
	if ing.Spec.DefaultBackend != nil && ing.Spec.DefaultBackend.Service != nil && ing.Spec.DefaultBackend.Service.Name != "" {
		backends[ing.Spec.DefaultBackend.Service.Name] = struct{}{}
	}
	for _, r := range ing.Spec.Rules {
		if r.Host != "" {
			hosts = append(hosts, r.Host)
		}
		if r.HTTP != nil {
			for _, p := range r.HTTP.Paths {
				if p.Backend.Service != nil && p.Backend.Service.Name != "" {
					backends[p.Backend.Service.Name] = struct{}{}
				}
			}
		}
	}
	hostStr := "*"
	if len(hosts) > 0 {
		hostStr = strings.Join(hosts, ", ")
	}
	var addrs []string
	for _, lb := range ing.Status.LoadBalancer.Ingress {
		if lb.IP != "" {
			addrs = append(addrs, lb.IP)
		} else if lb.Hostname != "" {
			addrs = append(addrs, lb.Hostname)
		}
	}
	ports := "80"
	if len(ing.Spec.TLS) > 0 {
		ports = "80, 443"
	}
	return IngressItem{
		Name:        ing.Metadata.Name,
		Namespace:   intern.get(ing.Metadata.Namespace),
		Class:       intern.get(cls),
		Hosts:       intern.get(hostStr),
		Address:     intern.get(strings.Join(addrs, ", ")),
		Ports:       ports,
		BackendsCSV: intern.get(sortedUniqueCSV(backends)),
		HelmRelease: intern.get(extractHelmRelease(ing.Metadata.Labels, ing.Metadata.Annotations)),
		CreatedAt:   ing.Metadata.CreationTimestamp,
		Age:         intern.get(FormatAge(ing.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseIngressItem(raw json.RawMessage) (IngressItem, bool) {
	it, ok, _ := decodeIngressItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodePVCItem(dec *json.Decoder, intern stringInterner) (PVCItem, bool, error) {
	var pvc struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			VolumeName       string   `json:"volumeName"`
			StorageClassName string   `json:"storageClassName"`
			AccessModes      []string `json:"accessModes"`
			Resources        struct {
				Requests map[string]string `json:"requests"`
			} `json:"resources"`
		} `json:"spec"`
		Status struct {
			Phase       string            `json:"phase"`
			AccessModes []string          `json:"accessModes"`
			Capacity    map[string]string `json:"capacity"`
		} `json:"status"`
	}
	if err := dec.Decode(&pvc); err != nil {
		return PVCItem{}, false, err
	}
	if pvc.Metadata.Name == "" {
		return PVCItem{}, false, nil
	}
	capStr := pvc.Status.Capacity["storage"]
	if capStr == "" {
		capStr = pvc.Spec.Resources.Requests["storage"]
	}
	modes := pvc.Status.AccessModes
	if len(modes) == 0 {
		modes = pvc.Spec.AccessModes
	}
	var shortModes []string
	for _, m := range modes {
		switch m {
		case "ReadWriteOnce":
			shortModes = append(shortModes, "RWO")
		case "ReadOnlyMany":
			shortModes = append(shortModes, "ROX")
		case "ReadWriteMany":
			shortModes = append(shortModes, "RWX")
		case "ReadWriteOncePod":
			shortModes = append(shortModes, "RWOP")
		default:
			shortModes = append(shortModes, m)
		}
	}
	sc := pvc.Spec.StorageClassName
	if sc == "" && pvc.Metadata.Annotations != nil {
		sc = pvc.Metadata.Annotations["volume.beta.kubernetes.io/storage-class"]
	}
	return PVCItem{
		Name:         pvc.Metadata.Name,
		Namespace:    intern.get(pvc.Metadata.Namespace),
		Status:       intern.get(pvc.Status.Phase),
		Volume:       pvc.Spec.VolumeName,
		Capacity:     intern.get(capStr),
		AccessModes:  intern.get(strings.Join(shortModes, ",")),
		StorageClass: intern.get(sc),
		HelmRelease:  intern.get(extractHelmRelease(pvc.Metadata.Labels, pvc.Metadata.Annotations)),
		CreatedAt:    pvc.Metadata.CreationTimestamp,
		Age:          intern.get(FormatAge(pvc.Metadata.CreationTimestamp)),
	}, true, nil
}

func parsePVCItem(raw json.RawMessage) (PVCItem, bool) {
	it, ok, _ := decodePVCItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeConfigMapItem(dec *json.Decoder, intern stringInterner) (ConfigMapItem, bool, error) {
	var cm struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Data       map[string]jsonDiscard `json:"data"`
		BinaryData map[string]jsonDiscard `json:"binaryData"`
	}
	if err := dec.Decode(&cm); err != nil {
		return ConfigMapItem{}, false, err
	}
	if cm.Metadata.Name == "" {
		return ConfigMapItem{}, false, nil
	}
	keys := make([]string, 0, len(cm.Data)+len(cm.BinaryData))
	for k := range cm.Data {
		keys = append(keys, k)
	}
	for k := range cm.BinaryData {
		keys = append(keys, k)
	}
	return ConfigMapItem{
		Name:        cm.Metadata.Name,
		Namespace:   intern.get(cm.Metadata.Namespace),
		KeysCount:   len(keys),
		KeysPreview: intern.get(summarizeKeyMap(keys)),
		HelmRelease: intern.get(extractHelmRelease(cm.Metadata.Labels, cm.Metadata.Annotations)),
		CreatedAt:   cm.Metadata.CreationTimestamp,
		Age:         intern.get(FormatAge(cm.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseConfigMapItem(raw json.RawMessage) (ConfigMapItem, bool) {
	it, ok, _ := decodeConfigMapItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeSecretItem(dec *json.Decoder, intern stringInterner) (SecretItem, bool, error) {
	var sec struct {
		Metadata struct {
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
		} `json:"metadata"`
		Type string                 `json:"type"`
		Data map[string]jsonDiscard `json:"data"`
	}
	if err := dec.Decode(&sec); err != nil {
		return SecretItem{}, false, err
	}
	if sec.Metadata.Name == "" {
		return SecretItem{}, false, nil
	}
	keys := make([]string, 0, len(sec.Data))
	for k := range sec.Data {
		keys = append(keys, k)
	}
	secType := sec.Type
	if secType == "" {
		secType = "Opaque"
	}
	return SecretItem{
		Name:        sec.Metadata.Name,
		Namespace:   intern.get(sec.Metadata.Namespace),
		Type:        intern.get(secType),
		KeysCount:   len(keys),
		KeysPreview: intern.get(summarizeKeyMap(keys)),
		HelmRelease: intern.get(extractHelmRelease(sec.Metadata.Labels, sec.Metadata.Annotations)),
		CreatedAt:   sec.Metadata.CreationTimestamp,
		Age:         intern.get(FormatAge(sec.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseSecretItem(raw json.RawMessage) (SecretItem, bool) {
	it, ok, _ := decodeSecretItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeCRDItem(dec *json.Decoder, intern stringInterner) (CRDItem, bool, error) {
	var crd struct {
		Metadata struct {
			Name              string    `json:"name"`
			CreationTimestamp time.Time `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Group string `json:"group"`
			Scope string `json:"scope"`
			Names struct {
				Kind   string `json:"kind"`
				Plural string `json:"plural"`
			} `json:"names"`
			Versions []struct {
				Name    string `json:"name"`
				Served  bool   `json:"served"`
				Storage bool   `json:"storage"`
			} `json:"versions"`
		} `json:"spec"`
	}
	if err := dec.Decode(&crd); err != nil {
		return CRDItem{}, false, err
	}
	if crd.Metadata.Name == "" {
		return CRDItem{}, false, nil
	}
	ver := ""
	for _, v := range crd.Spec.Versions {
		if v.Served && v.Storage {
			ver = v.Name
			break
		}
	}
	if ver == "" {
		for _, v := range crd.Spec.Versions {
			if v.Served {
				ver = v.Name
				break
			}
		}
	}
	if ver == "" && len(crd.Spec.Versions) > 0 {
		ver = crd.Spec.Versions[0].Name
	}
	return CRDItem{
		Name:      crd.Metadata.Name,
		Group:     intern.get(crd.Spec.Group),
		Version:   intern.get(ver),
		Kind:      crd.Spec.Names.Kind,
		Plural:    crd.Spec.Names.Plural,
		Scope:     intern.get(crd.Spec.Scope),
		CreatedAt: crd.Metadata.CreationTimestamp,
		Age:       intern.get(FormatAge(crd.Metadata.CreationTimestamp)),
	}, true, nil
}

func parseCRDItem(raw json.RawMessage) (CRDItem, bool) {
	it, ok, _ := decodeCRDItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

func decodeEventItem(dec *json.Decoder, intern stringInterner) (EventItem, bool, error) {
	var ev struct {
		Metadata struct {
			UID               string    `json:"uid"`
			Name              string    `json:"name"`
			Namespace         string    `json:"namespace"`
			CreationTimestamp time.Time `json:"creationTimestamp"`
		} `json:"metadata"`
		Type               string    `json:"type"`
		Reason             string    `json:"reason"`
		Message            string    `json:"message"`
		Count              int       `json:"count"`
		LastTimestamp      time.Time `json:"lastTimestamp"`
		EventTime          time.Time `json:"eventTime"`
		ReportingComponent string    `json:"reportingComponent"`
		Source             struct {
			Component string `json:"component"`
		} `json:"source"`
		Series struct {
			Count            int       `json:"count"`
			LastObservedTime time.Time `json:"lastObservedTime"`
		} `json:"series"`
		InvolvedObject struct {
			Kind      string `json:"kind"`
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
			UID       string `json:"uid"`
		} `json:"involvedObject"`
	}
	if err := dec.Decode(&ev); err != nil {
		return EventItem{}, false, err
	}
	if ev.Metadata.UID == "" && ev.Metadata.Name == "" {
		return EventItem{}, false, nil
	}
	ts := ev.LastTimestamp
	if !ev.Series.LastObservedTime.IsZero() && ev.Series.LastObservedTime.After(ts) {
		ts = ev.Series.LastObservedTime
	}
	if ts.IsZero() {
		ts = ev.EventTime
	}
	if ts.IsZero() {
		ts = ev.Metadata.CreationTimestamp
	}
	key := ev.Metadata.UID
	if key == "" {
		key = ev.Metadata.Namespace + "/" + ev.Metadata.Name
	}
	cnt := ev.Count
	if ev.Series.Count > cnt {
		cnt = ev.Series.Count
	}
	if cnt <= 0 {
		cnt = 1
	}
	src := strings.TrimSpace(ev.ReportingComponent)
	if src == "" {
		src = strings.TrimSpace(ev.Source.Component)
	}
	return EventItem{
		Key:          key,
		Name:         ev.Metadata.Name,
		Type:         intern.get(ev.Type),
		Reason:       intern.get(ev.Reason),
		Namespace:    intern.get(ev.Metadata.Namespace),
		Object:       ev.InvolvedObject.Kind + "/" + ev.InvolvedObject.Name,
		InvolvedKind: intern.get(ev.InvolvedObject.Kind),
		InvolvedName: ev.InvolvedObject.Name,
		InvolvedNS:   intern.get(ev.InvolvedObject.Namespace),
		InvolvedUID:  ev.InvolvedObject.UID,
		Source:       intern.get(src),
		Count:        cnt,
		Message:      strings.TrimSpace(ev.Message),
		Timestamp:    ts,
		Age:          intern.get(FormatAge(ts)),
	}, true, nil
}

func parseEventItem(raw json.RawMessage) (EventItem, bool) {
	it, ok, _ := decodeEventItem(json.NewDecoder(bytes.NewReader(raw)), nil)
	return it, ok
}

// NormalizeEventKind maps UI shorthand kinds (such as "PVC" or "CRD") to their
// canonical Kubernetes Event involvedObject.kind names.
func NormalizeEventKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "pvc":
		return "PersistentVolumeClaim"
	case "pv":
		return "PersistentVolume"
	case "hpa":
		return "HorizontalPodAutoscaler"
	case "pdb":
		return "PodDisruptionBudget"
	case "crd":
		return "CustomResourceDefinition"
	default:
		return strings.TrimSpace(kind)
	}
}

// EventMatchesResource reports whether ev pertains to the specified Kubernetes resource.
// Supports both live API events (with InvolvedKind/InvolvedName/InvolvedNS populated)
// and lightweight fixtures that populate Object as "Kind/Name".
func EventMatchesResource(ev EventItem, kind, namespace, name string) bool {
	targetKind := NormalizeEventKind(kind)
	if targetKind == "" || name == "" {
		return false
	}
	evKind := ev.InvolvedKind
	evName := ev.InvolvedName
	if evKind == "" && evName == "" && ev.Object != "" {
		if k, n, ok := strings.Cut(ev.Object, "/"); ok {
			evKind = k
			evName = n
		}
	}
	if !strings.EqualFold(evKind, targetKind) || evName != name {
		return false
	}
	if namespace == "" {
		// Cluster-scoped resources (e.g. Node, GatewayClass, CRD) emit events with
		// involvedObject.namespace == "" even though the Event itself is stored in "default".
		return ev.InvolvedNS == ""
	}
	if ev.InvolvedNS != "" {
		return ev.InvolvedNS == namespace
	}
	return ev.Namespace == namespace
}

// MergeResourceEvents combines live Watch events and targeted API-fetched events,
// deduplicating by event Key and sorting newest-first.
func MergeResourceEvents(live, fetched []EventItem) []EventItem {
	if len(live) == 0 && len(fetched) == 0 {
		return nil
	}
	byKey := make(map[string]EventItem, len(live)+len(fetched))
	add := func(it EventItem) {
		k := it.Key
		if k == "" {
			k = it.Namespace + "|" + it.Object + "|" + it.Reason + "|" + it.Message
		}
		if cur, exists := byKey[k]; exists {
			if it.Timestamp.After(cur.Timestamp) || (it.Timestamp.Equal(cur.Timestamp) && it.Count > cur.Count) {
				byKey[k] = it
			}
			return
		}
		byKey[k] = it
	}
	for _, it := range fetched {
		add(it)
	}
	for _, it := range live {
		add(it)
	}
	out := make([]EventItem, 0, len(byKey))
	for _, it := range byKey {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// --- List Fetchers ---

func fetchTypedList[T any](ctx context.Context, c *Client, path string, decode func(*json.Decoder, stringInterner) (T, bool, error)) ([]T, string, error) {
	var out []T
	rv, err := c.streamKubeList(ctx, path, func(dec *json.Decoder, intern stringInterner) error {
		it, ok, derr := decode(dec, intern)
		if derr != nil {
			if isFatalDecodeErr(ctx, derr) {
				return derr
			}
			return nil
		}
		if ok {
			out = append(out, it)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, rv, nil
}

func (c *Client) fetchNamespaces(ctx context.Context) ([]string, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/namespaces", func(dec *json.Decoder, _ stringInterner) (string, bool, error) {
		return decodeNamespaceName(dec)
	})
}

func (c *Client) fetchNodes(ctx context.Context) ([]NodeItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/nodes", decodeNodeItem)
}

func (c *Client) fetchPods(ctx context.Context) ([]PodItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/pods", decodePodItem)
}

func (c *Client) fetchDeployments(ctx context.Context) ([]DeploymentItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/apps/v1/deployments", decodeDeploymentItem)
}

func (c *Client) fetchStatefulSets(ctx context.Context) ([]StatefulSetItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/apps/v1/statefulsets", decodeStatefulSetItem)
}

func (c *Client) fetchDaemonSets(ctx context.Context) ([]DaemonSetItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/apps/v1/daemonsets", decodeDaemonSetItem)
}

func (c *Client) fetchJobs(ctx context.Context) ([]JobItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/batch/v1/jobs", decodeJobItem)
}

func (c *Client) fetchCronJobs(ctx context.Context) ([]CronJobItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/batch/v1/cronjobs", decodeCronJobItem)
}

func (c *Client) fetchServices(ctx context.Context) ([]ServiceItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/services", decodeServiceItem)
}

func (c *Client) fetchIngresses(ctx context.Context) ([]IngressItem, string, error) {
	return fetchTypedList(ctx, c, "/apis/networking.k8s.io/v1/ingresses", decodeIngressItem)
}

func (c *Client) fetchPVCs(ctx context.Context) ([]PVCItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/persistentvolumeclaims", decodePVCItem)
}

func (c *Client) fetchConfigMaps(ctx context.Context) ([]ConfigMapItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/configmaps", decodeConfigMapItem)
}

func (c *Client) fetchSecrets(ctx context.Context) ([]SecretItem, string, error) {
	return fetchTypedList(ctx, c, "/api/v1/secrets", decodeSecretItem)
}

func (c *Client) fetchCRDs(ctx context.Context) ([]CRDItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/apis/apiextensions.k8s.io/v1/customresourcedefinitions", decodeCRDItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Kind < out[j].Kind
	})
	return out, rv, nil
}

func (c *Client) fetchEvents(ctx context.Context) ([]EventItem, string, error) {
	out, rv, err := fetchTypedList(ctx, c, "/api/v1/events?limit=200", decodeEventItem)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Timestamp.After(out[j].Timestamp)
	})
	return out, rv, nil
}

// FetchResourceEvents queries the Kubernetes API for events targeting a specific
// resource using a server-side fieldSelector so resources on busy clusters show
// their complete recent event history even beyond the global Watch event cap.
func (c *Client) FetchResourceEvents(ctx context.Context, kind, namespace, name string) ([]EventItem, error) {
	apiKind := NormalizeEventKind(kind)
	if apiKind == "" || name == "" {
		return nil, nil
	}
	selector := fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=%s", name, apiKind)
	var apiPath string
	if namespace != "" {
		apiPath = fmt.Sprintf("/api/v1/namespaces/%s/events?fieldSelector=%s", url.PathEscape(namespace), url.QueryEscape(selector))
	} else {
		apiPath = fmt.Sprintf("/api/v1/events?fieldSelector=%s", url.QueryEscape(selector))
	}
	var out []EventItem
	_, err := c.streamKubeList(ctx, apiPath, func(dec *json.Decoder, intern stringInterner) error {
		it, ok, derr := decodeEventItem(dec, intern)
		if derr != nil {
			if isFatalDecodeErr(ctx, derr) {
				return derr
			}
			return nil
		}
		if ok && EventMatchesResource(it, apiKind, namespace, name) {
			out = append(out, it)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}
