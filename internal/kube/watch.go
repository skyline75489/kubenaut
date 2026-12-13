package kube

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const MaxStreamingLogBytes = 384 * 1024 // ~384 KB rolling log buffer

// AppendRollingLog appends chunk to existing and trims oldest complete lines if total exceeds maxBytes.
func AppendRollingLog(existing, chunk string, maxBytes int) string {
	if chunk == "" {
		return existing
	}
	if maxBytes <= 0 {
		maxBytes = MaxStreamingLogBytes
	}
	combined := existing + chunk
	if len(combined) <= maxBytes {
		return combined
	}
	excess := len(combined) - maxBytes
	cutIdx := strings.IndexByte(combined[excess:], '\n')
	if cutIdx >= 0 {
		return "... (older log lines trimmed) ...\n" + combined[excess+cutIdx+1:]
	}
	return combined[excess:]
}

type watchEnvelope struct {
	Type   string          `json:"type"`
	Object json.RawMessage `json:"object"`
}

func extractObjectMeta(raw json.RawMessage) (ns, name, uid, rv string, statusCode int) {
	var m struct {
		Metadata struct {
			Namespace       string `json:"namespace"`
			Name            string `json:"name"`
			UID             string `json:"uid"`
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Code int `json:"code"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Metadata.Namespace, m.Metadata.Name, m.Metadata.UID, m.Metadata.ResourceVersion, m.Code
}

type WatchHub struct {
	client *Client

	onSnapshot       func(*ClusterSnapshot)
	onResourceChange func(kind, ns, name, rawJSON string)
	onHelmSecret     func()

	mu            sync.Mutex
	cur           ClusterSnapshot
	nsSet         map[string]struct{}
	dirty         bool
	activeWatches atomic.Int32
}

func NewWatchHub(
	client *Client,
	onSnapshot func(*ClusterSnapshot),
	onResourceChange func(kind, ns, name, rawJSON string),
	onHelmSecret func(),
) *WatchHub {
	return &WatchHub{
		client:           client,
		onSnapshot:       onSnapshot,
		onResourceChange: onResourceChange,
		onHelmSecret:     onHelmSecret,
		nsSet:            make(map[string]struct{}),
	}
}

func (w *WatchHub) SyncSnapshot(snap ClusterSnapshot) {
	w.mu.Lock()
	snap.ActiveWatches = int(w.activeWatches.Load())
	if snap.ResourceVersions == nil {
		snap.ResourceVersions = make(map[string]string)
	}
	w.cur = snap
	w.nsSet = make(map[string]struct{})
	for _, n := range snap.Namespaces {
		if n != "" && n != "All Namespaces" {
			w.nsSet[n] = struct{}{}
		}
	}
	cloned := w.cloneLocked(false)
	w.dirty = false
	w.mu.Unlock()

	if w.onSnapshot != nil {
		w.onSnapshot(&cloned)
	}
}

func (w *WatchHub) Run(ctx context.Context) {
	if w.client == nil {
		return
	}

	if w.onHelmSecret != nil {
		w.onHelmSecret()
	}

	initCtx, cancelInit := context.WithTimeout(ctx, 30*time.Second)
	snap := w.client.FetchSnapshotProgressive(initCtx, func(partial ClusterSnapshot) {
		if ctx.Err() == nil {
			w.SyncSnapshot(partial)
		}
	})
	cancelInit()
	if ctx.Err() != nil {
		return
	}
	w.SyncSnapshot(snap)

	var wg sync.WaitGroup

	// Coalesced publisher loop (~100ms debounce when dirty, 15s age string refresh)
	wg.Add(1)
	go func() {
		defer wg.Done()
		coalesceTicker := time.NewTicker(100 * time.Millisecond)
		ageTicker := time.NewTicker(15 * time.Second)
		defer coalesceTicker.Stop()
		defer ageTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-coalesceTicker.C:
				w.mu.Lock()
				active := int(w.activeWatches.Load())
				if !w.dirty && w.cur.ActiveWatches == active {
					w.mu.Unlock()
					continue
				}
				w.cur.ActiveWatches = active
				w.cur.FetchedAt = time.Now()
				out := w.cloneLocked(false)
				w.dirty = false
				w.mu.Unlock()
				if w.onSnapshot != nil {
					w.onSnapshot(&out)
				}
			case <-ageTicker.C:
				w.mu.Lock()
				w.cur.ActiveWatches = int(w.activeWatches.Load())
				out := w.cloneLocked(true)
				w.dirty = false
				w.mu.Unlock()
				if w.onSnapshot != nil {
					w.onSnapshot(&out)
				}
			}
		}
	}()

	streams := []struct {
		key      string
		listPath string
		relist   func(context.Context) (string, error)
		apply    func(evType string, raw json.RawMessage)
	}{
		{
			key:      "namespaces",
			listPath: "/api/v1/namespaces",
			relist: func(c context.Context) (string, error) {
				nss, rv, err := w.client.fetchNamespaces(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				for _, n := range nss {
					w.nsSet[n] = struct{}{}
				}
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyNamespaceEvent,
		},
		{
			key:      "nodes",
			listPath: "/api/v1/nodes",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchNodes(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Nodes = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyNodeEvent,
		},
		{
			key:      "pods",
			listPath: "/api/v1/pods",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchPods(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Pods = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyPodEvent,
		},
		{
			key:      "deployments",
			listPath: "/apis/apps/v1/deployments",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchDeployments(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Deployments = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyDeploymentEvent,
		},
		{
			key:      "statefulsets",
			listPath: "/apis/apps/v1/statefulsets",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchStatefulSets(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.StatefulSets = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyStatefulSetEvent,
		},
		{
			key:      "daemonsets",
			listPath: "/apis/apps/v1/daemonsets",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchDaemonSets(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.DaemonSets = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyDaemonSetEvent,
		},
		{
			key:      "jobs",
			listPath: "/apis/batch/v1/jobs",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchJobs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Jobs = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyJobEvent,
		},
		{
			key:      "cronjobs",
			listPath: "/apis/batch/v1/cronjobs",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchCronJobs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.CronJobs = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyCronJobEvent,
		},
		{
			key:      "services",
			listPath: "/api/v1/services",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchServices(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Services = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyServiceEvent,
		},
		{
			key:      "ingresses",
			listPath: "/apis/networking.k8s.io/v1/ingresses",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchIngresses(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Ingresses = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyIngressEvent,
		},
		{
			key:      "pvcs",
			listPath: "/api/v1/persistentvolumeclaims",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchPVCs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.PVCs = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyPVCEvent,
		},
		{
			key:      "configmaps",
			listPath: "/api/v1/configmaps",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchConfigMaps(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.ConfigMaps = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyConfigMapEvent,
		},
		{
			key:      "secrets",
			listPath: "/api/v1/secrets",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchSecrets(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Secrets = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applySecretEvent,
		},
		{
			key:      "crds",
			listPath: "/apis/apiextensions.k8s.io/v1/customresourcedefinitions",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchCRDs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.CRDs = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyCRDEvent,
		},
		{
			key:      "events",
			listPath: "/api/v1/events",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchEvents(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.cur.Events = items
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyKubeEvent,
		},
	}

	if snap.GatewayAPIInstalled && len(snap.GatewayAPIVersions) > 0 {
		if ver, ok := snap.GatewayAPIVersions["gatewayclasses"]; ok {
			v := ver
			apiVer := gatewayAPIVersion(v)
			streams = append(streams, struct {
				key      string
				listPath string
				relist   func(context.Context) (string, error)
				apply    func(evType string, raw json.RawMessage)
			}{
				key:      "gatewayclasses",
				listPath: gatewayListPath(v, "gatewayclasses"),
				relist: func(c context.Context) (string, error) {
					items, rv, err := w.client.fetchGatewayClasses(c, v)
					if err != nil {
						return "", err
					}
					w.mu.Lock()
					w.cur.GatewayClasses = items
					w.dirty = true
					w.mu.Unlock()
					return rv, nil
				},
				apply: func(evType string, raw json.RawMessage) {
					w.applyGatewayClassEvent(apiVer, evType, raw)
				},
			})
		}
		if ver, ok := snap.GatewayAPIVersions["gateways"]; ok {
			v := ver
			apiVer := gatewayAPIVersion(v)
			streams = append(streams, struct {
				key      string
				listPath string
				relist   func(context.Context) (string, error)
				apply    func(evType string, raw json.RawMessage)
			}{
				key:      "gateways",
				listPath: gatewayListPath(v, "gateways"),
				relist: func(c context.Context) (string, error) {
					items, rv, err := w.client.fetchGateways(c, v)
					if err != nil {
						return "", err
					}
					w.mu.Lock()
					w.cur.Gateways = items
					w.dirty = true
					w.mu.Unlock()
					return rv, nil
				},
				apply: func(evType string, raw json.RawMessage) {
					w.applyGatewayEvent(apiVer, evType, raw)
				},
			})
		}
		for _, spec := range gatewayRouteSpecs {
			if ver, ok := snap.GatewayAPIVersions[spec.plural]; ok {
				sp := spec
				v := ver
				apiVer := gatewayAPIVersion(v)
				streams = append(streams, struct {
					key      string
					listPath string
					relist   func(context.Context) (string, error)
					apply    func(evType string, raw json.RawMessage)
				}{
					key:      "gw:" + sp.plural,
					listPath: gatewayListPath(v, sp.plural),
					relist: func(c context.Context) (string, error) {
						items, rv, err := w.client.fetchGatewayRoutes(c, v, sp.plural, sp.kind)
						if err != nil {
							return "", err
						}
						w.mu.Lock()
						kept := make([]GatewayRouteItem, 0, len(w.cur.GatewayRoutes)+len(items))
						for _, existing := range w.cur.GatewayRoutes {
							if existing.Kind != sp.kind {
								kept = append(kept, existing)
							}
						}
						kept = append(kept, items...)
						w.cur.GatewayRoutes = kept
						w.dirty = true
						w.mu.Unlock()
						return rv, nil
					},
					apply: func(evType string, raw json.RawMessage) {
						w.applyGatewayRouteEvent(sp.kind, apiVer, evType, raw)
					},
				})
			}
		}
	}

	for _, st := range streams {
		s := st
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.runResourceWatch(ctx, s.key, s.listPath, s.relist, s.apply)
		}()
	}

	wg.Wait()
}

func isPermanentWatchError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "HTTP 401:") ||
		strings.HasPrefix(msg, "HTTP 403:") ||
		strings.HasPrefix(msg, "HTTP 404:") ||
		strings.HasPrefix(msg, "HTTP 405:")
}

func (w *WatchHub) runResourceWatch(
	ctx context.Context,
	resKey, listPath string,
	relist func(context.Context) (string, error),
	apply func(evType string, raw json.RawMessage),
) {
	w.mu.Lock()
	rv := w.cur.ResourceVersions[resKey]
	w.mu.Unlock()

	backoff := 600 * time.Millisecond

	for {
		if ctx.Err() != nil {
			return
		}

		if rv == "" {
			lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			newRV, err := relist(lctx)
			cancel()
			if err != nil {
				if isPermanentWatchError(err) {
					return
				}
				if !sleepContext(ctx, backoff) {
					return
				}
				backoff = min(backoff*2, 10*time.Second)
				continue
			}
			rv = newRV
		}

		q := url.Values{}
		q.Set("watch", "true")
		q.Set("allowWatchBookmarks", "true")
		q.Set("timeoutSeconds", "300")
		if rv != "" {
			q.Set("resourceVersion", rv)
		}
		watchPath := listPath + "?" + q.Encode()

		body, err := w.client.openStream(ctx, watchPath, "application/json")
		if err != nil {
			if ctx.Err() != nil || isPermanentWatchError(err) {
				return
			}
			if strings.HasPrefix(err.Error(), "HTTP 410:") {
				rv = ""
			}
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 10*time.Second)
			continue
		}

		backoff = 600 * time.Millisecond
		w.activeWatches.Add(1)

		streamDone := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = body.Close()
			case <-streamDone:
			}
		}()

		dec := json.NewDecoder(body)
		expired := false
		for {
			var env watchEnvelope
			if derr := dec.Decode(&env); derr != nil {
				if !errors.Is(derr, io.EOF) && ctx.Err() == nil {
					rv = ""
				}
				break
			}
			evType := strings.ToUpper(env.Type)
			if evType == "ERROR" {
				_, _, _, _, code := extractObjectMeta(env.Object)
				if code == 403 || code == 401 {
					close(streamDone)
					_ = body.Close()
					w.activeWatches.Add(-1)
					return
				}
				expired = true
				break
			}
			_, _, _, objRV, _ := extractObjectMeta(env.Object)
			if objRV != "" {
				rv = objRV
			}
			if evType == "BOOKMARK" || len(env.Object) == 0 {
				continue
			}
			apply(evType, env.Object)
		}

		close(streamDone)
		_ = body.Close()
		w.activeWatches.Add(-1)

		if expired {
			rv = ""
		}
		if !sleepContext(ctx, 250*time.Millisecond) {
			return
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (w *WatchHub) notifyModified(kind, ns, name, rawJSON string) {
	if w.onResourceChange != nil {
		w.onResourceChange(kind, ns, name, rawJSON)
	}
}

func (w *WatchHub) applyNamespaceEvent(evType string, raw json.RawMessage) {
	name, ok := parseNamespaceName(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if evType == "DELETED" {
		delete(w.nsSet, name)
	} else {
		w.nsSet[name] = struct{}{}
	}
	w.dirty = true
}

func (w *WatchHub) applyNodeEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Nodes = removeSliceBy(w.cur.Nodes, func(x NodeItem) bool { return x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseNodeItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.cur.Nodes = upsertSliceBy(w.cur.Nodes, it, func(x NodeItem) bool { return x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Node", "", it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyPodEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Pods = removeSliceBy(w.cur.Pods, func(x PodItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parsePodItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Pods = upsertSliceBy(w.cur.Pods, it, func(x PodItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Pod", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyDeploymentEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Deployments = removeSliceBy(w.cur.Deployments, func(x DeploymentItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseDeploymentItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Deployments = upsertSliceBy(w.cur.Deployments, it, func(x DeploymentItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Deployment", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyStatefulSetEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.StatefulSets = removeSliceBy(w.cur.StatefulSets, func(x StatefulSetItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseStatefulSetItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.StatefulSets = upsertSliceBy(w.cur.StatefulSets, it, func(x StatefulSetItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("StatefulSet", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyDaemonSetEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.DaemonSets = removeSliceBy(w.cur.DaemonSets, func(x DaemonSetItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseDaemonSetItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.DaemonSets = upsertSliceBy(w.cur.DaemonSets, it, func(x DaemonSetItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("DaemonSet", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyJobEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Jobs = removeSliceBy(w.cur.Jobs, func(x JobItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseJobItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Jobs = upsertSliceBy(w.cur.Jobs, it, func(x JobItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Job", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyCronJobEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.CronJobs = removeSliceBy(w.cur.CronJobs, func(x CronJobItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseCronJobItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.CronJobs = upsertSliceBy(w.cur.CronJobs, it, func(x CronJobItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("CronJob", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyServiceEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Services = removeSliceBy(w.cur.Services, func(x ServiceItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseServiceItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Services = upsertSliceBy(w.cur.Services, it, func(x ServiceItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Service", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyIngressEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Ingresses = removeSliceBy(w.cur.Ingresses, func(x IngressItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseIngressItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Ingresses = upsertSliceBy(w.cur.Ingresses, it, func(x IngressItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Ingress", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyGatewayClassEvent(defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.GatewayClasses = removeSliceBy(w.cur.GatewayClasses, func(x GatewayClassItem) bool { return x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayClassItem(raw, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	w.cur.GatewayClasses = upsertSliceBy(w.cur.GatewayClasses, it, func(x GatewayClassItem) bool { return x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("GatewayClass", "", it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyGatewayEvent(defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.Gateways = removeSliceBy(w.cur.Gateways, func(x GatewayItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayItem(raw, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Gateways = upsertSliceBy(w.cur.Gateways, it, func(x GatewayItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Gateway", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyGatewayRouteEvent(defaultKind, defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		key := defaultKind + "/" + ns + "/" + name
		w.mu.Lock()
		w.cur.GatewayRoutes = removeSliceBy(w.cur.GatewayRoutes, func(x GatewayRouteItem) bool { return x.Key == key })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayRouteItem(raw, defaultKind, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.GatewayRoutes = upsertSliceBy(w.cur.GatewayRoutes, it, func(x GatewayRouteItem) bool { return x.Key == it.Key })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified(it.Kind, it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyPVCEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.PVCs = removeSliceBy(w.cur.PVCs, func(x PVCItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parsePVCItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.PVCs = upsertSliceBy(w.cur.PVCs, it, func(x PVCItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("PVC", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyConfigMapEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.ConfigMaps = removeSliceBy(w.cur.ConfigMaps, func(x ConfigMapItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseConfigMapItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.ConfigMaps = upsertSliceBy(w.cur.ConfigMaps, it, func(x ConfigMapItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("ConfigMap", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applySecretEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		if strings.HasPrefix(name, "sh.helm.release.v1.") && w.onHelmSecret != nil {
			w.onHelmSecret()
		}
		w.mu.Lock()
		w.cur.Secrets = removeSliceBy(w.cur.Secrets, func(x SecretItem) bool { return x.Namespace == ns && x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseSecretItem(raw)
	if !ok {
		return
	}
	if (it.Type == "helm.sh/release.v1" || strings.HasPrefix(it.Name, "sh.helm.release.v1.")) && w.onHelmSecret != nil {
		w.onHelmSecret()
	}
	w.mu.Lock()
	if it.Namespace != "" {
		w.nsSet[it.Namespace] = struct{}{}
	}
	w.cur.Secrets = upsertSliceBy(w.cur.Secrets, it, func(x SecretItem) bool { return x.Namespace == it.Namespace && x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Secret", it.Namespace, it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyCRDEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		w.cur.CRDs = removeSliceBy(w.cur.CRDs, func(x CRDItem) bool { return x.Name == name })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseCRDItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.cur.CRDs = upsertSliceBy(w.cur.CRDs, it, func(x CRDItem) bool { return x.Name == it.Name })
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("CRD", "", it.Name, it.RawJSON)
	}
}

func (w *WatchHub) applyKubeEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, uid, _, _ := extractObjectMeta(raw)
		key := uid
		if key == "" {
			key = ns + "/" + name
		}
		w.mu.Lock()
		w.cur.Events = removeSliceBy(w.cur.Events, func(x EventItem) bool { return x.Key == key })
		w.dirty = true
		w.mu.Unlock()
		return
	}
	it, ok := parseEventItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.cur.Events = upsertSliceBy(w.cur.Events, it, func(x EventItem) bool { return x.Key == it.Key })
	sort.Slice(w.cur.Events, func(i, j int) bool {
		return w.cur.Events[i].Timestamp.After(w.cur.Events[j].Timestamp)
	})
	if len(w.cur.Events) > 250 {
		w.cur.Events = w.cur.Events[:250]
	}
	w.dirty = true
	w.mu.Unlock()
}

func upsertSliceBy[T any](items []T, val T, match func(T) bool) []T {
	for i := range items {
		if match(items[i]) {
			items[i] = val
			return items
		}
	}
	return append(items, val)
}

func removeSliceBy[T any](items []T, match func(T) bool) []T {
	for i := range items {
		if match(items[i]) {
			return append(items[:i], items[i+1:]...)
		}
	}
	return items
}

func (w *WatchHub) cloneLocked(recomputeAges bool) ClusterSnapshot {
	clone := w.cur

	clone.Nodes = append([]NodeItem(nil), w.cur.Nodes...)
	clone.Pods = append([]PodItem(nil), w.cur.Pods...)
	clone.Deployments = append([]DeploymentItem(nil), w.cur.Deployments...)
	clone.StatefulSets = append([]StatefulSetItem(nil), w.cur.StatefulSets...)
	clone.DaemonSets = append([]DaemonSetItem(nil), w.cur.DaemonSets...)
	clone.Jobs = append([]JobItem(nil), w.cur.Jobs...)
	clone.CronJobs = append([]CronJobItem(nil), w.cur.CronJobs...)
	clone.Services = append([]ServiceItem(nil), w.cur.Services...)
	clone.Ingresses = append([]IngressItem(nil), w.cur.Ingresses...)
	clone.Gateways = append([]GatewayItem(nil), w.cur.Gateways...)
	clone.GatewayRoutes = append([]GatewayRouteItem(nil), w.cur.GatewayRoutes...)
	clone.GatewayClasses = append([]GatewayClassItem(nil), w.cur.GatewayClasses...)
	if w.cur.GatewayAPIVersions != nil {
		clone.GatewayAPIVersions = make(map[string]string, len(w.cur.GatewayAPIVersions))
		for k, v := range w.cur.GatewayAPIVersions {
			clone.GatewayAPIVersions[k] = v
		}
	}
	clone.PVCs = append([]PVCItem(nil), w.cur.PVCs...)
	clone.ConfigMaps = append([]ConfigMapItem(nil), w.cur.ConfigMaps...)
	clone.Secrets = append([]SecretItem(nil), w.cur.Secrets...)
	clone.CRDs = append([]CRDItem(nil), w.cur.CRDs...)
	clone.Events = append([]EventItem(nil), w.cur.Events...)

	if recomputeAges {
		for i := range clone.Nodes {
			clone.Nodes[i].Age = FormatAge(clone.Nodes[i].CreatedAt)
		}
		for i := range clone.Pods {
			clone.Pods[i].Age = FormatAge(clone.Pods[i].CreatedAt)
		}
		for i := range clone.Deployments {
			clone.Deployments[i].Age = FormatAge(clone.Deployments[i].CreatedAt)
		}
		for i := range clone.StatefulSets {
			clone.StatefulSets[i].Age = FormatAge(clone.StatefulSets[i].CreatedAt)
		}
		for i := range clone.DaemonSets {
			clone.DaemonSets[i].Age = FormatAge(clone.DaemonSets[i].CreatedAt)
		}
		for i := range clone.Jobs {
			clone.Jobs[i].Age = FormatAge(clone.Jobs[i].CreatedAt)
		}
		for i := range clone.CronJobs {
			clone.CronJobs[i].Age = FormatAge(clone.CronJobs[i].CreatedAt)
		}
		for i := range clone.Services {
			clone.Services[i].Age = FormatAge(clone.Services[i].CreatedAt)
		}
		for i := range clone.Ingresses {
			clone.Ingresses[i].Age = FormatAge(clone.Ingresses[i].CreatedAt)
		}
		for i := range clone.Gateways {
			clone.Gateways[i].Age = FormatAge(clone.Gateways[i].CreatedAt)
		}
		for i := range clone.GatewayRoutes {
			clone.GatewayRoutes[i].Age = FormatAge(clone.GatewayRoutes[i].CreatedAt)
		}
		for i := range clone.GatewayClasses {
			clone.GatewayClasses[i].Age = FormatAge(clone.GatewayClasses[i].CreatedAt)
		}
		for i := range clone.PVCs {
			clone.PVCs[i].Age = FormatAge(clone.PVCs[i].CreatedAt)
		}
		for i := range clone.ConfigMaps {
			clone.ConfigMaps[i].Age = FormatAge(clone.ConfigMaps[i].CreatedAt)
		}
		for i := range clone.Secrets {
			clone.Secrets[i].Age = FormatAge(clone.Secrets[i].CreatedAt)
		}
		for i := range clone.CRDs {
			clone.CRDs[i].Age = FormatAge(clone.CRDs[i].CreatedAt)
		}
		for i := range clone.Events {
			clone.Events[i].Age = FormatAge(clone.Events[i].Timestamp)
		}
	}

	nss := make([]string, 0, len(w.nsSet)+1)
	for k := range w.nsSet {
		nss = append(nss, k)
	}
	sort.Strings(nss)
	clone.Namespaces = append([]string{"All Namespaces"}, nss...)
	return clone
}
