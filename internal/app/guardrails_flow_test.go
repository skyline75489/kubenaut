package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestConfirmDialogFlowFlags(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("prod-eu-1")
	a.activeServer.Set("https://k8s.prod.example.com:6443")
	a.protectedContexts.Set("*prod*")

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	// Each confirm* wrapper must populate Destructive / RequireText / ContextName /
	// ContextServer according to computeConfirmRequireText.
	a.confirmRestartWorkload("Deployment", "default", "web")
	if d := a.dialogs.confirm.data; d.Destructive != true || d.RequireText != "prod-eu-1" ||
		d.ContextName != "prod-eu-1" || d.ContextServer != "https://k8s.prod.example.com:6443" {
		t.Fatalf("restart flags wrong: Destructive=%v RequireText=%q ContextName=%q ContextServer=%q",
			d.Destructive, d.RequireText, d.ContextName, d.ContextServer)
	}
	a.dialogs.confirm.open.Set(false)

	a.confirmCordonNode("node-1")
	if d := a.dialogs.confirm.data; d.Destructive != true || d.RequireText != "prod-eu-1" ||
		d.ContextName != "prod-eu-1" {
		t.Fatalf("cordon flags wrong: Destructive=%v RequireText=%q", d.Destructive, d.RequireText)
	}
	a.dialogs.confirm.open.Set(false)

	a.confirmUncordonNode("node-1")
	if d := a.dialogs.confirm.data; d.Destructive != false || d.RequireText != "" {
		t.Fatalf("uncordon flags wrong: Destructive=%v RequireText=%q", d.Destructive, d.RequireText)
	}
	a.dialogs.confirm.open.Set(false)

	a.confirmRollbackHelm("default", "release", 2)
	if d := a.dialogs.confirm.data; d.Destructive != true || d.RequireText != "prod-eu-1" {
		t.Fatalf("rollback flags wrong: Destructive=%v RequireText=%q", d.Destructive, d.RequireText)
	}
	a.dialogs.confirm.open.Set(false)

	a.confirmUninstallHelm("default", "release")
	if d := a.dialogs.confirm.data; d.Destructive != true || d.RequireText != "release" ||
		d.ContextName != "prod-eu-1" || d.ContextServer != "https://k8s.prod.example.com:6443" {
		t.Fatalf("uninstall flags wrong: Destructive=%v RequireText=%q ContextName=%q ContextServer=%q",
			d.Destructive, d.RequireText, d.ContextName, d.ContextServer)
	}
	a.dialogs.confirm.open.Set(false)

	// Non-destructive confirm fires immediately on click without typing.
	fired := false
	a.askConfirmFor("Deployment", "api", "Restart Deployment", "Roll out api?", "Restart", false, func() {
		fired = true
	})
	tester.Frame()
	if a.dialogs.confirm.data.RequireText != "" {
		t.Fatalf("expected empty RequireText for non-destructive confirm, got %q", a.dialogs.confirm.data.RequireText)
	}
	if err := tester.Click("Restart"); err != nil {
		t.Fatalf("expected Restart button to be clickable: %v", err)
	}
	tester.Frame()
	if !fired {
		t.Fatalf("expected non-destructive OnConfirm to fire")
	}

	// Read-only mode blocks every confirm dialog.
	a.readOnly.Set(true)
	a.dialogs.confirm.open.Set(false)
	a.confirmRestartWorkload("Deployment", "default", "web")
	if a.dialogs.confirm.open.Peek() {
		t.Fatalf("expected confirm dialog to stay closed in read-only mode")
	}
	a.readOnly.Set(false)
}

func TestCronJobActionsBlockedReadOnly(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	a := New(newTestKubeClient(t, srv.URL), nil)
	a.autoRefresh.Set(false)
	a.readOnly.Set(true)

	a.triggerCronJobAction("default", "nightly")
	a.toggleCronJobSuspend("default", "nightly", true)
	a.toggleCronJobSuspend("default", "nightly", false)

	if hits != 0 {
		t.Fatalf("expected 0 API hits while read-only, got %d", hits)
	}
}

