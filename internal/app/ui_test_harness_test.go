package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"
)

// uiViewportCase describes one device/breakpoint viewport used by responsive
// and mobile UI tests.
type uiViewportCase struct {
	Name string
	W, H float32
	Want layoutClass
}

// uiViewportCases is the shared viewport table for later test phases:
// common phones, a short landscape phone, a tablet, a desktop and the
// 600/900 breakpoint edges.
var uiViewportCases = []uiViewportCase{
	{Name: "small-phone", W: 360, H: 640, Want: layoutCompact},
	{Name: "phone", W: 393, H: 785, Want: layoutCompact},
	{Name: "large-phone", W: 412, H: 915, Want: layoutCompact},
	{Name: "phone-landscape", W: 915, H: 412, Want: layoutExpanded},
	{Name: "tablet-portrait", W: 768, H: 1024, Want: layoutMedium},
	{Name: "desktop", W: 1280, H: 820, Want: layoutExpanded},
	{Name: "edge-599-compact", W: 599, H: 800, Want: layoutCompact},
	{Name: "edge-600-medium", W: 600, H: 800, Want: layoutMedium},
	{Name: "edge-899-medium", W: 899, H: 800, Want: layoutMedium},
	{Name: "edge-900-expanded", W: 900, H: 800, Want: layoutExpanded},
}

