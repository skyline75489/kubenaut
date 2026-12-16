package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

func TestImportKubeconfigFilesCopiesDurably(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	t.Cleanup(srv.Close)

	srcDir := t.TempDir()
	destDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "shared-cluster.yaml")
	raw := "apiVersion: v1\nkind: Config\ncurrent-context: mobile-ctx\nclusters:\n- name: cl\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: mobile-ctx\n  context:\n    cluster: cl\n    user: u\nusers:\n- name: u\n  user:\n    token: test-tok\n"
	if err := os.WriteFile(srcFile, []byte(raw), 0o600); err != nil {
		t.Fatalf("write source kubeconfig: %v", err)
	}

	a := New(nil, nil)
	a.SetExplicitKubeconfig(destDir)
	a.autoRefresh.Set(false)
	tester := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(func() {
		a.stopWatchers()
		a.cancelPendingRefresh()
	})
	tester.Frame()

	if err := a.importKubeconfigFilesToDir(destDir, []string{srcFile}); err != nil {
		t.Fatalf("importKubeconfigFilesToDir failed: %v", err)
	}

	// Simulate Android reclaiming the temporary cache copy after import.
	if err := os.Remove(srcFile); err != nil {
		t.Fatalf("remove temp source: %v", err)
	}

	expectedDest := filepath.Join(destDir, "shared-cluster.yaml")
	if _, err := os.Stat(expectedDest); err != nil {
		t.Fatalf("expected durable copy at %q: %v", expectedDest, err)
	}
	paths := *a.kubeconfigPaths.Peek()
	if len(paths) != 1 || filepath.Clean(paths[0]) != filepath.Clean(expectedDest) {
		t.Fatalf("expected kubeconfigPaths=[%q], got %v", expectedDest, paths)
	}
	if a.client == nil {
		t.Fatalf("expected client to be loaded after durable import")
	}
	if ctxName, _ := a.client.ActiveContext(); ctxName != "mobile-ctx" {
		t.Fatalf("expected active context mobile-ctx, got %q", ctxName)
	}
}

func TestSuspendAndResumeLiveUpdates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	kcPath := filepath.Join(dir, "config")
	raw := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-a\nclusters:\n- name: cl\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: ctx-a\n  context:\n    cluster: cl\nusers:\n- name: u\n  user:\n    token: t\n"
	if err := os.WriteFile(kcPath, []byte(raw), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	client, err := kube.NewClientWithPaths([]string{kcPath})
	if err != nil {
		t.Fatalf("NewClientWithPaths: %v", err)
	}

	a := New(client, nil)
	a.autoRefresh.Set(true)
	tester := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(func() {
		a.stopWatchers()
		a.cancelPendingRefresh()
	})
	tester.Frame()

	a.startWatchers()
	if a.watch.currentHub() == nil {
		t.Fatalf("expected active watch hub after startWatchers")
	}

	a.SuspendLiveUpdates()
	if a.watch.currentHub() != nil {
		t.Fatalf("expected watch hub stopped on suspend")
	}
	if !a.autoRefresh.Peek() {
		t.Fatalf("expected suspend to preserve autoRefresh=true")
	}

	// Second suspend is a safe no-op.
	a.SuspendLiveUpdates()

	a.ResumeLiveUpdates()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if a.watch.currentHub() != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected watch hub restarted after ResumeLiveUpdates")
}

func TestCapabilityGatedUIOnMobile(t *testing.T) {
	origMobile := isMobileOS
	origTerm := interactiveTerminalSupported
	isMobileOS = func() bool { return true }
	interactiveTerminalSupported = func() bool { return false }
	t.Cleanup(func() {
		isMobileOS = origMobile
		interactiveTerminalSupported = origTerm
	})

	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.language.Set("en")

	snap := &kube.ClusterSnapshot{
		Pods: []kube.PodItem{{Namespace: "default", Name: "web-0", Status: "Running"}},
	}
	ins := &inspectorState{Open: true, Kind: "Pod", Namespace: "default", Name: "web-0"}
	if got := a.inspectedPodShellReason(ins, snap); got != a.t("insp.shellUnsupportedPlatform") {
		t.Fatalf("expected %q, got %q", a.t("insp.shellUnsupportedPlatform"), got)
	}

	tester := ui.NewTester(a.View, 1280, 820)
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabGeneral)
	tester.Frame()
	if tester.HasText(a.t("prefs.minimizeToTray")) {
		t.Fatalf("expected system tray preference hidden on mobile")
	}

	a.prefsTab.Set(prefsTabEditor)
	tester.Frame()
	if tester.HasText(a.t("prefs.yamlEditorLabel")) {
		t.Fatalf("expected external YAML editor selector hidden on mobile")
	}
	if tester.HasText(a.t("prefs.podShellHead")) {
		t.Fatalf("expected Pod Shell terminal card hidden when terminal is unsupported")
	}
	if !tester.HasText(a.t("prefs.editorFontLabel")) {
		t.Fatalf("expected built-in editor font size setting to remain visible on mobile")
	}
}
