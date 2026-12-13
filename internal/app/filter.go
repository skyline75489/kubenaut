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

func matchesTerms(terms []string, fields ...string) bool {
	if len(terms) == 0 {
		return true
	}
	for _, term := range terms {
		matched := false
		for _, f := range fields {
			if strings.Contains(strings.ToLower(f), term) {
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

func refListContainsName(refs, target string) bool {
	if refs == "" || refs == "<none>" || target == "" {
		return false
	}
	for _, entry := range strings.Split(refs, ",") {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		// Strip optional ":port" / ":sectionName" suffix and optional "namespace/" prefix.
		if base, _, ok := strings.Cut(e, ":"); ok {
			e = base
		}
		if _, name, ok := strings.Cut(e, "/"); ok {
			e = name
		}
		if e == target {
			return true
		}
	}
	return false
}

func (a *App) podMatchesScope(sn *kube.ClusterSnapshot, p kube.PodItem, q smartQuery) bool {
	val := q.ScopeValue
	switch q.ScopeKind {
	case "node":
		return p.NodeName == val
	case "deployment":
		matchedDep := false
		for _, d := range sn.Deployments {
			if d.Name == val && (d.Namespace == p.Namespace || d.Namespace == "") {
				matchedDep = true
				if podBelongsToDeployment(p, d) {
					return true
				}
			}
		}
		if matchedDep {
			return false
		}
		if p.OwnerKind == "ReplicaSet" {
			return strings.HasPrefix(p.OwnerName, val+"-")
		}
		return strings.HasPrefix(p.Name, val+"-")
	case "statefulset":
		matchedSTS := false
		for _, st := range sn.StatefulSets {
			if st.Name == val && (st.Namespace == p.Namespace || st.Namespace == "") {
				matchedSTS = true
				if podBelongsToStatefulSet(p, st) {
					return true
				}
			}
		}
		if matchedSTS {
			return false
		}
		return (p.OwnerKind == "StatefulSet" && p.OwnerName == val) || strings.HasPrefix(p.Name, val+"-")
	case "daemonset":
		matchedDS := false
		for _, ds := range sn.DaemonSets {
			if ds.Name == val && (ds.Namespace == p.Namespace || ds.Namespace == "") {
				matchedDS = true
				if podBelongsToDaemonSet(p, ds) {
					return true
				}
			}
		}
		if matchedDS {
			return false
		}
		return (p.OwnerKind == "DaemonSet" && p.OwnerName == val) || strings.HasPrefix(p.Name, val+"-")
	case "job":
		matchedJob := false
		for _, j := range sn.Jobs {
			if j.Name == val && (j.Namespace == p.Namespace || j.Namespace == "") {
				matchedJob = true
				if podBelongsToJob(p, j) {
					return true
				}
			}
		}
		if matchedJob {
			return false
		}
		return (p.OwnerKind == "Job" && p.OwnerName == val) || strings.HasPrefix(p.Name, val+"-")
	case "cronjob":
		for _, j := range sn.Jobs {
			if j.Namespace == p.Namespace && jobBelongsToCronJob(j, val) && podBelongsToJob(p, j) {
				return true
			}
		}
		return strings.HasPrefix(p.Name, val+"-")
	case "service":
		for _, sv := range sn.Services {
			if sv.Name == val && (sv.Namespace == p.Namespace || sv.Namespace == "") {
				if podMatchesService(p, sv) {
					return true
				}
			}
		}
		return false
	case "ingress":
		for _, ing := range sn.Ingresses {
			if ing.Name == val && (ing.Namespace == p.Namespace || ing.Namespace == "") {
				for _, sv := range sn.Services {
					if sv.Namespace == ing.Namespace && kube.CSVContains(ing.BackendsCSV, sv.Name) && podMatchesService(p, sv) {
						return true
					}
				}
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

func (a *App) anyScopedPod(sn *kube.ClusterSnapshot, q smartQuery, pred func(kube.PodItem) bool) bool {
	for _, p := range sn.Pods {
		if a.matchesNS(p.Namespace) && a.podMatchesScope(sn, p, q) && pred(p) {
			return true
		}
	}
	return false
}

func (a *App) matchNode(sn *kube.ClusterSnapshot, n kube.NodeItem) bool {
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "node":
			if n.Name != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return p.NodeName == n.Name }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, n.Name, n.Status, n.Roles, n.InternalIP, n.OSImage, n.Version)
}

func (a *App) matchPod(sn *kube.ClusterSnapshot, p kube.PodItem) bool {
	if !a.matchesNS(p.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() && !a.podMatchesScope(sn, p, q) {
		return false
	}
	return matchesTerms(q.Terms, p.Name, p.Namespace, p.Status, p.NodeName, p.PodIP)
}

func (a *App) matchDeployment(sn *kube.ClusterSnapshot, d kube.DeploymentItem) bool {
	if !a.matchesNS(d.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "deployment":
			if d.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if d.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return podBelongsToDeployment(p, d) }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, d.Name, d.Namespace, d.Ready)
}

func (a *App) matchStatefulSet(sn *kube.ClusterSnapshot, st kube.StatefulSetItem) bool {
	if !a.matchesNS(st.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "statefulset":
			if st.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if st.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return podBelongsToStatefulSet(p, st) }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, st.Name, st.Namespace, st.Ready)
}

func (a *App) matchDaemonSet(sn *kube.ClusterSnapshot, ds kube.DaemonSetItem) bool {
	if !a.matchesNS(ds.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "daemonset":
			if ds.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if ds.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return podBelongsToDaemonSet(p, ds) }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, ds.Name, ds.Namespace, ds.NodeSelector)
}

func (a *App) matchJob(sn *kube.ClusterSnapshot, j kube.JobItem) bool {
	if !a.matchesNS(j.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "job":
			if j.Name != q.ScopeValue {
				return false
			}
		case "cronjob":
			if !jobBelongsToCronJob(j, q.ScopeValue) {
				return false
			}
		case "helm":
			if j.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return podBelongsToJob(p, j) }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, j.Name, j.Namespace, j.Status)
}

func (a *App) matchCronJob(sn *kube.ClusterSnapshot, cj kube.CronJobItem) bool {
	if !a.matchesNS(cj.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "cronjob":
			if cj.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if cj.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			found := false
			for _, j := range sn.Jobs {
				if j.Namespace == cj.Namespace && jobBelongsToCronJob(j, cj.Name) && a.matchJob(sn, j) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, cj.Name, cj.Namespace, cj.Schedule)
}

func (a *App) matchService(sn *kube.ClusterSnapshot, sv kube.ServiceItem) bool {
	if !a.matchesNS(sv.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "service":
			if sv.Name != q.ScopeValue {
				return false
			}
		case "ingress":
			matched := false
			for _, ing := range sn.Ingresses {
				if ing.Name == q.ScopeValue && ing.Namespace == sv.Namespace && kube.CSVContains(ing.BackendsCSV, sv.Name) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		case "gateway":
			matched := false
			for _, rt := range sn.GatewayRoutes {
				if refListContainsName(rt.ParentRefs, q.ScopeValue) && refListContainsName(rt.Backends, sv.Name) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		case "helm":
			if sv.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool { return podMatchesService(p, sv) }) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, sv.Name, sv.Namespace, sv.Type, sv.ClusterIP, sv.ExternalIP, sv.Ports)
}

func (a *App) matchIngress(sn *kube.ClusterSnapshot, ing kube.IngressItem) bool {
	if !a.matchesNS(ing.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "ingress":
			if ing.Name != q.ScopeValue {
				return false
			}
		case "service":
			if !kube.CSVContains(ing.BackendsCSV, q.ScopeValue) {
				return false
			}
		case "helm":
			if ing.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			matched := false
			for _, sv := range sn.Services {
				if sv.Namespace == ing.Namespace && kube.CSVContains(ing.BackendsCSV, sv.Name) && a.matchService(sn, sv) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, ing.Name, ing.Namespace, ing.Class, ing.Hosts, ing.Address)
}

func (a *App) matchGateway(sn *kube.ClusterSnapshot, gw kube.GatewayItem) bool {
	if !a.matchesNS(gw.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "gateway":
			if gw.Name != q.ScopeValue {
				return false
			}
		case "gatewayclass":
			if gw.Class != q.ScopeValue {
				return false
			}
		case "helm":
			if gw.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(q.Terms, gw.Name, gw.Namespace, gw.Class, gw.Listeners, gw.Addresses, gw.Status)
}

func (a *App) matchGatewayRoute(sn *kube.ClusterSnapshot, rt kube.GatewayRouteItem) bool {
	if !a.matchesNS(rt.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "gateway":
			if !refListContainsName(rt.ParentRefs, q.ScopeValue) {
				return false
			}
		case "gatewayclass":
			matched := false
			for _, gw := range sn.Gateways {
				if gw.Class == q.ScopeValue && refListContainsName(rt.ParentRefs, gw.Name) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		case "service":
			if !refListContainsName(rt.Backends, q.ScopeValue) {
				return false
			}
		case "helm":
			if rt.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(q.Terms, rt.Kind, rt.Name, rt.Namespace, rt.ParentRefs, rt.Hostnames, rt.Backends, rt.Status)
}

func (a *App) matchGatewayClass(_ *kube.ClusterSnapshot, gc kube.GatewayClassItem) bool {
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "gatewayclass":
			if gc.Name != q.ScopeValue {
				return false
			}
		default:
			return false
		}
	}
	return matchesTerms(q.Terms, gc.Name, gc.Controller, gc.Description, gc.Status)
}

func (a *App) matchPortForward(sn *kube.ClusterSnapshot, pf kube.PortForwardItem) bool {
	if !a.matchesNS(pf.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "service":
			if !(strings.EqualFold(pf.TargetKind, "Service") && pf.TargetName == q.ScopeValue) {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool {
				return p.Namespace == pf.Namespace && (p.Name == pf.PodName || (strings.EqualFold(pf.TargetKind, "Pod") && p.Name == pf.TargetName))
			}) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, pf.TargetKind, pf.Namespace, pf.TargetName, pf.PodName, pf.Status, pf.LocalAddress())
}

func (a *App) matchPVC(sn *kube.ClusterSnapshot, pvc kube.PVCItem) bool {
	if !a.matchesNS(pvc.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "pvc":
			if pvc.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if pvc.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool {
				return p.Namespace == pvc.Namespace && kube.CSVContains(p.PVCsCSV, pvc.Name)
			}) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, pvc.Name, pvc.Namespace, pvc.Status, pvc.Volume, pvc.StorageClass, pvc.Capacity)
}

func (a *App) matchConfigMap(sn *kube.ClusterSnapshot, cm kube.ConfigMapItem) bool {
	if !a.matchesNS(cm.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "configmap":
			if cm.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if cm.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool {
				return p.Namespace == cm.Namespace && kube.CSVContains(p.ConfigMapsCSV, cm.Name)
			}) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, cm.Name, cm.Namespace, cm.KeysPreview)
}

func (a *App) matchSecret(sn *kube.ClusterSnapshot, sec kube.SecretItem) bool {
	if !a.matchesNS(sec.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		switch q.ScopeKind {
		case "secret":
			if sec.Name != q.ScopeValue {
				return false
			}
		case "helm":
			if sec.HelmRelease != q.ScopeValue {
				return false
			}
		default:
			if !a.anyScopedPod(sn, q, func(p kube.PodItem) bool {
				return p.Namespace == sec.Namespace && kube.CSVContains(p.SecretsCSV, sec.Name)
			}) {
				return false
			}
		}
	}
	return matchesTerms(q.Terms, sec.Name, sec.Namespace, sec.Type, sec.KeysPreview)
}

func (a *App) matchEvent(sn *kube.ClusterSnapshot, ev kube.EventItem) bool {
	if !a.matchesNS(ev.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		directKind := scopeKindToK8sKind(q.ScopeKind)
		directNS := ""
		if !isAllNamespaces(a.namespace.Get()) && directKind != "Node" && directKind != "GatewayClass" {
			directNS = a.namespace.Get()
		}
		matched := directKind != "" && kube.EventMatchesResource(ev, directKind, directNS, q.ScopeValue)
		if !matched {
			matched = a.anyScopedPod(sn, q, func(p kube.PodItem) bool {
				return kube.EventMatchesResource(ev, "Pod", p.Namespace, p.Name)
			})
		}
		if !matched && q.ScopeKind == "cronjob" {
			for _, j := range sn.Jobs {
				if a.matchesNS(j.Namespace) && jobBelongsToCronJob(j, q.ScopeValue) && kube.EventMatchesResource(ev, "Job", j.Namespace, j.Name) {
					matched = true
					break
				}
			}
		}
		if !matched {
			return false
		}
	}
	return matchesTerms(q.Terms, ev.Type, ev.Reason, ev.Namespace, ev.Object, ev.Message)
}

func (a *App) matchHelmRelease(_ *kube.ClusterSnapshot, r helm.ReleaseItem) bool {
	if !a.matchesNS(r.Namespace) {
		return false
	}
	q := parseSmartQuery(a.search.Get())
	if q.HasScope() {
		if q.ScopeKind != "helm" || r.Name != q.ScopeValue {
			return false
		}
	}
	return matchesTerms(q.Terms, r.Name, r.Namespace, r.Status, r.Chart, r.AppVersion, r.Description)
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
