package app

import (
	"testing"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"
)

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSmartQueryParsing(t *testing.T) {
	cases := []struct {
		raw            string
		wantScopeKind  string
		wantScopeValue string
		wantTerms      []string
	}{
		{"", "", "", nil},
		{"   ", "", "", nil},
		{"nginx", "", "", []string{"nginx"}},
		{"Nginx Ingress", "", "", []string{"nginx", "ingress"}},
		{"deployment:api-gateway", "deployment", "api-gateway", nil},
		{"Deployment:Api-Gateway", "deployment", "Api-Gateway", nil},
		{"deploy:api", "deployment", "api", nil},
		{"sts:postgres", "statefulset", "postgres", nil},
		{"cj:cleanup", "cronjob", "cleanup", nil},
		{"svc:api-svc", "service", "api-svc", nil},
		{"ing:api-ing", "ingress", "api-ing", nil},
		{"gw:prod-gw", "gateway", "prod-gw", nil},
		{"gc:envoy", "gatewayclass", "envoy", nil},
		{"pvc:pg-pvc", "pvc", "pg-pvc", nil},
		{"cm:app-cm", "configmap", "app-cm", nil},
		{"secret:app-secret", "secret", "app-secret", nil},
		{"helm:prometheus", "helm", "prometheus", nil},
		{"release:prometheus", "helm", "prometheus", nil},
		{"node:worker-1", "node", "worker-1", nil},
		// Unknown scope falls back to a free-text term.
		{"namespace:default", "", "", []string{"namespace:default"}},
		{"deployment:api nginx", "deployment", "api", []string{"nginx"}},
		{"deployment:api nginx error", "deployment", "api", []string{"nginx", "error"}},
		// CJK / unicode terms.
		{"工作负载", "", "", []string{"工作负载"}},
	}
	for _, tc := range cases {
		q := parseSmartQuery(tc.raw)
		if q.ScopeKind != tc.wantScopeKind || q.ScopeValue != tc.wantScopeValue {
			t.Errorf("parseSmartQuery(%q) scope=%q:%q want %q:%q", tc.raw, q.ScopeKind, q.ScopeValue, tc.wantScopeKind, tc.wantScopeValue)
		}
		if !equalStrings(q.Terms, tc.wantTerms) {
			t.Errorf("parseSmartQuery(%q) terms=%v want %v", tc.raw, q.Terms, tc.wantTerms)
		}
	}
}

func FuzzParseSmartQuery(f *testing.F) {
	seeds := []string{"", "nginx", "deployment:api", "node:worker-1", "Deployment:Api-Gateway nginx",
		"namespace:default", "a b c", "工作负载", "::", ":", "helm:prometheus", "deploy:api svc:web"}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		q := parseSmartQuery(raw)
		// Must not panic; Token() must be consistent with HasScope().
		if q.Token() != "" && !q.HasScope() {
			t.Fatalf("Token() non-empty without scope for %q", raw)
		}
		if q.HasScope() && q.Token() != q.ScopeKind+":"+q.ScopeValue {
			t.Fatalf("Token() mismatch for %q", raw)
		}
	})
}

