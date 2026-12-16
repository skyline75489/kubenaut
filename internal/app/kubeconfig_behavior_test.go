package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/ui"
)

func TestImportKubeconfigYAMLToDir(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.SetExplicitKubeconfig(dir)
	// Mount a tester so postUI routes through the test host instead of
	// mygo.RunOnMain, which blocks without a running event loop.
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	valid := "apiVersion: v1\nkind: Config\ncurrent-context: ctx\nclusters:\n- name: cl\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: ctx\n  context:\n    cluster: cl\n    user: u\nusers:\n- name: u\n  user:\n    token: t\n"

	// Valid kubeconfig is written and loaded into the client.
	if err := a.ImportKubeconfigYAMLToDir(dir, "my-cluster", valid); err != nil {
		t.Fatalf("ImportKubeconfigYAMLToDir valid: %v", err)
	}
	dest := filepath.Join(dir, "my-cluster.yaml")
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("expected imported kubeconfig file to be created: %v", err)
	}
	if string(got) != valid {
		t.Fatalf("imported file content does not match the source YAML")
	}
	if !a.hasClient.Peek() || len(*a.contextsList.Peek()) != 1 || a.kubeContext.Peek() != "ctx" || a.activeServer.Peek() != srv.URL {
		t.Fatalf("expected client + ctx context loaded after import")
	}

	// Invalid YAML is rejected.
	if err := a.ImportKubeconfigYAMLToDir(dir, "bad-yaml", "foo: [unclosed\n"); err == nil {
		t.Fatalf("expected error for invalid YAML")
	}
	// A kubeconfig without clusters is rejected.
	if err := a.ImportKubeconfigYAMLToDir(dir, "no-clusters", "apiVersion: v1\nkind: Config\ncontexts: []\n"); err == nil {
		t.Fatalf("expected error for kubeconfig without clusters")
	}

	// Filename sanitization keeps every imported file inside dir.
	for _, name := range []string{"../evil", "a/b", "weird name.yml"} {
		if err := a.ImportKubeconfigYAMLToDir(dir, name, valid); err != nil {
			t.Fatalf("import %q: %v", name, err)
		}
	}
	if _, err := os.ReadFile(filepath.Join(dir, "evil.yaml")); err != nil {
		t.Errorf("expected sanitized evil.yaml inside dir, got %v", err)
	}
	if _, err := os.ReadFile(filepath.Join(dir, "a-b.yaml")); err != nil {
		t.Errorf("expected sanitized a-b.yaml inside dir, got %v", err)
	}
	if _, err := os.ReadFile(filepath.Join(dir, "weird-name.yaml")); err != nil {
		t.Errorf("expected sanitized weird-name.yaml inside dir, got %v", err)
	}
}

func TestRemoveAndRescanKubeconfigs(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	kc := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-a\nclusters:\n- name: cl-a\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: ctx-a\n  context:\n    cluster: cl-a\n    user: u\nusers:\n- name: u\n  user:\n    token: t\n"

	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.SetExplicitKubeconfig(dir)
	// Mount a tester so postUI routes through the test host instead of
	// mygo.RunOnMain, which blocks without a running event loop.
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	if err := a.ImportKubeconfigYAMLToDir(dir, "cluster-a", kc); err != nil {
		t.Fatalf("import: %v", err)
	}
	paths := *a.kubeconfigPaths.Peek()
	if len(paths) != 1 || filepath.Base(paths[0]) != "cluster-a.yaml" {
		t.Fatalf("expected one imported path named cluster-a.yaml, got %v", paths)
	}
	if len(*a.contextsList.Peek()) != 1 || a.kubeContext.Peek() != "ctx-a" || a.activeServer.Peek() != srv.URL {
		t.Fatalf("expected ctx-a loaded after import")
	}

	// Removing the only kubeconfig empties paths and clears the client.
	a.RemoveKubeconfigFile(paths[0])
	if len(*a.kubeconfigPaths.Peek()) != 0 {
		t.Fatalf("expected paths emptied after removal, got %v", *a.kubeconfigPaths.Peek())
	}
	if a.client != nil {
		t.Fatalf("expected client to be nil after removing the last kubeconfig")
	}
	if len(*a.contextsList.Peek()) != 0 || a.kubeContext.Peek() != "" {
		t.Fatalf("expected contexts cleared after removal")
	}

	// Re-import then rescan preserves the context.
	if err := a.ImportKubeconfigYAMLToDir(dir, "cluster-a", kc); err != nil {
		t.Fatalf("re-import: %v", err)
	}
	a.RescanKubeconfigs()
	if len(*a.contextsList.Peek()) != 1 || a.kubeContext.Peek() != "ctx-a" {
		t.Fatalf("expected rescan to preserve ctx-a")
	}
}

