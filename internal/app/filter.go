package app

import (
	"strings"

	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type drillReturnState struct {
	Section   int
	Namespace string
	Search    string
	Token     string
}

type smartQuery struct {
	ScopeKind  string
	ScopeValue string
	Terms      []string
}

func (q smartQuery) HasScope() bool {
	return q.ScopeKind != "" && q.ScopeValue != ""
}

func (q smartQuery) Token() string {
	if !q.HasScope() {
		return ""
	}
	return q.ScopeKind + ":" + q.ScopeValue
}

func canonicalScopeKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "node":
		return "node"
	case "deployment", "deploy":
		return "deployment"
	case "statefulset", "sts":
		return "statefulset"
	case "daemonset", "ds":
		return "daemonset"
	case "job":
		return "job"
	case "cronjob", "cj":
		return "cronjob"
	case "service", "svc":
		return "service"
	case "ingress", "ing":
		return "ingress"
	case "gateway", "gw":
		return "gateway"
	case "gatewayclass", "gc":
		return "gatewayclass"
	case "pvc":
		return "pvc"
	case "configmap", "cm":
		return "configmap"
	case "secret":
		return "secret"
	case "helm", "release":
		return "helm"
	default:
		return ""
	}
}

// parseSmartQuery splits a search string into an optional structured scope token
// (e.g. "deployment:api-gateway", "node:worker-1") plus any remaining free-text terms.
func parseSmartQuery(raw string) smartQuery {
	var q smartQuery
	for _, tok := range strings.Fields(strings.TrimSpace(raw)) {
		if q.ScopeKind == "" {
			if k, v, ok := strings.Cut(tok, ":"); ok && v != "" {
				if canon := canonicalScopeKind(k); canon != "" {
					q.ScopeKind = canon
					q.ScopeValue = v
					continue
				}
			}
		}
		q.Terms = append(q.Terms, strings.ToLower(tok))
	}
	return q
}

