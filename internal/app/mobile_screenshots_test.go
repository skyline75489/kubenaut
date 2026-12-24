package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

// mobileScreenshotTime is the fixed timestamp used for all mobile screenshots
// so snapshots are deterministic and avoid golden flakiness.
var mobileScreenshotTime = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// mobileScreenshotRawPodJSON is a representative Pod manifest used for the
// Pod Inspector mobile screenshot.
const mobileScreenshotRawPodJSON = `{
  "apiVersion": "v1",
  "kind": "Pod",
  "metadata": {
    "name": "web-0",
    "namespace": "default",
    "labels": {
      "app": "web"
    }
  },
  "spec": {
    "nodeName": "worker-1",
    "containers": [
      {
        "name": "worker",
        "image": "ghcr.io/acme/web:1.0.0",
        "resources": {
          "requests": {"cpu": "100m", "memory": "128Mi"},
          "limits": {"cpu": "500m", "memory": "256Mi"}
        }
      }
    ]
  },
  "status": {
    "phase": "Running",
    "podIP": "10.244.0.21",
    "hostIP": "10.0.0.2"
  }
}`

// mobileScreenshotDir returns the output directory for mobile screenshots,
// honouring KUBENAUT_MOBILE_SCREENSHOT_DIR or defaulting to the repo docs tree.
func mobileScreenshotDir(t *testing.T) string {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("KUBENAUT_MOBILE_SCREENSHOT_DIR"))
	if dir == "" {
		dir = filepath.Join("..", "..", "docs", "screenshots", "mobile")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	return dir
}

// mobileScreenshotApp builds a deterministic mobile-friendly App with dark
// GitHub theme, English locale, rich snapshot data and no background watchers.
func mobileScreenshotApp(t *testing.T, section int) *App {
	t.Helper()

	prefs := DefaultPreferences()
	prefs.Language = langEN
	prefs.ThemePreset = "github"
	prefs.ThemeMode = 2 // Dark
	prefs.WatchEnabled = true
	store := NewMemoryPrefStore(&prefs)

	a := newUIApp(t)
	a.BindPreferences(store)
	a.hasClient.Set(true)
	a.autoRefresh.Set(false)
	a.kubeContext.Set("prod-us-east")
	a.activeServer.Set("https://k8s.prod.example.com:6443")

	ctxs := []kube.ContextInfo{
		{Name: "prod-us-east", Cluster: "eks-prod-us-east", Server: "https://k8s.prod.example.com:6443"},
	}
	a.contextsList.Set(&ctxs)

	populateRichTestSnapshot(a)

	// Add a few extra Pods across namespaces so the Pods table looks populated.
	now := mobileScreenshotTime
	extraPods := []kube.PodItem{
		{Name: "web-0", Namespace: "default", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-1", PodIP: "10.244.0.21", ContainersCSV: "worker", CreatedAt: now.Add(-2 * time.Hour), Age: "2h", RawJSON: mobileScreenshotRawPodJSON},
		{Name: "redis-0", Namespace: "default", Status: "Running", Ready: "1/1", Restarts: 0, NodeName: "worker-1", PodIP: "10.244.0.22", ContainersCSV: "redis", CreatedAt: now.Add(-18 * time.Hour), Age: "18h", RawJSON: `{"kind":"Pod"}`},
		{Name: "api-abc", Namespace: "monitoring", Status: "Pending", Ready: "0/1", Restarts: 0, NodeName: "worker-1", PodIP: "10.244.0.23", ContainersCSV: "api", CreatedAt: now.Add(-5 * time.Minute), Age: "5m", RawJSON: `{"kind":"Pod"}`},
	}
	sn := a.snapshot.Peek()
	sn.Pods = append(sn.Pods, extraPods...)
	a.snapshot.Set(sn)

	// Hide host-dependent detected external editors for deterministic screenshots.
	emptyEditors := []ExternalEditorOption{}
	a.detectedEditors.Set(&emptyEditors)

	a.section.Set(section)
	return a
}

// saveMobileShot renders the current App view at phone size 393x785 and writes
// a PNG to outDir. It mirrors saveShot from screenshots_test.go but uses the
// mobile viewport and does not apply a desktop titlebar.
func saveMobileShot(t *testing.T, a *App, outDir, name string) {
	t.Helper()

	tt := ui.NewTesterWith(a.View, 393, 785, ui.TesterOptions{Dark: true, Now: mobileScreenshotTime})
	defer tt.Close()

	// Warm up layout/rendering.
	tt.Frame()
	tt.Frame()

	img := tt.Image()
	path := filepath.Join(outDir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	fi, _ := f.Stat()
	t.Logf("wrote %s (%dx%d, %d KB)", path, img.Bounds().Dx(), img.Bounds().Dy(), fi.Size()/1024)
}

// TestGenerateMobileScreenshots is an opt-in visual smoke test that captures
// phone-sized screenshots for the main mobile UI surfaces. It does not assert
// pixel-level correctness to avoid golden flakiness.
func TestGenerateMobileScreenshots(t *testing.T) {
	if os.Getenv("KUBENAUT_CAPTURE_MOBILE_SCREENSHOTS") == "" {
		t.Skip("set KUBENAUT_CAPTURE_MOBILE_SCREENSHOTS=1 to capture mobile screenshots")
	}

	outDir := mobileScreenshotDir(t)

	// Simulate a phone OS for larger touch targets and mobile-specific chrome.
	withMobileOS(t, true)
	// No published Android Ghostty artifact is available in mygo beta.15 yet.
	withTerminalSupport(t, false)

	// 01. Navigation drawer open over the Pods table.
	{
		a := mobileScreenshotApp(t, sectionPods)
		a.navDrawerOpen.Set(true)
		saveMobileShot(t, a, outDir, "01-drawer.png")
	}

	// 02. Fullscreen compact Preferences (Appearance tab).
	{
		a := mobileScreenshotApp(t, sectionPods)
		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabAppearance)
		saveMobileShot(t, a, outDir, "02-preferences.png")
	}

	// 03. Fullscreen compact Pod Inspector showing the YAML tab.
	{
		a := mobileScreenshotApp(t, sectionPods)
		a.openInspector("Pod", "default", "web-0", mobileScreenshotRawPodJSON, []string{"worker"}, 0)
		a.insp.tab.Set(inspTabYAML)
		saveMobileShot(t, a, outDir, "03-inspector.png")
	}

	// 04. Fullscreen compact Helm Install dialog.
	{
		a := mobileScreenshotApp(t, sectionPods)
		m := &a.dialogs.helmModal
		m.isUpgrade.Set(false)
		m.name.Set("my-release")
		m.ns.Set("default")
		m.chart.Set("stable/nginx")
		m.repoURL.Set("https://charts.example.com")
		m.version.Set("1.0.0")
		m.createNS.Set(true)
		m.reuseVals.Set(false)
		m.resetVals.Set(false)
		m.err.Set("")
		m.ctxName = "prod-us-east"
		m.ctxServer = "https://k8s.prod.example.com:6443"
		m.valuesEditor.Buffer.Reset("replicaCount: 2\n")
		m.valuesEditor.ScrollTo(0)
		m.valuesEditor.SoftWrap = false
		m.valuesEditor.Refresh()
		m.open.Set(true)
		saveMobileShot(t, a, outDir, "04-helm-install.png")
	}
}
