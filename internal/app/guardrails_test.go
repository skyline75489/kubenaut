package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

func newTestKubeClient(t *testing.T, serverURL string) *kube.Client {
	t.Helper()
	kcPath := filepath.Join(t.TempDir(), "kubeconfig")
	kc := `apiVersion: v1
kind: Config
current-context: test-ctx
clusters:
- name: test-cluster
  cluster:
    server: ` + serverURL + `
users:
- name: test-user
  user:
    token: test-token
contexts:
- name: test-ctx
  context:
    cluster: test-cluster
    user: test-user
`
	if err := os.WriteFile(kcPath, []byte(kc), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	cli, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return cli
}

func TestMatchContextPatterns(t *testing.T) {
	cases := []struct {
		patterns string
		ctx      string
		want     bool
	}{
		{"", "prod-us-east", false},
		{"   , ,  ", "prod-us-east", false},
		{"*prod*", "eks/prod-us-east-1", true},
		{"*PROD*", "arn:aws:eks:us-east-1:123:cluster/prod", true},
		{"gke_*_us-east1_*, *prod*", "gke_acme_us-east1_main", true},
		{"gke_*_us-east1_*, *prod*", "gke_acme_us-west1_dev", false},
		{"cluster-?", "cluster-1", true},
		{"cluster-?", "cluster-12", false},
		{"team/*/prod", "team/payments/prod", true},
	}
	for _, tc := range cases {
		if got := matchContextPatterns(tc.patterns, tc.ctx); got != tc.want {
			t.Errorf("matchContextPatterns(%q, %q) = %v, want %v", tc.patterns, tc.ctx, got, tc.want)
		}
	}
}

func TestReadOnlyModeBlocksMutations(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a := New(newTestKubeClient(t, srv.URL), nil)
	a.autoRefresh.Set(false)
	a.readOnly.Set(true)

	a.confirmDeleteResource("Pod", "default", "web-0")
	if a.dialogs.confirm.open.Peek() {
		t.Fatalf("expected confirm dialog to stay closed in read-only mode")
	}

	a.openScaleModal("Deployment", "default", "web", 2)
	if a.dialogs.scale.open.Peek() {
		t.Fatalf("expected scale dialog to stay closed in read-only mode")
	}

	a.openNewYAMLModal("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n")
	if a.dialogs.yamlEdit.open.Peek() {
		t.Fatalf("expected YAML modal to stay closed in read-only mode")
	}

	a.openInstallChartModal("bitnami/nginx", "18.0.0", "")
	if a.dialogs.helmModal.open.Peek() {
		t.Fatalf("expected Helm modal to stay closed in read-only mode")
	}

	err := a.applyEditedYAML("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n  namespace: default\n")
	if err == nil {
		t.Fatalf("expected applyEditedYAML to return error in read-only mode")
	}
	// The error must be a fully formatted message: no leftover %s placeholders,
	// and it must name the blocked action (EN).
	editApply := a.t("common.editApply")
	if strings.Contains(err.Error(), "%!") || strings.Contains(err.Error(), "%s") {
		t.Fatalf("expected formatted read-only error without placeholders, got %q", err.Error())
	}
	if !strings.Contains(err.Error(), editApply) {
		t.Fatalf("expected read-only error to mention %q, got %q", editApply, err.Error())
	}
	// Same check in zh-CN.
	a.language.Set(langZHCN)
	err = a.applyEditedYAML("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n  namespace: default\n")
	if err == nil {
		t.Fatalf("expected applyEditedYAML to return error in read-only mode (zh-CN)")
	}
	if strings.Contains(err.Error(), "%!") || strings.Contains(err.Error(), "%s") ||
		!strings.Contains(err.Error(), a.t("common.editApply")) {
		t.Fatalf("expected formatted zh-CN read-only error mentioning %q, got %q", a.t("common.editApply"), err.Error())
	}
	a.language.Set(langAuto)
	if hits != 0 {
		t.Fatalf("expected 0 HTTP requests while read-only mode is enabled, got %d", hits)
	}
}

func TestComputeConfirmRequireText(t *testing.T) {
	a := New(nil, nil)
	a.protectedContexts.Set("*prod*")

	// High-blast-radius destructive actions always require target name, even outside protected contexts.
	for _, kind := range []string{"Namespace", "PersistentVolume", "CustomResourceDefinition", "Node", "HelmRelease"} {
		if got := a.computeConfirmRequireText(kind, "critical-target", "dev-local", true); got != "critical-target" {
			t.Errorf("kind=%s dev destructive: got %q, want %q", kind, got, "critical-target")
		}
		// Target name takes precedence over context name inside protected contexts too.
		if got := a.computeConfirmRequireText(kind, "critical-target", "aws-prod-1", true); got != "critical-target" {
			t.Errorf("kind=%s prod destructive: got %q, want %q", kind, got, "critical-target")
		}
	}

	// Ordinary destructive actions require context name only in protected contexts.
	if got := a.computeConfirmRequireText("Pod", "web-0", "dev-local", true); got != "" {
		t.Errorf("Pod dev destructive: got %q, want empty", got)
	}
	if got := a.computeConfirmRequireText("Pod", "web-0", "aws-prod-1", true); got != "aws-prod-1" {
		t.Errorf("Pod prod destructive: got %q, want %q", got, "aws-prod-1")
	}

	// Non-destructive confirmations never require typing. (Cordon and Helm
	// rollback wrappers pass destructive=true, so they are covered by the
	// protected-context rules above.)
	for _, kind := range []string{"Node", "HelmRelease", "Deployment"} {
		if got := a.computeConfirmRequireText(kind, "target", "aws-prod-1", false); got != "" {
			t.Errorf("kind=%s non-destructive prod: got %q, want empty", kind, got)
		}
	}
}

func TestConfirmDialogTypeToConfirmUI(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("prod-eu-1")
	a.activeServer.Set("https://k8s.prod.example.com:6443")
	a.protectedContexts.Set("*prod*")

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	// 1. Non-destructive confirm fires immediately on click without typing.
	nonDestructiveFired := false
	a.askConfirmFor("Deployment", "api", "Restart Deployment", "Roll out api?", "Restart", false, func() {
		nonDestructiveFired = true
	})
	tester.Frame()
	if a.dialogs.confirm.data.RequireText != "" {
		t.Fatalf("expected empty RequireText for non-destructive confirm, got %q", a.dialogs.confirm.data.RequireText)
	}
	if err := tester.Click("Restart"); err != nil {
		t.Fatalf("expected Restart button to be clickable: %v", err)
	}
	tester.Frame()
	if !nonDestructiveFired {
		t.Fatalf("expected non-destructive OnConfirm to fire")
	}

	// 2. High-blast-radius destructive confirm stays disabled until exact text is entered.
	deleteFired := false
	a.askConfirmFor("Namespace", "payments", "Delete Namespace", "Delete payments?", "Delete", true, func() {
		deleteFired = true
	})
	tester.Frame()
	if a.dialogs.confirm.data.RequireText != "payments" {
		t.Fatalf("expected RequireText 'payments', got %q", a.dialogs.confirm.data.RequireText)
	}

	// Mismatched input must keep confirm blocked.
	a.dialogs.confirm.input.Set("payment")
	tester.Frame()
	_ = tester.Click("Delete")
	tester.Frame()
	if deleteFired {
		t.Fatalf("expected Delete to remain blocked while input does not match")
	}

	// Exact match (with surrounding whitespace trimmed) unlocks confirm.
	a.dialogs.confirm.input.Set("  payments  ")
	tester.Frame()
	if err := tester.Click("Delete"); err != nil {
		t.Fatalf("expected Delete button to click once required text matches: %v", err)
	}
	tester.Frame()
	if !deleteFired {
		t.Fatalf("expected Delete OnConfirm to fire after matching input")
	}
}

func TestRBACPreflightCacheAndPrecedence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := New(newTestKubeClient(t, srv.URL), nil)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("prod-1")

	key := a.rbac.key("prod-1", "delete", "apps", "deployments", "default", "web")
	a.rbac.setTestEntry(key, false, "forbidden by RBAC")

	// Denied entry disables with localized reason.
	dis, reason := a.actionDisabledReason("delete", "apps", "deployments", "default", "web")
	if !dis || !strings.Contains(reason, "forbidden by RBAC") {
		t.Fatalf("expected RBAC denial disabled=true with reason, got dis=%v reason=%q", dis, reason)
	}

	// Read-only mode takes precedence over RBAC denial.
	a.readOnly.Set(true)
	dis, reason = a.actionDisabledReason("delete", "apps", "deployments", "default", "web")
	if !dis || reason != a.t("rbac.readOnlyTooltip") {
		t.Fatalf("expected read-only tooltip precedence, got dis=%v reason=%q", dis, reason)
	}
	a.readOnly.Set(false)

	// Invalidation clears cached denial (fail-open until refreshed).
	a.rbac.invalidate()
	dis, reason = a.actionDisabledReason("delete", "apps", "deployments", "default", "web")
	if dis || reason != "" {
		t.Fatalf("expected fail-open after invalidate, got dis=%v reason=%q", dis, reason)
	}
}

