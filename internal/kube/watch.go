package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	if err := json.Unmarshal(raw, &m); err != nil {
		// Malformed watch object metadata is skipped by callers (zero metadata
		// never matches a resource key or DELETE target). Stream-level decode
		// failures are recorded by runResourceWatch.
		return "", "", "", "", 0
	}
	return m.Metadata.Namespace, m.Metadata.Name, m.Metadata.UID, m.Metadata.ResourceVersion, m.Code
}

// watchList maintains a copy-on-write slice with an O(1) key->index map and a
// monotonic generation counter. Unchanged slices are shared read-only across
// published ClusterSnapshots with zero copying, while mutations clone at most
// once per coalesce window.
type watchList[T any] struct {
	items  []T
	idx    map[string]int
	shared bool
	gen    uint64
	keyFn  func(T) string
}

func newWatchList[T any](keyFn func(T) string) watchList[T] {
	return watchList[T]{keyFn: keyFn}
}

func (l *watchList[T]) ensureWritable() {
	if l.shared {
		cp := make([]T, len(l.items))
		copy(cp, l.items)
		l.items = cp
		l.shared = false
	}
}

func (l *watchList[T]) rebuildIndex() {
	l.idx = make(map[string]int, len(l.items))
	for i := range l.items {
		l.idx[l.keyFn(l.items[i])] = i
	}
}

func (l *watchList[T]) reset(items []T) {
	l.items = items
	l.shared = true
	l.gen++
	l.rebuildIndex()
}

func (l *watchList[T]) upsert(val T) {
	l.ensureWritable()
	if l.idx == nil {
		l.rebuildIndex()
	}
	k := l.keyFn(val)
	if i, ok := l.idx[k]; ok {
		l.items[i] = val
	} else {
		l.idx[k] = len(l.items)
		l.items = append(l.items, val)
	}
	l.gen++
}

func (l *watchList[T]) remove(key string) bool {
	if l.idx == nil {
		l.rebuildIndex()
	}
	i, ok := l.idx[key]
	if !ok {
		return false
	}
	l.ensureWritable()
	last := len(l.items) - 1
	if i != last {
		moved := l.items[last]
		l.items[i] = moved
		l.idx[l.keyFn(moved)] = i
	}
	var zero T
	l.items[last] = zero
	l.items = l.items[:last]
	delete(l.idx, key)
	l.gen++
	return true
}

func (l *watchList[T]) publish() ([]T, uint64) {
	l.shared = true
	return l.items, l.gen
}

// refreshAges updates Age strings (copy-on-write) only when at least one item's
// formatted Age actually changed. Returns true when the slice was modified.
func (l *watchList[T]) refreshAges(curAge func(T) string, createdAt func(T) time.Time, setAge func(*T, string)) bool {
	changed := false
	for i := range l.items {
		next := FormatAge(createdAt(l.items[i]))
		if next != curAge(l.items[i]) {
			if !changed {
				l.ensureWritable()
				changed = true
			}
			setAge(&l.items[i], next)
		}
	}
	if changed {
		l.gen++
	}
	return changed
}

type inspectedTarget struct {
	kind string
	ns   string
	name string
}