func TestSwitchToContextSignalsAndRBACInvalidation(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"2"},"items":[]}`))
	}))
	defer srvB.Close()

	dir := t.TempDir()
	multi := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-alpha\nclusters:\n- name: cl-a\n  cluster:\n    server: " + srvA.URL + "\n- name: cl-b\n  cluster:\n    server: " + srvB.URL + "\ncontexts:\n- name: ctx-alpha\n  context:\n    cluster: cl-a\n- name: ctx-beta\n  context:\n    cluster: cl-b\n    namespace: staging\nusers:\n- name: u\n  user:\n    token: t\n"

	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.SetExplicitKubeconfig(dir)
	// Mount a tester so postUI routes through the test host instead of
	// mygo.RunOnMain, which blocks without a running event loop.
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()
	if err := a.ImportKubeconfigYAMLToDir(dir, "multi", multi); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(*a.contextsList.Peek()) != 2 || a.kubeContext.Peek() != "ctx-alpha" || a.activeServer.Peek() != srvA.URL {
		t.Fatalf("expected ctx-alpha active after import")
	}

	// Seed an RBAC denial for ctx-alpha.
	key := a.rbac.key("ctx-alpha", "delete", "apps", "deployments", "default", "web")
	a.rbac.setTestEntry(key, false, "forbidden by RBAC")
	if dis, _ := a.actionDisabledReason("delete", "apps", "deployments", "default", "web"); !dis {
		t.Fatalf("expected denial before context switch")
	}

	// Switch to ctx-beta: contextGen increments, RBAC cache invalidated, signals update.
	prevGen := a.contextGen.Load()
	a.SwitchToContext("ctx-beta")
	if a.contextGen.Load() <= prevGen {
		t.Fatalf("expected contextGen to increment on context switch")
	}
	if a.kubeContext.Peek() != "ctx-beta" || a.activeServer.Peek() != srvB.URL || a.namespace.Peek() != "staging" {
		t.Fatalf("unexpected switch state: ctx=%q server=%q ns=%q",
			a.kubeContext.Peek(), a.activeServer.Peek(), a.namespace.Peek())
	}

	// Denial cleared by invalidation -> fail-open.
	if dis, reason := a.actionDisabledReason("delete", "apps", "deployments", "default", "web"); dis || reason != "" {
		t.Fatalf("expected RBAC denial cleared after context switch, got dis=%v reason=%q", dis, reason)
	}
}

func TestPreferencesNormalizeRoundTripReset(t *testing.T) {
	// Normalize clamps invalid values but preserves safety booleans / strings.
	bad := UserPreferences{
		ThemeMode:         99,
		ThemePreset:       "nonexistent",
		AccentColor:       "unknown",
		UIDensity:         -5,
		UIScale:           300,
		SidebarWidth:      50,
		InspectorHeight:   20,
		EditorFontSize:    99,
		TerminalFontSize:  2,
		HelmDiffLayout:    7,
		DefaultShell:      "/bin/bogus",
		PodLogTail:        "999999",
		LastNamespace:     "",
		ReadOnlyMode:      true,
		ProtectedContexts: "*prod*",
	}.Normalize()
	def := DefaultPreferences()
	if bad.ThemeMode != def.ThemeMode || bad.ThemePreset != "default" || bad.AccentColor != "" ||
		bad.UIDensity != def.UIDensity || bad.UIScale != def.UIScale || bad.SidebarWidth != def.SidebarWidth ||
		bad.EditorFontSize != def.EditorFontSize || bad.TerminalFontSize != def.TerminalFontSize ||
		bad.PodLogTail != def.PodLogTail || bad.DefaultShell != def.DefaultShell ||
		bad.LastNamespace != "All Namespaces" {
		t.Fatalf("Normalize did not sanitize invalid preferences: %+v", bad)
	}
	if bad.ReadOnlyMode != true || bad.ProtectedContexts != "*prod*" {
		t.Fatalf("ReadOnlyMode/ProtectedContexts should survive normalize: %+v", bad)
	}

	// Round-trip: applyPreferencesToSignals -> SnapshotPreferences.
	initial := UserPreferences{
		ThemeMode:         2,
		ThemePreset:       "catppuccin",
		AccentColor:       "emerald",
		UIDensity:         0,
		UIScale:           115,
		ReadOnlyMode:      true,
		ProtectedContexts: "*prod*",
		LastNamespace:     "monitoring",
		PodLogTail:        "500",
	}
	store := NewMemoryPrefStore(&initial)
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.BindPreferences(store)

	if a.readOnly.Peek() != true || a.protectedContexts.Peek() != "*prod*" ||
		a.themePreset.Peek() != "catppuccin" || a.uiScale.Peek() != 115 {
		t.Fatalf("applyPreferencesToSignals did not restore signals: readOnly=%v protected=%q preset=%q scale=%.0f",
			a.readOnly.Peek(), a.protectedContexts.Peek(), a.themePreset.Peek(), a.uiScale.Peek())
	}

	snap := a.SnapshotPreferences()
	if snap.ReadOnlyMode != true || snap.ProtectedContexts != "*prod*" ||
		snap.ThemePreset != "catppuccin" || snap.UIScale != 115 {
		t.Fatalf("SnapshotPreferences round-trip failed: %+v", snap)
	}

	// Reset restores defaults.
	a.ResetPreferences()
	if a.readOnly.Peek() != false || a.protectedContexts.Peek() != "" ||
		a.themePreset.Peek() != "default" || a.uiScale.Peek() != 100 {
		t.Fatalf("ResetPreferences did not restore defaults: readOnly=%v protected=%q preset=%q scale=%.0f",
			a.readOnly.Peek(), a.protectedContexts.Peek(), a.themePreset.Peek(), a.uiScale.Peek())
	}
}

// TestSwitchToContextFailureReArmsLiveUpdates covers the failed-switch path:
// SwitchToContext tears down watchers/refresh before calling
// kube.Client.SwitchContext; when the switch fails (here: a user whose
// token-file is missing, so validation fails before any state mutation) the
// old context stays active and the error branch must re-arm live updates so
// the app does not sit with dead watch streams and stale data.
func TestSwitchToContextFailureReArmsLiveUpdates(t *testing.T) {
	var (
		mu   sync.Mutex
		hits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"List","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	kcPath := filepath.Join(dir, "kubeconfig")
	// ctx-broken references user u-broken whose tokenFile does not exist, so
	// kube.Client.SwitchContext("ctx-broken") fails during validation while
	// ctx-good (the current context) remains fully functional.
	kc := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-good\n" +
		"clusters:\n- name: cl\n  cluster:\n    server: " + srv.URL + "\n" +
		"contexts:\n" +
		"- name: ctx-good\n  context:\n    cluster: cl\n    user: u-good\n" +
		"- name: ctx-broken\n  context:\n    cluster: cl\n    user: u-broken\n" +
		"users:\n- name: u-good\n  user:\n    token: t\n" +
		"- name: u-broken\n  user:\n    tokenFile: missing-token-file\n"
	if err := os.WriteFile(kcPath, []byte(kc), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	cli, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	// Sanity: the broken target must actually fail SwitchContext on its own.
	if err := cli.SwitchContext("ctx-broken"); err == nil {
		t.Fatalf("expected SwitchContext(ctx-broken) to fail on missing token file")
	}
	if cur, _ := cli.ActiveContext(); cur != "ctx-good" {
		t.Fatalf("expected client to remain on ctx-good after failed switch, got %q", cur)
	}

	a := New(cli, nil)
	a.autoRefresh.Set(false)
	// Mount a tester so postUI routes through the test host instead of
	// mygo.RunOnMain, which blocks without a running event loop.
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	mu.Lock()
	before := hits
	mu.Unlock()

	a.SwitchToContext("ctx-broken")

	// Failed switch must leave the original context active and untouched.
	if cur, _ := a.client.ActiveContext(); cur != "ctx-good" {
		t.Fatalf("expected client to stay on ctx-good after failed switch, got %q", cur)
	}
	if a.kubeContext.Peek() != "ctx-good" {
		t.Fatalf("expected kubeContext signal unchanged, got %q", a.kubeContext.Peek())
	}

	// The pre-switch teardown stopped watchers/refresh; the error branch must
	// re-arm a refresh against the still-active context. Poll the fake API
	// server until at least one new request arrives (no fixed sleeps).
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := hits
		mu.Unlock()
		if got > before {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	got := hits
	mu.Unlock()
	t.Fatalf("expected fallback Refresh to re-fetch after failed context switch (hits before=%d after=%d)", before, got)
}

func TestSwitchToContextReplacesClientWithIndependentClone(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"2"},"items":[]}`))
	}))
	defer srvB.Close()

	dir := t.TempDir()
	multi := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-alpha\nclusters:\n- name: cl-a\n  cluster:\n    server: " + srvA.URL + "\n- name: cl-b\n  cluster:\n    server: " + srvB.URL + "\ncontexts:\n- name: ctx-alpha\n  context:\n    cluster: cl-a\n- name: ctx-beta\n  context:\n    cluster: cl-b\n    namespace: staging\nusers:\n- name: u\n  user:\n    token: t\n"

	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.SetExplicitKubeconfig(dir)
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	if err := a.ImportKubeconfigYAMLToDir(dir, "multi", multi); err != nil {
		t.Fatalf("import: %v", err)
	}
	oldClient := a.client
	if oldClient == nil {
		t.Fatalf("expected client after import")
	}
	oldCtx, oldSrv := oldClient.ActiveContext()
	if oldCtx != "ctx-alpha" || oldSrv != srvA.URL {
		t.Fatalf("unexpected initial context: ctx=%q srv=%q", oldCtx, oldSrv)
	}

	a.SwitchToContext("ctx-beta")

	if a.client == nil {
		t.Fatalf("expected client after switch")
	}
	if a.client == oldClient {
		t.Fatalf("expected SwitchToContext to replace client with an independent clone")
	}
	newCtx, newSrv := a.client.ActiveContext()
	if newCtx != "ctx-beta" || newSrv != srvB.URL {
		t.Fatalf("unexpected new client context: ctx=%q srv=%q", newCtx, newSrv)
	}
	oldCtx2, oldSrv2 := oldClient.ActiveContext()
	if oldCtx2 != "ctx-alpha" || oldSrv2 != srvA.URL {
		t.Fatalf("old client was mutated by switch: ctx=%q srv=%q", oldCtx2, oldSrv2)
	}
	if a.kubeContext.Peek() != "ctx-beta" || a.activeServer.Peek() != srvB.URL {
		t.Fatalf("signals not updated: ctx=%q server=%q", a.kubeContext.Peek(), a.activeServer.Peek())
	}
}