func testFilterSnapshot() *kube.ClusterSnapshot {
	now := time.Now()
	return &kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default", "monitoring"},
		FetchedAt:  now,
		Pods: []kube.PodItem{
			{Name: "api-1", Namespace: "default", Status: "Running", NodeName: "node-1", PodIP: "10.0.0.1",
				LabelsKV: "app=api\n tier=web", OwnerKind: "", OwnerName: "", CreatedAt: now, Age: "1h", RawJSON: `{}`},
			{Name: "api-2", Namespace: "default", Status: "Running", NodeName: "node-2", PodIP: "10.0.0.2",
				LabelsKV: "app=api", OwnerKind: "", OwnerName: "", CreatedAt: now, Age: "1h", RawJSON: `{}`},
			{Name: "postgres-0", Namespace: "default", Status: "Running", NodeName: "node-1", PodIP: "10.0.0.3",
				LabelsKV: "app=postgres", OwnerKind: "StatefulSet", OwnerName: "postgres", CreatedAt: now, Age: "2d", RawJSON: `{}`},
			{Name: "other-ns-pod", Namespace: "monitoring", Status: "Running", NodeName: "node-1", PodIP: "10.0.1.1",
				LabelsKV: "app=api", OwnerKind: "", OwnerName: "", CreatedAt: now, Age: "1h", RawJSON: `{}`},
		},
		Deployments: []kube.DeploymentItem{
			{Name: "api", Namespace: "default", Ready: "2/2", DesiredReplicas: 2, SelectorKV: "app=api",
				CreatedAt: now, Age: "6h", RawJSON: `{}`},
			{Name: "other", Namespace: "monitoring", Ready: "1/1", DesiredReplicas: 1, SelectorKV: "app=other",
				CreatedAt: now, Age: "1h", RawJSON: `{}`},
		},
		StatefulSets: []kube.StatefulSetItem{
			{Name: "postgres", Namespace: "default", Ready: "1/1", DesiredReplicas: 1, SelectorKV: "app=postgres",
				CreatedAt: now, Age: "2d", RawJSON: `{}`},
		},
		Services: []kube.ServiceItem{
			{Name: "api-svc", Namespace: "default", Type: "ClusterIP", ClusterIP: "10.96.1.5", Ports: "80/TCP",
				SelectorKV: "app=api", CreatedAt: now, Age: "6h", RawJSON: `{}`},
		},
		Jobs: []kube.JobItem{
			{Name: "db-seed", Namespace: "default", Status: "Complete", OwnerKind: "CronJob", OwnerName: "cleanup",
				CreatedAt: now, Age: "1h", RawJSON: `{}`},
		},
		CronJobs: []kube.CronJobItem{
			{Name: "cleanup", Namespace: "default", Schedule: "*/15 * * * *", Suspend: false,
				CreatedAt: now, Age: "3d", RawJSON: `{}`},
		},
		Events: []kube.EventItem{
			{Key: "ev-1", Type: "Warning", Reason: "BackOff", Namespace: "default", Object: "Pod/api-1",
				InvolvedKind: "Pod", InvolvedName: "api-1", InvolvedNS: "default", Count: 7, Message: "Back-off",
				Timestamp: now, Age: "1m", RawJSON: `{}`},
		},
	}
}

func TestSmartFilterScopedMatching(t *testing.T) {
	sn := testFilterSnapshot()

	// Namespace scoping: only default-ns pods match when ns=default.
	idx := buildSmartFilterIndex(sn, "default", "")
	if !idx.matchPod(sn.Pods[0]) {
		t.Errorf("expected api-1 (default ns) to match in default scope")
	}
	if idx.matchPod(sn.Pods[3]) {
		t.Errorf("expected monitoring pod to not match in default ns scope")
	}

	// Free-text status keyword matches across namespaces.
	idx = buildSmartFilterIndex(sn, "", "running")
	if !idx.matchPod(sn.Pods[0]) {
		t.Errorf("expected running pod to match 'running' term")
	}

	// Relationship scope: deployment:api scopes to its pods.
	idx = buildSmartFilterIndex(sn, "", "deployment:api")
	if !idx.hasScopedPod("default", "api-1") {
		t.Errorf("expected api-1 to be scoped under deployment:api")
	}
	if !idx.matchDeployment(sn.Deployments[0]) {
		t.Errorf("expected deployment api to match deployment:api scope")
	}
	if idx.matchDeployment(sn.Deployments[1]) {
		t.Errorf("expected deployment other to not match deployment:api scope")
	}

	// Service scope via label selector.
	idx = buildSmartFilterIndex(sn, "", "service:api-svc")
	if !idx.hasScopedPod("default", "api-1") {
		t.Errorf("expected api-1 to be scoped under service:api-svc")
	}
	if !idx.matchService(sn.Services[0]) {
		t.Errorf("expected service api-svc to match service:api-svc scope")
	}

	// CronJob scope: its Jobs match.
	idx = buildSmartFilterIndex(sn, "", "cronjob:cleanup")
	if !idx.matchJob(sn.Jobs[0]) {
		t.Errorf("expected db-seed job to match cronjob:cleanup scope")
	}
}