func TestApplyEditedYAMLDryRunOrdering(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
		failDry  = true
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[]}`))
			return
		}
		mu.Lock()
		dr := r.URL.Query().Get("dryRun")
		requests = append(requests, dr)
		shouldFail := failDry && dr == "All"
		mu.Unlock()
		if shouldFail {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"dry-run rejected manifest"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"}}`))
	}))
	defer srv.Close()

	a := New(newTestKubeClient(t, srv.URL), nil)
	a.autoRefresh.Set(false)
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()
	manifest := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n  namespace: default\ndata:\n  k: v\n"

	// 1. Failing dry-run must prevent real apply.
	if err := a.applyEditedYAML(manifest); err == nil {
		t.Fatalf("expected error when dry-run fails")
	}
	mu.Lock()
	if len(requests) != 1 || requests[0] != "All" {
		mu.Unlock()
		t.Fatalf("expected only a single dryRun=All request on failure, got %v", requests)
	}
	requests = nil
	failDry = false
	mu.Unlock()

	// 2. Passing dry-run must proceed to real apply in order.
	if err := a.applyEditedYAML(manifest); err != nil {
		t.Fatalf("expected applyEditedYAML to succeed once dry-run passes: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 || requests[0] != "All" || requests[1] != "" {
		t.Fatalf("expected [All, \"\"] dry-run then real apply order, got %v", requests)
	}
}
