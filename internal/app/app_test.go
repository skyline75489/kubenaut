package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestNativeUIViewsAndReactivity(t *testing.T) {
	a := New(nil, nil)
	now := time.Now()
	secRaw := `{"kind":"Secret","type":"Opaque","metadata":{"name":"app-secret","namespace":"default"},"data":{"token":"` + base64.StdEncoding.EncodeToString([]byte("top-secret-tok")) + `"}}`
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

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	// Verify embedded titlebar insets on both Windows (controls right) and macOS (traffic lights left)
	tester.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight, Right: 138, Bottom: EmbeddedTitleBarHeight})
	tester.Frame()
	winTitleRect, ok := tester.Find(brand.Name)
	if !ok || !tester.DragRegionAt(winTitleRect.Center()) {
		t.Fatalf("expected Windows embedded top bar title/empty region (%v) to be a window drag handle", winTitleRect)
	}

	tester.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight, Left: 72, ControlsLeft: 16, Bottom: 30})
	tester.Frame()
	macTitleRect, ok := tester.Find(brand.Name)
	if !ok || macTitleRect.X < 72 || !tester.DragRegionAt(macTitleRect.Center()) {
		t.Fatalf("expected macOS traffic-light inset to shift %s title >= 72px, got %v", brand.Name, macTitleRect)
	}

	allSections := []int{
		sectionOverview,
		sectionNodes,
		sectionEvents,
		sectionCRDs,
		sectionPods,
		sectionDeployments,
		sectionStatefulSets,
		sectionDaemonSets,
		sectionJobs,
		sectionCronJobs,
		sectionServices,
		sectionIngresses,
		sectionGateways,
		sectionPortForwards,
		sectionPVCs,
		sectionConfigMaps,
		sectionSecrets,
		sectionHelmReleases,
		sectionHelmRepos,
	}
	for _, sec := range allSections {
		a.section.Set(sec)
		tester.Frame()
		if untracked := tester.Untracked(); len(untracked) > 0 {
			t.Fatalf("untracked signal reads in section %d: %v", sec, untracked)
		}
	}

	// Secret Inspector: YAML first (tab 0), Data tab (tab 1) with mask & reveal, Events (tab 2)
	a.openInspector("Secret", "default", "app-secret", secRaw, nil, 0)
	tester.Frame()
	if a.insp.editor.Buffer.Language() != langYAML {
		t.Fatalf("expected YAML syntax language on Secret default YAML tab, got %v", a.insp.editor.Buffer.Language())
	}
	a.insp.tab.Set(dataTabIndex)
	tester.Frame()
	if strings.Contains(a.insp.editor.Buffer.String(), "top-secret-tok") {
		t.Fatalf("secret value must be masked by default, got: %s", a.insp.editor.Buffer.String())
	}
	a.insp.secretReveal.Set(true)
	tester.Frame()
	if !strings.Contains(a.insp.editor.Buffer.String(), "top-secret-tok") {
		t.Fatalf("expected decoded secret value after enabling Reveal Values, got: %s", a.insp.editor.Buffer.String())
	}
	a.insp.tab.Set(inspectorTabIndex(a.inspector.Peek(), tabKindEvents))
	tester.Frame()
	if activeInspectorTabKind(a.inspector.Peek(), 2) != tabKindEvents {
		t.Fatalf("expected tab 2 to be Events tab for Secret")
	}
	a.closeInspector()
	tester.Frame()

	// Helm Release Inspector: syntax-highlighted YAML & native DiffView (Split + Unified)
	a.openInspector("HelmRelease", "monitoring", "prometheus", "", nil, 0)
	a.helmUI.loading.Set(false)
	a.helmUI.diffRev.Set(2)
	a.helmUI.detail.Set(&helm.ReleaseDetail{
		Name:               "prometheus",
		Namespace:          "monitoring",
		Revision:           3,
		Status:             "deployed",
		ChartName:          "kube-prometheus-stack",
		ChartVersion:       "65.0.0",
		AppVersion:         "v0.77.1",
		Updated:            now.Format(time.RFC3339),
		Description:        "Upgrade complete",
		Notes:              "Prometheus is running.",
		UserValuesYAML:     "replicas: 2\nretention: 14d\n",
		ComputedValuesYAML: "replicas: 2\nretention: 14d\n",
		ManifestYAML:       "apiVersion: v1\nkind: Service\nmetadata:\n  name: prom\n",
		History: []helm.RevisionItem{
			{Revision: 3, Status: "deployed", Chart: "kube-prometheus-stack-65.0.0", Description: "Upgrade complete", UserValuesYAML: "replicas: 2\nretention: 14d\n", ManifestYAML: "apiVersion: v1\nkind: Service\nmetadata:\n  name: prom\n"},
			{Revision: 2, Status: "superseded", Chart: "kube-prometheus-stack-64.0.0", Description: "Initial deploy", UserValuesYAML: "replicas: 1\nretention: 7d\n", ManifestYAML: "apiVersion: v1\nkind: Service\nmetadata:\n  name: prom-old\n"},
		},
	})
	tester.Frame()
	a.helmUI.inspTab.Set(1) // Values (User)
	tester.Frame()
	if a.helmUI.editor.Buffer.Language() != langYAML || !strings.Contains(a.helmUI.editor.Buffer.String(), "retention: 14d") {
		t.Fatalf("expected Helm Values editor with YAML language, got lang=%v text=%q", a.helmUI.editor.Buffer.Language(), a.helmUI.editor.Buffer.String())
	}
	a.helmUI.inspTab.Set(4) // History & Diff (Split)
	tester.Frame()
	added, deleted := a.helmUI.diffEditor.Stats()
	if added == 0 || deleted == 0 || len(a.helmUI.diffEditor.Hunks()) == 0 {
		t.Fatalf("expected non-empty Helm DiffView stats & hunks, got +%d -%d hunks=%d", added, deleted, len(a.helmUI.diffEditor.Hunks()))
	}
	a.helmUI.diffLayout.Set(1) // Switch to Unified DiffView
	tester.Frame()
	a.helmUI.diffMode.Set(1) // Switch to Manifest Diff
	tester.Frame()
	if !strings.Contains(a.helmUI.diffEditor.Old.String(), "prom-old") || !strings.Contains(a.helmUI.diffEditor.New.String(), "name: prom") {
		t.Fatalf("expected Manifest Diff buffers to sync")
	}
	a.closeInspector()
	tester.Frame()

	// Writable syntax-highlighted YAML & Helm Values dialogs (mount + remount)
	a.openNewYAMLModal("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\n")
	tester.Frame()
	if a.dialogs.yamlEdit.editor.Buffer.Language() != langYAML || !strings.Contains(a.dialogs.yamlEdit.editor.Buffer.String(), "kind: ConfigMap") {
		t.Fatalf("expected writable YAML editor modal to load manifest")
	}
	a.dialogs.yamlEdit.open.Set(false)
	tester.Frame()

	a.openInstallChartModal("bitnami/nginx", "18.0.0", "")
	tester.Frame()
	if a.dialogs.helmModal.valuesEditor.Buffer.Language() != langYAML {
		t.Fatalf("expected Helm Values editor modal with YAML language")
	}
	a.dialogs.helmModal.open.Set(false)
	tester.Frame()

	// Node Inspector Cordon / Uncordon action button
	a.openInspectorState(inspectorState{Kind: "Node", Name: "worker-1", RawJSON: `{"kind":"Node","spec":{"unschedulable":false}}`, Unschedulable: false})
	tester.Frame()
	if !tester.HasText("Cordon…") {
		t.Fatalf("expected Cordon… button for schedulable Node")
	}
	a.openInspectorState(inspectorState{Kind: "Node", Name: "worker-1", RawJSON: `{"kind":"Node","spec":{"unschedulable":true}}`, Unschedulable: true})
	tester.Frame()
	if !tester.HasText("Uncordon…") {
		t.Fatalf("expected Uncordon… button for cordoned Node")
	}
	a.closeInspector()
	tester.Frame()

	// Pod Inspector live streaming controls, Shell tab, and Port Forward modal
	a.openInspector("Pod", "monitoring", "broken-job-0", `{"kind":"Pod"}`, []string{"worker"}, 0)
	a.insp.tab.Set(podTabLogs)
	a.logs.text.Set("line 1\nline 2\n")
	a.logs.streamLive.Set(true)
	tester.Frame()
	if !tester.HasText("LIVE") || !tester.HasText("Follow") {
		t.Fatalf("expected Pod streaming controls and LIVE badge")
	}
	a.insp.tab.Set(podTabShell)
	tester.Frame()
	if !tester.HasText("Connect Shell") {
		t.Fatalf("expected Pod Shell tab prompt")
	}
	a.openPortForwardModal("Service", "default", "api-svc", `{"kind":"Service","spec":{"ports":[{"port":443}]}}`)
	tester.Frame()
	if !tester.HasText(":443") {
		t.Fatalf("expected Port Forward modal with detected port :443")
	}
	a.pf.modalOpen.Set(false)
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads after interactions: %v", untracked)
	}
}

type mockExecConn struct {
	outR *io.PipeReader
	outW *io.PipeWriter
	inR  *io.PipeReader
	inW  *io.PipeWriter

	mu         sync.Mutex
	cols, rows int
	once       sync.Once
}

func newMockExecConn() *mockExecConn {
	outR, outW := io.Pipe()
	inR, inW := io.Pipe()
	return &mockExecConn{outR: outR, outW: outW, inR: inR, inW: inW}
}

func (m *mockExecConn) Read(p []byte) (int, error)  { return m.outR.Read(p) }
func (m *mockExecConn) Write(p []byte) (int, error) { return m.inW.Write(p) }
func (m *mockExecConn) Resize(cols, rows int) error {
	m.mu.Lock()
	m.cols, m.rows = cols, rows
	m.mu.Unlock()
	return nil
}
func (m *mockExecConn) Close() error {
	m.once.Do(func() {
		_ = m.outR.Close()
		_ = m.outW.Close()
		_ = m.inR.Close()
		_ = m.inW.Close()
	})
	return nil
}

func TestGhosttyTerminalPluginWithCustomConn(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skipf("libghostty-vt not available: %v", err)
	}

	mockConn := newMockExecConn()
	defer mockConn.Close()

	term, err := terminal.New(terminal.Options{Conn: mockConn})
	if err != nil {
		t.Fatalf("terminal.New failed: %v", err)
	}
	defer term.Close()

	a := New(nil, nil)
	a.openInspector("Pod", "default", "demo-pod", `{"kind":"Pod"}`, []string{"app"}, 0)
	a.insp.tab.Set(podTabShell)
	a.exec.mu.Lock()
	a.exec.term = term
	a.exec.mu.Unlock()
	a.exec.status.Set("Connected")
	a.exec.sessionID.Set(1)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	mockConn.mu.Lock()
	cols, rows := mockConn.cols, mockConn.rows
	mockConn.mu.Unlock()
	if cols <= 0 || rows <= 0 {
		t.Fatalf("expected terminal.View to call Resize with positive dimensions, got %dx%d", cols, rows)
	}

	_, _ = mockConn.outW.Write([]byte("\x1b[32mroot@demo-pod:/#\x1b[0m hello-from-ghostty\r\n"))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if strings.Contains(term.Text(), "hello-from-ghostty") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !strings.Contains(term.Text(), "hello-from-ghostty") {
		t.Fatalf("expected Ghostty terminal buffer to render container output, got:\n%s", term.Text())
	}
}

func TestPreferencesPersistenceAndThemes(t *testing.T) {
	// 1. Verify Normalize clamps out-of-range and unknown values cleanly
	bad := UserPreferences{
		ThemeMode:        99,
		ThemePreset:      "nonexistent",
		AccentColor:      "unknown",
		UIDensity:        -5,
		UIScale:          300,
		SidebarWidth:     50,
		InspectorHeight:  20,
		EditorFontSize:   99,
		TerminalFontSize: 2,
		HelmDiffLayout:   7,
		DefaultShell:     "/bin/bogus",
		PodLogTail:       "999999",
		LastNamespace:    "",
	}.Normalize()
	def := DefaultPreferences()
	if bad.ThemeMode != def.ThemeMode || bad.ThemePreset != "default" || bad.AccentColor != "" ||
		bad.UIDensity != def.UIDensity || bad.UIScale != def.UIScale || bad.SidebarWidth != def.SidebarWidth ||
		bad.EditorFontSize != def.EditorFontSize || bad.TerminalFontSize != def.TerminalFontSize ||
		bad.PodLogTail != def.PodLogTail || bad.DefaultShell != def.DefaultShell ||
		bad.LastNamespace != "All Namespaces" {
		t.Fatalf("Normalize did not sanitize invalid preferences: %+v", bad)
	}

	// 2. Verify all 10 theme presets build valid UI, Editor, and Ghostty Terminal themes
	for _, p := range themePresets {
		b := resolveThemeBundle(p.ID, "", 1)
		if b.lightUI == nil || b.darkUI == nil || b.lightEd == nil || b.darkEd == nil || b.lightTerm == nil || b.darkTerm == nil {
			t.Fatalf("theme preset %q returned nil bundle component", p.ID)
		}
		if b.lightUI.Dark || !b.darkUI.Dark {
			t.Fatalf("theme preset %q has inverted Dark flags", p.ID)
		}
		if css := windowBackgroundCSS(p.ID, 0); !strings.HasPrefix(css, "light-dark(") {
			t.Fatalf("expected light-dark() CSS for auto mode, got %q", css)
		}
	}

	// 3. Verify BindPreferences restores state and applies custom theme + accent + density
	initial := UserPreferences{
		ThemeMode:          2, // Dark
		ThemePreset:        "catppuccin",
		AccentColor:        "emerald",
		UIDensity:          0, // Compact
		UIScale:            115,
		SidebarWidth:       250,
		InspectorHeight:    360,
		EditorFontSize:     15,
		TerminalFontSize:   14,
		SoftWrapDefault:    true,
		HideManaged:        false,
		HelmDiffLayout:     1,
		HelmDiffExpand:     true,
		DefaultShell:       "/bin/bash",
		WatchEnabled:       false,
		RestoreLastContext: true,
		LastNamespace:      "monitoring",
		PodLogTail:         "500",
		PodLogTimestamps:   true,
		PodLogFollow:       true,
		PortForwardOpen:    false,
	}
	store := NewMemoryPrefStore(&initial)
	a := New(nil, nil)
	a.BindPreferences(store)

	if a.themePreset.Peek() != "catppuccin" || a.accentColor.Peek() != "emerald" ||
		a.namespace.Peek() != "monitoring" || a.insp.editor.Font.Size != 15 ||
		a.helmUI.diffEditor.Font.Size != 15 || a.logs.tail.Peek() != "500" ||
		!a.insp.wrap.Peek() || a.insp.clean.Peek() {
		t.Fatalf("BindPreferences did not restore expected signals/editor settings")
	}

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	curTheme := ui.Untrack(a.uiCtx.Theme)
	if !curTheme.Dark || curTheme.Background != s.Hex("#1e1e2e") || curTheme.Accent != s.Hex("#10b981") || curTheme.Spacing != 3 {
		t.Fatalf("expected Catppuccin Mocha + Emerald + Compact theme, got Dark=%v Bg=%v Accent=%v Spacing=%v",
			curTheme.Dark, curTheme.Background, curTheme.Accent, curTheme.Spacing)
	}
	if z := ui.Untrack(a.uiCtx.Zoom); z < 1.149 || z > 1.151 {
		t.Fatalf("expected restored UIScale=115 to apply 1.15x zoom, got %.4f", z)
	}

	// 4. Open Preferences dialog and exercise all 5 left-sidebar sections (General, Appearance, Cluster & Logs, Editor & Terminal, About)
	a.prefsOpen.Set(true)
	for tab := range prefsTabCount {
		a.prefsTab.Set(tab)
		tester.Frame()
		if untracked := tester.Untracked(); len(untracked) > 0 {
			t.Fatalf("untracked signal reads in Preferences tab %d: %v", tab, untracked)
		}
	}
	if !tester.HasText("Preferences") || !tester.HasText(brand.ShortVersion()) || !tester.HasText(brand.License) {
		t.Fatalf("expected Preferences dialog heading, version %q, and license %q on About tab", brand.ShortVersion(), brand.License)
	}

	// Switch to Nord Light live and verify UI + Editor themes update
	a.themePreset.Set("nord")
	a.accentColor.Set("")
	a.themeMode.Set(1) // Light
	a.editorFontSize.Set(14)
	tester.Frame()

	curTheme = ui.Untrack(a.uiCtx.Theme)
	if curTheme.Dark || curTheme.Background != s.Hex("#eceff4") || a.insp.editor.Font.Size != 14 {
		t.Fatalf("expected live switch to Nord Light + 14px editor font, got Dark=%v Bg=%v Font=%.1f",
			curTheme.Dark, curTheme.Background, a.insp.editor.Font.Size)
	}

	// Flush persistence and verify round-trip save
	a.FlushPreferences()
	saved, ok := store.Load()
	if !ok || saved.ThemePreset != "nord" || saved.ThemeMode != 1 || saved.EditorFontSize != 14 {
		t.Fatalf("expected FlushPreferences to persist updated settings, got ok=%v %+v", ok, saved)
	}

	// Reset to defaults and verify
	a.ResetPreferences()
	tester.Frame()
	if a.themePreset.Peek() != "default" || a.themeMode.Peek() != 0 || a.editorFontSize.Peek() != 12.5 || a.uiScale.Peek() != 100 {
		t.Fatalf("ResetPreferences did not restore defaults: preset=%q mode=%d font=%.1f scale=%.0f",
			a.themePreset.Peek(), a.themeMode.Peek(), a.editorFontSize.Peek(), a.uiScale.Peek())
	}
	if z := ui.Untrack(a.uiCtx.Zoom); z != 1 {
		t.Fatalf("expected ResetPreferences to restore 1.0x zoom, got %.4f", z)
	}

	a.prefsOpen.Set(false)
	tester.Frame()
	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads after Preferences interactions: %v", untracked)
	}
}

func TestVisualCraftIconsEmptyStatesAndAppIcon(t *testing.T) {
	// 1. Verify every vector icon has zero unsupported SVG primitives
	for i, ic := range allAppIcons() {
		if ic == nil {
			t.Fatalf("icon %d is nil", i)
		}
		if unsup := ic.Unsupported(); len(unsup) > 0 {
			t.Fatalf("icon %d has unsupported SVG features: %v", i, unsup)
		}
	}

	// 2. Verify programmatic PNG rasterization for window / Dock / Tray icons
	pngHeader := "\x89PNG\r\n\x1a\n"
	for name, data := range map[string][]byte{
		"BrandIconPNG(128)":      BrandIconPNG(128),
		"TrayIconPNG(64, false)": TrayIconPNG(64, false),
		"TrayIconPNG(36, true)":  TrayIconPNG(36, true),
	} {
		if len(data) < 32 || string(data[:8]) != pngHeader {
			t.Fatalf("%s did not return valid PNG bytes (len=%d)", name, len(data))
		}
	}

	// 3. Verify empty states (both truly empty and filtered empty) + tray menu builder
	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		Pods: []kube.PodItem{
			{Name: "web-0", Namespace: "default", Status: "Running", Ready: "1/1", Age: "2m", RawJSON: `{"kind":"Pod"}`},
		},
	})

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	// Empty Port Forwards section
	a.section.Set(sectionPortForwards)
	tester.Frame()
	if !tester.HasText("No Port Forwards Found") {
		t.Fatalf("expected empty state for Port Forwards")
	}

	// Filtered empty Pods section
	a.section.Set(sectionPods)
	a.search.Set("zzz-nonexistent-pod")
	tester.Frame()
	if !tester.HasText("No matching Pods") || !tester.HasText("Clear Search") {
		t.Fatalf("expected filtered empty state with Clear Search button for Pods")
	}
	a.search.Set("")
	tester.Frame()
	if !tester.HasText("web-0") {
		t.Fatalf("expected pod table row after clearing search")
	}

	// Tray menu & tooltip with active port-forwards
	pfs := []kube.PortForwardItem{
		{ID: "pf-1", TargetKind: "Service", Namespace: "default", TargetName: "web", LocalPort: 8080, RemotePort: 80, Status: "Active"},
	}
	a.pf.items.Set(&pfs)
	if tip := a.trayTooltipText(); !strings.Contains(tip, "1 active port-forward") {
		t.Fatalf("unexpected tray tooltip: %q", tip)
	}
	if menu := a.buildTrayMenu(); menu == nil {
		t.Fatalf("expected non-nil tray menu")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in visual craft test: %v", untracked)
	}
}