type WatchHub struct {
	client *Client

	onSnapshot       func(*ClusterSnapshot)
	onResourceChange func(kind, ns, name, rawJSON string)
	onHelmSecret     func()
	inspected        atomic.Pointer[inspectedTarget] // nil = notify all; non-nil = notify only matching target

	mu             sync.Mutex
	cur            ClusterSnapshot
	nodes          watchList[NodeItem]
	pods           watchList[PodItem]
	deployments    watchList[DeploymentItem]
	replicaSets    watchList[ReplicaSetItem]
	statefulSets   watchList[StatefulSetItem]
	daemonSets     watchList[DaemonSetItem]
	jobs           watchList[JobItem]
	cronJobs       watchList[CronJobItem]
	hpas           watchList[HPAItem]
	pdbs           watchList[PDBItem]
	services       watchList[ServiceItem]
	ingresses      watchList[IngressItem]
	gateways       watchList[GatewayItem]
	gatewayRoutes  watchList[GatewayRouteItem]
	gatewayClasses watchList[GatewayClassItem]
	pvcs           watchList[PVCItem]
	pvs            watchList[PVItem]
	storageClasses watchList[StorageClassItem]
	configMaps     watchList[ConfigMapItem]
	secrets        watchList[SecretItem]
	crds           watchList[CRDItem]
	events         watchList[EventItem]
	eventsNeedSort bool
	nsSet          map[string]struct{}
	nsDirty        bool
	nsGen          uint64
	cachedNS       []string
	dirty          bool
	watchErrs      map[string]string
	activeWatches  atomic.Int32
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
		nodes:            newWatchList(func(x NodeItem) string { return x.Name }),
		pods:             newWatchList(func(x PodItem) string { return x.Namespace + "/" + x.Name }),
		deployments:      newWatchList(func(x DeploymentItem) string { return x.Namespace + "/" + x.Name }),
		replicaSets:      newWatchList(func(x ReplicaSetItem) string { return x.Namespace + "/" + x.Name }),
		statefulSets:     newWatchList(func(x StatefulSetItem) string { return x.Namespace + "/" + x.Name }),
		daemonSets:       newWatchList(func(x DaemonSetItem) string { return x.Namespace + "/" + x.Name }),
		jobs:             newWatchList(func(x JobItem) string { return x.Namespace + "/" + x.Name }),
		cronJobs:         newWatchList(func(x CronJobItem) string { return x.Namespace + "/" + x.Name }),
		hpas:             newWatchList(func(x HPAItem) string { return x.Namespace + "/" + x.Name }),
		pdbs:             newWatchList(func(x PDBItem) string { return x.Namespace + "/" + x.Name }),
		services:         newWatchList(func(x ServiceItem) string { return x.Namespace + "/" + x.Name }),
		ingresses:        newWatchList(func(x IngressItem) string { return x.Namespace + "/" + x.Name }),
		gateways:         newWatchList(func(x GatewayItem) string { return x.Namespace + "/" + x.Name }),
		gatewayRoutes:    newWatchList(func(x GatewayRouteItem) string { return x.Key }),
		gatewayClasses:   newWatchList(func(x GatewayClassItem) string { return x.Name }),
		pvcs:             newWatchList(func(x PVCItem) string { return x.Namespace + "/" + x.Name }),
		pvs:              newWatchList(func(x PVItem) string { return x.Name }),
		storageClasses:   newWatchList(func(x StorageClassItem) string { return x.Name }),
		configMaps:       newWatchList(func(x ConfigMapItem) string { return x.Namespace + "/" + x.Name }),
		secrets:          newWatchList(func(x SecretItem) string { return x.Namespace + "/" + x.Name }),
		crds:             newWatchList(func(x CRDItem) string { return x.Name }),
		events:           newWatchList(func(x EventItem) string { return x.Key }),
		nsSet:            make(map[string]struct{}),
		nsDirty:          true,
		watchErrs:        make(map[string]string),
	}
}