// containsFold reports whether s contains lowerSub (which must already be
// lowercased) using a zero-allocation ASCII fast path with Unicode fallback.
func containsFold(s, lowerSub string) bool {
	subLen := len(lowerSub)
	if subLen == 0 {
		return true
	}
	if len(s) < subLen {
		return false
	}
	for i := 0; i < subLen; i++ {
		if lowerSub[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), lowerSub)
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), lowerSub)
		}
	}
	first := lowerSub[0]
	limit := len(s) - subLen
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < subLen; j++ {
			b := s[i+j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != lowerSub[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func matchesTerms(terms []string, fields ...string) bool {
	if len(terms) == 0 {
		return true
	}
	for _, term := range terms {
		matched := false
		for _, f := range fields {
			if f != "" && containsFold(f, term) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func podBelongsToDeployment(p kube.PodItem, d kube.DeploymentItem) bool {
	if d.Namespace != "" && p.Namespace != d.Namespace {
		return false
	}
	if d.SelectorKV != "" && p.LabelsKV != "" {
		return kube.LabelsMatchSelector(p.LabelsKV, d.SelectorKV)
	}
	if p.OwnerKind == "ReplicaSet" {
		return strings.HasPrefix(p.OwnerName, d.Name+"-")
	}
	return p.OwnerKind == "" && p.LabelsKV == "" && strings.HasPrefix(p.Name, d.Name+"-")
}

func podBelongsToStatefulSet(p kube.PodItem, st kube.StatefulSetItem) bool {
	if st.Namespace != "" && p.Namespace != st.Namespace {
		return false
	}
	if p.OwnerKind == "StatefulSet" && p.OwnerName == st.Name {
		return true
	}
	if st.SelectorKV != "" && p.LabelsKV != "" {
		return kube.LabelsMatchSelector(p.LabelsKV, st.SelectorKV)
	}
	return p.OwnerKind == "" && p.LabelsKV == "" && strings.HasPrefix(p.Name, st.Name+"-")
}

func podBelongsToDaemonSet(p kube.PodItem, ds kube.DaemonSetItem) bool {
	if ds.Namespace != "" && p.Namespace != ds.Namespace {
		return false
	}
	if p.OwnerKind == "DaemonSet" && p.OwnerName == ds.Name {
		return true
	}
	if ds.SelectorKV != "" && p.LabelsKV != "" {
		return kube.LabelsMatchSelector(p.LabelsKV, ds.SelectorKV)
	}
	return p.OwnerKind == "" && p.LabelsKV == "" && strings.HasPrefix(p.Name, ds.Name+"-")
}

func podBelongsToJob(p kube.PodItem, j kube.JobItem) bool {
	if j.Namespace != "" && p.Namespace != j.Namespace {
		return false
	}
	if p.OwnerKind == "Job" && p.OwnerName == j.Name {
		return true
	}
	if j.SelectorKV != "" && p.LabelsKV != "" {
		return kube.LabelsMatchSelector(p.LabelsKV, j.SelectorKV)
	}
	return p.OwnerKind == "" && p.LabelsKV == "" && strings.HasPrefix(p.Name, j.Name+"-")
}

func jobBelongsToCronJob(j kube.JobItem, cjName string) bool {
	if j.OwnerKind == "CronJob" && j.OwnerName == cjName {
		return true
	}
	return j.OwnerKind == "" && strings.HasPrefix(j.Name, cjName+"-")
}

func podMatchesService(p kube.PodItem, sv kube.ServiceItem) bool {
	if sv.Namespace != "" && p.Namespace != sv.Namespace {
		return false
	}
	return sv.SelectorKV != "" && p.LabelsKV != "" && kube.LabelsMatchSelector(p.LabelsKV, sv.SelectorKV)
}

func forEachCSV(csv string, fn func(part string)) {
	if csv == "" {
		return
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
		if part != "" {
			fn(part)
		}
		if comma < 0 {
			return
		}
	}
}

func forEachLine(s string, fn func(line string)) {
	if s == "" {
		return
	}
	rest := s
	for rest != "" {
		var line string
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			line = rest[:nl]
			rest = rest[nl+1:]
		} else {
			line = rest
			rest = ""
		}
		if line != "" {
			fn(line)
		}
	}
}

func forEachRefName(refs string, fn func(name string)) {
	if refs == "" || refs == "<none>" {
		return
	}
	forEachCSV(refs, func(entry string) {
		e := strings.TrimSpace(entry)
		if e == "" {
			return
		}
		// Strip optional ":port" / ":sectionName" suffix and optional "namespace/" prefix.
		if base, _, ok := strings.Cut(e, ":"); ok {
			e = base
		}
		if _, name, ok := strings.Cut(e, "/"); ok {
			e = name
		}
		if e != "" {
			fn(e)
		}
	})
}

func refListContainsName(refs, target string) bool {
	if refs == "" || refs == "<none>" || target == "" {
		return false
	}
	found := false
	forEachRefName(refs, func(name string) {
		if name == target {
			found = true
		}
	})
	return found
}

type nsName struct {
	ns   string
	name string
}

type nsLabel struct {
	ns string
	kv string
}

// smartFilterIndex precomputes O(1) lookup sets and an inverted pod label index
// once per (snapshot, namespace, search) tuple. This eliminates O(E×P×D) / O(P×D)
// nested scans across sidebar badge counts and resource tables on large clusters.
type smartFilterIndex struct {
	snap *kube.ClusterSnapshot
	ns   string // "" means All Namespaces
	raw  string
	q    smartQuery

	// Scoped pod set & reverse indexes (populated once when q.HasScope())
	scopedPods []kube.PodItem
	podSet     map[nsName]struct{}
	nodeSet    map[string]struct{}
	pvcSet     map[nsName]struct{}
	cmSet      map[nsName]struct{}
	secSet     map[nsName]struct{}

	// Owner & label inverted indexes over scopedPods for O(1) workload/service reverse checks
	ownerSTS               map[nsName]struct{}
	ownerDS                map[nsName]struct{}
	ownerJob               map[nsName]struct{}
	ownerRSByNS            map[string][]string // all ReplicaSet-owned scoped pods
	ownerRSUnlabeledByNS   map[string][]string // ReplicaSet-owned scoped pods with LabelsKV == ""
	unlabeledNoOwnerByNS   map[string][]string // OwnerKind == "" && LabelsKV == ""
	podsByLabel            map[nsLabel][]int   // (ns, "k=v") -> indices into scopedPods

	// Scope-specific precomputed indexes
	cronJobSet         map[nsName]struct{} // Jobs owned by cronjob:<val>
	ingressBackendSvcs map[nsName]struct{} // Services referenced by ingress:<val>
	gatewayBackendSvcs map[string]struct{} // Service names referenced by routes of gateway:<val>
	gcGatewayNames     map[string]struct{} // Gateway names belonging to gatewayclass:<val>

	// Lazily computed derived sets (used by Ingress and CronJob default scope branches)
	matchedSvcReady        bool
	matchedSvcSet          map[nsName]struct{}
	matchedCronJobReady    bool
	matchedCronJobSet      map[nsName]struct{}
	matchedNoOwnerJobsByNS map[string][]string
}

// filterIndex returns a cached smartFilterIndex for the current (snapshot, namespace, search),
// always reading the reactive namespace & search signals so callers stay subscribed.
func (a *App) filterIndex(sn *kube.ClusterSnapshot) *smartFilterIndex {
	selNS := a.namespace.Get()
	raw := a.search.Get()
	ns := selNS
	if isAllNamespaces(selNS) {
		ns = ""
	}
	if idx := a.filterCache; idx != nil && idx.snap == sn && idx.ns == ns && idx.raw == raw {
		return idx
	}
	idx := buildSmartFilterIndex(sn, ns, raw)
	a.filterCache = idx
	return idx
}

func (idx *smartFilterIndex) matchesNS(ns string) bool {
	return idx.ns == "" || ns == "" || ns == idx.ns
}

func buildSmartFilterIndex(sn *kube.ClusterSnapshot, ns, raw string) *smartFilterIndex {
	q := parseSmartQuery(raw)
	idx := &smartFilterIndex{
		snap: sn,
		ns:   ns,
		raw:  raw,
		q:    q,
	}
	if sn == nil || !q.HasScope() {
		return idx
	}

	val := q.ScopeValue

	// Phase 1: Pre-index ONLY the scope's direct target objects in O(target slice len),
	// so the single Pod pass below never scans Deployments/Services/Jobs per Pod.
	var (
		depByNS      map[string][]kube.DeploymentItem
		globalDeps   []kube.DeploymentItem
		stsByNS      map[string][]kube.StatefulSetItem
		globalSTSs   []kube.StatefulSetItem
		dsByNS       map[string][]kube.DaemonSetItem
		globalDSs    []kube.DaemonSetItem
		jobByNS      map[string][]kube.JobItem
		globalJobs   []kube.JobItem
		cronJobsByNS map[string][]kube.JobItem
		svcByNS      map[string][]kube.ServiceItem
		globalSvcs   []kube.ServiceItem
	)

	scanPods := true
	switch q.ScopeKind {
	case "deployment":
		for _, d := range sn.Deployments {
			if d.Name != val {
				continue
			}
			if d.Namespace == "" {
				globalDeps = append(globalDeps, d)
			} else if idx.matchesNS(d.Namespace) {
				if depByNS == nil {
					depByNS = make(map[string][]kube.DeploymentItem, 2)
				}
				depByNS[d.Namespace] = append(depByNS[d.Namespace], d)
			}
		}
	case "statefulset":
		for _, st := range sn.StatefulSets {
			if st.Name != val {
				continue
			}
			if st.Namespace == "" {
				globalSTSs = append(globalSTSs, st)
			} else if idx.matchesNS(st.Namespace) {
				if stsByNS == nil {
					stsByNS = make(map[string][]kube.StatefulSetItem, 2)
				}
				stsByNS[st.Namespace] = append(stsByNS[st.Namespace], st)
			}
		}
	case "daemonset":
		for _, ds := range sn.DaemonSets {
			if ds.Name != val {
				continue
			}
			if ds.Namespace == "" {
				globalDSs = append(globalDSs, ds)
			} else if idx.matchesNS(ds.Namespace) {
				if dsByNS == nil {
					dsByNS = make(map[string][]kube.DaemonSetItem, 2)
				}
				dsByNS[ds.Namespace] = append(dsByNS[ds.Namespace], ds)
			}
		}
	case "job":
		for _, j := range sn.Jobs {
			if j.Name != val {
				continue
			}
			if j.Namespace == "" {
				globalJobs = append(globalJobs, j)
			} else if idx.matchesNS(j.Namespace) {
				if jobByNS == nil {
					jobByNS = make(map[string][]kube.JobItem, 2)
				}
				jobByNS[j.Namespace] = append(jobByNS[j.Namespace], j)
			}
		}
	case "cronjob":
		for _, j := range sn.Jobs {
			if !idx.matchesNS(j.Namespace) || !jobBelongsToCronJob(j, val) {
				continue
			}
			if cronJobsByNS == nil {
				cronJobsByNS = make(map[string][]kube.JobItem, 2)
			}
			cronJobsByNS[j.Namespace] = append(cronJobsByNS[j.Namespace], j)
			if idx.cronJobSet == nil {
				idx.cronJobSet = make(map[nsName]struct{}, 4)
			}
			idx.cronJobSet[nsName{j.Namespace, j.Name}] = struct{}{}
		}
	case "service":
		for _, sv := range sn.Services {
			if sv.Name != val {
				continue
			}
			if sv.Namespace == "" {
				globalSvcs = append(globalSvcs, sv)
			} else if idx.matchesNS(sv.Namespace) {
				if svcByNS == nil {
					svcByNS = make(map[string][]kube.ServiceItem, 2)
				}
				svcByNS[sv.Namespace] = append(svcByNS[sv.Namespace], sv)
			}
		}
	case "ingress":
		var globalIngBackends map[string]struct{}
		for _, ing := range sn.Ingresses {
			if ing.Name != val {
				continue
			}
			if ing.Namespace == "" {
				if globalIngBackends == nil {
					globalIngBackends = make(map[string]struct{}, 4)
				}
				forEachCSV(ing.BackendsCSV, func(b string) {
					globalIngBackends[b] = struct{}{}
				})
				continue
			}
			if !idx.matchesNS(ing.Namespace) {
				continue
			}
			if idx.ingressBackendSvcs == nil {
				idx.ingressBackendSvcs = make(map[nsName]struct{}, 4)
			}
			forEachCSV(ing.BackendsCSV, func(b string) {
				idx.ingressBackendSvcs[nsName{ing.Namespace, b}] = struct{}{}
			})
		}
		if len(idx.ingressBackendSvcs) > 0 || len(globalIngBackends) > 0 {
			for _, sv := range sn.Services {
				_, okNS := idx.ingressBackendSvcs[nsName{sv.Namespace, sv.Name}]
				_, okGlobal := globalIngBackends[sv.Name]
				if okNS || (sv.Namespace == "" && okGlobal) {
					if sv.Namespace == "" {
						globalSvcs = append(globalSvcs, sv)
					} else {
						if svcByNS == nil {
							svcByNS = make(map[string][]kube.ServiceItem, 2)
						}
						svcByNS[sv.Namespace] = append(svcByNS[sv.Namespace], sv)
					}
				}
			}
		} else {
			scanPods = false
		}
	case "gateway":
		scanPods = false
		for _, rt := range sn.GatewayRoutes {
			if !refListContainsName(rt.ParentRefs, val) {
				continue
			}
			if idx.gatewayBackendSvcs == nil {
				idx.gatewayBackendSvcs = make(map[string]struct{}, 4)
			}
			forEachRefName(rt.Backends, func(b string) {
				idx.gatewayBackendSvcs[b] = struct{}{}
			})
		}
	case "gatewayclass":
		scanPods = false
		for _, gw := range sn.Gateways {
			if gw.Class != val {
				continue
			}
			if idx.gcGatewayNames == nil {
				idx.gcGatewayNames = make(map[string]struct{}, 4)
			}
			idx.gcGatewayNames[gw.Name] = struct{}{}
		}
	case "node", "pvc", "configmap", "secret", "helm":
		// Handled directly in O(1) per pod below.
	default:
		scanPods = false
	}

	if !scanPods || len(sn.Pods) == 0 {
		return idx
	}

	valDash := val + "-"

	podInScope := func(p kube.PodItem) bool {
		switch q.ScopeKind {
		case "node":
			return p.NodeName == val
		case "deployment":
			nsDeps := depByNS[p.Namespace]
			if len(nsDeps) > 0 || len(globalDeps) > 0 {
				for _, d := range nsDeps {
					if podBelongsToDeployment(p, d) {
						return true
					}
				}
				for _, d := range globalDeps {
					if podBelongsToDeployment(p, d) {
						return true
					}
				}
				return false
			}
			if p.OwnerKind == "ReplicaSet" {
				return strings.HasPrefix(p.OwnerName, valDash)
			}
			return strings.HasPrefix(p.Name, valDash)
		case "statefulset":
			nsSTSs := stsByNS[p.Namespace]
			if len(nsSTSs) > 0 || len(globalSTSs) > 0 {
				for _, st := range nsSTSs {
					if podBelongsToStatefulSet(p, st) {
						return true
					}
				}
				for _, st := range globalSTSs {
					if podBelongsToStatefulSet(p, st) {
						return true
					}
				}
				return false
			}
			return (p.OwnerKind == "StatefulSet" && p.OwnerName == val) || strings.HasPrefix(p.Name, valDash)
		case "daemonset":
			nsDSs := dsByNS[p.Namespace]
			if len(nsDSs) > 0 || len(globalDSs) > 0 {
				for _, ds := range nsDSs {
					if podBelongsToDaemonSet(p, ds) {
						return true
					}
				}
				for _, ds := range globalDSs {
					if podBelongsToDaemonSet(p, ds) {
						return true
					}
				}
				return false
			}
			return (p.OwnerKind == "DaemonSet" && p.OwnerName == val) || strings.HasPrefix(p.Name, valDash)
		case "job":
			nsJobs := jobByNS[p.Namespace]
			if len(nsJobs) > 0 || len(globalJobs) > 0 {
				for _, j := range nsJobs {
					if podBelongsToJob(p, j) {
						return true
					}
				}
				for _, j := range globalJobs {
					if podBelongsToJob(p, j) {
						return true
					}
				}
				return false
			}
			return (p.OwnerKind == "Job" && p.OwnerName == val) || strings.HasPrefix(p.Name, valDash)
		case "cronjob":
			if p.OwnerKind == "Job" {
				if _, ok := idx.cronJobSet[nsName{p.Namespace, p.OwnerName}]; ok {
					return true
				}
			}
			for _, j := range cronJobsByNS[p.Namespace] {
				if podBelongsToJob(p, j) {
					return true
				}
			}
			return strings.HasPrefix(p.Name, valDash)
		case "service", "ingress":
			for _, sv := range svcByNS[p.Namespace] {
				if podMatchesService(p, sv) {
					return true
				}
			}
			for _, sv := range globalSvcs {
				if podMatchesService(p, sv) {
					return true
				}
			}
			return false
		case "pvc":
			return kube.CSVContains(p.PVCsCSV, val)
		case "configmap":
			return kube.CSVContains(p.ConfigMapsCSV, val)
		case "secret":
			return kube.CSVContains(p.SecretsCSV, val)
		case "helm":
			return p.HelmRelease == val
		default:
			return false
		}
	}

	// Phase 2: Single linear O(P) pass over sn.Pods to build scopedPods and all O(1) reverse lookup indexes.
	for _, p := range sn.Pods {
		if !idx.matchesNS(p.Namespace) || !podInScope(p) {
			continue
		}
		pi := len(idx.scopedPods)
		idx.scopedPods = append(idx.scopedPods, p)

		if idx.podSet == nil {
			idx.podSet = make(map[nsName]struct{}, 16)
		}
		idx.podSet[nsName{p.Namespace, p.Name}] = struct{}{}

		if p.NodeName != "" {
			if idx.nodeSet == nil {
				idx.nodeSet = make(map[string]struct{}, 4)
			}
			idx.nodeSet[p.NodeName] = struct{}{}
		}
		if p.PVCsCSV != "" {
			if idx.pvcSet == nil {
				idx.pvcSet = make(map[nsName]struct{}, 8)
			}
			forEachCSV(p.PVCsCSV, func(name string) {
				idx.pvcSet[nsName{p.Namespace, name}] = struct{}{}
			})
		}
		if p.ConfigMapsCSV != "" {
			if idx.cmSet == nil {
				idx.cmSet = make(map[nsName]struct{}, 8)
			}
			forEachCSV(p.ConfigMapsCSV, func(name string) {
				idx.cmSet[nsName{p.Namespace, name}] = struct{}{}
			})
		}
		if p.SecretsCSV != "" {
			if idx.secSet == nil {
				idx.secSet = make(map[nsName]struct{}, 8)
			}
			forEachCSV(p.SecretsCSV, func(name string) {
				idx.secSet[nsName{p.Namespace, name}] = struct{}{}
			})
		}

		switch p.OwnerKind {
		case "StatefulSet":
			if idx.ownerSTS == nil {
				idx.ownerSTS = make(map[nsName]struct{}, 4)
			}
			idx.ownerSTS[nsName{p.Namespace, p.OwnerName}] = struct{}{}
		case "DaemonSet":
			if idx.ownerDS == nil {
				idx.ownerDS = make(map[nsName]struct{}, 4)
			}
			idx.ownerDS[nsName{p.Namespace, p.OwnerName}] = struct{}{}
		case "Job":
			if idx.ownerJob == nil {
				idx.ownerJob = make(map[nsName]struct{}, 4)
			}
			idx.ownerJob[nsName{p.Namespace, p.OwnerName}] = struct{}{}
		case "ReplicaSet":
			if idx.ownerRSByNS == nil {
				idx.ownerRSByNS = make(map[string][]string, 4)
			}
			idx.ownerRSByNS[p.Namespace] = append(idx.ownerRSByNS[p.Namespace], p.OwnerName)
			if p.LabelsKV == "" {
				if idx.ownerRSUnlabeledByNS == nil {
					idx.ownerRSUnlabeledByNS = make(map[string][]string, 2)
				}
				idx.ownerRSUnlabeledByNS[p.Namespace] = append(idx.ownerRSUnlabeledByNS[p.Namespace], p.OwnerName)
			}
		case "":
			if p.LabelsKV == "" {
				if idx.unlabeledNoOwnerByNS == nil {
					idx.unlabeledNoOwnerByNS = make(map[string][]string, 2)
				}
				idx.unlabeledNoOwnerByNS[p.Namespace] = append(idx.unlabeledNoOwnerByNS[p.Namespace], p.Name)
			}
		}

		if p.LabelsKV != "" {
			if idx.podsByLabel == nil {
				idx.podsByLabel = make(map[nsLabel][]int, 32)
			}
			forEachLine(p.LabelsKV, func(kv string) {
				k := nsLabel{p.Namespace, kv}
				idx.podsByLabel[k] = append(idx.podsByLabel[k], pi)
			})
		}
	}

	return idx
}

func (idx *smartFilterIndex) hasScopedPod(ns, name string) bool {
	if name == "" || len(idx.podSet) == 0 {
		return false
	}
	_, ok := idx.podSet[nsName{ns, name}]
	return ok
}

// hasScopedPodMatchingSelector uses the inverted (ns, "k=v") index to check whether
// any scoped pod in ns satisfies every requirement in selectorKV in O(1) typical time.
func (idx *smartFilterIndex) hasScopedPodMatchingSelector(ns, selectorKV string) bool {
	if selectorKV == "" || len(idx.podsByLabel) == 0 {
		return false
	}
	if ns == "" {
		// Rare fallback for synthetic fixtures with empty workload Namespace.
		for _, p := range idx.scopedPods {
			if p.LabelsKV != "" && kube.LabelsMatchSelector(p.LabelsKV, selectorKV) {
				return true
			}
		}
		return false
	}

	var best []int
	first := true
	single := true
	rest := selectorKV
	for rest != "" {
		var kv string
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			kv = rest[:nl]
			rest = rest[nl+1:]
		} else {
			kv = rest
			rest = ""
		}
		if kv == "" {
			continue
		}
		cands := idx.podsByLabel[nsLabel{ns, kv}]
		if len(cands) == 0 {
			return false
		}
		if first {
			best = cands
			first = false
		} else {
			single = false
			if len(cands) < len(best) {
				best = cands
			}
		}
	}
	if first {
		return false
	}
	if single {
		return true
	}
	for _, pi := range best {
		if kube.LabelsMatchSelector(idx.scopedPods[pi].LabelsKV, selectorKV) {
			return true
		}
	}
	return false
}

func hasPrefixInSlice(names []string, prefix string) bool {
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func (idx *smartFilterIndex) anyScopedPodBelongsToDeployment(d kube.DeploymentItem) bool {
	if len(idx.scopedPods) == 0 {
		return false
	}
	if d.Namespace == "" {
		for _, p := range idx.scopedPods {
			if podBelongsToDeployment(p, d) {
				return true
			}
		}
		return false
	}
	prefix := d.Name + "-"
	if d.SelectorKV != "" {
		if idx.hasScopedPodMatchingSelector(d.Namespace, d.SelectorKV) {
			return true
		}
		// Only unlabeled pods can fall through when d.SelectorKV != "".
		if hasPrefixInSlice(idx.ownerRSUnlabeledByNS[d.Namespace], prefix) {
			return true
		}
		return hasPrefixInSlice(idx.unlabeledNoOwnerByNS[d.Namespace], prefix)
	}
	if hasPrefixInSlice(idx.ownerRSByNS[d.Namespace], prefix) {
		return true
	}
	return hasPrefixInSlice(idx.unlabeledNoOwnerByNS[d.Namespace], prefix)
}

func (idx *smartFilterIndex) anyScopedPodBelongsToStatefulSet(st kube.StatefulSetItem) bool {
	if len(idx.scopedPods) == 0 {
		return false
	}
	if st.Namespace == "" {
		for _, p := range idx.scopedPods {
			if podBelongsToStatefulSet(p, st) {
				return true
			}
		}
		return false
	}
	if _, ok := idx.ownerSTS[nsName{st.Namespace, st.Name}]; ok {
		return true
	}
	if st.SelectorKV != "" && idx.hasScopedPodMatchingSelector(st.Namespace, st.SelectorKV) {
		return true
	}
	return hasPrefixInSlice(idx.unlabeledNoOwnerByNS[st.Namespace], st.Name+"-")
}

func (idx *smartFilterIndex) anyScopedPodBelongsToDaemonSet(ds kube.DaemonSetItem) bool {
	if len(idx.scopedPods) == 0 {
		return false
	}
	if ds.Namespace == "" {
		for _, p := range idx.scopedPods {
			if podBelongsToDaemonSet(p, ds) {
				return true
			}
		}
		return false
	}
	if _, ok := idx.ownerDS[nsName{ds.Namespace, ds.Name}]; ok {
		return true
	}
	if ds.SelectorKV != "" && idx.hasScopedPodMatchingSelector(ds.Namespace, ds.SelectorKV) {
		return true
	}
	return hasPrefixInSlice(idx.unlabeledNoOwnerByNS[ds.Namespace], ds.Name+"-")
}

func (idx *smartFilterIndex) anyScopedPodBelongsToJob(j kube.JobItem) bool {
	if len(idx.scopedPods) == 0 {
		return false
	}
	if j.Namespace == "" {
		for _, p := range idx.scopedPods {
			if podBelongsToJob(p, j) {
				return true
			}
		}
		return false
	}
	if _, ok := idx.ownerJob[nsName{j.Namespace, j.Name}]; ok {
		return true
	}
	if j.SelectorKV != "" && idx.hasScopedPodMatchingSelector(j.Namespace, j.SelectorKV) {
		return true
	}
	return hasPrefixInSlice(idx.unlabeledNoOwnerByNS[j.Namespace], j.Name+"-")
}

func (idx *smartFilterIndex) ensureMatchedServices() {
	if idx.matchedSvcReady {
		return
	}
	idx.matchedSvcReady = true
	if idx.snap == nil || len(idx.snap.Services) == 0 {
		return
	}
	for _, sv := range idx.snap.Services {
		if idx.matchService(sv) {
			if idx.matchedSvcSet == nil {
				idx.matchedSvcSet = make(map[nsName]struct{}, 8)
			}
			idx.matchedSvcSet[nsName{sv.Namespace, sv.Name}] = struct{}{}
		}
	}
}

func (idx *smartFilterIndex) ensureMatchedCronJobs() {
	if idx.matchedCronJobReady {
		return
	}
	idx.matchedCronJobReady = true
	if idx.snap == nil || len(idx.snap.Jobs) == 0 {
		return
	}
	for _, j := range idx.snap.Jobs {
		if !idx.matchJob(j) {
			continue
		}
		if j.OwnerKind == "CronJob" && j.OwnerName != "" {
			if idx.matchedCronJobSet == nil {
				idx.matchedCronJobSet = make(map[nsName]struct{}, 4)
			}
			idx.matchedCronJobSet[nsName{j.Namespace, j.OwnerName}] = struct{}{}
		} else if j.OwnerKind == "" {
			if idx.matchedNoOwnerJobsByNS == nil {
				idx.matchedNoOwnerJobsByNS = make(map[string][]string, 2)
			}
			idx.matchedNoOwnerJobsByNS[j.Namespace] = append(idx.matchedNoOwnerJobsByNS[j.Namespace], j.Name)
		}
	}
}

func (idx *smartFilterIndex) matchNode(n kube.NodeItem) bool {
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "node":
			if n.Name != idx.q.ScopeValue {
				return false
			}
		default:
			if _, ok := idx.nodeSet[n.Name]; !ok {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, n.Name, n.Status, n.Roles, n.InternalIP, n.OSImage, n.Version)
}

func (idx *smartFilterIndex) matchPod(p kube.PodItem) bool {
	if !idx.matchesNS(p.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		if !idx.hasScopedPod(p.Namespace, p.Name) {
			return false
		}
	}
	return matchesTerms(idx.q.Terms, p.Name, p.Namespace, p.Status, p.NodeName, p.PodIP)
}

func (idx *smartFilterIndex) matchDeployment(d kube.DeploymentItem) bool {
	if !idx.matchesNS(d.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "deployment":
			if d.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if d.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.anyScopedPodBelongsToDeployment(d) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, d.Name, d.Namespace, d.Ready)
}

func (idx *smartFilterIndex) matchStatefulSet(st kube.StatefulSetItem) bool {
	if !idx.matchesNS(st.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "statefulset":
			if st.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if st.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.anyScopedPodBelongsToStatefulSet(st) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, st.Name, st.Namespace, st.Ready)
}

func (idx *smartFilterIndex) matchDaemonSet(ds kube.DaemonSetItem) bool {
	if !idx.matchesNS(ds.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "daemonset":
			if ds.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if ds.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.anyScopedPodBelongsToDaemonSet(ds) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, ds.Name, ds.Namespace, ds.NodeSelector)
}

func (idx *smartFilterIndex) matchJob(j kube.JobItem) bool {
	if !idx.matchesNS(j.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "job":
			if j.Name != idx.q.ScopeValue {
				return false
			}
		case "cronjob":
			if !jobBelongsToCronJob(j, idx.q.ScopeValue) {
				return false
			}
		case "helm":
			if j.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.anyScopedPodBelongsToJob(j) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, j.Name, j.Namespace, j.Status)
}

func (idx *smartFilterIndex) matchCronJob(cj kube.CronJobItem) bool {
	if !idx.matchesNS(cj.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "cronjob":
			if cj.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if cj.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			idx.ensureMatchedCronJobs()
			_, ok := idx.matchedCronJobSet[nsName{cj.Namespace, cj.Name}]
			if !ok && !hasPrefixInSlice(idx.matchedNoOwnerJobsByNS[cj.Namespace], cj.Name+"-") {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, cj.Name, cj.Namespace, cj.Schedule)
}

func (idx *smartFilterIndex) matchService(sv kube.ServiceItem) bool {
	if !idx.matchesNS(sv.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "service":
			if sv.Name != idx.q.ScopeValue {
				return false
			}
		case "ingress":
			if _, ok := idx.ingressBackendSvcs[nsName{sv.Namespace, sv.Name}]; !ok {
				return false
			}
		case "gateway":
			if _, ok := idx.gatewayBackendSvcs[sv.Name]; !ok {
				return false
			}
		case "helm":
			if sv.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.hasScopedPodMatchingSelector(sv.Namespace, sv.SelectorKV) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, sv.Name, sv.Namespace, sv.Type, sv.ClusterIP, sv.ExternalIP, sv.Ports)
}

func (idx *smartFilterIndex) matchIngress(ing kube.IngressItem) bool {
	if !idx.matchesNS(ing.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "ingress":
			if ing.Name != idx.q.ScopeValue {
				return false
			}
		case "service":
			if !kube.CSVContains(ing.BackendsCSV, idx.q.ScopeValue) {
				return false
			}
		case "helm":
			if ing.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			idx.ensureMatchedServices()
			matched := false
			forEachCSV(ing.BackendsCSV, func(svcName string) {
				if !matched {
					if _, ok := idx.matchedSvcSet[nsName{ing.Namespace, svcName}]; ok {
						matched = true
					}
				}
			})
			if !matched {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, ing.Name, ing.Namespace, ing.Class, ing.Hosts, ing.Address)
}

func (idx *smartFilterIndex) matchGateway(gw kube.GatewayItem) bool {
	if !idx.matchesNS(gw.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "gateway":
			if gw.Name != idx.q.ScopeValue {
				return false
			}
		case "gatewayclass":
			if gw.Class != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if gw.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(idx.q.Terms, gw.Name, gw.Namespace, gw.Class, gw.Listeners, gw.Addresses, gw.Status)
}

func (idx *smartFilterIndex) matchGatewayRoute(rt kube.GatewayRouteItem) bool {
	if !idx.matchesNS(rt.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "gateway":
			if !refListContainsName(rt.ParentRefs, idx.q.ScopeValue) {
				return false
			}
		case "gatewayclass":
			matched := false
			forEachRefName(rt.ParentRefs, func(gwName string) {
				if !matched {
					if _, ok := idx.gcGatewayNames[gwName]; ok {
						matched = true
					}
				}
			})
			if !matched {
				return false
			}
		case "service":
			if !refListContainsName(rt.Backends, idx.q.ScopeValue) {
				return false
			}
		case "helm":
			if rt.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(idx.q.Terms, rt.Kind, rt.Name, rt.Namespace, rt.ParentRefs, rt.Hostnames, rt.Backends, rt.Status)
}

func (idx *smartFilterIndex) matchGatewayClass(gc kube.GatewayClassItem) bool {
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "gatewayclass":
			if gc.Name != idx.q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(idx.q.Terms, gc.Name, gc.Controller, gc.Description, gc.Status)
}

func (idx *smartFilterIndex) matchPortForward(pf kube.PortForwardItem) bool {
	if !idx.matchesNS(pf.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "service":
			if !(strings.EqualFold(pf.TargetKind, "Service") && pf.TargetName == idx.q.ScopeValue) {
				return false
			}
		default:
			if !idx.hasScopedPod(pf.Namespace, pf.PodName) &&
				!(strings.EqualFold(pf.TargetKind, "Pod") && idx.hasScopedPod(pf.Namespace, pf.TargetName)) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, pf.TargetKind, pf.Namespace, pf.TargetName, pf.PodName, pf.Status, pf.LocalAddress())
}

func (idx *smartFilterIndex) matchPVC(pvc kube.PVCItem) bool {
	if !idx.matchesNS(pvc.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "pvc":
			if pvc.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if pvc.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if _, ok := idx.pvcSet[nsName{pvc.Namespace, pvc.Name}]; !ok {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, pvc.Name, pvc.Namespace, pvc.Status, pvc.Volume, pvc.StorageClass, pvc.Capacity)
}

func (idx *smartFilterIndex) matchReplicaSet(rs kube.ReplicaSetItem) bool {
	if !idx.matchesNS(rs.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "deployment":
			if rs.OwnerKind != "Deployment" || rs.OwnerName != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if rs.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.hasScopedPodMatchingSelector(rs.Namespace, rs.SelectorKV) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, rs.Name, rs.Namespace, rs.OwnerKind, rs.OwnerName, rs.Ready)
}

func (idx *smartFilterIndex) matchHPA(h kube.HPAItem) bool {
	if !idx.matchesNS(h.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "deployment":
			if !strings.EqualFold(h.TargetKind, "Deployment") || h.TargetName != idx.q.ScopeValue {
				return false
			}
		case "statefulset":
			if !strings.EqualFold(h.TargetKind, "StatefulSet") || h.TargetName != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if h.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(idx.q.Terms, h.Name, h.Namespace, h.Target, h.Targets)
}

func (idx *smartFilterIndex) matchPDB(p kube.PDBItem) bool {
	if !idx.matchesNS(p.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "helm":
			if p.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if !idx.hasScopedPodMatchingSelector(p.Namespace, p.SelectorKV) {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, p.Name, p.Namespace, p.MinAvailable, p.MaxUnavailable)
}

func (idx *smartFilterIndex) matchPV(pv kube.PVItem) bool {
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "pvc":
			if !strings.HasSuffix(pv.Claim, "/"+idx.q.ScopeValue) && pv.Claim != idx.q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(idx.q.Terms, pv.Name, pv.Status, pv.Capacity, pv.AccessModes, pv.ReclaimPolicy, pv.StorageClass, pv.Claim)
}

func (idx *smartFilterIndex) matchStorageClass(sc kube.StorageClassItem) bool {
	if idx.q.HasScope() {
		return false
	}
	return matchesTerms(idx.q.Terms, sc.Name, sc.Provisioner, sc.ReclaimPolicy, sc.VolumeBindingMode)
}

func (idx *smartFilterIndex) matchConfigMap(cm kube.ConfigMapItem) bool {
	if !idx.matchesNS(cm.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "configmap":
			if cm.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if cm.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if _, ok := idx.cmSet[nsName{cm.Namespace, cm.Name}]; !ok {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, cm.Name, cm.Namespace, cm.KeysPreview)
}

func (idx *smartFilterIndex) matchSecret(sec kube.SecretItem) bool {
	if !idx.matchesNS(sec.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		switch idx.q.ScopeKind {
		case "secret":
			if sec.Name != idx.q.ScopeValue {
				return false
			}
		case "helm":
			if sec.HelmRelease != idx.q.ScopeValue {
				return false
			}
		default:
			if _, ok := idx.secSet[nsName{sec.Namespace, sec.Name}]; !ok {
				return false
			}
		}
	}
	return matchesTerms(idx.q.Terms, sec.Name, sec.Namespace, sec.Type, sec.KeysPreview)
}

func eventInvolvedTuple(ev kube.EventItem) (kind, ns, name string) {
	kind = ev.InvolvedKind
	name = ev.InvolvedName
	if kind == "" && name == "" && ev.Object != "" {
		if k, n, ok := strings.Cut(ev.Object, "/"); ok {
			kind = k
			name = n
		}
	}
	ns = ev.InvolvedNS
	if ns == "" {
		ns = ev.Namespace
	}
	return kind, ns, name
}

func (idx *smartFilterIndex) matchEvent(ev kube.EventItem) bool {
	if !idx.matchesNS(ev.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		directKind := scopeKindToK8sKind(idx.q.ScopeKind)
		directNS := idx.ns
		if directKind == "Node" || directKind == "GatewayClass" {
			directNS = ""
		}
		matched := directKind != "" && kube.EventMatchesResource(ev, directKind, directNS, idx.q.ScopeValue)
		if !matched {
			evKind, evNS, evName := eventInvolvedTuple(ev)
			if evName != "" {
				if strings.EqualFold(evKind, "Pod") && idx.hasScopedPod(evNS, evName) {
					matched = true
				} else if idx.q.ScopeKind == "cronjob" && strings.EqualFold(evKind, "Job") {
					if _, ok := idx.cronJobSet[nsName{evNS, evName}]; ok {
						matched = true
					}
				}
			}
		}
		if !matched {
			return false
		}
	}
	return matchesTerms(idx.q.Terms, ev.Type, ev.Reason, ev.Namespace, ev.Object, ev.Message)
}

func (idx *smartFilterIndex) matchHelmRelease(r helm.ReleaseItem) bool {
	if !idx.matchesNS(r.Namespace) {
		return false
	}
	if idx.q.HasScope() {
		if idx.q.ScopeKind != "helm" || r.Name != idx.q.ScopeValue {
			return false
		}
	}
	return matchesTerms(idx.q.Terms, r.Name, r.Namespace, r.Status, r.Chart, r.AppVersion, r.Description)
}

func (a *App) matchNode(sn *kube.ClusterSnapshot, n kube.NodeItem) bool {
	return a.filterIndex(sn).matchNode(n)
}

func (a *App) matchPod(sn *kube.ClusterSnapshot, p kube.PodItem) bool {
	return a.filterIndex(sn).matchPod(p)
}

func (a *App) matchDeployment(sn *kube.ClusterSnapshot, d kube.DeploymentItem) bool {
	return a.filterIndex(sn).matchDeployment(d)
}

func (a *App) matchStatefulSet(sn *kube.ClusterSnapshot, st kube.StatefulSetItem) bool {
	return a.filterIndex(sn).matchStatefulSet(st)
}

func (a *App) matchDaemonSet(sn *kube.ClusterSnapshot, ds kube.DaemonSetItem) bool {
	return a.filterIndex(sn).matchDaemonSet(ds)
}

func (a *App) matchJob(sn *kube.ClusterSnapshot, j kube.JobItem) bool {
	return a.filterIndex(sn).matchJob(j)
}

func (a *App) matchCronJob(sn *kube.ClusterSnapshot, cj kube.CronJobItem) bool {
	return a.filterIndex(sn).matchCronJob(cj)
}

func (a *App) matchService(sn *kube.ClusterSnapshot, sv kube.ServiceItem) bool {
	return a.filterIndex(sn).matchService(sv)
}

func (a *App) matchIngress(sn *kube.ClusterSnapshot, ing kube.IngressItem) bool {
	return a.filterIndex(sn).matchIngress(ing)
}

func (a *App) matchGateway(sn *kube.ClusterSnapshot, gw kube.GatewayItem) bool {
	return a.filterIndex(sn).matchGateway(gw)
}

func (a *App) matchGatewayRoute(sn *kube.ClusterSnapshot, rt kube.GatewayRouteItem) bool {
	return a.filterIndex(sn).matchGatewayRoute(rt)
}

func (a *App) matchGatewayClass(sn *kube.ClusterSnapshot, gc kube.GatewayClassItem) bool {
	return a.filterIndex(sn).matchGatewayClass(gc)
}

func (a *App) matchPortForward(sn *kube.ClusterSnapshot, pf kube.PortForwardItem) bool {
	return a.filterIndex(sn).matchPortForward(pf)
}

func (a *App) matchPVC(sn *kube.ClusterSnapshot, pvc kube.PVCItem) bool {
	return a.filterIndex(sn).matchPVC(pvc)
}

func (a *App) matchConfigMap(sn *kube.ClusterSnapshot, cm kube.ConfigMapItem) bool {
	return a.filterIndex(sn).matchConfigMap(cm)
}

func (a *App) matchSecret(sn *kube.ClusterSnapshot, sec kube.SecretItem) bool {
	return a.filterIndex(sn).matchSecret(sec)
}

func (a *App) matchEvent(sn *kube.ClusterSnapshot, ev kube.EventItem) bool {
	return a.filterIndex(sn).matchEvent(ev)
}

func (a *App) matchHelmRelease(sn *kube.ClusterSnapshot, r helm.ReleaseItem) bool {
	return a.filterIndex(sn).matchHelmRelease(r)
}

func scopeKindToK8sKind(scopeKind string) string {
	switch scopeKind {
	case "node":
		return "Node"
	case "deployment":
		return "Deployment"
	case "statefulset":
		return "StatefulSet"
	case "daemonset":
		return "DaemonSet"
	case "job":
		return "Job"
	case "cronjob":
		return "CronJob"
	case "service":
		return "Service"
	case "ingress":
		return "Ingress"
	case "gateway":
		return "Gateway"
	case "gatewayclass":
		return "GatewayClass"
	case "pvc":
		return "PersistentVolumeClaim"
	case "configmap":
		return "ConfigMap"
	case "secret":
		return "Secret"
	default:
		return ""
	}
}

func (a *App) scopeKindDisplayLabel(scopeKind string) string {
	switch scopeKind {
	case "node":
		return a.t("filter.kind.node")
	case "deployment":
		return "Deployment"
	case "statefulset":
		return "StatefulSet"
	case "daemonset":
		return "DaemonSet"
	case "job":
		return "Job"
	case "cronjob":
		return "CronJob"
	case "service":
		return "Service"
	case "ingress":
		return "Ingress"
	case "gateway":
		return "Gateway"
	case "gatewayclass":
		return "GatewayClass"
	case "pvc":
		return "PVC"
	case "configmap":
		return "ConfigMap"
	case "secret":
		return "Secret"
	case "helm":
		return a.t("filter.kind.helm")
	default:
		return scopeKind
	}
}

// drillDownFilter applies a smart scope filter (e.g. "deployment:api-gateway" or
// "node:worker-1"), adjusts namespace, remembers the return point for one-click Back,
// and navigates cleanly to targetSection.
func (a *App) drillDownFilter(scopeKind, ns, name string, targetSection int) {
	if scopeKind == "" || name == "" {
		return
	}
	tok := scopeKind + ":" + name
	// Preserve the original return point if drilling sequentially, or record a fresh one.
	if ret := a.drillReturn.Peek(); ret == nil {
		a.drillReturn.Set(&drillReturnState{
			Section:   a.section.Peek(),
			Namespace: a.namespace.Peek(),
			Search:    a.search.Peek(),
			Token:     tok,
		})
	} else {
		cp := *ret
		cp.Token = tok
		a.drillReturn.Set(&cp)
	}

	if ns != "" {
		a.namespace.Set(ns)
	} else {
		a.namespace.Set(a.t("ns.all"))
	}
	a.search.Set(tok)
	a.selectSection(targetSection)
	a.announce(a.tf("filter.activeLabel", a.scopeKindDisplayLabel(scopeKind), name))
}

func (a *App) drillDownGatewayClass(name string) {
	if name == "" {
		return
	}
	a.drillDownFilter("gatewayclass", "", name, sectionGateways)
	a.gwTab.Set(0)
}

func (a *App) clearSmartFilter() {
	ret := a.drillReturn.Peek()
	a.search.Set("")
	if ret != nil && ret.Namespace != "" {
		if isAllNamespaces(ret.Namespace) {
			a.namespace.Set(a.t("ns.all"))
		} else {
			a.namespace.Set(ret.Namespace)
		}
	}
	a.drillReturn.Set(nil)
}

func (a *App) returnFromDrillDown() {
	ret := a.drillReturn.Peek()
	if ret == nil {
		a.clearSmartFilter()
		return
	}
	a.drillReturn.Set(nil)
	a.search.Set(ret.Search)
	if isAllNamespaces(ret.Namespace) {
		a.namespace.Set(a.t("ns.all"))
	} else if ret.Namespace != "" {
		a.namespace.Set(ret.Namespace)
	}
	a.selectSection(ret.Section)
}

// activeFilterBannerView renders a slim dismissible filter bar at the top of the
// workspace whenever a smart filter token (such as node:worker-1 or deployment:api)
// is active in the global filter box.
func (a *App) activeFilterBannerView() {
	ui.Show(func() bool { return parseSmartQuery(a.search.Get()).HasScope() }, func() {
		ui.Row().
			Role(ui.RoleRegion).
			Label(a.t("a11y.activeFilter")).
			Style(s.Dynamic(func() s.Attr {
				bg := s.Palette.SurfaceHover
				if c := ui.Current(); c != nil {
					if th := c.Theme(); th != nil {
						bg = th.Resolve(s.Palette.Accent).Alpha(0.10)
					}
				}
				return s.Of(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(8),
					s.Padding(5, 10),
					s.Radius(7),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Accent),
					s.NoShrink(true),
				)
			})).
			Children(func() {
				ui.Icon(iconFilter).AccessHidden(true).Style(s.Size(13, 13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Text(func() string {
					q := parseSmartQuery(a.search.Get())
					val := q.ScopeValue
					if !isAllNamespaces(a.namespace.Get()) && q.ScopeKind != "node" && q.ScopeKind != "gatewayclass" {
						val = a.namespace.Get() + "/" + val
					}
					return a.tf("filter.activeLabel", a.scopeKindDisplayLabel(q.ScopeKind), val)
				}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true)).TooltipTruncated()

				ui.Show(func() bool {
					ret := a.drillReturn.Get()
					return ret != nil && ret.Section != a.section.Get()
				}, func() {
					ui.Button(a.t("filter.back")).Style(s.NoShrink(true)).OnClick(a.returnFromDrillDown)
				})

				ui.Button(a.t("filter.clear")).Style(s.NoShrink(true)).OnClick(a.clearSmartFilter)
			})
	})
}

func (a *App) matches(ns string, fields ...string) bool {
	if !a.matchesNS(ns) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		return matchesTerms(append([]string{strings.ToLower(q.ScopeValue)}, q.Terms...), fields...)
	}
	return matchesTerms(q.Terms, fields...)
}

func (a *App) matchesNS(ns string) bool {
	selNS := a.namespace.Get()
	return isAllNamespaces(selNS) || ns == "" || ns == selNS
}