func TestResourceRelationshipHelpers(t *testing.T) {
	now := time.Now()
	dep := kube.DeploymentItem{Name: "api", Namespace: "default", SelectorKV: "app=api", CreatedAt: now, RawJSON: `{}`}
	podLabeled := kube.PodItem{Name: "api-1", Namespace: "default", LabelsKV: "app=api\n tier=web", OwnerKind: "", OwnerName: "", CreatedAt: now, RawJSON: `{}`}
	podOwnerRS := kube.PodItem{Name: "rs-1", Namespace: "default", LabelsKV: "", OwnerKind: "ReplicaSet", OwnerName: "api-abc", CreatedAt: now, RawJSON: `{}`}
	podOtherNS := kube.PodItem{Name: "api-1", Namespace: "monitoring", LabelsKV: "app=api", OwnerKind: "", OwnerName: "", CreatedAt: now, RawJSON: `{}`}
	depOther := kube.DeploymentItem{Name: "other", Namespace: "default", SelectorKV: "app=other", CreatedAt: now, RawJSON: `{}`}

	if !podBelongsToDeployment(podLabeled, dep) {
		t.Errorf("expected labeled pod to belong to deployment")
	}
	if podBelongsToDeployment(podOtherNS, dep) {
		t.Errorf("expected namespace mismatch to reject deployment ownership")
	}
	if !podBelongsToDeployment(podOwnerRS, dep) {
		t.Errorf("expected ReplicaSet-owned pod with name prefix to belong to deployment")
	}
	if podBelongsToDeployment(podLabeled, depOther) {
		t.Errorf("expected app=api pod to not belong to app=other deployment")
	}

	sts := kube.StatefulSetItem{Name: "postgres", Namespace: "default", SelectorKV: "app=postgres", CreatedAt: now, RawJSON: `{}`}
	podSTS := kube.PodItem{Name: "postgres-0", Namespace: "default", OwnerKind: "StatefulSet", OwnerName: "postgres", LabelsKV: "app=postgres", CreatedAt: now, RawJSON: `{}`}
	podNoOwner := kube.PodItem{Name: "postgres-1", Namespace: "default", OwnerKind: "", LabelsKV: "", CreatedAt: now, RawJSON: `{}`}

	if !podBelongsToStatefulSet(podSTS, sts) {
		t.Errorf("expected StatefulSet-owned pod to belong")
	}
	if !podBelongsToStatefulSet(podNoOwner, sts) {
		t.Errorf("expected name-prefix pod to belong to StatefulSet")
	}

	ds := kube.DaemonSetItem{Name: "node-exporter", Namespace: "default", SelectorKV: "app=node-exporter", CreatedAt: now, RawJSON: `{}`}
	podDS := kube.PodItem{Name: "ds-1", Namespace: "default", OwnerKind: "DaemonSet", OwnerName: "node-exporter", CreatedAt: now, RawJSON: `{}`}
	if !podBelongsToDaemonSet(podDS, ds) {
		t.Errorf("expected DaemonSet-owned pod to belong")
	}

	job := kube.JobItem{Name: "db-seed", Namespace: "default", SelectorKV: "app=db-seed", CreatedAt: now, RawJSON: `{}`}
	podJob := kube.PodItem{Name: "db-seed-0", Namespace: "default", OwnerKind: "Job", OwnerName: "db-seed", CreatedAt: now, RawJSON: `{}`}
	if !podBelongsToJob(podJob, job) {
		t.Errorf("expected Job-owned pod to belong")
	}

	cjJob := kube.JobItem{Name: "cleanup-123", Namespace: "default", OwnerKind: "CronJob", OwnerName: "cleanup", CreatedAt: now, RawJSON: `{}`}
	if !jobBelongsToCronJob(cjJob, "cleanup") {
		t.Errorf("expected CronJob-owned job to belong")
	}
	jobNoOwner := kube.JobItem{Name: "cleanup-456", Namespace: "default", OwnerKind: "", OwnerName: "", CreatedAt: now, RawJSON: `{}`}
	if !jobBelongsToCronJob(jobNoOwner, "cleanup") {
		t.Errorf("expected name-prefix job to belong to CronJob")
	}
	if jobBelongsToCronJob(jobNoOwner, "other") {
		t.Errorf("expected job to not belong to another CronJob")
	}

	svc := kube.ServiceItem{Name: "api-svc", Namespace: "default", SelectorKV: "app=api", CreatedAt: now, RawJSON: `{}`}
	if !podMatchesService(podLabeled, svc) {
		t.Errorf("expected labeled pod to match service")
	}
	if podMatchesService(podOtherNS, svc) {
		t.Errorf("expected namespace mismatch pod to not match service")
	}

	// eventInvolvedTuple: direct involved fields.
	ev := kube.EventItem{InvolvedKind: "Pod", InvolvedName: "api-1", InvolvedNS: "default", Namespace: "default", Object: ""}
	kind, ns, name := eventInvolvedTuple(ev)
	if kind != "Pod" || name != "api-1" || ns != "default" {
		t.Errorf("eventInvolvedTuple direct = %q/%q/%q want Pod/api-1/default", kind, name, ns)
	}
	// eventInvolvedTuple: Object fallback.
	ev2 := kube.EventItem{Object: "Deployment/my-dep", InvolvedKind: "", InvolvedName: "", InvolvedNS: "", Namespace: ""}
	kind, ns, name = eventInvolvedTuple(ev2)
	if kind != "Deployment" || name != "my-dep" || ns != "" {
		t.Errorf("eventInvolvedTuple fallback = %q/%q/%q want Deployment/my-dep/\"\"", kind, name, ns)
	}
}