func copyResourceErrors(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func joinResourceErrors(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	errs := make([]error, 0, len(keys))
	for _, k := range keys {
		errs = append(errs, fmt.Errorf("%s: %s", k, m[k]))
	}
	return errors.Join(errs...).Error()
}

func (w *WatchHub) setWatchError(key string, err error) {
	if err == nil {
		w.clearWatchError(key)
		return
	}
	msg := err.Error()
	w.mu.Lock()
	if w.watchErrs == nil {
		w.watchErrs = make(map[string]string)
	}
	if w.watchErrs[key] != msg {
		w.watchErrs[key] = msg
		w.dirty = true
	}
	w.mu.Unlock()
}

func (w *WatchHub) clearWatchError(key string) {
	w.mu.Lock()
	changed := false
	if _, ok := w.watchErrs[key]; ok {
		delete(w.watchErrs, key)
		changed = true
	}
	if _, ok := w.cur.ResourceErrors[key]; ok {
		delete(w.cur.ResourceErrors, key)
		changed = true
	}
	if changed {
		w.dirty = true
	}
	w.mu.Unlock()
}

func (w *WatchHub) mergedResourceErrorsLocked() map[string]string {
	total := len(w.cur.ResourceErrors) + len(w.watchErrs)
	if total == 0 {
		return nil
	}
	out := make(map[string]string, total)
	for k, v := range w.cur.ResourceErrors {
		out[k] = v
	}
	for k, v := range w.watchErrs {
		out[k] = v
	}
	return out
}

func (w *WatchHub) addNamespaceLocked(ns string) {
	if ns == "" || ns == "All Namespaces" {
		return
	}
	if _, ok := w.nsSet[ns]; !ok {
		w.nsSet[ns] = struct{}{}
		w.nsDirty = true
	}
}

// SetInspectedTarget restricts onResourceChange notifications (and RawJSON string
// conversions) to the single resource currently open in the Inspector. Passing
// kind == "" disables notifications while the Inspector is closed.
func (w *WatchHub) SetInspectedTarget(kind, ns, name string) {
	w.inspected.Store(&inspectedTarget{kind: kind, ns: ns, name: name})
}

func (w *WatchHub) SyncSnapshot(snap ClusterSnapshot) {
	w.mu.Lock()
	snap.ActiveWatches = int(w.activeWatches.Load())
	if snap.ResourceVersions == nil {
		snap.ResourceVersions = make(map[string]string)
	}
	w.nodes.reset(snap.Nodes)
	w.pods.reset(snap.Pods)
	w.deployments.reset(snap.Deployments)
	w.replicaSets.reset(snap.ReplicaSets)
	w.statefulSets.reset(snap.StatefulSets)
	w.daemonSets.reset(snap.DaemonSets)
	w.jobs.reset(snap.Jobs)
	w.cronJobs.reset(snap.CronJobs)
	w.hpas.reset(snap.HPAs)
	w.pdbs.reset(snap.PDBs)
	w.services.reset(snap.Services)
	w.ingresses.reset(snap.Ingresses)
	w.gateways.reset(snap.Gateways)
	w.gatewayRoutes.reset(snap.GatewayRoutes)
	w.gatewayClasses.reset(snap.GatewayClasses)
	w.pvcs.reset(snap.PVCs)
	w.pvs.reset(snap.PVs)
	w.storageClasses.reset(snap.StorageClasses)
	w.configMaps.reset(snap.ConfigMaps)
	w.secrets.reset(snap.Secrets)
	w.crds.reset(snap.CRDs)
	w.events.reset(snap.Events)
	// Keep only scalar/map metadata in w.cur so initial resource slices are never
	// pinned after Watch mutations copy-on-write replace individual watchLists.
	w.cur = ClusterSnapshot{
		GatewayAPIInstalled: snap.GatewayAPIInstalled,
		GatewayAPIVersions:  snap.GatewayAPIVersions,
		ServerVersion:       snap.ServerVersion,
		ResourceVersions:    snap.ResourceVersions,
		ActiveWatches:       snap.ActiveWatches,
		SyncDone:            snap.SyncDone,
		SyncTotal:           snap.SyncTotal,
		Syncing:             snap.Syncing,
		FetchedAt:           snap.FetchedAt,
		Err:                 snap.Err,
		PartialErr:          snap.PartialErr,
		ResourceErrors:      copyResourceErrors(snap.ResourceErrors),
	}
	w.eventsNeedSort = false
	w.nsSet = make(map[string]struct{}, len(snap.Namespaces))
	for _, n := range snap.Namespaces {
		if n != "" && n != "All Namespaces" {
			w.nsSet[n] = struct{}{}
		}
	}
	w.nsDirty = true
	cloned, _ := w.cloneLocked(false)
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
		defer recoverGoroutine("watch-hub-publisher")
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
				out, _ := w.cloneLocked(false)
				w.dirty = false
				w.mu.Unlock()
				if w.onSnapshot != nil {
					w.onSnapshot(&out)
				}
			case <-ageTicker.C:
				w.mu.Lock()
				active := int(w.activeWatches.Load())
				activeChanged := w.cur.ActiveWatches != active
				w.cur.ActiveWatches = active
				out, changed := w.cloneLocked(true)
				if !changed && !w.dirty && !activeChanged {
					w.mu.Unlock()
					continue
				}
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
					w.addNamespaceLocked(n)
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
				w.nodes.reset(items)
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
				w.pods.reset(items)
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
				w.deployments.reset(items)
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
				w.statefulSets.reset(items)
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
				w.daemonSets.reset(items)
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
				w.jobs.reset(items)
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
				w.cronJobs.reset(items)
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
				w.services.reset(items)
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
				w.ingresses.reset(items)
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
				w.pvcs.reset(items)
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
				w.configMaps.reset(items)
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
				w.secrets.reset(items)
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
				w.crds.reset(items)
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
				w.events.reset(items)
				w.eventsNeedSort = false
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
					w.gatewayClasses.reset(items)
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
					w.gateways.reset(items)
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
						kept := make([]GatewayRouteItem, 0, len(w.gatewayRoutes.items)+len(items))
						for _, existing := range w.gatewayRoutes.items {
							if existing.Kind != sp.kind {
								kept = append(kept, existing)
							}
						}
						kept = append(kept, items...)
						w.gatewayRoutes.reset(kept)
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

	streams = append(streams, []struct {
		key      string
		listPath string
		relist   func(context.Context) (string, error)
		apply    func(evType string, raw json.RawMessage)
	}{
		{
			key:      "replicasets",
			listPath: "/apis/apps/v1/replicasets",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchReplicaSets(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.replicaSets.reset(items)
				for _, it := range items {
					w.addNamespaceLocked(it.Namespace)
				}
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyReplicaSetEvent,
		},
		{
			key:      "hpas",
			listPath: "/apis/autoscaling/v2/horizontalpodautoscalers",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchHPAs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.hpas.reset(items)
				for _, it := range items {
					w.addNamespaceLocked(it.Namespace)
				}
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyHPAEvent,
		},
		{
			key:      "pdbs",
			listPath: "/apis/policy/v1/poddisruptionbudgets",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchPDBs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.pdbs.reset(items)
				for _, it := range items {
					w.addNamespaceLocked(it.Namespace)
				}
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyPDBEvent,
		},
		{
			key:      "pvs",
			listPath: "/api/v1/persistentvolumes",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchPVs(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.pvs.reset(items)
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyPVEvent,
		},
		{
			key:      "storageclasses",
			listPath: "/apis/storage.k8s.io/v1/storageclasses",
			relist: func(c context.Context) (string, error) {
				items, rv, err := w.client.fetchStorageClasses(c)
				if err != nil {
					return "", err
				}
				w.mu.Lock()
				w.storageClasses.reset(items)
				w.dirty = true
				w.mu.Unlock()
				return rv, nil
			},
			apply: w.applyStorageClassEvent,
		},
	}...)

	for _, st := range streams {
		s := st
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer recoverGoroutine("watch-stream-" + s.key)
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
				if ctx.Err() != nil {
					return
				}
				w.setWatchError(resKey, fmt.Errorf("list %s: %w", resKey, err))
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
			w.clearWatchError(resKey)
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
			if ctx.Err() != nil {
				return
			}
			if strings.HasPrefix(err.Error(), "HTTP 410:") {
				// Expected watch expiry: re-list without flagging stale data.
				rv = ""
			} else {
				w.setWatchError(resKey, fmt.Errorf("watch %s: %w", resKey, err))
			}
			if isPermanentWatchError(err) {
				return
			}
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 10*time.Second)
			continue
		}

		backoff = 600 * time.Millisecond
		w.clearWatchError(resKey)
		w.activeWatches.Add(1)

		streamDone := make(chan struct{})
		go func() {
			defer recoverGoroutine("watch-stream-close-" + resKey)
			select {
			case <-ctx.Done():
				// Best-effort close to unblock the watch decoder on cancellation.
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
					// Record the malformed stream error once per failure; the next
					// successful reconnect or event clears it.
					w.setWatchError(resKey, fmt.Errorf("decode %s watch event: %w", resKey, derr))
				}
				break
			}
			evType := strings.ToUpper(env.Type)
			if evType == "ERROR" {
				_, _, _, _, code := extractObjectMeta(env.Object)
				if code == 403 || code == 401 {
					w.setWatchError(resKey, fmt.Errorf("watch %s: HTTP %d", resKey, code))
					close(streamDone)
					// Best-effort close before tearing down the unauthorized stream.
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
			if !json.Valid(env.Object) {
				// Skip malformed event payloads instead of dropping the stream; the
				// warning is deduplicated until the next healthy event/reconnect.
				w.setWatchError(resKey, fmt.Errorf("skip malformed %s watch event", resKey))
				continue
			}
			w.clearWatchError(resKey)
			apply(evType, env.Object)
		}

		close(streamDone)
		// Best-effort close of the completed watch response body.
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

func (w *WatchHub) notifyModified(kind, ns, name string, raw json.RawMessage, apiVersion string) {
	if w.onResourceChange == nil {
		return
	}
	if tgt := w.inspected.Load(); tgt != nil {
		if tgt.kind == "" || tgt.kind != kind || tgt.ns != ns || tgt.name != name {
			return
		}
	}
	var rawStr string
	if apiVersion != "" {
		rawStr = ensureGVKJSON(raw, apiVersion, kind)
	} else {
		rawStr = string(raw)
	}
	w.onResourceChange(kind, ns, name, rawStr)
}

func (w *WatchHub) applyNamespaceEvent(evType string, raw json.RawMessage) {
	name, ok := parseNamespaceName(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if evType == "DELETED" {
		if _, exists := w.nsSet[name]; exists {
			delete(w.nsSet, name)
			w.nsDirty = true
			w.dirty = true
		}
	} else {
		if _, exists := w.nsSet[name]; !exists {
			w.nsSet[name] = struct{}{}
			w.nsDirty = true
			w.dirty = true
		}
	}
}

func (w *WatchHub) applyNodeEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.nodes.remove(name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseNodeItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.nodes.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Node", "", it.Name, raw, "")
	}
}

func (w *WatchHub) applyPodEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.pods.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parsePodItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.pods.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Pod", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyDeploymentEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.deployments.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseDeploymentItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.deployments.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Deployment", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyStatefulSetEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.statefulSets.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseStatefulSetItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.statefulSets.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("StatefulSet", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyDaemonSetEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.daemonSets.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseDaemonSetItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.daemonSets.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("DaemonSet", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyJobEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.jobs.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseJobItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.jobs.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Job", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyCronJobEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.cronJobs.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseCronJobItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.cronJobs.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("CronJob", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyServiceEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.services.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseServiceItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.services.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Service", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyIngressEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.ingresses.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseIngressItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.ingresses.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Ingress", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyGatewayClassEvent(defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.gatewayClasses.remove(name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayClassItem(raw, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	w.gatewayClasses.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("GatewayClass", "", it.Name, raw, it.APIVersion)
	}
}

func (w *WatchHub) applyGatewayEvent(defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.gateways.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayItem(raw, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.gateways.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Gateway", it.Namespace, it.Name, raw, it.APIVersion)
	}
}

func (w *WatchHub) applyGatewayRouteEvent(defaultKind, defaultAPIVersion, evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		key := defaultKind + "/" + ns + "/" + name
		w.mu.Lock()
		if w.gatewayRoutes.remove(key) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseGatewayRouteItem(raw, defaultKind, defaultAPIVersion)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.gatewayRoutes.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified(it.Kind, it.Namespace, it.Name, raw, it.APIVersion)
	}
}

func (w *WatchHub) applyPVCEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.pvcs.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parsePVCItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.pvcs.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("PVC", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyConfigMapEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.configMaps.remove(ns + "/" + name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseConfigMapItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.addNamespaceLocked(it.Namespace)
	w.configMaps.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("ConfigMap", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applySecretEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		ns, name, _, _, _ := extractObjectMeta(raw)
		if strings.HasPrefix(name, "sh.helm.release.v1.") && w.onHelmSecret != nil {
			w.onHelmSecret()
		}
		w.mu.Lock()
		if w.secrets.remove(ns + "/" + name) {
			w.dirty = true
		}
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
	w.addNamespaceLocked(it.Namespace)
	w.secrets.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("Secret", it.Namespace, it.Name, raw, "")
	}
}

func (w *WatchHub) applyCRDEvent(evType string, raw json.RawMessage) {
	if evType == "DELETED" {
		_, name, _, _, _ := extractObjectMeta(raw)
		w.mu.Lock()
		if w.crds.remove(name) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseCRDItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.crds.upsert(it)
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("CRD", "", it.Name, raw, "")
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
		if w.events.remove(key) {
			w.dirty = true
		}
		w.mu.Unlock()
		return
	}
	it, ok := parseEventItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	w.events.upsert(it)
	w.eventsNeedSort = true
	w.dirty = true
	w.mu.Unlock()
}

func (w *WatchHub) applyReplicaSetEvent(evType string, raw json.RawMessage) {
	item, ok := parseReplicaSetItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if evType == "DELETED" {
		w.replicaSets.remove(item.Namespace + "/" + item.Name)
	} else {
		w.replicaSets.upsert(item)
		w.addNamespaceLocked(item.Namespace)
	}
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("ReplicaSet", item.Namespace, item.Name, raw, "")
	}
}

func (w *WatchHub) applyHPAEvent(evType string, raw json.RawMessage) {
	item, ok := parseHPAItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if evType == "DELETED" {
		w.hpas.remove(item.Namespace + "/" + item.Name)
	} else {
		w.hpas.upsert(item)
		w.addNamespaceLocked(item.Namespace)
	}
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("HorizontalPodAutoscaler", item.Namespace, item.Name, raw, "autoscaling/v2")
	}
}

func (w *WatchHub) applyPDBEvent(evType string, raw json.RawMessage) {
	item, ok := parsePDBItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if evType == "DELETED" {
		w.pdbs.remove(item.Namespace + "/" + item.Name)
	} else {
		w.pdbs.upsert(item)
		w.addNamespaceLocked(item.Namespace)
	}
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("PodDisruptionBudget", item.Namespace, item.Name, raw, "policy/v1")
	}
}

func (w *WatchHub) applyPVEvent(evType string, raw json.RawMessage) {
	item, ok := parsePVItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if evType == "DELETED" {
		w.pvs.remove(item.Name)
	} else {
		w.pvs.upsert(item)
	}
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("PersistentVolume", "", item.Name, raw, "v1")
	}
}