func TestExternalEditorDetectionAndCommandBuilder(t *testing.T) {
	// 1. Auto-detection always starts with Built-in and ends with Custom
	eds := DetectExternalEditors()
	if len(eds) < 2 || eds[0].ID != "builtin" || eds[len(eds)-1].ID != "custom" {
		t.Fatalf("unexpected detected editors boundaries: %+v", eds)
	}
	t.Logf("Detected %d editor options on this host:", len(eds))
	for _, e := range eds {
		t.Logf("  - %s (%s): %s %v", e.ID, e.DisplayLabel(), e.Command, e.Args)
	}

	// 2. Quoted command splitting preserves Windows backslashes & spaces
	parts := splitCommandArgs(`"C:\Program Files\Sublime Text\subl.exe" --wait "{file}"`)
	if len(parts) != 3 || parts[0] != `C:\Program Files\Sublime Text\subl.exe` || parts[1] != "--wait" || parts[2] != "{file}" {
		t.Fatalf("unexpected splitCommandArgs output: %#v", parts)
	}

	// 3. BuildExternalEditorCommand: preset, custom with {file}, custom without {file}, empty custom
	preset := ExternalEditorOption{ID: "zed", Name: "Zed", Command: "/usr/bin/zed", Args: []string{"--wait"}, Detected: true}
	bin, args, err := BuildExternalEditorCommand(preset, "", "/tmp/pod.yaml")
	if err != nil || bin != "/usr/bin/zed" || len(args) != 2 || args[0] != "--wait" || args[1] != "/tmp/pod.yaml" {
		t.Fatalf("preset build mismatch: bin=%q args=%v err=%v", bin, args, err)
	}

	customOpt := ExternalEditorOption{ID: "custom", Name: "Custom Command…", Detected: true}
	bin, args, err = BuildExternalEditorCommand(customOpt, `"C:\Tools\myed.exe" --flag "{file}"`, `C:\Temp\demo.yaml`)
	if err != nil || bin != `C:\Tools\myed.exe` || len(args) != 2 || args[1] != `C:\Temp\demo.yaml` {
		t.Fatalf("custom {file} build mismatch: bin=%q args=%v err=%v", bin, args, err)
	}

	bin, args, err = BuildExternalEditorCommand(customOpt, `code --wait`, `/tmp/a.yaml`)
	if err != nil || bin != "code" || len(args) != 2 || args[0] != "--wait" || args[1] != "/tmp/a.yaml" {
		t.Fatalf("custom append build mismatch: bin=%q args=%v err=%v", bin, args, err)
	}

	if _, _, err := BuildExternalEditorCommand(customOpt, "   ", "/tmp/a.yaml"); err == nil {
		t.Fatalf("expected error for empty custom editor command")
	}

	// 4. Preferences persistence & UI rendering (including Custom Command input + External Session dialog)
	initial := DefaultPreferences()
	initial.ExternalEditor = "custom"
	initial.CustomEditorCmd = "code --wait {file}"
	store := NewMemoryPrefStore(&initial)

	a := New(nil, nil)
	a.BindPreferences(store)
	if a.externalEditor.Peek() != "custom" || a.customEditorCmd.Peek() != "code --wait {file}" {
		t.Fatalf("external editor preferences not restored")
	}

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabEditor) // Editor & Terminal tab
	tester.Frame()
	if !tester.HasText("Preferred YAML Editor") || !tester.HasText("Re-scan") {
		t.Fatalf("expected YAML Editor section in Preferences")
	}
	a.prefsOpen.Set(false)
	tester.Frame()

	// Exercise non-blocking external edit session dialog rendering & clean dismissal
	a.extEdit.title.Set("Deployment default/api")
	a.extEdit.editor.Set("Notepad")
	a.extEdit.file.Set(`C:\Temp\` + brand.TempFilePrefix + `Deployment-default-api.yaml`)
	a.extEdit.open.Set(true)
	tester.Frame()
	if !tester.HasText("Apply Changes") || !tester.HasText("Waiting for saved changes…") {
		t.Fatalf("expected external edit session dialog content")
	}
	a.extEdit.modified.Set(true)
	tester.Frame()
	if !tester.HasText("File modified — ready to apply") {
		t.Fatalf("expected modified status pill in external edit dialog")
	}
	a.closeExternalEditSession()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in external editor test: %v", untracked)
	}
}

func TestI18nZhCNParityAndLiveSwitching(t *testing.T) {
	// 1. Verify 100% key parity between enMessages and zhCNMessages
	for k, enVal := range enMessages {
		zhVal, ok := zhCNMessages[k]
		if !ok || strings.TrimSpace(zhVal) == "" {
			t.Errorf("missing or empty zh-CN translation for key %q (en=%q)", k, enVal)
		}
		if strings.Contains(strings.ToLower(enVal), strings.ToLower(brand.Name)) || strings.Contains(strings.ToLower(zhVal), strings.ToLower(brand.Name)) {
			t.Errorf("i18n key %q should use brand.Name via format placeholder instead of hardcoding app name", k)
		}
	}
	for k := range zhCNMessages {
		if _, ok := enMessages[k]; !ok {
			t.Errorf("orphan zh-CN key %q not present in enMessages", k)
		}
	}

	// 2. Verify canonical Kubernetes API terms remain intact in zh-CN per official K8s zh-cn style guide
	for _, key := range []string{
		"nav.pods", "nav.deployments", "nav.statefulsets", "nav.daemonsets",
		"nav.jobs", "nav.cronjobs", "nav.services", "nav.ingresses", "nav.gateways",
		"nav.pvcs", "nav.configmaps", "nav.secrets", "nav.helmReleases",
	} {
		en := enMessages[key]
		zh := zhCNMessages[key]
		// Canonical singular K8s resource names (Pod, Deployment, StatefulSet, DaemonSet, Job, CronJob, Service, Ingress, PVC, ConfigMap, Secret, Release)
		if zh == "" || strings.Contains(zh, "豆荚") || strings.Contains(zh, "秘密") {
			t.Fatalf("unexpected K8s terminology translation for %q: en=%q zh=%q", key, en, zh)
		}
	}

	// 3. Verify live zero-restart language switching en -> zh-CN -> en + persistence
	initial := DefaultPreferences()
	initial.Language = langEN
	store := NewMemoryPrefStore(&initial)

	a := New(nil, nil)
	a.BindPreferences(store)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		Nodes:      []kube.NodeItem{{Name: "node-1", Status: "Ready", Roles: "worker", Age: "1d", RawJSON: `{"kind":"Node"}`}},
		Pods:       []kube.PodItem{{Name: "api-0", Namespace: "default", Status: "Running", Ready: "1/1", Age: "5m", RawJSON: `{"kind":"Pod"}`}},
	})

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("Cluster Overview") || !tester.HasText("No kubeconfig found") {
		t.Fatalf("expected English UI initially")
	}

	// Switch live to Simplified Chinese (zh-CN)
	a.language.Set(langZHCN)
	tester.Frame()
	if !tester.HasText("集群概览") || !tester.HasText("未找到 kubeconfig") || !tester.HasText("工作负载") || !tester.HasText("Pod") || !tester.HasText("Deployment") {
		t.Fatalf("expected live switch to zh-CN UI with intact K8s terms")
	}
	if a.namespace.Peek() != "全部命名空间" {
		t.Fatalf("expected All Namespaces sentinel to localize to 全部命名空间, got %q", a.namespace.Peek())
	}

	// Exercise Preferences dialog + Nodes/Pods views + Tray menu in zh-CN
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabGeneral)
	tester.Frame()
	if !tester.HasText("偏好设置") || !tester.HasText("显示语言") || !tester.HasText("关闭窗口时最小化到系统托盘") {
		t.Fatalf("expected localized General Preferences tab in zh-CN")
	}
	a.prefsTab.Set(prefsTabAppearance)
	tester.Frame()
	if !tester.HasText("外观模式") || !tester.HasText("界面密度") || !tester.HasText("配色主题") {
		t.Fatalf("expected localized Appearance Preferences tab in zh-CN")
	}
	a.prefsOpen.Set(false)
	a.section.Set(sectionNodes)
	tester.Frame()
	if !tester.HasText("节点 (Nodes)") {
		t.Fatalf("expected localized Nodes section header")
	}
	if tip := a.buildTrayMenu(); tip == nil {
		t.Fatalf("expected localized tray menu")
	}

	// Persist and confirm canonical namespace is saved
	a.FlushPreferences()
	saved, ok := store.Load()
	if !ok || saved.Language != langZHCN || saved.LastNamespace != allNamespacesCanonical {
		t.Fatalf("unexpected persisted preferences after zh-CN switch: ok=%v %+v", ok, saved)
	}

	// Switch back to English live
	a.language.Set(langEN)
	a.section.Set(sectionOverview)
	tester.Frame()
	if !tester.HasText("Cluster Overview") || a.namespace.Peek() != "All Namespaces" {
		t.Fatalf("expected clean live switch back to English, ns=%q", a.namespace.Peek())
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in i18n test: %v", untracked)
	}
}

func TestGatewayAPIViewsAndInteractions(t *testing.T) {
	initial := DefaultPreferences()
	initial.Language = langEN
	store := NewMemoryPrefStore(&initial)

	a := New(nil, nil)
	a.BindPreferences(store)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces"},
		FetchedAt:  time.Now(),
	})
	a.section.Set(sectionGateways)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	// 1. Not-installed empty state (en & zh-CN)
	tester.Frame()
	if !tester.HasText("Gateway API Not Installed") {
		t.Fatalf("expected Gateway API Not Installed empty state")
	}
	a.language.Set(langZHCN)
	tester.Frame()
	if !tester.HasText("未安装 Gateway API") {
		t.Fatalf("expected localized zh-CN Gateway API Not Installed state")
	}
	a.language.Set(langEN)
	tester.Frame()

	// 2. Installed Gateway API with Gateways, multi-protocol Routes, and GatewayClasses
	now := time.Now()
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces:          []string{"All Namespaces", "default", "infra"},
		GatewayAPIInstalled: true,
		GatewayClasses: []kube.GatewayClassItem{
			{Name: "envoy", Controller: "gateway.envoyproxy.io/gatewayclass-controller", Description: "Envoy Proxy", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "2d", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"GatewayClass","metadata":{"name":"envoy"}}`},
		},
		Gateways: []kube.GatewayItem{
			{Name: "prod-gw", Namespace: "infra", Class: "envoy", Listeners: "80/HTTP, 443/HTTPS", Addresses: "203.0.113.50", AttachedRoutes: 2, Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "1d", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"Gateway","metadata":{"name":"prod-gw","namespace":"infra"}}`},
		},
		GatewayRoutes: []kube.GatewayRouteItem{
			{Key: "HTTPRoute/default/web-route", Kind: "HTTPRoute", Name: "web-route", Namespace: "default", ParentRefs: "infra/prod-gw:https", Hostnames: "app.example.com", Backends: "web-svc:8080", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "3h", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"HTTPRoute","metadata":{"name":"web-route","namespace":"default"}}`},
			{Key: "GRPCRoute/default/rpc-route", Kind: "GRPCRoute", Name: "rpc-route", Namespace: "default", ParentRefs: "infra/prod-gw", Hostnames: "grpc.example.com", Backends: "rpc-svc:9090", Status: "BackendNotFound", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "2h", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1","kind":"GRPCRoute","metadata":{"name":"rpc-route","namespace":"default"}}`},
			{Key: "TCPRoute/default/db-tcp", Kind: "TCPRoute", Name: "db-tcp", Namespace: "default", ParentRefs: "other-gw:5432", Hostnames: "-", Backends: "pg-svc:5432", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1alpha2", CreatedAt: now, Age: "1h", RawJSON: `{"apiVersion":"gateway.networking.k8s.io/v1alpha2","kind":"TCPRoute","metadata":{"name":"db-tcp","namespace":"default"}}`},
		},
	})
	tester.Frame()
	if !tester.HasText("prod-gw") || !tester.HasText("Programmed") || !tester.HasText("203.0.113.50") {
		t.Fatalf("expected Gateway row in Gateways tab")
	}

	// Select Gateway -> opens compact Inspector with View Routes + collapsed Actions menu
	a.tables.gateways.sel.Set("infra/prod-gw")
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Kind != "Gateway" || a.inspector.Peek().APIVersion != "gateway.networking.k8s.io/v1" {
		t.Fatalf("expected Gateway inspector open with APIVersion, got %+v", a.inspector.Peek())
	}
	if !tester.HasText("View Routes") {
		t.Fatalf("expected View Routes quick button in Gateway inspector")
	}
	a.insp.actionsOpen.Set(true)
	tester.Frame()
	if !tester.HasText("Edit YAML…") || !tester.HasText("Hide managed fields") || !tester.HasText("Delete…") {
		t.Fatalf("expected Edit YAML, Hide managed fields, and Delete inside collapsed Actions menu")
	}
	a.insp.actionsOpen.Set(false)
	tester.Frame()

	// Exercise collapsed Pod Log Options menu and optional Line Filter toggle
	a.openInspector("Pod", "default", "demo-pod", `{"kind":"Pod"}`, []string{"app"}, 0)
	a.insp.tab.Set(podTabLogs)
	tester.Frame()
	a.insp.logOptsOpen.Set(true)
	tester.Frame()
	if !tester.HasText("Timestamps") || !tester.HasText("Previous") || !tester.HasText("Clear") {
		t.Fatalf("expected Timestamps, Previous, and Clear inside collapsed Pod Log Options menu")
	}
	a.insp.logOptsOpen.Set(false)
	a.insp.tab.Set(inspTabYAML) // YAML tab
	a.insp.filterOpen.Set(true)
	tester.Frame()
	a.insp.filterOpen.Set(false)
	a.closeInspector()
	tester.Frame()

	// Re-select Gateway and test View Attached Routes -> switches to Routes tab filtered by prod-gw
	a.tables.gateways.sel.Set("infra/prod-gw")
	tester.Frame()
	a.viewGatewayRoutes("prod-gw")
	tester.Frame()
	if a.gwTab.Peek() != 1 || !tester.HasText("web-route") || !tester.HasText("rpc-route") || tester.HasText("db-tcp") {
		t.Fatalf("expected Routes tab filtered to prod-gw routes only")
	}

	// Filter Routes by protocol type GRPCRoute
	a.search.Set("")
	a.gwRouteKind.Set("GRPCRoute")
	tester.Frame()
	if !tester.HasText("rpc-route") || tester.HasText("web-route") {
		t.Fatalf("expected GRPCRoute protocol filter to narrow routes")
	}

	// Reset route filter and check GatewayClasses tab (cluster-scoped even when namespace="default")
	a.gwRouteKind.Set(allRouteTypesCanonical)
	a.namespace.Set("default")
	a.gwTab.Set(2)
	tester.Frame()
	if !tester.HasText("gateway.envoyproxy.io/gatewayclass-controller") || !tester.HasText("Envoy Proxy") {
		t.Fatalf("expected cluster-scoped GatewayClass visible under namespace filter")
	}

	// Live switch to zh-CN localizes route filter sentinel & tabs
	a.language.Set(langZHCN)
	a.gwTab.Set(1)
	tester.Frame()
	if a.gwRouteKind.Peek() != "全部路由类型" || !tester.HasText("路由") || !tester.HasText("GatewayClass") {
		t.Fatalf("expected localized zh-CN Gateway tabs and route filter, gwRouteKind=%q", a.gwRouteKind.Peek())
	}

	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in Gateway API test: %v", untracked)
	}
}