func TestSwitchToContextKeepsConnectingUntilInitialSyncCompletes(t *testing.T) {
	const nodeA = `{"kind":"Node","apiVersion":"v1","metadata":{"name":"node-a","uid":"node-a","resourceVersion":"1","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"conditions":[{"type":"Ready","status":"True"}],"addresses":[{"type":"InternalIP","address":"10.0.0.1"}],"nodeInfo":{"kubeletVersion":"v1.30.0","osImage":"linux"}}}`
	const nodeB = `{"kind":"Node","apiVersion":"v1","metadata":{"name":"node-b","uid":"node-b","resourceVersion":"1","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"conditions":[{"type":"Ready","status":"True"}],"addresses":[{"type":"InternalIP","address":"10.0.0.2"}],"nodeInfo":{"kubeletVersion":"v1.30.0","osImage":"linux"}}}`

	makeServer := func(nodeJSON string, delayPods bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			q := r.URL.Query()
			isWatch := q.Get("watch") == "true"
			if isWatch {
				http.NotFound(w, r)
				return
			}
			switch {
			case r.URL.Path == "/api/v1/nodes":
				_, _ = w.Write([]byte(`{"kind":"NodeList","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[` + nodeJSON + `]}`))
			case r.URL.Path == "/api/v1/pods":
				if delayPods {
					time.Sleep(350 * time.Millisecond)
				}
				_, _ = w.Write([]byte(`{"kind":"PodList","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[]}`))
			case r.URL.Path == "/api/v1/namespaces":
				_, _ = w.Write([]byte(`{"kind":"NamespaceList","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[{"metadata":{"name":"default","resourceVersion":"1"}}]}`))
			default:
				// Generic empty list for other resources.
				_, _ = w.Write([]byte(`{"kind":"List","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[]}`))
			}
		}))
	}

	srvA := makeServer(nodeA, false)
	defer srvA.Close()
	srvB := makeServer(nodeB, true)
	defer srvB.Close()

	dir := t.TempDir()
	multi := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-alpha\nclusters:\n- name: cl-a\n  cluster:\n    server: " + srvA.URL + "\n- name: cl-b\n  cluster:\n    server: " + srvB.URL + "\ncontexts:\n- name: ctx-alpha\n  context:\n    cluster: cl-a\n- name: ctx-beta\n  context:\n    cluster: cl-b\nusers:\n- name: u\n  user:\n    token: t\n"

	a := New(nil, nil)
	a.autoRefresh.Set(true)
	a.SetExplicitKubeconfig(dir)
	tester := ui.NewTester(a.View, 1280, 820)
	defer func() {
		a.stopWatchers()
		a.cancelPendingRefresh()
		tester.Close()
	}()
	tester.Frame()

	if err := a.ImportKubeconfigYAMLToDir(dir, "multi", multi); err != nil {
		t.Fatalf("import: %v", err)
	}

	// Wait for initial alpha sync to settle.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		sn := a.snapshot.Peek()
		if !sn.Syncing && len(sn.Nodes) == 1 && sn.Nodes[0].Name == "node-a" {
			break
		}
		tester.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	sn0 := a.snapshot.Peek()
	if sn0.Syncing || len(sn0.Nodes) != 1 || sn0.Nodes[0].Name != "node-a" {
		t.Fatalf("expected alpha snapshot to settle before switch, got syncing=%v nodes=%v", sn0.Syncing, sn0.Nodes)
	}

	a.SwitchToContext("ctx-beta")

	// Observe a partial snapshot from target context while still syncing.
	sawPartial := false
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		sn := a.snapshot.Peek()
		hasNodeB := len(sn.Nodes) == 1 && sn.Nodes[0].Name == "node-b"
		hasNodeA := len(sn.Nodes) == 1 && sn.Nodes[0].Name == "node-a"
		if hasNodeA {
			t.Fatalf("old-context node appeared after switch")
		}
		if sn.Syncing && sn.SyncDone > 0 && hasNodeB {
			if !a.clusterSwitching.Peek() {
				t.Fatalf("clusterSwitching cleared on partial syncing snapshot (syncDone=%d syncTotal=%d)", sn.SyncDone, sn.SyncTotal)
			}
			sawPartial = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !sawPartial {
		t.Fatalf("did not observe partial syncing snapshot for target context")
	}

	// Then wait for sync completion and ensure connecting clears.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		sn := a.snapshot.Peek()
		if !sn.Syncing {
			if a.clusterSwitching.Peek() {
				t.Fatalf("clusterSwitching still true after sync completed")
			}
			if len(sn.Nodes) != 1 || sn.Nodes[0].Name != "node-b" {
				t.Fatalf("expected node-b after sync completed, got %+v", sn.Nodes)
			}
			a.stopWatchers()
			a.cancelPendingRefresh()
			tester.Frame()
			if errs := tester.Untracked(); len(errs) > 0 {
				t.Fatalf("untracked UI errors: %v", errs)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for target sync completion")
}

func TestStopStartWatchersChangesHubIdentityWithoutGenBump(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		if q.Get("watch") == "true" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"kind":"List","apiVersion":"v1","metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	kc := "apiVersion: v1\nkind: Config\ncurrent-context: ctx\nclusters:\n- name: cl\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: ctx\n  context:\n    cluster: cl\nusers:\n- name: u\n  user:\n    token: t\n"
	if err := os.WriteFile(filepath.Join(dir, "kubeconfig"), []byte(kc), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	cli, err := kube.NewClient(filepath.Join(dir, "kubeconfig"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	a := New(cli, nil)
	a.autoRefresh.Set(false)
	tester := ui.NewTester(a.View, 1280, 820)
	defer func() {
		a.stopWatchers()
		a.cancelPendingRefresh()
		tester.Close()
	}()

	a.startWatchers()
	hub1 := a.watch.currentHub()
	gen1 := a.contextGen.Load()
	if hub1 == nil {
		t.Fatalf("expected hub1")
	}

	a.stopWatchers()
	a.startWatchers()
	hub2 := a.watch.currentHub()
	gen2 := a.contextGen.Load()
	if hub2 == nil {
		t.Fatalf("expected hub2")
	}
	if hub1 == hub2 {
		t.Fatalf("expected different hub identity after restart")
	}
	if gen1 != gen2 {
		t.Fatalf("expected context gen unchanged across watcher restart, got %d -> %d", gen1, gen2)
	}
}