func TestRBACGroupResourceMapping(t *testing.T) {
	cases := []struct {
		apiVersion, kind        string
		wantGroup, wantResource string
	}{
		{"v1", "Pod", "", "pods"},
		{"v1", "Node", "", "nodes"},
		{"v1", "Namespace", "", "namespaces"},
		{"v1", "Service", "", "services"},
		{"v1", "ConfigMap", "", "configmaps"},
		{"v1", "Secret", "", "secrets"},
		{"v1", "PersistentVolumeClaim", "", "persistentvolumeclaims"},
		{"v1", "PersistentVolume", "", "persistentvolumes"},
		{"v1", "Event", "", "events"},
		{"apps/v1", "Deployment", "apps", "deployments"},
		{"apps/v1", "StatefulSet", "apps", "statefulsets"},
		{"apps/v1", "DaemonSet", "apps", "daemonsets"},
		{"apps/v1", "ReplicaSet", "apps", "replicasets"},
		{"batch/v1", "Job", "batch", "jobs"},
		{"batch/v1", "CronJob", "batch", "cronjobs"},
		{"networking.k8s.io/v1", "Ingress", "networking.k8s.io", "ingresses"},
		{"autoscaling/v2", "HorizontalPodAutoscaler", "autoscaling", "horizontalpodautoscalers"},
		{"policy/v1", "PodDisruptionBudget", "policy", "poddisruptionbudgets"},
		{"storage.k8s.io/v1", "StorageClass", "storage.k8s.io", "storageclasses"},
		{"apiextensions.k8s.io/v1", "CustomResourceDefinition", "apiextensions.k8s.io", "customresourcedefinitions"},
		{"gateway.networking.k8s.io/v1", "Gateway", "gateway.networking.k8s.io", "gateways"},
		{"gateway.networking.k8s.io/v1", "GatewayClass", "gateway.networking.k8s.io", "gatewayclasses"},
		{"gateway.networking.k8s.io/v1", "HTTPRoute", "gateway.networking.k8s.io", "httproutes"},
		{"gateway.networking.k8s.io/v1", "GRPCRoute", "gateway.networking.k8s.io", "grpcroutes"},
		{"gateway.networking.k8s.io/v1", "TLSRoute", "gateway.networking.k8s.io", "tlsroutes"},
		{"gateway.networking.k8s.io/v1", "TCPRoute", "gateway.networking.k8s.io", "tcproutes"},
		{"gateway.networking.k8s.io/v1", "UDPRoute", "gateway.networking.k8s.io", "udproutes"},
		// Gateway kinds set their group even when apiVersion has none.
		{"", "Gateway", "gateway.networking.k8s.io", "gateways"},
		// Default fallback pluralization (group preserved from apiVersion).
		{"example.com/v1", "Widget", "example.com", "widgets"},
		{"", "Things", "", "thingses"},
	}
	for _, tc := range cases {
		gotGroup, gotResource := rbacGroupResource(tc.apiVersion, tc.kind)
		if gotGroup != tc.wantGroup || gotResource != tc.wantResource {
			t.Errorf("rbacGroupResource(%q,%q)=(%q,%q) want (%q,%q)",
				tc.apiVersion, tc.kind, gotGroup, gotResource, tc.wantGroup, tc.wantResource)
		}
	}
}