func (w *WatchHub) applyStorageClassEvent(evType string, raw json.RawMessage) {
	item, ok := parseStorageClassItem(raw)
	if !ok {
		return
	}
	w.mu.Lock()
	if evType == "DELETED" {
		w.storageClasses.remove(item.Name)
	} else {
		w.storageClasses.upsert(item)
	}
	w.dirty = true
	w.mu.Unlock()
	if evType == "MODIFIED" {
		w.notifyModified("StorageClass", "", item.Name, raw, "storage.k8s.io/v1")
	}
}

func (w *WatchHub) cloneLocked(recomputeAges bool) (ClusterSnapshot, bool) {
	anyAgeChanged := false
	if recomputeAges {
		if w.nodes.refreshAges(func(x NodeItem) string { return x.Age }, func(x NodeItem) time.Time { return x.CreatedAt }, func(x *NodeItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.pods.refreshAges(func(x PodItem) string { return x.Age }, func(x PodItem) time.Time { return x.CreatedAt }, func(x *PodItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.deployments.refreshAges(func(x DeploymentItem) string { return x.Age }, func(x DeploymentItem) time.Time { return x.CreatedAt }, func(x *DeploymentItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.replicaSets.refreshAges(func(x ReplicaSetItem) string { return x.Age }, func(x ReplicaSetItem) time.Time { return x.CreatedAt }, func(x *ReplicaSetItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.statefulSets.refreshAges(func(x StatefulSetItem) string { return x.Age }, func(x StatefulSetItem) time.Time { return x.CreatedAt }, func(x *StatefulSetItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.daemonSets.refreshAges(func(x DaemonSetItem) string { return x.Age }, func(x DaemonSetItem) time.Time { return x.CreatedAt }, func(x *DaemonSetItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.jobs.refreshAges(func(x JobItem) string { return x.Age }, func(x JobItem) time.Time { return x.CreatedAt }, func(x *JobItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.cronJobs.refreshAges(func(x CronJobItem) string { return x.Age }, func(x CronJobItem) time.Time { return x.CreatedAt }, func(x *CronJobItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.hpas.refreshAges(func(x HPAItem) string { return x.Age }, func(x HPAItem) time.Time { return x.CreatedAt }, func(x *HPAItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.pdbs.refreshAges(func(x PDBItem) string { return x.Age }, func(x PDBItem) time.Time { return x.CreatedAt }, func(x *PDBItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.services.refreshAges(func(x ServiceItem) string { return x.Age }, func(x ServiceItem) time.Time { return x.CreatedAt }, func(x *ServiceItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.ingresses.refreshAges(func(x IngressItem) string { return x.Age }, func(x IngressItem) time.Time { return x.CreatedAt }, func(x *IngressItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.gateways.refreshAges(func(x GatewayItem) string { return x.Age }, func(x GatewayItem) time.Time { return x.CreatedAt }, func(x *GatewayItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.gatewayRoutes.refreshAges(func(x GatewayRouteItem) string { return x.Age }, func(x GatewayRouteItem) time.Time { return x.CreatedAt }, func(x *GatewayRouteItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.gatewayClasses.refreshAges(func(x GatewayClassItem) string { return x.Age }, func(x GatewayClassItem) time.Time { return x.CreatedAt }, func(x *GatewayClassItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.pvcs.refreshAges(func(x PVCItem) string { return x.Age }, func(x PVCItem) time.Time { return x.CreatedAt }, func(x *PVCItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.pvs.refreshAges(func(x PVItem) string { return x.Age }, func(x PVItem) time.Time { return x.CreatedAt }, func(x *PVItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.storageClasses.refreshAges(func(x StorageClassItem) string { return x.Age }, func(x StorageClassItem) time.Time { return x.CreatedAt }, func(x *StorageClassItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.configMaps.refreshAges(func(x ConfigMapItem) string { return x.Age }, func(x ConfigMapItem) time.Time { return x.CreatedAt }, func(x *ConfigMapItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.secrets.refreshAges(func(x SecretItem) string { return x.Age }, func(x SecretItem) time.Time { return x.CreatedAt }, func(x *SecretItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.crds.refreshAges(func(x CRDItem) string { return x.Age }, func(x CRDItem) time.Time { return x.CreatedAt }, func(x *CRDItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
		if w.events.refreshAges(func(x EventItem) string { return x.Age }, func(x EventItem) time.Time { return x.Timestamp }, func(x *EventItem, a string) { x.Age = a }) {
			anyAgeChanged = true
		}
	}

	if w.eventsNeedSort {
		w.events.ensureWritable()
		sort.Slice(w.events.items, func(i, j int) bool {
			return w.events.items[i].Timestamp.After(w.events.items[j].Timestamp)
		})
		if len(w.events.items) > 250 {
			clear(w.events.items[250:])
			w.events.items = w.events.items[:250]
		}
		w.events.rebuildIndex()
		w.eventsNeedSort = false
	}

	if w.nsDirty || w.cachedNS == nil {
		nss := make([]string, 0, len(w.nsSet))
		for k := range w.nsSet {
			nss = append(nss, k)
		}
		sort.Strings(nss)
		w.cachedNS = append([]string{"All Namespaces"}, nss...)
		w.nsDirty = false
		w.nsGen++
	}

	clone := w.cur
	clone.ResourceErrors = w.mergedResourceErrorsLocked()
	if clone.Err == "" {
		clone.PartialErr = joinResourceErrors(clone.ResourceErrors)
	} else {
		clone.PartialErr = ""
	}
	clone.Nodes, clone.Gens.Nodes = w.nodes.publish()
	clone.Pods, clone.Gens.Pods = w.pods.publish()
	clone.Deployments, clone.Gens.Deployments = w.deployments.publish()
	clone.ReplicaSets, clone.Gens.ReplicaSets = w.replicaSets.publish()
	clone.StatefulSets, clone.Gens.StatefulSets = w.statefulSets.publish()
	clone.DaemonSets, clone.Gens.DaemonSets = w.daemonSets.publish()
	clone.Jobs, clone.Gens.Jobs = w.jobs.publish()
	clone.CronJobs, clone.Gens.CronJobs = w.cronJobs.publish()
	clone.HPAs, clone.Gens.HPAs = w.hpas.publish()
	clone.PDBs, clone.Gens.PDBs = w.pdbs.publish()
	clone.Services, clone.Gens.Services = w.services.publish()
	clone.Ingresses, clone.Gens.Ingresses = w.ingresses.publish()
	clone.Gateways, clone.Gens.Gateways = w.gateways.publish()
	clone.GatewayRoutes, clone.Gens.GatewayRoutes = w.gatewayRoutes.publish()
	clone.GatewayClasses, clone.Gens.GatewayClasses = w.gatewayClasses.publish()
	clone.PVCs, clone.Gens.PVCs = w.pvcs.publish()
	clone.PVs, clone.Gens.PVs = w.pvs.publish()
	clone.StorageClasses, clone.Gens.StorageClasses = w.storageClasses.publish()
	clone.ConfigMaps, clone.Gens.ConfigMaps = w.configMaps.publish()
	clone.Secrets, clone.Gens.Secrets = w.secrets.publish()
	clone.CRDs, clone.Gens.CRDs = w.crds.publish()
	clone.Events, clone.Gens.Events = w.events.publish()
	clone.Namespaces = w.cachedNS
	clone.Gens.Namespaces = w.nsGen
	if w.cur.GatewayAPIVersions != nil {
		clone.GatewayAPIVersions = make(map[string]string, len(w.cur.GatewayAPIVersions))
		for k, v := range w.cur.GatewayAPIVersions {
			clone.GatewayAPIVersions[k] = v
		}
	}
	return clone, anyAgeChanged
}