func TestNoContextOnboardingMultiContextSwitcherAndSlowLoading(t *testing.T) {
	// 1. No kubeconfig / no context -> onboarding screen renders in both en & zh-CN
	initial := DefaultPreferences()
	initial.Language = langEN
	initial.WatchEnabled = false
	store := NewMemoryPrefStore(&initial)

	a := New(nil, nil)
	a.BindPreferences(store)
	a.kubeconfigErr.Set("read kubeconfig: file does not exist")

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	tester.Frame()
	if !tester.HasText("Connect to a Kubernetes Cluster") || !tester.HasText("Open Kubeconfig File…") || !tester.HasText("Paste Kubeconfig YAML…") {
		t.Fatalf("expected welcoming onboarding screen when no kubeconfig is loaded")
	}
	a.language.Set(langZHCN)
	tester.Frame()
	if !tester.HasText("连接到 Kubernetes 集群") || !tester.HasText("打开 kubeconfig 文件…") {
		t.Fatalf("expected localized zh-CN onboarding screen")
	}
	a.language.Set(langEN)
	tester.Frame()

	// 2. Import multi-context kubeconfig YAML pointing to two mock clusters
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/nodes" {
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[{"metadata":{"name":"alpha-node"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/apis/gateway.networking.k8s.io") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
	}))
	defer srvA.Close()

	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/apis/gateway.networking.k8s.io") {
			http.NotFound(w, r)
			return
		}
		// Slight delay to simulate slower remote cluster
		time.Sleep(150 * time.Millisecond)
		if r.URL.Path == "/api/v1/nodes" {
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"2"},"items":[{"metadata":{"name":"beta-node"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"2"},"items":[]}`))
	}))
	defer srvB.Close()

	multiYAML := "apiVersion: v1\nkind: Config\ncurrent-context: ctx-alpha\nclusters:\n" +
		"  - name: cl-a\n    cluster:\n      server: " + srvA.URL + "\n" +
		"  - name: cl-b\n    cluster:\n      server: " + srvB.URL + "\n" +
		"contexts:\n" +
		"  - name: ctx-alpha\n    context:\n      cluster: cl-a\n" +
		"  - name: ctx-beta\n    context:\n      cluster: cl-b\n      namespace: staging\n"

	a.SetExplicitKubeconfig(t.TempDir()) // isolate from host ~/.kube/config
	if err := a.ImportKubeconfigYAMLToDir(t.TempDir(), "multi-cluster", multiYAML); err != nil {
		t.Fatalf("ImportKubeconfigYAMLToDir failed: %v", err)
	}
	if !a.hasClient.Peek() || len(*a.contextsList.Peek()) != 2 {
		t.Fatalf("expected 2 contexts loaded after import, hasClient=%v ctxs=%d", a.hasClient.Peek(), len(*a.contextsList.Peek()))
	}

	// Open rich Context Switcher popover and verify both contexts + default namespace + Tray submenu
	a.ctxPickerOpen.Set(true)
	tester.Frame()
	if !tester.HasText("Kubernetes Contexts") || !tester.HasText("ctx-alpha") || !tester.HasText("ctx-beta") || !tester.HasText("ns: staging") {
		t.Fatalf("expected rich multi-context popover content")
	}
	if menu := a.buildTrayMenu(); menu == nil {
		t.Fatalf("expected tray menu with context submenu")
	}

	// Switch to ctx-beta -> immediately clears old state, shows Connecting card, applies default namespace
	prevGen := a.contextGen.Load()
	a.SwitchToContext("ctx-beta")
	tester.Frame()
	if a.contextGen.Load() <= prevGen {
		t.Fatalf("expected contextGen to increment on context switch")
	}
	if a.kubeContext.Peek() != "ctx-beta" || a.namespace.Peek() != "staging" || !a.clusterSwitching.Peek() {
		t.Fatalf("unexpected switch state: ctx=%q ns=%q switching=%v", a.kubeContext.Peek(), a.namespace.Peek(), a.clusterSwitching.Peek())
	}
	if !tester.HasText("Connecting to ctx-beta…") {
		t.Fatalf("expected cluster connecting view while switching to slow cluster")
	}
	a.cancelPendingRefresh()
	a.clusterSwitching.Set(false)

	// 3. Slow-network progressive loading states (EmptyState Syncing, Pod Logs loading, Helm loading, CRD instances loading)
	a.section.Set(sectionPods)
	a.namespace.Set(a.t("ns.all"))
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces"},
		Syncing:    true,
		SyncDone:   4,
		SyncTotal:  16,
		FetchedAt:  time.Now(),
	})
	tester.Frame()
	if !tester.HasText("Loading Pods…") || !tester.HasText("Synced 4 of 16 resource groups") {
		t.Fatalf("expected progressive loading state instead of false empty state")
	}

	a.section.Set(sectionHelmReleases)
	a.helmUI.listLoading.Set(true)
	tester.Frame()
	if !tester.HasText("Loading Helm Releases…") {
		t.Fatalf("expected Helm Releases loading state")
	}
	a.helmUI.listLoading.Set(false)

	// 4. Large >32KB JSON resource formats asynchronously off the UI thread without freezing
	bigVal := strings.Repeat("x", 40*1024)
	bigJSON := `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"giant-cm","namespace":"default"},"data":{"blob":"` + bigVal + `"}}`
	a.openInspector("ConfigMap", "default", "giant-cm", bigJSON, nil, 0)
	a.insp.tab.Set(inspTabYAML) // YAML tab
	tester.Frame()
	if !a.insp.formatting.Peek() {
		// It may have already completed if fast; poll briefly for formatted result
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if !a.insp.formatting.Peek() && strings.Contains(a.insp.editor.Buffer.String(), "giant-cm") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a.insp.formatting.Peek() || !strings.Contains(a.insp.editor.Buffer.String(), "giant-cm") {
		t.Fatalf("expected async large YAML formatting to complete cleanly, formatting=%v len=%d", a.insp.formatting.Peek(), len(a.insp.editor.Buffer.String()))
	}

	// Verify Preferences General tab renders Minimize to Tray, and Cluster tab renders Kubeconfig Sources
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabGeneral)
	tester.Frame()
	if !tester.HasText("Minimize to system tray when closing window") {
		t.Fatalf("expected Minimize to tray option in Preferences General tab")
	}
	a.prefsTab.Set(prefsTabCluster)
	tester.Frame()
	if !tester.HasText("KUBECONFIG SOURCES") {
		t.Fatalf("expected KUBECONFIG SOURCES in Preferences Cluster tab")
	}
	// Verify default close quits, opt-in hides only while tray is attached, and MarkQuitting overrides hide
	if a.minimizeToTray.Peek() || a.ShouldHideOnClose() {
		t.Fatalf("expected MinimizeToTray disabled by default")
	}
	a.minimizeToTray.Set(true)
	if a.ShouldHideOnClose() {
		t.Fatalf("expected ShouldHideOnClose false when tray is not attached")
	}
	a.sysTray.attached.Store(true)
	if !a.ShouldHideOnClose() {
		t.Fatalf("expected ShouldHideOnClose true when opted in and tray attached")
	}
	a.MarkQuitting()
	if a.ShouldHideOnClose() {
		t.Fatalf("expected ShouldHideOnClose false once quitting")
	}
	a.ClearQuitting()
	a.FlushPreferences()
	if saved, ok := store.Load(); !ok || !saved.MinimizeToTray {
		t.Fatalf("expected MinimizeToTray preference persisted, ok=%v saved=%+v", ok, saved)
	}
	a.prefsOpen.Set(false)
	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in onboarding/multi-context/slow-loading test: %v", untracked)
	}
}

func TestAccessibilityTreeKeyboardAndHighContrast(t *testing.T) {
	if brand.Name != "Kubenaut" || brand.Slug != "kubenaut" {
		t.Fatalf("expected Kubenaut branding, got Name=%q Slug=%q", brand.Name, brand.Slug)
	}

	initial := DefaultPreferences()
	initial.Language = langEN
	initial.WatchEnabled = false
	store := NewMemoryPrefStore(&initial)

	a := New(nil, nil)
	a.BindPreferences(store)
	now := time.Now()
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces:          []string{"All Namespaces", "default"},
		FetchedAt:           now,
		Nodes:               []kube.NodeItem{{Name: "node-a", Status: "Ready", Roles: "worker", CPU: "4", Memory: "8 Gi", Version: "v1.32.0", InternalIP: "10.0.0.1", OSImage: "Linux", CreatedAt: now, Age: "1d", RawJSON: `{"kind":"Node"}`}},
		Pods:                []kube.PodItem{{Name: "crash-pod", Namespace: "default", Status: "CrashLoopBackOff", Ready: "0/1", Restarts: 3, NodeName: "node-a", ContainersCSV: "app,sidecar", CreatedAt: now, Age: "5m", RawJSON: `{"kind":"Pod"}`}},
		GatewayAPIInstalled: true,
		Gateways:            []kube.GatewayItem{{Name: "main-gw", Namespace: "default", Class: "envoy", Listeners: "80/HTTP", Addresses: "10.0.0.9", AttachedRoutes: 1, Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "2h", RawJSON: `{"kind":"Gateway"}`}},
		GatewayRoutes:       []kube.GatewayRouteItem{{Key: "HTTPRoute/default/web", Kind: "HTTPRoute", Name: "web", Namespace: "default", ParentRefs: "main-gw", Hostnames: "example.com", Backends: "web:80", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", CreatedAt: now, Age: "2h", RawJSON: `{"kind":"HTTPRoute"}`}},
		Events:              []kube.EventItem{{Key: "ev-1", Type: "Warning", Reason: "BackOff", Namespace: "default", Object: "Pod/crash-pod", Count: 3, Message: "Back-off restarting", Timestamp: now, Age: "1m", RawJSON: `{"kind":"Event"}`}},
	})
	rels := []helm.ReleaseItem{{Name: "web", Namespace: "default", Revision: 2, Status: "deployed", Chart: "nginx-1.0.0", UpdatedAt: now, Age: "1h"}}
	a.helmUI.releases.Set(&rels)
	pfs := []kube.PortForwardItem{{ID: "pf-1", TargetKind: "Service", Namespace: "default", TargetName: "web", LocalPort: 8080, RemotePort: 80, Status: "Active", StartedAt: now}}
	a.pf.items.Set(&pfs)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.UseScreenReader()
	tester.Frame()

	assertNoUnlabeledControls := func(contextName string) {
		t.Helper()
		for _, n := range tester.AccessAll() {
			switch n.Role {
			case ui.RoleButton, ui.RoleTextField, ui.RoleComboBox, ui.RolePopUpButton,
				ui.RoleSwitch, ui.RoleCheckBox, ui.RoleStepper, ui.RoleRadio,
				ui.RoleRadioGroup, ui.RoleTable, ui.RoleMenuButton, ui.RoleToggleButton:
				if strings.TrimSpace(n.Name) == "" {
					t.Errorf("[%s] interactive element with role %v has empty accessible name (bounds=%+v)", contextName, n.Role, n.Bounds)
				}
			}
		}
	}

	// 1. Verify landmarks, heading hierarchy, shortcuts, and popup state on Overview
	if _, ok := tester.AccessByRole(ui.RoleBanner, "Application toolbar"); !ok {
		t.Fatalf("expected RoleBanner landmark for top bar")
	}
	if _, ok := tester.AccessByRole(ui.RoleNavigation, "Cluster navigation"); !ok {
		t.Fatalf("expected RoleNavigation landmark for sidebar")
	}
	if _, ok := tester.AccessByRole(ui.RoleMain, "Cluster Overview"); !ok {
		t.Fatalf("expected RoleMain landmark named Cluster Overview")
	}
	h1, ok := tester.AccessByRole(ui.RoleHeading, "Cluster Overview")
	if !ok || h1.Level != 1 {
		t.Fatalf("expected Cluster Overview H1 heading, ok=%v level=%d", ok, h1.Level)
	}
	searchInfo, ok := tester.AccessByRole(ui.RoleTextField, "Filter resources")
	if !ok || !searchInfo.Search || searchInfo.KeyShortcuts == "" {
		t.Fatalf("expected named search field with KeyShortcuts, ok=%v info=%+v", ok, searchInfo)
	}
	refreshInfo, ok := tester.AccessByRole(ui.RoleButton, "Refresh")
	if !ok || refreshInfo.KeyShortcuts == "" {
		t.Fatalf("expected Refresh button with KeyShortcuts, ok=%v info=%+v", ok, refreshInfo)
	}
	ctxInfo, ok := tester.AccessByRole(ui.RoleButton, "Kubernetes Contexts: No Cluster")
	if !ok || ctxInfo.HasPopup != ui.PopupDialog || ctxInfo.Expanded {
		t.Fatalf("expected Context Switcher button with HasPopup=Dialog and Expanded=false, ok=%v info=%+v", ok, ctxInfo)
	}
	assertNoUnlabeledControls("Overview")

	// Keyboard-activate an unhealthy Pod row on Overview -> opens Pod Inspector
	if err := tester.Focus("default/crash-pod"); err != nil {
		t.Fatalf("expected unhealthy pod row on Overview to be keyboard-focusable: %v", err)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Name != "crash-pod" {
		t.Fatalf("expected Enter on Overview unhealthy pod row to open Pod inspector, got %+v", a.inspector.Peek())
	}
	a.closeInspector()
	tester.Frame()

	// Keyboard-activate a metric card on Overview -> navigates to Nodes
	if err := tester.Focus("NODES"); err != nil {
		t.Fatalf("expected NODES metric card on Overview to be keyboard-focusable: %v", err)
	}
	tester.Key(0, ui.KeySpace)
	tester.Frame()
	if a.section.Peek() != sectionNodes {
		t.Fatalf("expected Space on NODES metric card to switch to Nodes, got %d", a.section.Peek())
	}
	a.section.Set(sectionOverview)
	tester.Frame()

	// 2. Context Switcher popover expands & exposes accessible controls
	a.ctxPickerOpen.Set(true)
	tester.Frame()
	ctxInfo, ok = tester.AccessByRole(ui.RoleButton, "Kubernetes Contexts: No Cluster")
	if !ok || !ctxInfo.Expanded {
		t.Fatalf("expected Context Switcher Expanded=true while open, ok=%v info=%+v", ok, ctxInfo)
	}
	assertNoUnlabeledControls("ContextSwitcher")
	a.ctxPickerOpen.Set(false)
	tester.Frame()

	// 3. Keyboard-only F6 landmark cycling & Sidebar arrow+Enter navigation
	tester.Key(0, ui.KeyF6) // -> Top Bar (Context Switcher)
	tester.Frame()
	if !a.topBarEl.FocusWithin() {
		t.Fatalf("expected first F6 to move focus into Top Bar")
	}
	tester.Key(0, ui.KeyF6) // -> Sidebar Navigation (Overview item)
	tester.Frame()
	if !a.sidebarEl.FocusWithin() {
		t.Fatalf("expected second F6 to move focus into Sidebar Navigation")
	}
	tester.Key(0, ui.KeyDown)  // Overview -> Nodes
	tester.Key(0, ui.KeyEnter) // Activate Nodes section
	tester.Frame()
	if a.section.Peek() != sectionNodes {
		t.Fatalf("expected Down+Enter in sidebar to switch to Nodes section, got %d", a.section.Peek())
	}
	if _, ok := tester.AccessByRole(ui.RoleTable, "Nodes"); !ok {
		t.Fatalf("expected named Nodes RoleTable after keyboard navigation")
	}
	assertNoUnlabeledControls("Nodes")

	// 4. Pod Table + Pod Logs Inspector (RoleComplementary, RoleLog, labeled selects & search)
	a.section.Set(sectionPods)
	a.openInspector("Pod", "default", "crash-pod", `{"kind":"Pod"}`, []string{"app", "sidecar"}, 0)
	a.insp.tab.Set(podTabLogs)
	a.logs.text.Set("hello pod log\n")
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleTable, "Pods"); !ok {
		t.Fatalf("expected named Pods RoleTable")
	}
	if _, ok := tester.AccessByRole(ui.RoleComplementary, "Pod: default/crash-pod"); !ok {
		t.Fatalf("expected RoleComplementary inspector landmark")
	}
	if _, ok := tester.AccessByRole(ui.RoleLog, "Pod log output"); !ok {
		t.Fatalf("expected RoleLog live region for Pod logs")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "Close"); !ok {
		t.Fatalf("expected Close button in inspector")
	}
	assertNoUnlabeledControls("Pods+PodLogsInspector")

	// F6 reaches Main Content then Inspector when open
	tester.Key(0, ui.KeyF6) // Sidebar -> Main
	tester.Frame()
	if !a.mainHostEl.FocusWithin() {
		t.Fatalf("expected F6 to reach Main Content landmark")
	}
	tester.Key(0, ui.KeyF6) // Main -> Inspector
	tester.Frame()
	if !a.inspectorEl.FocusWithin() {
		t.Fatalf("expected F6 to reach open Inspector landmark")
	}
	tester.Key(ui.Shift, ui.KeyF6) // Inspector -> Main
	tester.Frame()
	if !a.mainHostEl.FocusWithin() {
		t.Fatalf("expected Shift+F6 to return to Main Content landmark")
	}

	// 5. Helm History & Diff Inspector (labeled hunk buttons, revision listbox, diff segmented controls)
	a.openInspector("HelmRelease", "default", "web", "", nil, 0)
	a.helmUI.loading.Set(false)
	a.helmUI.diffRev.Set(1)
	a.helmUI.detail.Set(&helm.ReleaseDetail{
		Name: "web", Namespace: "default", Revision: 2, Status: "deployed",
		UserValuesYAML: "replicas: 2\n", ManifestYAML: "kind: Service\n",
		History: []helm.RevisionItem{
			{Revision: 2, Status: "deployed", Chart: "nginx-1.0.0", Description: "Upgrade", UserValuesYAML: "replicas: 2\n"},
			{Revision: 1, Status: "superseded", Chart: "nginx-0.9.0", Description: "Install", UserValuesYAML: "replicas: 1\n"},
		},
	})
	a.helmUI.inspTab.Set(4)
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleButton, "Previous change hunk"); !ok {
		t.Fatalf("expected descriptive accessible name on previous change hunk button")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "Next change hunk"); !ok {
		t.Fatalf("expected descriptive accessible name on next change hunk button")
	}
	assertNoUnlabeledControls("HelmDiffInspector")
	a.closeInspector()
	tester.Frame()

	// 6. Gateways Routes tab & Cluster API error RoleAlert
	a.section.Set(sectionGateways)
	a.gwTab.Set(1)
	snapWithErr := *a.snapshot.Peek()
	snapWithErr.Err = "connection refused"
	a.snapshot.Set(&snapWithErr)
	tester.Frame()
	foundAlert := false
	for _, n := range tester.AccessAll() {
		if n.Role == ui.RoleAlert {
			foundAlert = true
			break
		}
	}
	if !foundAlert {
		t.Fatalf("expected RoleAlert for cluster API error banner")
	}
	assertNoUnlabeledControls("GatewaysRoutes")

	// 7. Preferences Dialog: all 5 sidebar tabs have zero unlabeled controls + keyboard radio selection for Theme & Accent
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabGeneral)
	tester.Frame()
	assertNoUnlabeledControls("Preferences-General")

	a.prefsTab.Set(prefsTabAppearance)
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleRadioGroup, "COLOR THEME"); !ok {
		t.Fatalf("expected COLOR THEME RoleRadioGroup in Preferences")
	}
	if _, ok := tester.AccessByRole(ui.RoleRadioGroup, "ACCENT COLOR OVERRIDE"); !ok {
		t.Fatalf("expected ACCENT COLOR OVERRIDE RoleRadioGroup in Preferences")
	}
	assertNoUnlabeledControls("Preferences-Appearance")

	// Keyboard navigate Color Theme radio group: focus System Default -> Right -> Space selects Catppuccin
	if err := tester.Focus("System Default"); err != nil {
		t.Fatalf("expected System Default theme card to be focusable: %v", err)
	}
	tester.Key(0, ui.KeyRight)
	tester.Key(0, ui.KeySpace)
	tester.Frame()
	if a.themePreset.Peek() != "catppuccin" {
		t.Fatalf("expected Right+Space on Color Theme radio group to select catppuccin, got %q", a.themePreset.Peek())
	}

	// Keyboard navigate Accent Color radio group: focus Theme Default -> Right -> Enter selects Blue
	if err := tester.Focus("Theme Default"); err != nil {
		t.Fatalf("expected Theme Default accent chip to be focusable: %v", err)
	}
	tester.Key(0, ui.KeyRight)
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if a.accentColor.Peek() != "blue" {
		t.Fatalf("expected Right+Enter on Accent Color radio group to select blue, got %q", a.accentColor.Peek())
	}

	a.prefsTab.Set(prefsTabCluster)
	tester.Frame()
	assertNoUnlabeledControls("Preferences-Cluster")

	a.prefsTab.Set(prefsTabEditor)
	tester.Frame()
	assertNoUnlabeledControls("Preferences-Editor")

	a.prefsTab.Set(prefsTabAbout)
	tester.Frame()
	assertNoUnlabeledControls("Preferences-About")
	a.prefsOpen.Set(false)
	tester.Frame()

	// 7b. Audit ALL 19 sections & remaining modals for zero unlabeled interactive controls
	for sec := 0; sec < sectionCount; sec++ {
		a.section.Set(sec)
		tester.Frame()
		assertNoUnlabeledControls(a.currentSectionTitle())
	}
	a.openPortForwardModal("Service", "default", "api-svc", `{"kind":"Service","spec":{"ports":[{"port":443}]}}`)
	tester.Frame()
	assertNoUnlabeledControls("PortForwardModal")
	a.pf.modalOpen.Set(false)
	a.openScaleModal("Deployment", "default", "web", 2)
	tester.Frame()
	assertNoUnlabeledControls("ScaleModal")
	a.dialogs.scale.open.Set(false)
	a.openNewYAMLModal("apiVersion: v1\nkind: ConfigMap\n")
	tester.Frame()
	assertNoUnlabeledControls("YAMLEditModal")
	a.dialogs.yamlEdit.open.Set(false)
	a.openInstallChartModal("bitnami/nginx", "18.0.0", "")
	tester.Frame()
	assertNoUnlabeledControls("HelmInstallModal")
	a.dialogs.helmModal.open.Set(false)
	a.openPasteKubeconfigModal()
	tester.Frame()
	assertNoUnlabeledControls("PasteKubeconfigModal")
	a.dialogs.kcPaste.open.Set(false)
	tester.Frame()

	// 8. OS Accessibility Preferences (HighContrast + TextScale) apply live to active theme
	baseTheme := ui.Untrack(a.uiCtx.Theme)
	baseFont := baseTheme.FontSize
	baseBorder := baseTheme.Border
	tester.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 1.25})
	tester.Frame()
	hcTheme := ui.Untrack(a.uiCtx.Theme)
	if hcTheme.FontSize <= baseFont {
		t.Fatalf("expected OS TextScale=1.25 to increase theme FontSize (base=%.2f got=%.2f)", baseFont, hcTheme.FontSize)
	}
	if hcTheme.Border == baseBorder {
		t.Fatalf("expected OS HighContrast=true to strengthen theme Border color (still %v)", hcTheme.Border)
	}

	// 9. Verify screen-reader announcements were emitted during navigation & inspector lifecycle
	if anns := tester.Announcements(); len(anns) == 0 {
		t.Fatalf("expected non-empty screen-reader announcements for navigation/inspector actions")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in accessibility test: %v", untracked)
	}
}

func TestInspectorResourceEventsTab(t *testing.T) {
	now := time.Now()

	// Mock API server returning an extra older event for Deployment/default/api-server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/namespaces/default/events" && strings.Contains(r.URL.Query().Get("fieldSelector"), "involvedObject.name=api-server") {
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"uid":"ev-api-fetched","namespace":"default","creationTimestamp":"2026-12-13T08:00:00Z"},"type":"Normal","reason":"ScalingReplicaSet","message":"Scaled up replica set api-server-abc to 3","reportingComponent":"deployment-controller","count":1,"lastTimestamp":"2026-12-13T08:00:00Z","involvedObject":{"kind":"Deployment","namespace":"default","name":"api-server"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()

	kcPath := filepath.Join(t.TempDir(), "config")
	kcYAML := "apiVersion: v1\nkind: Config\ncurrent-context: test\nclusters:\n- name: c\n  cluster:\n    server: " + srv.URL + "\ncontexts:\n- name: test\n  context:\n    cluster: c\n"
	if err := os.WriteFile(kcPath, []byte(kcYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	cli, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatalf("kube.NewClient: %v", err)
	}

	a := New(cli, nil)
	a.autoRefresh.Set(false)
	a.section.Set(sectionPods)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces:  []string{"All Namespaces", "default"},
		FetchedAt:   now,
		Nodes:       []kube.NodeItem{{Name: "worker-1", Status: "Ready", Roles: "worker", Age: "1d", RawJSON: `{"kind":"Node"}`}},
		Pods:        []kube.PodItem{{Name: "api-0", Namespace: "default", Status: "CrashLoopBackOff", Ready: "0/1", ContainersCSV: "app", Age: "5m", RawJSON: `{"kind":"Pod"}`}},
		Deployments: []kube.DeploymentItem{{Name: "api-server", Namespace: "default", Ready: "2/2", ReadyReplicas: 2, DesiredReplicas: 2, Age: "1h", RawJSON: `{"kind":"Deployment"}`}},
		PVCs:        []kube.PVCItem{{Name: "pg-data", Namespace: "default", Status: "Bound", Age: "2d", RawJSON: `{"kind":"PersistentVolumeClaim"}`}},
		Events: []kube.EventItem{
			{Key: "ev-pod-warn", Type: "Warning", Reason: "BackOff", Namespace: "default", Object: "Pod/api-0", InvolvedKind: "Pod", InvolvedName: "api-0", InvolvedNS: "default", Source: "kubelet", Count: 5, Message: "Back-off restarting container", Timestamp: now.Add(-1 * time.Minute), Age: "1m", RawJSON: `{"kind":"Event","reason":"BackOff"}`},
			{Key: "ev-pod-ok", Type: "Normal", Reason: "Pulled", Namespace: "default", Object: "Pod/api-0", InvolvedKind: "Pod", InvolvedName: "api-0", InvolvedNS: "default", Source: "kubelet", Count: 1, Message: "Container image already present", Timestamp: now.Add(-3 * time.Minute), Age: "3m", RawJSON: `{"kind":"Event","reason":"Pulled"}`},
			{Key: "ev-other-pod", Type: "Warning", Reason: "FailedScheduling", Namespace: "default", Object: "Pod/other-pod", InvolvedKind: "Pod", InvolvedName: "other-pod", InvolvedNS: "default", Source: "default-scheduler", Count: 1, Message: "Insufficient cpu", Timestamp: now.Add(-2 * time.Minute), Age: "2m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-node", Type: "Normal", Reason: "NodeReady", Namespace: "default", Object: "Node/worker-1", InvolvedKind: "Node", InvolvedName: "worker-1", InvolvedNS: "", Source: "kubelet", Count: 1, Message: "Node worker-1 is Ready", Timestamp: now.Add(-10 * time.Minute), Age: "10m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-pvc", Type: "Normal", Reason: "ProvisioningSucceeded", Namespace: "default", Object: "PersistentVolumeClaim/pg-data", InvolvedKind: "PersistentVolumeClaim", InvolvedName: "pg-data", InvolvedNS: "default", Source: "ebs-csi", Count: 1, Message: "Successfully provisioned volume", Timestamp: now.Add(-20 * time.Minute), Age: "20m", RawJSON: `{"kind":"Event"}`},
		},
	})

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.UseScreenReader()
	tester.Frame()

	// 1. Pod inspector shows warning shortcut chip while on Logs tab, and switches cleanly to Events tab
	a.openInspector("Pod", "default", "api-0", `{"kind":"Pod"}`, []string{"app"}, 0)
	tester.Frame()
	if !tester.HasText("1 warning(s)") {
		t.Fatalf("expected warning shortcut chip in Pod inspector header")
	}
	if err := tester.Click("1 warning(s)"); err != nil {
		t.Fatalf("click warning chip: %v", err)
	}
	tester.Frame()
	if want := inspectorTabIndex(a.inspector.Peek(), tabKindEvents); a.insp.tab.Peek() != want {
		t.Fatalf("expected clicking warning chip to jump to Events tab (%d), got %d", want, a.insp.tab.Peek())
	}
	if !tester.HasText("Back-off restarting container") || !tester.HasText("Container image already present") {
		t.Fatalf("expected both Pod events in Events tab")
	}
	if tester.HasText("Insufficient cpu") {
		t.Fatalf("unrelated Pod event must not appear in api-0 Events tab")
	}
	if _, ok := tester.AccessByRole(ui.RoleTable, "Resource events"); !ok {
		t.Fatalf("expected accessible RoleTable named 'Resource events'")
	}

	// Filter Warnings only -> hides Normal event
	a.insp.eventsWarnOnly.Set(true)
	tester.Frame()
	if !tester.HasText("Back-off restarting container") || tester.HasText("Container image already present") {
		t.Fatalf("expected Warnings only toggle to hide Normal events")
	}
	a.insp.eventsWarnOnly.Set(false)
	a.insp.eventsFilter.Set("no-match-xyz")
	tester.Frame()
	if !tester.HasText("No events match the current filter.") {
		t.Fatalf("expected filtered empty state on Events tab")
	}
	a.insp.eventsFilter.Set("")
	tester.Frame()

	// 2. Deployment inspector lazily fetches targeted resource events via fieldSelector API
	a.openInspector("Deployment", "default", "api-server", `{"kind":"Deployment"}`, nil, 2)
	a.insp.tab.Set(inspectorTabIndex(a.inspector.Peek(), tabKindEvents))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasText("Scaled up replica set api-server-abc to 3") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !tester.HasText("Scaled up replica set api-server-abc to 3") {
		t.Fatalf("expected on-demand FetchResourceEvents to populate Deployment Events tab")
	}

	// 3. Cluster-scoped Node & shorthand PVC resources match their events cleanly
	a.openInspector("Node", "", "worker-1", `{"kind":"Node"}`, nil, 0)
	a.insp.tab.Set(inspectorTabIndex(a.inspector.Peek(), tabKindEvents))
	tester.Frame()
	if !tester.HasText("Node worker-1 is Ready") {
		t.Fatalf("expected cluster-scoped Node event in Node inspector Events tab")
	}

	a.openInspector("PVC", "default", "pg-data", `{"kind":"PersistentVolumeClaim"}`, nil, 0)
	a.insp.tab.Set(inspectorTabIndex(a.inspector.Peek(), tabKindEvents))
	tester.Frame()
	if !tester.HasText("Successfully provisioned volume") {
		t.Fatalf("expected PersistentVolumeClaim event in PVC inspector Events tab")
	}

	// 4. Inspecting an Event itself does NOT show a recursive Events tab
	a.openInspector("Event", "default", "Pod/api-0", `{"kind":"Event"}`, nil, 0)
	tester.Frame()
	if hasInspectorEventsTab(a.inspector.Peek()) || inspectorTabIndex(a.inspector.Peek(), tabKindEvents) >= 0 {
		t.Fatalf("expected Event inspector not to expose a recursive Events tab")
	}

	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in resource events inspector test: %v", untracked)
	}
}

func TestCRDInstancesHeaderResize(t *testing.T) {
	now := time.Now()
	crd := kube.CRDItem{
		Name:      "backendtrafficpolicies.gateway.envoyproxy.io",
		Group:     "gateway.envoyproxy.io",
		Version:   "v1alpha1",
		Kind:      "BackendTrafficPolicy",
		Plural:    "backendtrafficpolicies",
		Scope:     "Namespaced",
		CreatedAt: now,
		Age:       "5d",
		RawJSON:   `{"kind":"CustomResourceDefinition"}`,
	}
	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		FetchedAt:  now,
		CRDs:       []kube.CRDItem{crd},
	})
	a.section.Set(sectionCRDs)
	a.crd.active.Set(&crd)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()

	for _, w := range []float32{1280, 960, 820, 720, 1440} {
		tester.Resize(w, 820)
		tester.Frame()
		refRect, ok1 := tester.Find("Refresh Instances")
		creRect, ok2 := tester.Find("+ Create Instance YAML…")
		if !ok1 || !ok2 {
			t.Fatalf("width=%.0f: expected Refresh Instances (ok=%v) and + Create Instance YAML… (ok=%v)", w, ok1, ok2)
		}
		if refRect.X+refRect.W > w || creRect.X+creRect.W > w {
			t.Errorf("width=%.0f: header buttons overflow right edge! Refresh=%+v Create=%+v", w, refRect, creRect)
		}
	}

	// Widening the sidebar should also keep both buttons strictly inside the window bounds
	tester.Resize(900, 820)
	a.sidebarWidth.Set(320)
	tester.Frame()
	if refRect, ok := tester.Find("Refresh Instances"); !ok || refRect.X+refRect.W > 900 {
		t.Fatalf("expected Refresh Instances inside bounds with wide sidebar, ok=%v rect=%+v", ok, refRect)
	}
	if creRect, ok := tester.Find("+ Create Instance YAML…"); !ok || creRect.X+creRect.W > 900 {
		t.Fatalf("expected + Create Instance YAML… inside bounds with wide sidebar, ok=%v rect=%+v", ok, creRect)
	}

	// CRD definitions header ("Browse Selected CRD") should also never overflow on narrow widths
	a.crd.active.Set(nil)
	tester.Resize(760, 820)
	tester.Frame()
	if browseRect, ok := tester.Find("Browse Selected CRD"); !ok || browseRect.X+browseRect.W > 760 {
		t.Fatalf("expected Browse Selected CRD button inside narrow window bounds, ok=%v rect=%+v", ok, browseRect)
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in CRD header resize test: %v", untracked)
	}
}

func TestInitialWindowBoundsAndCompactLayout(t *testing.T) {
	// 1. Large monitor: uses compact default slightly above minimum
	big := InitialWindowBounds(1920, 1032)
	if big.Width != DefaultWindowWidth || big.Height != DefaultWindowHeight || big.MinWidth != MinWindowWidth || big.MinHeight != MinWindowHeight {
		t.Fatalf("unexpected bounds for 1920x1032: %+v", big)
	}

	// 2. Common 13-14" laptop (1920x1080 @ 150% DPI -> 1280x672 work area): clamps height cleanly inside visible screen
	laptop := InitialWindowBounds(1280, 672)
	if laptop.Width > 1280-48 || laptop.Height > 672-48 || laptop.Height < laptop.MinHeight {
		t.Fatalf("expected laptop bounds to fit inside 1280x672 work area with margin: %+v", laptop)
	}

	// 3. Very small screen (e.g. 900x520 work area): clamps initial and minimum bounds so Min <= Size <= WorkArea
	small := InitialWindowBounds(900, 520)
	if small.Width > 900-48 || small.Height > 520-48 || small.MinWidth > small.Width || small.MinHeight > small.Height {
		t.Fatalf("expected small screen bounds to stay within work area with Min <= Size: %+v", small)
	}

	// 4. Unknown work area falls back to defaults
	fallback := InitialWindowBounds(0, 0)
	if fallback.Width != DefaultWindowWidth || fallback.Height != DefaultWindowHeight {
		t.Fatalf("unexpected fallback bounds: %+v", fallback)
	}

	// 5. Verify top bar + Preferences modal fit cleanly at default (1040x650) and minimum (880x540) sizes with Windows caption inset
	now := time.Now()
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.kubeContext.Set("prod-us-east-cluster")
	a.activeServer.Set("https://very-long-api-server.example.internal:6443")
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		FetchedAt:  now,
		Nodes:      []kube.NodeItem{{Name: "n1", Status: "Ready", Age: "1d", RawJSON: `{"kind":"Node"}`}},
	})
	pfs := []kube.PortForwardItem{{ID: "pf-1", TargetKind: "Service", Namespace: "default", TargetName: "web", LocalPort: 8080, RemotePort: 80, Status: "Active", StartedAt: now}}
	a.pf.items.Set(&pfs)

	tester := ui.NewTester(a.View, float32(DefaultWindowWidth), float32(DefaultWindowHeight))
	defer tester.Close()
	tester.SetTitleBar(ui.TitleBar{Height: EmbeddedTitleBarHeight, Right: 138, Bottom: EmbeddedTitleBarHeight})

	for _, sz := range [][2]float32{
		{float32(DefaultWindowWidth), float32(DefaultWindowHeight)},
		{float32(MinWindowWidth), float32(MinWindowHeight)},
	} {
		tester.Resize(sz[0], sz[1])
		tester.Frame()
		setInfo, ok := tester.AccessByRole(ui.RoleButton, "Settings")
		if !ok {
			t.Fatalf("%.0fx%.0f: expected Settings button in top bar", sz[0], sz[1])
		}
		if setInfo.Bounds.X+setInfo.Bounds.W > sz[0]-138 {
			t.Fatalf("%.0fx%.0f: Settings button overlaps Windows caption controls (right=%.1f, limit=%.1f)", sz[0], sz[1], setInfo.Bounds.X+setInfo.Bounds.W, sz[0]-138)
		}
	}

	// Preferences dialog stays vertically within MinWindowHeight (540px)
	a.prefsOpen.Set(true)
	tester.Frame()
	doneRect, ok := tester.Find("Done")
	if !ok || doneRect.Y+doneRect.H > float32(MinWindowHeight) {
		t.Fatalf("expected Preferences Done button inside %dpx min height, ok=%v rect=%+v", MinWindowHeight, ok, doneRect)
	}
	a.prefsOpen.Set(false)
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in window bounds test: %v", untracked)
	}
}

func TestSelectedRowRemainsVisibleWhenInspectorOpens(t *testing.T) {
	now := time.Now()
	pods := make([]kube.PodItem, 30)
	for i := range pods {
		pods[i] = kube.PodItem{
			Name:          fmt.Sprintf("worker-pod-%02d", i),
			Namespace:     "default",
			Status:        "Running",
			Ready:         "1/1",
			NodeName:      "node-1",
			PodIP:         fmt.Sprintf("10.244.0.%d", i+10),
			ContainersCSV: "app",
			CreatedAt:     now.Add(-time.Duration(i) * time.Minute),
			Age:           fmt.Sprintf("%dm", i+1),
			RawJSON:       fmt.Sprintf(`{"kind":"Pod","metadata":{"name":"worker-pod-%02d","namespace":"default"}}`, i),
		}
	}

	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		FetchedAt:  now,
		Pods:       pods,
	})
	a.section.Set(sectionPods)

	tester := ui.NewTester(a.View, float32(DefaultWindowWidth), float32(DefaultWindowHeight))
	defer tester.Close()
	tester.Frame()

	// Pick a pod rendered in the lower half of the table (which would be covered when the 270px Inspector opens)
	target := "worker-pod-13"
	beforeRect, ok := tester.Find(target)
	if !ok {
		t.Fatalf("expected %s visible before clicking", target)
	}
	if beforeRect.Y < 400 {
		t.Fatalf("expected %s in lower portion of 650px window before Inspector opens, got %+v", target, beforeRect)
	}

	// Click the row -> opens bottom Inspector and scrolls table so selected row stays visible above Inspector
	if err := tester.Click(target); err != nil {
		t.Fatalf("click %s: %v", target, err)
	}
	tester.Frame()
	tester.Frame()

	if !a.inspector.Peek().Open || a.inspector.Peek().Name != target {
		t.Fatalf("expected Inspector open for %s, got %+v", target, a.inspector.Peek())
	}

	inspInfo, ok := tester.AccessByRole(ui.RoleComplementary, "Pod: default/"+target)
	if !ok {
		t.Fatalf("expected Inspector RoleComplementary landmark")
	}
	afterRect, ok := tester.Find(target)
	if !ok {
		t.Fatalf("expected selected row %s to remain visible (not hidden behind Inspector)", target)
	}
	if afterRect.Y+afterRect.H > inspInfo.Bounds.Y+1 {
		t.Fatalf("selected row %s (%+v) is hidden behind Inspector (Y=%.1f)", target, afterRect, inspInfo.Bounds.Y)
	}

	// Growing the Inspector taller should keep the selected row scrolled above the divider
	a.inspectorHeight.Set(360)
	tester.Frame()
	tester.Frame()
	inspTall, ok := tester.AccessByRole(ui.RoleComplementary, "Pod: default/"+target)
	if !ok {
		t.Fatalf("expected Inspector landmark after resize")
	}
	tallRowRect, ok := tester.Find(target)
	if !ok || tallRowRect.Y+tallRowRect.H > inspTall.Bounds.Y+1 {
		t.Fatalf("expected %s visible above taller Inspector (row=%+v ok=%v inspY=%.1f)", target, tallRowRect, ok, inspTall.Bounds.Y)
	}

	// Closing the Inspector keeps the table mounted without resetting scroll back to row 0
	a.closeInspector()
	tester.Frame()
	if _, ok := tester.Find(target); !ok {
		t.Fatalf("expected %s to remain visible after closing Inspector", target)
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in selected-row visibility test: %v", untracked)
	}
}

func TestInspectorClosesAndClearsSelectionOnSectionSwitch(t *testing.T) {
	now := time.Now()
	crd := kube.CRDItem{Name: "certificates.cert-manager.io", Group: "cert-manager.io", Version: "v1", Kind: "Certificate", Plural: "certificates", Scope: "Namespaced", CreatedAt: now, Age: "1d", RawJSON: `{"kind":"CustomResourceDefinition"}`}
	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces:          []string{"All Namespaces", "default"},
		FetchedAt:           now,
		Pods:                []kube.PodItem{{Name: "api-0", Namespace: "default", Status: "Running", Ready: "1/1", ContainersCSV: "app", Age: "5m", RawJSON: `{"kind":"Pod"}`}},
		Services:            []kube.ServiceItem{{Name: "api-svc", Namespace: "default", Type: "ClusterIP", ClusterIP: "10.96.0.10", Ports: "80/TCP", Age: "1h", RawJSON: `{"kind":"Service"}`}},
		GatewayAPIInstalled: true,
		Gateways:            []kube.GatewayItem{{Name: "edge-gw", Namespace: "default", Class: "envoy", Status: "Programmed", APIVersion: "gateway.networking.k8s.io/v1", Age: "1h", RawJSON: `{"kind":"Gateway"}`}},
		GatewayRoutes:       []kube.GatewayRouteItem{{Key: "HTTPRoute/default/web", Kind: "HTTPRoute", Name: "web", Namespace: "default", ParentRefs: "edge-gw", Status: "Accepted", APIVersion: "gateway.networking.k8s.io/v1", Age: "1h", RawJSON: `{"kind":"HTTPRoute"}`}},
		CRDs:                []kube.CRDItem{crd},
	})
	a.section.Set(sectionPods)

	tester := ui.NewTester(a.View, float32(DefaultWindowWidth), float32(DefaultWindowHeight))
	defer tester.Close()
	tester.Frame()

	// 1. Click Pod -> opens Pod Inspector
	if err := tester.Click("api-0"); err != nil {
		t.Fatalf("click api-0: %v", err)
	}
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Kind != "Pod" || a.tables.pods.sel.Peek() != "default/api-0" {
		t.Fatalf("expected Pod Inspector open with podSel set, ins=%+v podSel=%q", a.inspector.Peek(), a.tables.pods.sel.Peek())
	}

	// 2. Switch to Services via sidebar -> closes Inspector & clears stale podSel
	a.selectSection(sectionServices)
	tester.Frame()
	if a.inspector.Peek().Open || a.tables.pods.sel.Peek() != "" {
		t.Fatalf("expected Inspector closed and podSel cleared on section switch, open=%v podSel=%q", a.inspector.Peek().Open, a.tables.pods.sel.Peek())
	}

	// 3. Click Service -> opens Service Inspector, then switch back to Pods -> clears svcSel and allows clicking api-0 again immediately
	if err := tester.Click("api-svc"); err != nil {
		t.Fatalf("click api-svc: %v", err)
	}
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Kind != "Service" {
		t.Fatalf("expected Service Inspector open, got %+v", a.inspector.Peek())
	}
	a.selectSection(sectionPods)
	tester.Frame()
	if a.inspector.Peek().Open || a.tables.services.sel.Peek() != "" || a.tables.pods.sel.Peek() != "" {
		t.Fatalf("expected clean state after switching back to Pods, open=%v svcSel=%q podSel=%q", a.inspector.Peek().Open, a.tables.services.sel.Peek(), a.tables.pods.sel.Peek())
	}
	if err := tester.Click("api-0"); err != nil {
		t.Fatalf("re-click api-0: %v", err)
	}
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Name != "api-0" {
		t.Fatalf("expected clicking api-0 after returning to Pods to re-open Pod Inspector immediately, got %+v", a.inspector.Peek())
	}

	// 4. Switching Gateway sub-tabs closes Gateway Inspector & clears gwSel
	a.selectSection(sectionGateways)
	tester.Frame()
	a.tables.gateways.sel.Set("default/edge-gw")
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Kind != "Gateway" {
		t.Fatalf("expected Gateway Inspector open, got %+v", a.inspector.Peek())
	}
	a.gwTab.Set(1) // Routes tab
	tester.Frame()
	if a.inspector.Peek().Open || a.tables.gateways.sel.Peek() != "" {
		t.Fatalf("expected Gateway Inspector closed on sub-tab switch, open=%v gwSel=%q", a.inspector.Peek().Open, a.tables.gateways.sel.Peek())
	}

	// 5. Drilling into CRD instances closes CRD definition Inspector, and re-clicking Custom Resources returns to CRD list
	a.selectSection(sectionCRDs)
	tester.Frame()
	a.tables.crds.sel.Set(crd.Name)
	tester.Frame()
	if !a.inspector.Peek().Open || a.inspector.Peek().Kind != "CRD" {
		t.Fatalf("expected CRD Inspector open, got %+v", a.inspector.Peek())
	}
	a.browseCRD(crd)
	tester.Frame()
	if a.inspector.Peek().Open || a.tables.crds.sel.Peek() != "" || a.crd.active.Peek() == nil {
		t.Fatalf("expected CRD Inspector closed when entering CRD instances, open=%v crdSel=%q activeCRD=%v", a.inspector.Peek().Open, a.tables.crds.sel.Peek(), a.crd.active.Peek())
	}
	a.selectSection(sectionCRDs)
	tester.Frame()
	if a.crd.active.Peek() != nil {
		t.Fatalf("expected clicking Custom Resources sidebar item from CRD instances to return to CRD list")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in section-switch inspector test: %v", untracked)
	}
}

func TestDoubleClickSmartFilterDrillDown(t *testing.T) {
	now := time.Now()
	apiSel := kube.EncodeLabelMap(map[string]string{"app": "api"})
	canarySel := kube.EncodeLabelMap(map[string]string{"app": "api", "track": "canary"})
	dbSel := kube.EncodeLabelMap(map[string]string{"app": "postgres"})

	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod", "staging"},
		FetchedAt:  now,
		Nodes: []kube.NodeItem{
			{Name: "worker-1", Status: "Ready", Roles: "worker", Age: "1d", RawJSON: `{"kind":"Node"}`},
			{Name: "worker-2", Status: "Ready", Roles: "worker", Age: "1d", RawJSON: `{"kind":"Node"}`},
		},
		Pods: []kube.PodItem{
			{Name: "api-7f8d-aaa", Namespace: "prod", Status: "Running", Ready: "1/1", NodeName: "worker-1", OwnerKind: "ReplicaSet", OwnerName: "api-7f8d", LabelsKV: apiSel, HelmRelease: "api-rel", ConfigMapsCSV: "app-cfg", SecretsCSV: "db-creds", ContainersCSV: "api", Age: "1h", RawJSON: `{"kind":"Pod"}`},
			{Name: "api-canary-9a1b-bbb", Namespace: "prod", Status: "CrashLoopBackOff", Ready: "0/1", NodeName: "worker-2", OwnerKind: "ReplicaSet", OwnerName: "api-canary-9a1b", LabelsKV: canarySel, ContainersCSV: "api", Age: "10m", RawJSON: `{"kind":"Pod"}`},
			{Name: "postgres-0", Namespace: "prod", Status: "Running", Ready: "1/1", NodeName: "worker-1", OwnerKind: "StatefulSet", OwnerName: "postgres", LabelsKV: dbSel, PVCsCSV: "pg-data", SecretsCSV: "db-creds", ContainersCSV: "pg", Age: "2d", RawJSON: `{"kind":"Pod"}`},
			{Name: "staging-web-1", Namespace: "staging", Status: "Running", Ready: "1/1", NodeName: "worker-1", OwnerKind: "ReplicaSet", OwnerName: "staging-web", LabelsKV: kube.EncodeLabelMap(map[string]string{"app": "web"}), ContainersCSV: "web", Age: "3h", RawJSON: `{"kind":"Pod"}`},
		},
		Deployments: []kube.DeploymentItem{
			{Name: "api", Namespace: "prod", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, SelectorKV: kube.EncodeLabelMap(map[string]string{"app": "api"}), HelmRelease: "api-rel", Age: "1d", RawJSON: `{"kind":"Deployment"}`},
			{Name: "api-canary", Namespace: "prod", Ready: "0/1", ReadyReplicas: 0, DesiredReplicas: 1, SelectorKV: canarySel, Age: "1h", RawJSON: `{"kind":"Deployment"}`},
		},
		StatefulSets: []kube.StatefulSetItem{
			{Name: "postgres", Namespace: "prod", Ready: "1/1", ReadyReplicas: 1, DesiredReplicas: 1, SelectorKV: dbSel, Age: "2d", RawJSON: `{"kind":"StatefulSet"}`},
		},
		Jobs: []kube.JobItem{
			{Name: "nightly-28800", Namespace: "prod", Status: "Complete", OwnerKind: "CronJob", OwnerName: "nightly", Age: "2h", RawJSON: `{"kind":"Job"}`},
			{Name: "adhoc-seed", Namespace: "prod", Status: "Complete", Age: "1h", RawJSON: `{"kind":"Job"}`},
		},
		CronJobs: []kube.CronJobItem{
			{Name: "nightly", Namespace: "prod", Schedule: "0 3 * * *", Age: "10d", RawJSON: `{"kind":"CronJob"}`},
		},
		Services: []kube.ServiceItem{
			{Name: "api-svc", Namespace: "prod", Type: "ClusterIP", SelectorKV: apiSel, HelmRelease: "api-rel", Age: "1d", RawJSON: `{"kind":"Service"}`},
			{Name: "pg-svc", Namespace: "prod", Type: "ClusterIP", SelectorKV: dbSel, Age: "2d", RawJSON: `{"kind":"Service"}`},
		},
		Ingresses: []kube.IngressItem{
			{Name: "api-ing", Namespace: "prod", Hosts: "api.example.com", BackendsCSV: "api-svc", HelmRelease: "api-rel", Age: "1d", RawJSON: `{"kind":"Ingress"}`},
		},
		PVCs: []kube.PVCItem{
			{Name: "pg-data", Namespace: "prod", Status: "Bound", Age: "2d", RawJSON: `{"kind":"PersistentVolumeClaim"}`},
		},
		ConfigMaps: []kube.ConfigMapItem{
			{Name: "app-cfg", Namespace: "prod", KeysCount: 1, Age: "1d", RawJSON: `{"kind":"ConfigMap"}`},
		},
		Secrets: []kube.SecretItem{
			{Name: "db-creds", Namespace: "prod", Type: "Opaque", KeysCount: 1, Age: "1d", RawJSON: `{"kind":"Secret"}`},
		},
		Events: []kube.EventItem{
			{Key: "ev-n1", Type: "Normal", Reason: "NodeReady", Namespace: "default", Object: "Node/worker-1", InvolvedKind: "Node", InvolvedName: "worker-1", InvolvedNS: "", Message: "worker-1 ready", Timestamp: now, Age: "1m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-p1", Type: "Normal", Reason: "Started", Namespace: "prod", Object: "Pod/api-7f8d-aaa", InvolvedKind: "Pod", InvolvedName: "api-7f8d-aaa", InvolvedNS: "prod", Message: "api pod started", Timestamp: now, Age: "1m", RawJSON: `{"kind":"Event"}`},
			{Key: "ev-p2", Type: "Warning", Reason: "BackOff", Namespace: "prod", Object: "Pod/api-canary-9a1b-bbb", InvolvedKind: "Pod", InvolvedName: "api-canary-9a1b-bbb", InvolvedNS: "prod", Message: "canary crash", Timestamp: now, Age: "1m", RawJSON: `{"kind":"Event"}`},
		},
	})
	rels := []helm.ReleaseItem{{Name: "api-rel", Namespace: "prod", Revision: 1, Status: "deployed", Chart: "api-1.0.0", UpdatedAt: now, Age: "1d"}}
	a.helmUI.releases.Set(&rels)
	a.section.Set(sectionDeployments)

	tester := ui.NewTester(a.View, float32(DefaultWindowWidth), float32(DefaultWindowHeight))
	defer tester.Close()
	tester.UseScreenReader()
	tester.Frame()

	dblClick := func(p ui.Point) {
		tester.ClickCount(p, 1)
		tester.ClickCount(p, 2)
	}

	// 1. Double-click Deployment "api-canary" -> jumps to Pods in prod filtered strictly to api-canary's pods
	depRect, ok := tester.Find("api-canary")
	if !ok {
		t.Fatalf("expected api-canary Deployment row")
	}
	dblClick(depRect.Center())
	tester.Frame()
	if a.section.Peek() != sectionPods || a.namespace.Peek() != "prod" || a.search.Peek() != "deployment:api-canary" {
		t.Fatalf("expected double-click Deployment to drill into Pods, sec=%d ns=%q search=%q", a.section.Peek(), a.namespace.Peek(), a.search.Peek())
	}
	if a.inspector.Peek().Open {
		t.Fatalf("expected Deployment inspector closed after drilling down to Pods")
	}
	if !tester.HasText("api-canary-9a1b-bbb") || tester.HasText("api-7f8d-aaa") || tester.HasText("postgres-0") {
		t.Fatalf("expected only api-canary pods visible after Deployment drill-down")
	}
	if !tester.HasText("Filtered by Deployment: prod/api-canary") {
		t.Fatalf("expected active smart-filter banner")
	}

	// Click "← Back" restores Deployments section, All Namespaces, and empty search
	if err := tester.Click("← Back"); err != nil {
		t.Fatalf("click Back: %v", err)
	}
	tester.Frame()
	if a.section.Peek() != sectionDeployments || a.namespace.Peek() != "All Namespaces" || a.search.Peek() != "" {
		t.Fatalf("expected Back to restore Deployments/All Namespaces/empty search, sec=%d ns=%q search=%q", a.section.Peek(), a.namespace.Peek(), a.search.Peek())
	}

	// 2. Double-click Node "worker-1" -> shows ALL pods on worker-1 across namespaces, and switches cleanly to Events/PVCs/Services on worker-1
	a.selectSection(sectionNodes)
	tester.Frame()
	nodeRect, ok := tester.Find("worker-1")
	if !ok {
		t.Fatalf("expected worker-1 Node row")
	}
	dblClick(nodeRect.Center())
	tester.Frame()
	if a.section.Peek() != sectionPods || a.search.Peek() != "node:worker-1" || a.namespace.Peek() != "All Namespaces" {
		t.Fatalf("expected double-click Node to filter node:worker-1 in Pods, sec=%d ns=%q search=%q nodeSel=%q ins=%+v", a.section.Peek(), a.namespace.Peek(), a.search.Peek(), a.tables.nodes.sel.Peek(), a.inspector.Peek())
	}
	if !tester.HasText("api-7f8d-aaa") || !tester.HasText("postgres-0") || !tester.HasText("staging-web-1") || tester.HasText("api-canary-9a1b-bbb") {
		t.Fatalf("expected only pods scheduled on worker-1 across all namespaces")
	}

	// Switch to Events while node:worker-1 is active -> shows Node event + worker-1 Pod event, excludes worker-2 Pod event
	a.selectSection(sectionEvents)
	tester.Frame()
	if !tester.HasText("worker-1 ready") || !tester.HasText("api pod started") || tester.HasText("canary crash") {
		t.Fatalf("expected Events filtered strictly to worker-1 and its pods")
	}

	// Switch to PVCs while node:worker-1 is active -> shows pg-data mounted by postgres-0 on worker-1
	a.selectSection(sectionPVCs)
	tester.Frame()
	if !tester.HasText("pg-data") {
		t.Fatalf("expected PVC pg-data visible under node:worker-1")
	}

	// Clear Filter button resets smart filter cleanly
	if err := tester.Click("Clear Filter"); err != nil {
		t.Fatalf("click Clear Filter: %v", err)
	}
	tester.Frame()
	if a.search.Peek() != "" || tester.HasText("Filtered by") {
		t.Fatalf("expected Clear Filter to clear search and hide banner, search=%q", a.search.Peek())
	}

	// 3. Double-click Service, Ingress, CronJob, ConfigMap, and Helm Release
	a.selectSection(sectionServices)
	tester.Frame()
	r, ok := tester.Find("pg-svc")
	if !ok {
		t.Fatalf("expected pg-svc row")
	}
	dblClick(r.Center())
	tester.Frame()
	if a.section.Peek() != sectionPods || !tester.HasText("postgres-0") || tester.HasText("api-7f8d-aaa") {
		t.Fatalf("expected Service pg-svc double-click to filter to postgres-0 pod")
	}

	a.clearSmartFilter()
	a.selectSection(sectionIngresses)
	tester.Frame()
	r, ok = tester.Find("api-ing")
	if !ok {
		t.Fatalf("expected api-ing row")
	}
	dblClick(r.Center())
	tester.Frame()
	if a.section.Peek() != sectionServices || !tester.HasText("api-svc") || tester.HasText("pg-svc") {
		t.Fatalf("expected Ingress api-ing double-click to filter to backend service api-svc")
	}

	a.clearSmartFilter()
	a.selectSection(sectionCronJobs)
	tester.Frame()
	r, ok = tester.Find("nightly")
	if !ok {
		t.Fatalf("expected nightly CronJob row")
	}
	dblClick(r.Center())
	tester.Frame()
	if a.section.Peek() != sectionJobs || !tester.HasText("nightly-28800") || tester.HasText("adhoc-seed") {
		t.Fatalf("expected CronJob nightly double-click to filter to its Jobs")
	}

	a.clearSmartFilter()
	a.selectSection(sectionConfigMaps)
	tester.Frame()
	r, ok = tester.Find("app-cfg")
	if !ok {
		t.Fatalf("expected app-cfg ConfigMap row")
	}
	dblClick(r.Center())
	tester.Frame()
	if a.section.Peek() != sectionPods || !tester.HasText("api-7f8d-aaa") || tester.HasText("postgres-0") {
		t.Fatalf("expected ConfigMap app-cfg double-click to filter to pods referencing app-cfg")
	}

	a.clearSmartFilter()
	a.selectSection(sectionHelmReleases)
	tester.Frame()
	r, ok = tester.Find("api-rel")
	if !ok {
		t.Fatalf("expected api-rel Helm Release row")
	}
	dblClick(r.Center())
	tester.Frame()
	if a.section.Peek() != sectionPods || !tester.HasText("api-7f8d-aaa") || tester.HasText("postgres-0") {
		t.Fatalf("expected Helm Release api-rel double-click to filter to release pods")
	}

	// 4. Double-clicking a leaf Pod does NOT reset or refresh an already-open Inspector tab
	a.clearSmartFilter()
	a.selectSection(sectionPods)
	tester.Frame()
	podRect, ok := tester.Find("api-7f8d-aaa")
	if !ok {
		t.Fatalf("expected api-7f8d-aaa Pod row")
	}
	tester.ClickCount(podRect.Center(), 1)
	tester.Frame()
	a.insp.tab.Set(2) // Switch to YAML tab
	tester.Frame()
	dblClick(podRect.Center())
	tester.Frame()
	if !a.inspector.Peek().Open || a.insp.tab.Peek() != 2 || a.search.Peek() != "" {
		t.Fatalf("expected double-clicking a Pod to be a no-op without resetting Inspector tab, open=%v tab=%d search=%q", a.inspector.Peek().Open, a.insp.tab.Peek(), a.search.Peek())
	}

	// 5. Long filter query clips strictly between search icon and Clear button (zero overlap)
	a.search.Set("deployment:super-long-production-api-gateway-controller")
	tester.Frame()
	inInfo, ok1 := tester.AccessByRole(ui.RoleTextField, "Filter resources")
	clrInfo, ok2 := tester.AccessByRole(ui.RoleButton, "Clear")
	if !ok1 || !ok2 {
		t.Fatalf("expected Filter resources text field (ok=%v) and Clear button (ok=%v)", ok1, ok2)
	}
	if inInfo.Bounds.X+inInfo.Bounds.W > clrInfo.Bounds.X {
		t.Fatalf("search text box (%+v) overlaps Clear button (%+v)", inInfo.Bounds, clrInfo.Bounds)
	}
	if err := tester.Click("Clear"); err != nil {
		t.Fatalf("click Clear button: %v", err)
	}
	tester.Frame()
	if a.search.Peek() != "" {
		t.Fatalf("expected Clear button to empty search query, got %q", a.search.Peek())
	}

	a.closeInspector()
	a.clearSmartFilter()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in smart double-click filter test: %v", untracked)
	}
}

func TestUIScaleZoomShortcutsAndResponsiveBounds(t *testing.T) {
	store := NewMemoryPrefStore(nil)
	a := New(nil, nil)
	a.BindPreferences(store)
	a.hasClient.Set(true)
	a.kubeContext.Set("prod-us-east-cluster")
	a.activeServer.Set("https://k8s.example.com:6443")

	snap := &kube.ClusterSnapshot{
		Namespaces: []string{"prod"},
		Pods: []kube.PodItem{
			{Namespace: "prod", Name: "api-7f8d-aaa", Status: "Running", Ready: "1/1", NodeName: "worker-1", Age: "2h", RawJSON: `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"api-7f8d-aaa","namespace":"prod"}}`},
		},
	}
	a.snapshot.Set(snap)
	a.section.Set(sectionPods)

	tester := ui.NewTester(a.View, DefaultWindowWidth, DefaultWindowHeight)
	defer tester.Close()
	tester.UseScreenReader()
	tester.Frame()

	if z := ui.Untrack(a.uiCtx.Zoom); z != 1 {
		t.Fatalf("expected default zoom 1.0, got %.4f", z)
	}

	// 1. Keyboard shortcuts step through the zoom ladder and clamp cleanly
	wantIn := []float64{110, 125, 140, 150, 150}
	for _, want := range wantIn {
		tester.Key(ui.Cmd, ui.KeyEqual)
		tester.Frame()
		if a.uiScale.Peek() != want {
			t.Fatalf("after Cmd+= expected uiScale=%.0f, got %.0f", want, a.uiScale.Peek())
		}
		gotZ := ui.Untrack(a.uiCtx.Zoom)
		wantZ := float32(want / 100.0)
		if gotZ < wantZ-0.001 || gotZ > wantZ+0.001 {
			t.Fatalf("expected Zoom()=%.2f for uiScale=%.0f, got %.4f", wantZ, want, gotZ)
		}
	}

	// 2. At 150% zoom on default 1040x650 window, top bar buttons and Preferences modal stay inside window bounds
	prefsBtn, ok := tester.AccessByRole(ui.RoleButton, "Settings")
	if !ok {
		t.Fatalf("expected Settings button in top bar at 150%% zoom")
	}
	if prefsBtn.Bounds.X+prefsBtn.Bounds.W > float32(DefaultWindowWidth)+1 {
		t.Fatalf("Settings button overflows right window edge at 150%% zoom: %+v (windowW=%d)", prefsBtn.Bounds, DefaultWindowWidth)
	}

	// Open Preferences dialog at 150% zoom: modal + Done button + Appearance scale Reset stay completely on-screen
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabAppearance)
	tester.Frame()
	if !tester.HasText("Interface & Font Scale") || !tester.HasText("150%") {
		t.Fatalf("expected Interface & Font Scale card and 150%% readout in Preferences")
	}
	doneBtn, ok := tester.AccessByRole(ui.RoleButton, "Done")
	if !ok {
		t.Fatalf("expected Done button in Preferences dialog at 150%% zoom")
	}
	if doneBtn.Bounds.X+doneBtn.Bounds.W > float32(DefaultWindowWidth)+1 ||
		doneBtn.Bounds.Y+doneBtn.Bounds.H > float32(DefaultWindowHeight)+1 ||
		doneBtn.Bounds.Y < 0 {
		t.Fatalf("Preferences Done button clipped outside 1040x650 window at 150%% zoom: %+v", doneBtn.Bounds)
	}

	// Click Reset button inside Preferences to jump back to 100%
	resetBtn, ok := tester.AccessByRole(ui.RoleButton, "Reset interface scale to 100%")
	if !ok {
		t.Fatalf("expected accessible Reset interface scale button")
	}
	tester.ClickAt(resetBtn.Bounds.Center())
	tester.Frame()
	if a.uiScale.Peek() != 100 || ui.Untrack(a.uiCtx.Zoom) != 1 {
		t.Fatalf("expected Reset button to restore 100%% scale, got scale=%.0f zoom=%.3f", a.uiScale.Peek(), ui.Untrack(a.uiCtx.Zoom))
	}

	a.prefsOpen.Set(false)
	tester.Frame()

	// 3. Cmd+- steps down to 90% -> 80% (clamped), Cmd+Shift+= steps back up, Cmd+0 resets to 100%
	for _, want := range []float64{90, 80, 80} {
		tester.Key(ui.Cmd, ui.KeyMinus)
		tester.Frame()
		if a.uiScale.Peek() != want {
			t.Fatalf("after Cmd+- expected uiScale=%.0f, got %.0f", want, a.uiScale.Peek())
		}
	}
	tester.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	tester.Frame()
	if a.uiScale.Peek() != 90 {
		t.Fatalf("after Cmd+Shift+= expected uiScale=90, got %.0f", a.uiScale.Peek())
	}
	tester.Key(ui.Cmd, ui.Key0)
	tester.Frame()
	if a.uiScale.Peek() != 100 || ui.Untrack(a.uiCtx.Zoom) != 1 {
		t.Fatalf("after Cmd+0 expected uiScale=100, got %.0f (zoom=%.3f)", a.uiScale.Peek(), ui.Untrack(a.uiCtx.Zoom))
	}

	// 4. Short minimum-size window (880x540) at 125% zoom with Inspector open keeps both table & Inspector visible
	tester.Resize(MinWindowWidth, MinWindowHeight)
	a.uiScale.Set(125)
	a.openInspector("Pod", "prod", "api-7f8d-aaa", snap.Pods[0].RawJSON, nil, 0)
	tester.Frame()
	if !tester.HasText("api-7f8d-aaa") {
		t.Fatalf("expected Pod row to remain visible above Inspector at 880x540 @ 125%% zoom")
	}
	a.prefsOpen.Set(true)
	tester.Frame()
	doneBtnMin, ok := tester.AccessByRole(ui.RoleButton, "Done")
	if !ok {
		t.Fatalf("expected Done button in Preferences at 880x540 @ 125%% zoom")
	}
	if doneBtnMin.Bounds.X+doneBtnMin.Bounds.W > float32(MinWindowWidth)+1 ||
		doneBtnMin.Bounds.Y+doneBtnMin.Bounds.H > float32(MinWindowHeight)+1 {
		t.Fatalf("Preferences Done button clipped at 880x540 @ 125%% zoom: %+v", doneBtnMin.Bounds)
	}
	a.prefsOpen.Set(false)
	a.closeInspector()
	a.uiScale.Set(100)
	tester.Frame()

	// 5. Persistence round-trip
	a.uiScale.Set(125)
	a.FlushPreferences()
	saved, ok := store.Load()
	if !ok || saved.UIScale != 125 {
		t.Fatalf("expected FlushPreferences to save UIScale=125, got ok=%v scale=%.0f", ok, saved.UIScale)
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in UI scale test: %v", untracked)
	}
}

func TestSmartFilterLargeClusterNoFreeze(t *testing.T) {
	// Synthesize a large cluster (5,000 Pods, 500 Deployments, 2,000 Events,
	// 1,000 ConfigMaps, 1,000 Secrets, 500 Services, 200 Ingresses, 200 PVCs,
	// 200 Jobs, 50 CronJobs) that previously caused an O(E×P×D) UI-thread freeze
	// when double-clicking a Deployment.
	const (
		numDeps = 500
		numPods = 5000
		numEvts = 2000
		numCMs  = 1000
		numSecs = 1000
		numSvcs = 500
		numIngs = 200
		numPVCs = 200
		numJobs = 200
		numCJs  = 50
	)
	sn := &kube.ClusterSnapshot{
		Namespaces:  []string{"prod", "staging"},
		Nodes:       make([]kube.NodeItem, 50),
		Deployments: make([]kube.DeploymentItem, numDeps),
		Pods:        make([]kube.PodItem, numPods),
		Events:      make([]kube.EventItem, numEvts),
		ConfigMaps:  make([]kube.ConfigMapItem, numCMs),
		Secrets:     make([]kube.SecretItem, numSecs),
		Services:    make([]kube.ServiceItem, numSvcs),
		Ingresses:   make([]kube.IngressItem, numIngs),
		PVCs:        make([]kube.PVCItem, numPVCs),
		Jobs:        make([]kube.JobItem, numJobs),
		CronJobs:    make([]kube.CronJobItem, numCJs),
	}
	for i := range sn.Nodes {
		sn.Nodes[i] = kube.NodeItem{Name: fmt.Sprintf("node-%03d", i), Status: "Ready"}
	}
	for i := range sn.Deployments {
		ns := "prod"
		if i%2 == 1 {
			ns = "staging"
		}
		name := fmt.Sprintf("app-%03d", i)
		sn.Deployments[i] = kube.DeploymentItem{
			Namespace:  ns,
			Name:       name,
			Ready:      "10/10",
			SelectorKV: fmt.Sprintf("app=%s\ntier=backend", name),
		}
	}
	for i := range sn.Pods {
		dIdx := i % numDeps
		ns := sn.Deployments[dIdx].Namespace
		depName := sn.Deployments[dIdx].Name
		sn.Pods[i] = kube.PodItem{
			Namespace:     ns,
			Name:          fmt.Sprintf("%s-rs-%04d", depName, i),
			Status:        "Running",
			Ready:         "1/1",
			NodeName:      fmt.Sprintf("node-%03d", i%50),
			OwnerKind:     "ReplicaSet",
			OwnerName:     fmt.Sprintf("%s-7f8d9a", depName),
			LabelsKV:      fmt.Sprintf("app=%s\npod-template-hash=7f8d9a\ntier=backend", depName),
			ConfigMapsCSV: fmt.Sprintf("cm-%03d", dIdx),
			SecretsCSV:    fmt.Sprintf("sec-%03d", dIdx),
			PVCsCSV:       fmt.Sprintf("pvc-%03d", dIdx%numPVCs),
		}
	}
	for i := range sn.Events {
		p := sn.Pods[i%numPods]
		sn.Events[i] = kube.EventItem{
			Namespace:    p.Namespace,
			Type:         "Normal",
			Reason:       "Started",
			Object:       "Pod/" + p.Name,
			InvolvedKind: "Pod",
			InvolvedNS:   p.Namespace,
			InvolvedName: p.Name,
			Message:      "Started container",
		}
	}
	for i := range sn.ConfigMaps {
		sn.ConfigMaps[i] = kube.ConfigMapItem{Namespace: "prod", Name: fmt.Sprintf("cm-%03d", i)}
	}
	for i := range sn.Secrets {
		sn.Secrets[i] = kube.SecretItem{Namespace: "prod", Name: fmt.Sprintf("sec-%03d", i)}
	}
	for i := range sn.Services {
		ns := sn.Deployments[i].Namespace
		name := fmt.Sprintf("svc-%03d", i)
		sn.Services[i] = kube.ServiceItem{
			Namespace:  ns,
			Name:       name,
			SelectorKV: fmt.Sprintf("app=app-%03d\ntier=backend", i),
		}
	}
	for i := range sn.Ingresses {
		sn.Ingresses[i] = kube.IngressItem{
			Namespace:   "prod",
			Name:        fmt.Sprintf("ing-%03d", i),
			BackendsCSV: fmt.Sprintf("svc-%03d", i),
		}
	}
	for i := range sn.PVCs {
		sn.PVCs[i] = kube.PVCItem{Namespace: "prod", Name: fmt.Sprintf("pvc-%03d", i), Status: "Bound"}
	}
	for i := range sn.CronJobs {
		sn.CronJobs[i] = kube.CronJobItem{Namespace: "prod", Name: fmt.Sprintf("cj-%03d", i)}
	}
	for i := range sn.Jobs {
		sn.Jobs[i] = kube.JobItem{
			Namespace: "prod",
			Name:      fmt.Sprintf("cj-%03d-run-%d", i%numCJs, i),
			OwnerKind: "CronJob",
			OwnerName: fmt.Sprintf("cj-%03d", i%numCJs),
		}
	}

	a := New(nil, nil)
	a.BindPreferences(NewMemoryPrefStore(nil))
	a.hasClient.Set(true)
	a.snapshot.Set(sn)
	a.section.Set(sectionDeployments)

	tester := ui.NewTester(a.View, DefaultWindowWidth, DefaultWindowHeight)
	defer tester.Close()
	tester.Frame()

	// Drill down into Deployment "prod/app-000" (10 pods out of 5,000) and time the full frame
	// (which recomputes ALL 16 sidebar counts AND the filtered Pods table).
	start := time.Now()
	a.drillDownFilter("deployment", "prod", "app-000", sectionPods)
	tester.Frame()
	drillElapsed := time.Since(start)
	t.Logf("large-cluster deployment drill-down + full UI frame (5000 pods, 500 deployments, 2000 events): %v", drillElapsed)
	if drillElapsed > 500*time.Millisecond {
		t.Fatalf("deployment drill-down froze for %v (expected < 500ms)", drillElapsed)
	}

	idx := a.filterIndex(sn)
	if len(idx.scopedPods) != 10 {
		t.Fatalf("expected 10 scoped pods for prod/app-000, got %d", len(idx.scopedPods))
	}
	if !tester.HasText("app-000-rs-0000") || tester.HasText("app-002-rs-0002") {
		t.Fatalf("expected only prod/app-000 pods rendered after drill-down")
	}

	// Verify O(1) reverse-indexed cross-section switching stays fast & accurate
	switchStart := time.Now()
	for _, sec := range []int{sectionEvents, sectionServices, sectionIngresses, sectionConfigMaps, sectionSecrets, sectionPVCs, sectionNodes, sectionCronJobs} {
		a.selectSection(sec)
		tester.Frame()
	}
	switchElapsed := time.Since(switchStart)
	t.Logf("large-cluster 8 cross-section switches under deployment:app-000: %v", switchElapsed)
	if switchElapsed > 500*time.Millisecond {
		t.Fatalf("cross-section switching under smart filter took %v (expected < 500ms)", switchElapsed)
	}

	// Verify exact match counts on the cached index
	evtCnt, svcCnt, ingCnt, cmCnt, secCnt, pvcCnt := 0, 0, 0, 0, 0, 0
	for _, ev := range sn.Events {
		if idx.matchEvent(ev) {
			evtCnt++
		}
	}
	for _, sv := range sn.Services {
		if idx.matchService(sv) {
			svcCnt++
		}
	}
	for _, ing := range sn.Ingresses {
		if idx.matchIngress(ing) {
			ingCnt++
		}
	}
	for _, cm := range sn.ConfigMaps {
		if idx.matchConfigMap(cm) {
			cmCnt++
		}
	}
	for _, sec := range sn.Secrets {
		if idx.matchSecret(sec) {
			secCnt++
		}
	}
	for _, pvc := range sn.PVCs {
		if idx.matchPVC(pvc) {
			pvcCnt++
		}
	}
	if evtCnt != 4 || svcCnt != 1 || ingCnt != 1 || cmCnt != 1 || secCnt != 1 || pvcCnt != 1 {
		t.Fatalf("unexpected filtered counts for prod/app-000: evts=%d svcs=%d ings=%d cms=%d secs=%d pvcs=%d",
			evtCnt, svcCnt, ingCnt, cmCnt, secCnt, pvcCnt)
	}

	// Also verify node drill-down across All Namespaces (100 scoped pods across 500 deployments & 500 services)
	nodeStart := time.Now()
	a.clearSmartFilter()
	a.drillDownFilter("node", "", "node-000", sectionPods)
	tester.Frame()
	nodeElapsed := time.Since(nodeStart)
	t.Logf("large-cluster node drill-down + full UI frame (100 scoped pods across all namespaces): %v", nodeElapsed)
	if nodeElapsed > 500*time.Millisecond {
		t.Fatalf("node drill-down froze for %v (expected < 500ms)", nodeElapsed)
	}
	if got := len(a.filterIndex(sn).scopedPods); got != 100 {
		t.Fatalf("expected 100 scoped pods on node-000, got %d", got)
	}

	// Simulate 20 Event-only Watch ticks while viewing all 5,000 Pods (with WatchHub Gens):
	// Pods memo must skip re-filtering and re-sorting all 5,000 Pods on every tick.
	a.clearSmartFilter()
	sn.Gens = kube.SnapshotGens{
		Nodes: 1, Pods: 1, Deployments: 1, StatefulSets: 1, DaemonSets: 1,
		Jobs: 1, CronJobs: 1, Services: 1, Ingresses: 1, PVCs: 1,
		ConfigMaps: 1, Secrets: 1, CRDs: 1, Events: 1, Namespaces: 1,
	}
	a.snapshot.Set(sn)
	a.selectSection(sectionPods)
	tester.Frame()

	tickStart := time.Now()
	for tick := uint64(2); tick <= 21; tick++ {
		next := *sn
		next.Gens.Events = tick
		a.snapshot.Set(&next)
		tester.Frame()
	}
	tickElapsed := time.Since(tickStart)
	t.Logf("20 Event-only Watch ticks while viewing 5000 Pods: %v (%.2fms/tick)", tickElapsed, float64(tickElapsed.Microseconds())/20000.0)
	if tickElapsed > 250*time.Millisecond {
		t.Fatalf("20 Event-only Watch ticks on 5000 Pods view took %v (expected < 250ms)", tickElapsed)
	}

	// Overview dashboard single-pass memo on 5,000 Pods + 2,000 Events
	ovStart := time.Now()
	a.selectSection(sectionOverview)
	tester.Frame()
	ovElapsed := time.Since(ovStart)
	t.Logf("large-cluster Overview single-pass frame (5000 pods, 2000 events): %v", ovElapsed)
	if ovElapsed > 200*time.Millisecond {
		t.Fatalf("Overview frame on 5000 pods took %v (expected < 200ms)", ovElapsed)
	}

	// Verify containsFold handles ASCII and Unicode accurately
	if !containsFold("Api-Gateway-7F8D", "gateway") || containsFold("Api-Gateway", "canary") || !containsFold("容器名称-Pod", "容器名称") {
		t.Fatalf("containsFold failed basic ASCII/Unicode assertions")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads in large-cluster smart filter test: %v", untracked)
	}
}

func TestLazyInspectorRawJSONAndBufferCleanup(t *testing.T) {
	var podJSONFetches atomic.Int32
	var podLogFetches atomic.Int32
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/namespaces/prod/pods/web-0/log":
			podLogFetches.Add(1)
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("ready on :8080\n"))
		case "/api/v1/namespaces/prod/pods/web-0":
			podJSONFetches.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"web-0","namespace":"prod"},"spec":{"containers":[{"name":"web","image":"nginx:1.27"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer apiSrv.Close()

	kcPath := filepath.Join(t.TempDir(), "kubeconfig")
	kcYAML := "apiVersion: v1\nkind: Config\nclusters:\n- name: test\n  cluster:\n    server: " + apiSrv.URL + "\ncontexts:\n- name: test\n  context:\n    cluster: test\n    user: test\ncurrent-context: test\nusers:\n- name: test\n  user:\n    token: dummy\n"
	if err := os.WriteFile(kcPath, []byte(kcYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	cli, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatal(err)
	}

	a := New(cli, nil)
	a.autoRefresh.Set(false)
	snap := &kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		Pods: []kube.PodItem{
			{Name: "web-0", Namespace: "prod", Status: "Running", Ready: "1/1", ContainersCSV: "web", TargetPortsCSV: "8080"},
		},
	}
	a.snapshot.Set(snap)

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	// 1. Opening Pod on default Tab 0 (YAML) lazily fetches Pod RawJSON once and does NOT fetch logs yet
	a.openInspector("Pod", "prod", "web-0", "", []string{"web"}, 0)
	for range 30 {
		tester.Frame()
		if strings.Contains(a.insp.editor.Buffer.String(), "nginx:1.27") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := podJSONFetches.Load(); got != 1 {
		t.Fatalf("expected 1 lazy Pod JSON fetch on default YAML tab, got %d", got)
	}
	if got := podLogFetches.Load(); got != 0 {
		t.Fatalf("expected 0 Pod log fetches while viewing YAML tab, got %d", got)
	}
	if !strings.Contains(a.insp.editor.Buffer.String(), "nginx:1.27") {
		t.Fatalf("expected YAML editor to show fetched Pod manifest, got %q", a.insp.editor.Buffer.String())
	}

	// 2. Switching to Pod Logs tab lazily loads Pod logs once into Ghostty logTerm
	a.insp.tab.Set(podTabLogs)
	for range 30 {
		tester.Frame()
		if strings.Contains(a.getPodLogsText(), "ready on :8080") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := podLogFetches.Load(); got != 1 {
		t.Fatalf("expected 1 lazy Pod log fetch on Logs tab, got %d", got)
	}
	if !strings.Contains(a.getPodLogsText(), "ready on :8080") {
		t.Fatalf("expected Ghostty log viewer to contain fetched Pod log, got %q", a.getPodLogsText())
	}

	// 3. closeInspector must release editor buffers, logTerm, podLogs, and helmDetail
	a.helmUI.detail.Set(&helm.ReleaseDetail{Name: "demo", Namespace: "prod", ManifestYAML: "kind: Service\n"})
	a.helmUI.editor.Buffer.Reset("kind: Service\n")
	a.helmUI.diffEditor.Old.Reset("old: 1\n")
	a.helmUI.diffEditor.New.Reset("old: 2\n")
	a.closeInspector()
	tester.Frame()

	if a.insp.editor.Buffer.String() != "" || a.helmUI.editor.Buffer.String() != "" ||
		a.helmUI.diffEditor.Old.String() != "" || a.helmUI.diffEditor.New.String() != "" ||
		a.logs.text.Peek() != "" || a.logs.termID.Peek() != 0 || a.helmUI.detail.Peek() != nil {
		t.Fatalf("expected closeInspector to clear retained buffers and state")
	}

	// 4. Closing YAML, Helm, and Kubeconfig Paste modals clears their editor buffers
	a.openBuiltinYAMLModal("apiVersion: v1\nkind: ConfigMap\n")
	tester.Frame()
	a.dialogs.yamlEdit.open.Set(false)
	tester.Frame()
	if a.dialogs.yamlEdit.editor.Buffer.String() != "" {
		t.Fatalf("expected closing YAML modal to clear yamlEditor buffer")
	}

	a.openUpgradeReleaseModal("prod", "demo", "replicas: 3\n")
	tester.Frame()
	a.dialogs.helmModal.open.Set(false)
	tester.Frame()
	if a.dialogs.helmModal.valuesEditor.Buffer.String() != "" {
		t.Fatalf("expected closing Helm modal to clear helmValuesEditor buffer")
	}

	a.openPasteKubeconfigModal()
	tester.Frame()
	a.dialogs.kcPaste.open.Set(false)
	tester.Frame()
	if a.dialogs.kcPaste.editor.Buffer.String() != "" {
		t.Fatalf("expected closing Kubeconfig Paste modal to clear kubeconfigPasteEditor buffer")
	}

	// 5. clearActiveCRD clears crdInstances slice
	insts := []kube.CRInstanceItem{{Key: "1", Name: "cert-1"}}
	a.crd.instances.Set(&insts)
	a.clearActiveCRD()
	if len(*a.crd.instances.Peek()) != 0 {
		t.Fatalf("expected clearActiveCRD to release crdInstances")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestPodShellRejectedWhenNotRunning(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		Pods: []kube.PodItem{
			{Name: "db-migrate-0", Namespace: "prod", Status: "Completed", Ready: "0/1", ContainersCSV: "migrate"},
			{Name: "web-0", Namespace: "prod", Status: "Running", Ready: "1/1", ContainersCSV: "web"},
		},
	})

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	// 1. Non-running pod: Shell tab shows unavailable warning & startPodExecSession rejects immediately
	a.openInspector("Pod", "prod", "db-migrate-0", "", []string{"migrate"}, 0)
	a.insp.tab.Set(podTabShell)
	tester.Frame()
	if !tester.HasText("Unavailable") || !tester.HasText("pod is not running (status: Completed)") {
		t.Fatalf("expected Pod Shell tab to show unavailable rejection for Completed pod")
	}
	a.startPodExecSession()
	tester.Frame()
	if a.exec.sessionID.Peek() != 0 {
		t.Fatalf("expected exec.sessionID=0 for non-running pod, got %d", a.exec.sessionID.Peek())
	}
	if !strings.Contains(a.exec.err.Peek(), "Completed") {
		t.Fatalf("expected exec.err to explain pod is not running (Completed), got %q", a.exec.err.Peek())
	}

	// 2. Running pod: Shell tab shows normal connect hint
	a.openInspector("Pod", "prod", "web-0", "", []string{"web"}, 0)
	a.insp.tab.Set(podTabShell)
	tester.Frame()
	if !tester.HasText("Choose container & shell profile above, then click Connect Shell.") {
		t.Fatalf("expected Running pod Shell tab to show normal connect hint")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestTableVimKeybindings(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	now := time.Now()
	pods := make([]kube.PodItem, 25)
	for i := range pods {
		pods[i] = kube.PodItem{
			Name:          fmt.Sprintf("pod-%02d", i),
			Namespace:     "prod",
			Status:        "Running",
			Ready:         "1/1",
			ContainersCSV: "app",
			CreatedAt:     now.Add(-time.Duration(i) * time.Minute),
			Age:           fmt.Sprintf("%dm", i+1),
		}
	}
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		FetchedAt:  now,
		Pods:       pods,
	})
	a.section.Set(sectionPods)

	tester := ui.NewTester(a.View, 1280, 720)
	defer tester.Close()
	tester.Frame()

	// Click first row to focus the Pods table
	if err := tester.Click("pod-00"); err != nil {
		t.Fatalf("expected to click pod-00 row in Pods table: %v", err)
	}
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-00" {
		t.Fatalf("expected initial selection prod/pod-00, got %q", got)
	}

	// j moves down, k moves up
	tester.Key(0, ui.KeyJ)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-01" {
		t.Fatalf("after j: expected prod/pod-01, got %q", got)
	}
	tester.Key(0, ui.KeyJ)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-02" {
		t.Fatalf("after second j: expected prod/pod-02, got %q", got)
	}
	tester.Key(0, ui.KeyK)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-01" {
		t.Fatalf("after k: expected prod/pod-01, got %q", got)
	}

	// G jumps to last row
	tester.Key(ui.Shift, ui.KeyG)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-24" {
		t.Fatalf("after G: expected prod/pod-24, got %q", got)
	}

	// Single g does not jump yet; second g (gg) jumps to first row
	tester.Key(0, ui.KeyG)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-24" {
		t.Fatalf("after single g: expected prod/pod-24, got %q", got)
	}
	tester.Key(0, ui.KeyG)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-00" {
		t.Fatalf("after gg: expected prod/pod-00, got %q", got)
	}

	// Ctrl+d moves down by half-page, Ctrl+u moves back up
	tester.Key(ui.Ctrl, ui.KeyD)
	tester.Frame()
	afterCtrlD := a.tables.pods.sel.Peek()
	if afterCtrlD == "prod/pod-00" || afterCtrlD == "prod/pod-01" {
		t.Fatalf("after Ctrl+d: expected multi-row jump, got %q", afterCtrlD)
	}
	tester.Key(ui.Ctrl, ui.KeyU)
	tester.Frame()
	if got := a.tables.pods.sel.Peek(); got != "prod/pod-00" {
		t.Fatalf("after Ctrl+u: expected return to prod/pod-00, got %q", got)
	}

	// `/` focuses the top search bar, and typing `j` there does not move table selection
	tester.Key(0, ui.KeySlash)
	tester.Frame()
	tester.Type("j")
	tester.Frame()
	if a.search.Peek() != "j" {
		t.Fatalf("expected `/` + typing 'j' to populate search bar, got %q", a.search.Peek())
	}
	if a.tables.pods.sel.Peek() != "prod/pod-00" {
		t.Fatalf("expected typing 'j' in search bar not to change podSel, got %q", a.tables.pods.sel.Peek())
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestGhosttyPodLogsNormalizerAndSearch(t *testing.T) {
	// 1. LF -> CRLF normalization across chunk boundaries & destructive CSI stripping while keeping ANSI SGR colors
	prevCR := false
	in1 := []byte("\x1b[32mINFO\x1b[0m line1\n\x1b[?1049h\x1b[2J\x1bcline2\r")
	out1 := string(normalizeLogChunkForVT(in1, &prevCR))
	if out1 != "\x1b[32mINFO\x1b[0m line1\r\nline2\r" || !prevCR {
		t.Fatalf("unexpected chunk1 normalized output: %q (prevCR=%v)", out1, prevCR)
	}
	in2 := []byte("\nline3\x1b[?25h\n")
	out2 := string(normalizeLogChunkForVT(in2, &prevCR))
	if out2 != "\nline3\r\n" || prevCR {
		t.Fatalf("unexpected chunk2 normalized output: %q (prevCR=%v)", out2, prevCR)
	}

	// 2. Ghostty log viewer renders colored logs, supports Find, Clear, and Close
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.openInspector("Pod", "prod", "busy-0", `{"kind":"Pod"}`, []string{"app"}, 0)
	a.insp.tab.Set(podTabLogs)

	tester := ui.NewTester(a.View, 1280, 720)
	defer tester.Close()
	tester.Frame()

	term := a.resetLogTerminal()
	if term == nil {
		t.Skip("libghostty-vt unavailable in this environment")
	}
	cr := false
	term.Feed(normalizeLogChunkForVT([]byte("\x1b[32mINFO\x1b[0m started\n\x1b[31mERROR\x1b[0m timeout\n\x1b[31mERROR\x1b[0m retry\n"), &cr))
	tester.Frame()

	got := a.getPodLogsText()
	if !strings.Contains(got, "INFO started") || !strings.Contains(got, "ERROR timeout") {
		t.Fatalf("expected Ghostty log text to contain rendered log lines, got %q", got)
	}

	a.logs.find.Set("ERROR")
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleButton, "Previous match"); !ok {
		t.Fatalf("expected Previous match button when Find query is non-empty")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "Next match"); !ok {
		t.Fatalf("expected Next match button when Find query is non-empty")
	}

	a.clearPodLogs()
	tester.Frame()
	if strings.Contains(a.getPodLogsText(), "ERROR timeout") {
		t.Fatalf("expected clearPodLogs to wipe Ghostty scrollback, got %q", a.getPodLogsText())
	}
	a.closeInspector()
	tester.Frame()
	if a.logs.termID.Peek() != 0 {
		t.Fatalf("expected closeInspector to close logTerm")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestResourceMutationsConfirmDialogsAndCopyHelpers(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	record := func(r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
	}
	hasReq := func(want string) bool {
		mu.Lock()
		defer mu.Unlock()
		for _, r := range requests {
			if r == want {
				return true
			}
		}
		return false
	}

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces/prod/services/web-svc":
			_, _ = w.Write([]byte(`{"apiVersion":"v1","kind":"Service","metadata":{"name":"web-svc","namespace":"prod"},"spec":{"ports":[{"port":8080}]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/example.io/v1/namespaces/prod/widgets/w1":
			_, _ = w.Write([]byte(`{"apiVersion":"example.io/v1","kind":"Widget","metadata":{"name":"w1","namespace":"prod"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/batch/v1/namespaces/prod/cronjobs/nightly":
			_, _ = w.Write([]byte(`{"apiVersion":"batch/v1","kind":"CronJob","metadata":{"name":"nightly","namespace":"prod"},"spec":{"jobTemplate":{"spec":{"template":{"spec":{"containers":[{"name":"c","image":"busybox"}]}}}}}}`))
		default:
			_, _ = w.Write([]byte(`{"metadata":{"resourceVersion":"1"},"items":[]}`))
		}
	}))
	defer apiSrv.Close()

	kcPath := filepath.Join(t.TempDir(), "kubeconfig")
	kcYAML := "apiVersion: v1\nkind: Config\nclusters:\n- name: test\n  cluster:\n    server: " + apiSrv.URL + "\ncontexts:\n- name: test\n  context:\n    cluster: test\n    user: test\ncurrent-context: test\nusers:\n- name: test\n  user:\n    token: dummy\n"
	if err := os.WriteFile(kcPath, []byte(kcYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	cli, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatal(err)
	}

	a := New(cli, nil)
	a.autoRefresh.Set(false)
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	waitForReq := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			if hasReq(want) {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		mu.Lock()
		got := append([]string(nil), requests...)
		mu.Unlock()
		t.Fatalf("timed out waiting for %q; saw %v", want, got)
	}

	// 1. Confirm Delete Resource, Cordon/Uncordon, Restart Workload, Delete CRD Instance
	a.confirmDeleteResource("Pod", "prod", "web-0")
	tester.Frame()
	if !a.dialogs.confirm.open.Peek() || a.dialogs.confirm.data.OnConfirm == nil {
		t.Fatalf("expected confirm dialog for Delete Pod")
	}
	a.dialogs.confirm.data.OnConfirm()
	waitForReq("DELETE /api/v1/namespaces/prod/pods/web-0")

	a.confirmCordonNode("worker-1")
	a.dialogs.confirm.data.OnConfirm()
	waitForReq("PATCH /api/v1/nodes/worker-1")

	a.confirmUncordonNode("worker-1")
	a.dialogs.confirm.data.OnConfirm()

	a.confirmRestartWorkload("Deployment", "prod", "api")
	a.dialogs.confirm.data.OnConfirm()
	waitForReq("PATCH /apis/apps/v1/namespaces/prod/deployments/api")

	crInst := kube.CRInstanceItem{
		Key: "prod/w1", Group: "example.io", Version: "v1", Plural: "widgets",
		Kind: "Widget", Scope: "Namespaced", Namespace: "prod", Name: "w1",
	}
	a.confirmDeleteCRDInstance(crInst)
	a.dialogs.confirm.data.OnConfirm()
	waitForReq("DELETE /apis/example.io/v1/namespaces/prod/widgets/w1")

	// 2. CronJob trigger & suspend
	a.triggerCronJobAction("prod", "nightly")
	waitForReq("POST /apis/batch/v1/namespaces/prod/jobs")

	a.toggleCronJobSuspend("prod", "nightly", true)
	waitForReq("PATCH /apis/batch/v1/namespaces/prod/cronjobs/nightly")

	// 3. Lazy Edit YAML modal + Server-Side Apply
	a.openEditYAMLForResource("", "Service", "prod", "web-svc", "")
	waitForReq("GET /api/v1/namespaces/prod/services/web-svc")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if a.dialogs.yamlEdit.open.Peek() && strings.Contains(a.dialogs.yamlEdit.editor.Buffer.String(), "web-svc") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !a.dialogs.yamlEdit.open.Peek() {
		t.Fatalf("expected Edit YAML modal to open after lazy fetch")
	}
	a.applyEditedYAML("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: applied-cm\n  namespace: prod\n")
	waitForReq("PATCH /api/v1/namespaces/prod/configmaps/applied-cm")
	a.dialogs.yamlEdit.open.Set(false)
	tester.Frame()

	// 4. Lazy Port Forward modal
	a.openPortForwardForResource("Service", "prod", "web-svc", "")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if a.pf.modalOpen.Peek() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !a.pf.modalOpen.Peek() {
		t.Fatalf("expected Port Forward modal to open after lazy fetch")
	}
	a.pf.modalOpen.Set(false)
	tester.Frame()

	// 5. Copy YAML / JSON helpers (preloaded + lazy) & Event Inspector
	a.copyResourceYAML("", "Service", "prod", "web-svc", `{"kind":"Service"}`)
	a.copyResourceJSON("", "Service", "prod", "web-svc", `{"kind":"Service"}`)
	a.copyResourceJSON("", "Service", "prod", "web-svc", "")
	a.copyCRInstanceJSON(crInst)
	waitForReq("GET /apis/example.io/v1/namespaces/prod/widgets/w1")

	ev := kube.EventItem{Key: "ev-1", Name: "ev-1", Namespace: "prod", Type: "Warning", Reason: "BackOff", Object: "Pod/web-0", Message: "crash"}
	a.copyEventYAML(ev, true)
	a.copyEventJSON(ev)
	a.openEventInspector(ev)
	tester.Frame()
	a.copyInspectorJSON()
	a.closeInspector()
	tester.Frame()

	// 6. External editor pure helpers
	if got := sanitizeFileHint("prod/web:0"); got != "prod-web-0" {
		t.Fatalf("unexpected sanitizeFileHint: %q", got)
	}
	if got := normalizeLineEndings("a\r\nb\r\nc\n"); got != "a\nb\nc\n" {
		t.Fatalf("unexpected normalizeLineEndings: %q", got)
	}
	if label, slug := extractResourceHintFromJSON(`{"kind":"Pod","metadata":{"name":"web-0","namespace":"prod"}}`); label != "Pod prod/web-0" || slug != "Pod-prod-web-0" {
		t.Fatalf("unexpected extractResourceHintFromJSON: %q %q", label, slug)
	}
	if prev := formatEditorPreview(ExternalEditorOption{ID: "vscode", Command: "code", Args: []string{"--wait"}}, ""); !strings.Contains(prev, "code") || !strings.Contains(prev, "--wait") {
		t.Fatalf("unexpected formatEditorPreview: %q", prev)
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestFormatNodeResource(t *testing.T) {
	for _, tc := range []struct {
		name, display, capacityDisplay, want string
		usage, capacity                      int64
		available                            bool
		format                               func(int64) string
	}{
		{"cpu", "1.00", "4", "25% (1.00 / 4)", 1000, 4000, true, kube.FormatCPUMilli},
		{"memory", "4.0 Gi", "16.0 Gi", "25% (4.0 Gi / 16.0 Gi)", 4 << 30, 16 << 30, true, kube.FormatMemoryBytes},
		{"zero usage", "", "4", "0% (0m / 4)", 0, 4000, true, kube.FormatCPUMilli},
		{"missing capacity", "250m", "", "250m", 250, 0, true, kube.FormatCPUMilli},
		{"zero capacity", "250m", "0", "250m / 0", 250, 0, true, kube.FormatCPUMilli},
		{"no metrics", "", "16.0 Gi", "16.0 Gi", 0, 16 << 30, false, kube.FormatMemoryBytes},
		{"above capacity", "5", "4", "125% (5 / 4)", 5000, 4000, true, kube.FormatCPUMilli},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatNodeResource(tc.usage, tc.capacity, tc.display, tc.capacityDisplay, tc.available, tc.format); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMetricsViewsExtraResourcesAndSaveLogs(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		Nodes: []kube.NodeItem{
			{Name: "node-1", Status: "Ready", Roles: "worker", CPU: "4", Memory: "16.0 Gi", Age: "5d"},
		},
		Pods: []kube.PodItem{
			{Name: "web-0", Namespace: "prod", Status: "Running", Ready: "1/1", ReadyCount: 1, TotalCount: 1, NodeName: "node-1", ContainersCSV: "web", Age: "1h"},
			{Name: "api-0", Namespace: "prod", Status: "Running", Ready: "1/1", ReadyCount: 1, TotalCount: 1, NodeName: "node-1", ContainersCSV: "api", Age: "2h"},
		},
		ReplicaSets: []kube.ReplicaSetItem{
			{Name: "web-rs", Namespace: "prod", DesiredReplicas: 2, CurrentReplicas: 2, ReadyReplicas: 2, Ready: "2/2", OwnerKind: "Deployment", OwnerName: "web", Age: "1h"},
		},
		HPAs: []kube.HPAItem{
			{Name: "web-hpa", Namespace: "prod", Target: "Deployment/web", TargetKind: "Deployment", TargetName: "web", MinReplicas: 2, MaxReplicas: 8, Replicas: 3, Targets: "cpu: 50%/80%", Age: "1h"},
		},
		PDBs: []kube.PDBItem{
			{Name: "web-pdb", Namespace: "prod", MinAvailable: "2", MaxUnavailable: "-", AllowedDisruptions: 1, CurrentHealthy: 3, DesiredHealthy: 2, ExpectedPods: 3, Age: "1h"},
		},
		PVs: []kube.PVItem{
			{Name: "pv-data", Status: "Bound", Capacity: "20Gi", AccessModes: "RWO", ReclaimPolicy: "Retain", StorageClass: "fast-ssd", Claim: "prod/data-pvc", Age: "3d"},
		},
		StorageClasses: []kube.StorageClassItem{
			{Name: "fast-ssd", Provisioner: "rancher.io/local-path", ReclaimPolicy: "Delete", VolumeBindingMode: "WaitForFirstConsumer", AllowVolumeExpansion: true, IsDefault: true, Age: "10d"},
		},
	})
	a.metrics.Set(&kube.MetricsSnapshot{
		Available: true,
		Nodes: map[string]kube.NodeMetric{
			"node-1": {CPUMilli: 1000, MemBytes: 4 * 1024 * 1024 * 1024, CPUDisplay: "1.00", MemDisplay: "4.0 Gi"},
		},
		Pods: map[string]kube.PodMetric{
			"prod/web-0": {CPUMilli: 250, MemBytes: 256 * 1024 * 1024, CPUDisplay: "250m", MemDisplay: "256 Mi"},
			"prod/api-0": {CPUMilli: 50, MemBytes: 64 * 1024 * 1024, CPUDisplay: "50m", MemDisplay: "64 Mi"},
		},
		TotalCPU: 1000,
		TotalMem: 4 * 1024 * 1024 * 1024,
	})

	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()

	hasText := func(needle string) bool {
		_, ok := tester.Find(needle)
		return ok
	}

	// 1. Overview shows live CPU & Memory Usage cards (25% of 4 cores / 16 Gi)
	if !hasText("CPU USAGE") || !hasText("MEMORY USAGE") || !hasText("25%") {
		t.Fatalf("expected Overview to render live CPU & Memory Usage cards")
	}

	// 2. Nodes view shows utilization and live usage / capacity.
	allMetrics := a.metrics.Peek()
	a.selectSection(sectionNodes)
	tester.Frame()
	if !hasText("25% (1.00 / 4)") || !hasText("25% (4.0 Gi / 16.0 Gi)") {
		t.Fatalf("expected Nodes table to display live utilization and usage / capacity")
	}
	a.metrics.Set(&kube.MetricsSnapshot{Available: true, Nodes: map[string]kube.NodeMetric{}})
	tester.Frame()
	if !hasText("4") || !hasText("16.0 Gi") || hasText("25% (1.00 / 4)") {
		t.Fatalf("expected Nodes table to fall back to capacity when a node has no metrics")
	}
	a.metrics.Set(allMetrics)

	// 3. Pods view shows live CPU & Memory columns and sorts by CPU cleanly
	a.selectSection(sectionPods)
	a.tables.pods.sort.Set(ui.SortOrder{Column: "cpu", Descending: true})
	tester.Frame()
	if !hasText("250m") || !hasText("256Mi") {
		t.Fatalf("expected Pods table to display live CPU & Memory metrics")
	}

	// 4. All 5 new resource views render their items cleanly
	for _, tc := range []struct {
		sec  int
		want string
	}{
		{sectionReplicaSets, "web-rs"},
		{sectionHPAs, "web-hpa"},
		{sectionPDBs, "web-pdb"},
		{sectionPVs, "pv-data"},
		{sectionStorageClasses, "fast-ssd"},
	} {
		a.selectSection(tc.sec)
		tester.Frame()
		if !hasText(tc.want) {
			t.Fatalf("expected section %d to render %q", tc.sec, tc.want)
		}
	}

	// 5. One-click Save Pod Logs helpers + toolbar button
	fn := defaultPodLogFilename("prod", "web-0", "web", time.Date(2026, 12, 14, 18, 30, 0, 0, time.UTC))
	if fn != "prod-web-0-web-20261214-183000.log" {
		t.Fatalf("unexpected defaultPodLogFilename: %q", fn)
	}
	outPath := filepath.Join(t.TempDir(), "sub", fn)
	if err := writePodLogsFile(outPath, "line1\nline2\n"); err != nil {
		t.Fatalf("writePodLogsFile failed: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil || string(raw) != "line1\nline2\n" {
		t.Fatalf("saved log mismatch: %q, %v", string(raw), err)
	}

	a.openInspector("Pod", "prod", "web-0", `{"kind":"Pod","metadata":{"name":"web-0","namespace":"prod"}}`, []string{"web"}, 0)
	a.insp.tab.Set(podTabLogs)
	tester.Frame()
	a.closeInspector()
	tester.Frame()

	// 6. Dynamic TLS Certificate tab: absent on Opaque Secret, present on kubernetes.io/tls Secret
	a.openInspectorState(inspectorState{
		Kind:       "Secret",
		Namespace:  "prod",
		Name:       "app-env",
		SecretType: "Opaque",
		RawJSON:    `{"apiVersion":"v1","kind":"Secret","type":"Opaque","metadata":{"name":"app-env","namespace":"prod"},"data":{"k":"dg=="}}`,
	})
	tester.Frame()
	if hasText("Certificate") {
		t.Fatalf("expected Opaque Secret NOT to show dynamic Certificate tab")
	}

	// Generate a valid self-signed PEM certificate inline for TLS Secret UI test
	tlsRaw := makeTestTLSSecretJSON(t, "ingress.example.com")
	a.openInspectorState(inspectorState{
		Kind:      "Secret",
		Namespace: "prod",
		Name:      "ingress-tls",
		RawJSON:   tlsRaw,
	})
	tester.Frame()
	if !hasText("Certificate") {
		t.Fatalf("expected kubernetes.io/tls Secret to dynamically show Certificate tab")
	}
	a.insp.tab.Set(tlsCertTabIndex)
	tester.Frame()
	if !hasText("ingress.example.com") || !hasText("ECDSA P-256 · ECDSA-SHA256") {
		t.Fatalf("expected Certificate tab to display parsed Subject and Key Algorithm")
	}
	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestAutoDetectedProviderBadge(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.kubeContext.Set("default")
	a.activeServer.Set("https://127.0.0.1:6443")
	ctxs := []kube.ContextInfo{
		{Name: "default", Cluster: "default", Server: "https://127.0.0.1:6443"},
		{Name: "prod-aks", Cluster: "prod-aks", Server: "https://prod-1234.hcp.eastus.azmk8s.io:443"},
	}
	a.contextsList.Set(&ctxs)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Nodes: []kube.NodeItem{{Name: "n1", Status: "Ready", Version: "v1.31.4+k3s1"}},
	})

	tester := ui.NewTester(a.View, 1280, 800)
	tester.Frame()

	if !tester.HasText("k3s") {
		t.Fatalf("expected auto-detected k3s provider pill in titlebar")
	}

	// Open context switcher popover and verify AKS badge appears on the inactive AKS context row
	a.ctxPickerOpen.Set(true)
	tester.Frame()
	if !tester.HasText("AKS") {
		t.Fatalf("expected auto-detected AKS provider pill in context switcher popover")
	}
	a.ctxPickerOpen.Set(false)

	// Switch to generic vanilla node -> provider pill should disappear
	a.snapshot.Set(&kube.ClusterSnapshot{
		Nodes: []kube.NodeItem{{Name: "n1", Status: "Ready", Version: "v1.31.0", OSImage: "Ubuntu 24.04"}},
	})
	tester.Frame()
	if tester.HasText("k3s") || tester.HasText("AKS") {
		t.Fatalf("expected no provider pill for generic vanilla cluster")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestClusterUnreachableViewReplacesClusterSections(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.section.Set(sectionOverview)
	a.namespace.Set("All Namespaces")
	a.activeServer.Set("https://api.prod.example.invalid:6443")

	longToken := "https://api.prod.example.invalid:6443/apis/apps/v1/deployments?limit=500&continue=very-long-token-" + strings.Repeat("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 40)
	longNoSpaceToken := strings.Repeat("ZXCVBNM9876543210abcdefghijklmnopqrstuvwxyz", 120)
	longErr := strings.Join([]string{
		"nodes: Get \"" + longToken + "\": dial tcp 10.0.0.1:6443: i/o timeout",
		"pods: Get \"" + longToken + "\": dial tcp 10.0.0.1:6443: i/o timeout",
		"deployments: Get \"" + longToken + "\": context deadline exceeded",
		"services: Get \"" + longToken + "\": x509: certificate signed by unknown authority",
		"events: Get \"" + longToken + "\": EOF",
		"replicasets: " + longNoSpaceToken,
	}, "\n")
	if len(longErr) < 4000 {
		t.Fatalf("test setup: expected realistically large error, got %d bytes", len(longErr))
	}

	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "default"},
		Err:        longErr,
	})

	tester := ui.NewTester(a.View, 1280, 820)
	tester.Frame()

	assertNoBrokenFormat := func() {
		t.Helper()
		for _, txt := range tester.Texts() {
			if strings.Contains(txt, "%!") || strings.Contains(txt, "%s") {
				t.Fatalf("found broken format placeholder in visible text: %q", txt)
			}
		}
	}

	// RoleAlert exists and stays bounded within the viewport.
	var alert ui.AccessInfo
	foundAlert := false
	for _, n := range tester.AccessAll() {
		if n.Role == ui.RoleAlert {
			alert = n
			foundAlert = true
			break
		}
	}
	if !foundAlert {
		t.Fatalf("expected RoleAlert for cluster unreachable view")
	}
	if h := alert.Bounds.H; h <= 0 || h > 480 {
		t.Fatalf("expected compact bounded error view height (<=480px), got %.1f", h)
	}
	if alert.Bounds.X < 0 || alert.Bounds.Y < 0 || alert.Bounds.X+alert.Bounds.W > 1300 || alert.Bounds.Y+alert.Bounds.H > 840 {
		t.Fatalf("expected error view within viewport, got %+v", alert.Bounds)
	}

	visible := strings.Join(tester.Texts(), "\n")
	if !strings.Contains(visible, a.t("error.clusterUnreachableTitle")) {
		t.Fatalf("expected unreachable title")
	}
	if !strings.Contains(visible, a.t("common.retry")) {
		t.Fatalf("expected retry button")
	}
	if !strings.Contains(visible, "nodes: Get") {
		t.Fatalf("expected error details prefix")
	}
	if !strings.Contains(visible, "https://api.prod.example.invalid:6443") {
		t.Fatalf("expected active server to be shown")
	}
	assertNoBrokenFormat()
	if tester.HasExactText("0") {
		t.Fatalf("expected sidebar count badges hidden while cluster is unreachable")
	}

	// Overview content is hidden when cluster is unreachable (EN).
	a.section.Set(sectionOverview)
	tester.Frame()
	tester.Frame()
	if tester.HasText(a.t("overview.title")) {
		t.Fatalf("expected overview title hidden in EN unreachable state")
	}
	if tester.HasText(a.t("overview.applyYAML")) {
		t.Fatalf("expected overview Apply YAML button hidden in unreachable state")
	}
	if tester.HasText(a.t("overview.installHelm")) {
		t.Fatalf("expected overview Install Helm button hidden in unreachable state")
	}
	if tester.HasText(a.t("overview.card.nodes")) {
		t.Fatalf("expected overview card nodes hidden in unreachable state")
	}
	if tester.HasText(a.t("overview.card.pods")) {
		t.Fatalf("expected overview card pods hidden in unreachable state")
	}
	if tester.HasText(a.t("overview.podsAttention")) {
		t.Fatalf("expected overview podsAttention hidden in unreachable state")
	}
	if tester.HasText(a.t("overview.noWarnings")) {
		t.Fatalf("expected overview noWarnings hidden in unreachable state")
	}
	if got := a.currentSectionTitle(); got != a.t("error.clusterUnreachableTitle") {
		t.Fatalf("expected overview unreachable landmark title, got %q", got)
	}
	if _, ok := tester.AccessByRole(ui.RoleMain, a.t("error.clusterUnreachableTitle")); !ok {
		t.Fatalf("expected RoleMain landmark named %q in unreachable overview state", a.t("error.clusterUnreachableTitle"))
	}

	// Other cluster sections are replaced too.
	a.section.Set(sectionPods)
	tester.Frame()
	tester.Frame()
	if !tester.HasText(a.t("error.clusterUnreachableTitle")) {
		t.Fatalf("expected unreachable view on Pods section")
	}
	if tester.HasText(a.t("empty.pods")) {
		t.Fatalf("expected pods empty state to be hidden in unreachable state")
	}
	if got := a.currentSectionTitle(); got != a.t("error.clusterUnreachableTitle") {
		t.Fatalf("expected pods unreachable landmark title, got %q", got)
	}
	if _, ok := tester.AccessByRole(ui.RoleMain, a.t("error.clusterUnreachableTitle")); !ok {
		t.Fatalf("expected RoleMain landmark named %q in unreachable pods state", a.t("error.clusterUnreachableTitle"))
	}

	// Helm Repos remain browsable offline (actual view content, not just heading).
	a.section.Set(sectionHelmRepos)
	tester.Frame()
	tester.Frame()
	if tester.HasText(a.t("error.clusterUnreachableTitle")) {
		t.Fatalf("expected Helm Repos to remain visible while cluster is unreachable")
	}
	if !tester.HasText(a.t("sec.helmRepos")) {
		t.Fatalf("expected Helm Repos section heading to be visible")
	}
	if !tester.HasText(a.t("helm.addRepo")) {
		t.Fatalf("expected Helm Repos add-repo form to be visible while cluster is unreachable")
	}
	if !tester.HasText(a.t("btn.installFromOCI")) {
		t.Fatalf("expected Helm Repos Install from OCI action to be visible while cluster is unreachable")
	}
	if got := a.currentSectionTitle(); got != a.t("sec.helmRepos") {
		t.Fatalf("expected Helm Repos landmark title, got %q", got)
	}
	if _, ok := tester.AccessByRole(ui.RoleMain, a.t("sec.helmRepos")); !ok {
		t.Fatalf("expected RoleMain landmark named %q in Helm Repos state", a.t("sec.helmRepos"))
	}

	// zh-CN rendering.
	a.section.Set(sectionOverview)
	a.language.Set("zh-CN")
	tester.Frame()
	if !tester.HasText(a.t("error.clusterUnreachableTitle")) {
		t.Fatalf("expected zh-CN unreachable title")
	}
	if tester.HasText(a.t("overview.title")) {
		t.Fatalf("expected overview title hidden in zh-CN unreachable state")
	}
	assertNoBrokenFormat()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestContextSwitcherServerVersionPill(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.kubeContext.Set("default")
	a.activeServer.Set("https://127.0.0.1:6443")
	ctxs := []kube.ContextInfo{
		{Name: "default", Cluster: "default", Server: "https://127.0.0.1:6443"},
		{Name: "prod-eks", Cluster: "prod-eks", Server: "https://eks.us-east-1.amazonaws.com"},
	}
	a.contextsList.Set(&ctxs)
	a.snapshot.Set(&kube.ClusterSnapshot{
		ServerVersion: "v1.32.2",
		Nodes:         []kube.NodeItem{{Name: "n1", Status: "Ready"}},
	})

	tester := ui.NewTester(a.View, 1280, 820)
	tester.Frame()

	// Open the context switcher popover: the version pill renders next to the
	// context-count badge in the popover header.
	a.ctxPickerOpen.Set(true)
	tester.Frame()
	if !tester.HasText("v1.32.2") {
		t.Fatalf("expected Kubernetes server version pill in context switcher popover")
	}

	// Snapshot without a version (e.g. silent /version probe failure) hides the pill.
	a.snapshot.Set(&kube.ClusterSnapshot{
		Nodes: []kube.NodeItem{{Name: "n1", Status: "Ready"}},
	})
	tester.Frame()
	if tester.HasText("v1.32.2") {
		t.Fatalf("expected server version pill to disappear when snapshot has no version")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestConfigMapDataKeySelectorSyntaxAndCerts(t *testing.T) {
	a := New(nil, nil)
	certPEM := makeTestCertPEMString(t, "cm-ca.internal")
	cmObj, err := json.Marshal(map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata":   map[string]any{"name": "app-config", "namespace": "prod"},
		"data": map[string]string{
			"app.json":       `{"port":8080,"debug":true}`,
			"ca.crt":         certPEM,
			"config.yaml":    "server:\n  host: 0.0.0.0\n",
			"not-a-cert.pem": "plain text, not a certificate",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	tester := ui.NewTester(a.View, 1280, 800)
	a.openInspector("ConfigMap", "prod", "app-config", string(cmObj), nil, 0)
	a.insp.tab.Set(dataTabIndex)
	tester.Frame()

	// 1. First key alphabetically ("app.json") is auto-selected with JSON syntax highlighting
	if got := a.insp.cmSelectedKey.Peek(); got != "app.json" {
		t.Fatalf("expected initial key app.json, got %q", got)
	}
	if !strings.Contains(a.insp.editor.Buffer.String(), `"port":8080`) {
		t.Fatalf("expected app.json content in editor, got %q", a.insp.editor.Buffer.String())
	}
	if a.insp.editor.Buffer.Language() == nil {
		t.Fatalf("expected JSON syntax highlighting language for app.json")
	}

	// 2. Switch to config.yaml -> YAML syntax highlighting
	a.insp.cmSelectedKey.Set("config.yaml")
	tester.Frame()
	if a.insp.editor.Buffer.Language() != langYAML {
		t.Fatalf("expected YAML language for config.yaml")
	}
	if !strings.Contains(a.insp.editor.Buffer.String(), "host: 0.0.0.0") {
		t.Fatalf("expected config.yaml content in editor")
	}

	// 3. Switch to ca.crt -> best-effort X.509 certificate cards rendered by default
	a.insp.cmSelectedKey.Set("ca.crt")
	a.insp.cmCertViewMode.Set(0)
	tester.Frame()
	if !tester.HasText("cm-ca.internal") {
		t.Fatalf("expected best-effort parsed X.509 certificate card for ca.crt")
	}

	// Toggle to Raw PEM -> shows raw PEM text in code editor
	a.insp.cmCertViewMode.Set(1)
	tester.Frame()
	if !strings.Contains(a.insp.editor.Buffer.String(), "BEGIN CERTIFICATE") {
		t.Fatalf("expected raw PEM in editor when Raw PEM mode is selected")
	}

	// 4. Switch to not-a-cert.pem -> best-effort falls back silently to raw editor
	a.insp.cmSelectedKey.Set("not-a-cert.pem")
	a.insp.cmCertViewMode.Set(0)
	tester.Frame()
	if !strings.Contains(a.insp.editor.Buffer.String(), "plain text, not a certificate") {
		t.Fatalf("expected silent fallback to raw editor for non-cert .pem key")
	}

	// 5. Switch to "All keys" sentinel -> shows combined formatted ConfigMap data and survives language switch
	a.insp.cmSelectedKey.Set(cmAllKeysSentinel)
	tester.Frame()
	if !strings.Contains(a.insp.editor.Buffer.String(), "app.json") || !strings.Contains(a.insp.editor.Buffer.String(), "config.yaml") {
		t.Fatalf("expected All keys view to include multiple keys")
	}
	if !tester.HasText("All keys (4)") {
		t.Fatalf("expected localized All keys (4) label on picker trigger")
	}

	// 6. Large 120-key ConfigMap -> searchable, bounded-height popover filters cleanly
	manyData := make(map[string]string, 120)
	for i := 0; i < 120; i++ {
		manyData[fmt.Sprintf("service-%03d.yaml", i)] = fmt.Sprintf("id: %d\n", i)
	}
	bigCM, err := json.Marshal(map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata":   map[string]any{"name": "large-cm", "namespace": "prod"},
		"data":       manyData,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.openInspector("ConfigMap", "prod", "large-cm", string(bigCM), nil, 0)
	a.insp.tab.Set(dataTabIndex)
	a.insp.cmKeyPickerOpen.Set(true)
	a.insp.cmKeySearch.Set("099")
	tester.Frame()
	if !tester.HasText("service-099.yaml") {
		t.Fatalf("expected searchable popover to match service-099.yaml among 120 keys")
	}
	if tester.HasText("service-001.yaml") {
		t.Fatalf("expected non-matching key service-001.yaml to be filtered out")
	}
	a.insp.cmKeyPickerOpen.Set(false)

	a.closeInspector()
	tester.Frame()

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestPodResourceCRLDisplay(t *testing.T) {
	a := New(nil, nil)
	const mi = int64(1024 * 1024)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "prod"},
		Pods: []kube.PodItem{
			{
				Name: "api-0", Namespace: "prod", Status: "Running", Ready: "1/1",
				CPUReqMillis: 100, CPULimMillis: 500, MemReqBytes: 256 * mi, MemLimBytes: 512 * mi,
			},
			{
				Name: "bare-0", Namespace: "prod", Status: "Running", Ready: "1/1",
			},
		},
	})
	a.section.Set(sectionPods)

	tester := ui.NewTester(a.View, 1440, 800)

	// 1. Without live metrics: shows -/R/L when configured
	tester.Frame()
	if !tester.HasText("-/100m/500m") || !tester.HasText("-/256Mi/512Mi") {
		t.Fatalf("expected -/R/L fallback when metrics-server is unavailable")
	}

	// 2. With live metrics: shows C/R/L for configured pod and plain C for unconfigured pod
	a.metrics.Set(&kube.MetricsSnapshot{
		Available: true,
		Pods: map[string]kube.PodMetric{
			"prod/api-0":  {CPUMilli: 42, CPUDisplay: "42m", MemBytes: 128 * mi, MemDisplay: "128 Mi"},
			"prod/bare-0": {CPUMilli: 15, CPUDisplay: "15m", MemBytes: 64 * mi, MemDisplay: "64 Mi"},
		},
	})
	tester.Frame()
	if !tester.HasText("42m/100m/500m") || !tester.HasText("128Mi/256Mi/512Mi") {
		t.Fatalf("expected C/R/L formatting for pod with metrics + requests/limits")
	}
	if !tester.HasText("15m") || !tester.HasText("64Mi") {
		t.Fatalf("expected concise C-only formatting for pod without requests/limits")
	}

	tip := a.formatPodResourceTooltip(a.t("pod.res.cpuTitle"), 42, 100, 500, true, kube.FormatCPUMilli)
	if !strings.Contains(tip, "42m (8% of limit)") || !strings.Contains(tip, "100m") || !strings.Contains(tip, "500m") {
		t.Fatalf("unexpected CPU resource tooltip: %q", tip)
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestConditionalGPUColumn(t *testing.T) {
	a := New(nil, nil)
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "ml"},
		Nodes:      []kube.NodeItem{{Name: "cpu-node", Status: "Ready", CPU: "8", Memory: "16 Gi"}},
		Pods:       []kube.PodItem{{Name: "web-0", Namespace: "ml", Status: "Running", Ready: "1/1"}},
	})
	tester := ui.NewTester(a.View, 1440, 800)

	// 1. CPU-only cluster: no GPU column on Nodes or Pods
	a.section.Set(sectionNodes)
	tester.Frame()
	if tester.HasText("GPU") {
		t.Fatalf("expected no GPU column on CPU-only Nodes view")
	}
	a.section.Set(sectionPods)
	tester.Frame()
	if tester.HasText("GPU") {
		t.Fatalf("expected no GPU column on CPU-only Pods view")
	}

	// 2. GPU cluster: GPU column appears dynamically on both Nodes and Pods
	a.snapshot.Set(&kube.ClusterSnapshot{
		Namespaces: []string{"All Namespaces", "ml"},
		Nodes: []kube.NodeItem{
			{Name: "gpu-node", Status: "Ready", CPU: "32", Memory: "128 Gi", GPUCount: 8, GPUDetail: "nvidia.com/gpu: 8 allocatable / 8 capacity"},
		},
		Pods: []kube.PodItem{
			{Name: "train-0", Namespace: "ml", Status: "Running", Ready: "1/1", GPUCount: 2, GPUDisplay: "2", GPUDetail: "nvidia.com/gpu: 2"},
			{Name: "dra-0", Namespace: "ml", Status: "Running", Ready: "1/1", DRAClaimCount: 1, GPUDisplay: "1 DRA", GPUDetail: "DRA claim gpu (template: single-gpu)"},
		},
	})
	a.section.Set(sectionNodes)
	tester.Frame()
	if !tester.HasText("GPU") || !tester.HasText("8") {
		t.Fatalf("expected conditional GPU column on Nodes view")
	}
	a.section.Set(sectionPods)
	tester.Frame()
	if !tester.HasText("GPU") || !tester.HasText("1 DRA") {
		t.Fatalf("expected conditional GPU column on Pods view")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}