// pollDisabledReason waits up to 1s for actionDisabledReason to match the
// expected disabled state / reason substring, tolerating async RBAC preflight.
func pollDisabledReason(t *testing.T, a *App, verb, group, resource, ns, name string, wantDisabled bool, wantReasonContains string) {
	t.Helper()
	deadline := time.Now().Add(1 * time.Second)
	var dis bool
	var reason string
	for time.Now().Before(deadline) {
		dis, reason = a.actionDisabledReason(verb, group, resource, ns, name)
		if dis == wantDisabled && (wantReasonContains == "" || strings.Contains(reason, wantReasonContains)) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	dis, reason = a.actionDisabledReason(verb, group, resource, ns, name)
	t.Fatalf("timed out waiting for actionDisabledReason(disabled=%v, reason contains %q); got (%v, %q)",
		wantDisabled, wantReasonContains, dis, reason)
}

func TestRBACPreflightAsyncFailOpenAndInvalidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := New(newTestKubeClient(t, srv.URL), nil)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("prod-1")

	key := a.rbac.key("prod-1", "delete", "apps", "deployments", "default", "web")

	// Cache miss against a 500 server -> fail-open, not disabled yet.
	pollDisabledReason(t, a, "delete", "apps", "deployments", "default", "web", false, "")

	// Seeded denial disables with the localized reason.
	a.rbac.setTestEntry(key, false, "forbidden by RBAC")
	pollDisabledReason(t, a, "delete", "apps", "deployments", "default", "web", true, "forbidden by RBAC")

	// Read-only takes precedence over RBAC denial.
	a.readOnly.Set(true)
	pollDisabledReason(t, a, "delete", "apps", "deployments", "default", "web", true, a.t("rbac.readOnlyTooltip"))
	a.readOnly.Set(false)

	// Invalidation clears the cached denial -> fail-open again.
	a.invalidateRBAC()
	pollDisabledReason(t, a, "delete", "apps", "deployments", "default", "web", false, "")

	// A context switch also invalidates RBAC (SwitchToContext calls invalidateRBAC).
	a.rbac.setTestEntry(key, false, "forbidden by RBAC")
	a.invalidateRBAC() // represents context-switch clearing
	pollDisabledReason(t, a, "delete", "apps", "deployments", "default", "web", false, "")
}

func TestConfirmDialogDestructiveButtonStyle(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("dev-local")
	a.protectedContexts.Set("")

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	// Destructive confirm button uses a neutral Button surface (matching Cancel)
	// rather than the accent-filled PrimaryButton so Danger text stays legible.
	a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {})
	tester.Frame()

	cancelRect, ok := tester.Find(a.t("common.cancel"))
	if !ok {
		t.Fatalf("Cancel button not found")
	}
	deleteRect, ok := tester.Find("Delete")
	if !ok {
		t.Fatalf("Delete button not found")
	}

	img := tester.Image()
	// Sample inside the top-left padding of each button (avoiding border & text).
	cancelBG := img.RGBAAt(int(cancelRect.X)+4, int(cancelRect.Y)+4)
	deleteBG := img.RGBAAt(int(deleteRect.X)+4, int(deleteRect.Y)+4)
	if deleteBG != cancelBG {
		t.Fatalf("destructive Delete button background %v != neutral Cancel background %v", deleteBG, cancelBG)
	}

	// Non-destructive confirm button stays an accent-filled PrimaryButton.
	a.dialogs.confirm.open.Set(false)
	tester.Frame()
	a.askConfirm("Uncordon Node", "Uncordon node-1?", "Uncordon", false, func() {})
	tester.Frame()

	cancelRect, ok = tester.Find(a.t("common.cancel"))
	if !ok {
		t.Fatalf("Cancel button not found for non-destructive dialog")
	}
	uncordonRect, ok := tester.Find("Uncordon")
	if !ok {
		t.Fatalf("Uncordon button not found")
	}
	img = tester.Image()
	cancelBG = img.RGBAAt(int(cancelRect.X)+4, int(cancelRect.Y)+4)
	uncordonBG := img.RGBAAt(int(uncordonRect.X)+4, int(uncordonRect.Y)+4)
	if uncordonBG == cancelBG {
		t.Fatalf("non-destructive Uncordon button background %v unexpectedly matches neutral Cancel %v", uncordonBG, cancelBG)
	}
}