// uiViewportCaseByName returns the named viewport case, failing t if absent.
func uiViewportCaseByName(t *testing.T, name string) uiViewportCase {
	t.Helper()
	for _, c := range uiViewportCases {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("unknown viewport case %q (want one of: see uiViewportCases)", name)
	return uiViewportCase{}
}

// newUIApp builds a test App with no client, autoRefresh disabled and English
// locked, and registers cleanup to stop watchers and cancel pending refreshes.
// Safe with a nil client: stopWatchers/cancelPendingRefresh are no-ops then.
func newUIApp(t *testing.T) *App {
	t.Helper()
	return newUIAppWithClients(t, nil, nil)
}

// newUIAppWithClients is newUIApp with an optional cluster/Helm client for
// tests that need one.
func newUIAppWithClients(t *testing.T, client *kube.Client, helmClient *helm.Client) *App {
	t.Helper()
	a := New(client, helmClient)
	a.autoRefresh.Set(false)
	a.language.Set("en")
	t.Cleanup(func() {
		a.stopWatchers()
		a.cancelPendingRefresh()
	})
	return a
}

// withMobileOS fakes isMobileOS for the duration of t, restoring the original
// in cleanup. Because it mutates a package global, tests using it must not
// call t.Parallel().
func withMobileOS(t *testing.T, mobile bool) {
	t.Helper()
	orig := isMobileOS
	isMobileOS = func() bool { return mobile }
	t.Cleanup(func() { isMobileOS = orig })
}

// withTerminalSupport fakes interactiveTerminalSupported for the duration of
// t, restoring the original in cleanup. Because it mutates a package global,
// tests using it must not call t.Parallel().
func withTerminalSupport(t *testing.T, supported bool) {
	t.Helper()
	orig := interactiveTerminalSupported
	interactiveTerminalSupported = func() bool { return supported }
	t.Cleanup(func() { interactiveTerminalSupported = orig })
}

// populateRichTestSnapshot fills a.snapshot (and Helm/port-forward lists)
// with representative resources so later mobile tests can render populated
// views without duplicating fixture code. Based on
// TestNativeUIViewsAndReactivity's fixture.
func populateRichTestSnapshot(a *App) {
	now := time.Now()
	secRaw := `{"kind":"Secret","type":"Opaque","metadata":{"name":"app-secret","namespace":"default"},"data":{"token":"` + "dG9wLXNlY3JldC10b2s=" + `"}}`
	cmRaw := `{"kind":"ConfigMap","metadata":{"name":"app-cm","namespace":"default"},"data":{"LOG_LEVEL":"debug"}}`
	crdItem := kube.CRDItem{Name: "certificates.cert-manager.io", Group: "cert-manager.io", Version: "v1", Kind: "Certificate", Plural: "certificates", Scope: "Namespaced", CreatedAt: now, Age: "1d", RawJSON: `{"kind":"CustomResourceDefinition"}`}

	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces:          []string{"All Namespaces", "default", "monitoring"},
		FetchedAt:           now,
		Nodes:               []kube.NodeItem{{Name: "worker-1", Status: "Ready", Roles: "worker", CPU: "8", Memory: "16.0 Gi", Version: "v1.32.0", InternalIP: "10.0.0.2", OSImage: "Linux", CreatedAt: now, Age: "1d", RawJSON: `{"kind":"Node"}`}},
		Pods:                []kube.PodItem{{Name: "broken-job-0", Namespace: "monitoring", Status: "CrashLoopBackOff", Ready: "0/1", Restarts: 7, NodeName: "worker-1", PodIP: "10.244.0.11", ContainersCSV: "worker", CreatedAt: now, Age: "15m", RawJSON: `{"kind":"Pod"}`}},
		Deployments:         []kube.DeploymentItem{{Name: "api-server", Namespace: "default", Ready: "2/2", ReadyReplicas: 2, DesiredReplicas: 2, UpToDate: 2, Available: 2, CreatedAt: now, Age: "6h", RawJSON: `{"kind":"Deployment"}`}},
		StatefulSets:        []kube.StatefulSetItem{{Name: "postgres", Namespace: "default", Ready: "2/2", ReadyReplicas: 2, DesiredReplicas: 2, CreatedAt: now, Age: "2d", RawJSON: `{"kind":"StatefulSet"}`}},
		DaemonSets:          []kube.DaemonSetItem{{Name: "node-exporter", Namespace: "monitoring", Desired: 3, Current: 3, Ready: 3, Available: 3, NodeSelector: "kubernetes.io/os=linux", CreatedAt: now, Age: "5d", RawJSON: `{"kind":"DaemonSet"}`}},
		Jobs:                []kube.JobItem{{Name: "db-seed", Namespace: "default", Status: "Complete", Completions: "1/1", Succeeded: 1, TargetCompletions: 1, Duration: "14s", CreatedAt: now, Age: "1h", RawJSON: `{"kind":"Job"}`}},
		CronJobs:            []kube.CronJobItem{{Name: "cleanup", Namespace: "default", Schedule: "*/15 * * * *", Suspend: false, Active: 0, LastSchedule: "5m", CreatedAt: now, Age: "3d", RawJSON: `{"kind":"CronJob"}`}},
		Services:            []kube.ServiceItem{{Name: "api-svc", Namespace: "default", Type: "ClusterIP", ClusterIP: "10.96.1.5", ExternalIP: "<none>", Ports: "443/TCP", CreatedAt: now, Age: "6h", RawJSON: `{"kind":"Service","spec":{"ports":[{"port":443}]}}`}},
		Ingresses:           []kube.IngressItem{{Name: "api-ing", Namespace: "default", Class: "nginx", Hosts: "api.example.com", Address: "203.0.113.5", Ports: "80, 443", CreatedAt: now, Age: "6h", RawJSON: `{"kind":"Ingress"}`}},
		GatewayAPIInstalled: true,
		Gateways:            []kube.GatewayItem{{Name: "prod-gw", Namespace: "default", Class: "envoy", Listeners: "80/HTTP, 443/HTTPS", Addresses: "203.0.113.9", AttachedRoutes: 2, Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "4h", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"Gateway"}`}},
		GatewayRoutes:       []kube.GatewayRouteItem{{Key: "HTTPRoute/default/api-route", Kind: "HTTPRoute", Name: "api-route", Namespace: "default", ParentRefs: "prod-gw:https", Hostnames: "api.example.com", Backends: "api-svc:443", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "4h", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"HTTPRoute"}`}},
		GatewayClasses:      []kube.GatewayClassItem{{Name: "envoy", Controller: "gateway.envoyproxy.io/gatewayclass-controller", Description: "Envoy Gateway", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "2d", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"GatewayClass"}`}},
		PVCs:                []kube.PVCItem{{Name: "pg-pvc", Namespace: "default", Status: "Bound", Volume: "pv-1", Capacity: "20Gi", AccessModes: "RWO", StorageClass: "gp3", CreatedAt: now, Age: "2d", RawJSON: `{"kind":"PersistentVolumeClaim"}`}},
		ConfigMaps:          []kube.ConfigMapItem{{Name: "app-cm", Namespace: "default", KeysCount: 1, KeysPreview: "LOG_LEVEL", CreatedAt: now, Age: "1d", RawJSON: cmRaw}},
		Secrets:             []kube.SecretItem{{Name: "app-secret", Namespace: "default", Type: "Opaque", KeysCount: 1, KeysPreview: "token", CreatedAt: now, Age: "1d", RawJSON: secRaw}},
		CRDs:                []kube.CRDItem{crdItem},
		Events:              []kube.EventItem{{Key: "ev-1", Type: "Warning", Reason: "BackOff", Namespace: "monitoring", Object: "Pod/broken-job-0", Count: 7, Message: "Back-off restarting container", Timestamp: now, Age: "1m", RawJSON: `{"kind":"Event"}`}},
	})
	rels := []helm.ReleaseItem{
		{Name: "prometheus", Namespace: "monitoring", Revision: 3, Status: "deployed", Chart: "kube-prometheus-stack-65.0.0", AppVersion: "v0.77.1", Description: "Upgrade complete", UpdatedAt: now, Age: "3h"},
	}
	a.helmUI.releases.Set(&rels)
	pfs := []kube.PortForwardItem{
		{ID: "pf-1", TargetKind: "Service", Namespace: "default", TargetName: "api-svc", PodName: "api-server-1", LocalPort: 8443, RemotePort: 443, Status: "Active", StartedAt: now},
	}
	a.pf.items.Set(&pfs)
}

// assertRectWithinViewport fails t when rect exceeds the viewport bounds,
// allowing a 1 DIP tolerance (matching existing responsive tests' w+1 checks).
func assertRectWithinViewport(t *testing.T, what string, rect ui.Rect, w, h float32) {
	t.Helper()
	if rect.X+rect.W > w+1 || rect.Y+rect.H > h+1 || rect.X < -1 || rect.Y < -1 {
		t.Fatalf("%s overflows viewport %.0fx%.0f: %+v", what, w, h, rect)
	}
}

// assertMinTouchTarget fails t when rect's width or height is below min DIPs.
func assertMinTouchTarget(t *testing.T, what string, rect ui.Rect, min float32) {
	t.Helper()
	if rect.W < min || rect.H < min {
		t.Fatalf("%s touch target smaller than %.0fx%.0f DIP: %+v", what, min, min, rect)
	}
}

// assertNoUntracked fails t when tester observed untracked reactive reads.
func assertNoUntracked(t *testing.T, tester *ui.Tester) {
	t.Helper()
	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
}

// requireAccessByRole returns the accessible element with the given role and
// name, failing t with a helpful message when none is found.
func requireAccessByRole(t *testing.T, tester *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tester.AccessByRole(role, name)
	if !ok {
		var names []string
		for _, ai := range tester.AccessAll() {
			if ai.Role == role {
				names = append(names, ai.Name)
			}
		}
		t.Fatalf("expected accessible element role=%v name=%q; %v elements with that role: %v", role, name, role, names)
	}
	return info
}

// TestMobileUITestHarness smoke-exercises the shared harness: the viewport
// table renders with the expected layout class, no untracked reads occur, the
// capability toggles restore their originals, and the rich snapshot populates
// rendered views.
func TestMobileUITestHarness(t *testing.T) {
	// 1. Viewport table renders each case with the expected layout class.
	for _, tc := range uiViewportCases {
		t.Run(tc.Name, func(t *testing.T) {
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			if got := ui.Untrack(a.layoutSizeClass); got != tc.Want {
				t.Fatalf("layoutSizeClass at %.0fx%.0f = %v, want %v", tc.W, tc.H, got, tc.Want)
			}
			assertNoUntracked(t, tester)
		})
	}

	// 2. Capability toggles take effect during t and restore after cleanup.
	origMobile := isMobileOS
	origTerm := interactiveTerminalSupported
	t.Run("capabilities", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, false)
		if !isMobileOS() {
			t.Fatalf("expected isMobileOS to report true")
		}
		if interactiveTerminalSupported() {
			t.Fatalf("expected interactiveTerminalSupported to report false")
		}
	})
	if reflect.ValueOf(isMobileOS).Pointer() != reflect.ValueOf(origMobile).Pointer() ||
		reflect.ValueOf(interactiveTerminalSupported).Pointer() != reflect.ValueOf(origTerm).Pointer() {
		t.Fatalf("capability toggles did not restore originals after cleanup")
	}

	// 3. Rich snapshot populates rendered sections without untracked reads.
	a := newUIApp(t)
	populateRichTestSnapshot(a)
	a.section.Set(sectionPods)
	tester := ui.NewTester(a.View, 412, 915)
	defer tester.Close()
	tester.Frame()

	if !tester.HasText("broken-job-0") {
		t.Fatalf("expected Pods section to render pod name from rich snapshot")
	}
	assertNoUntracked(t, tester)

	// 4. Assertion helpers behave on a rendered element.
	podsTable := requireAccessByRole(t, tester, ui.RoleTable, "Pods")
	assertRectWithinViewport(t, "Pods table", podsTable.Bounds, 412, 915)
}
