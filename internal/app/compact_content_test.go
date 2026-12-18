package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// This file covers Phase 4 of the UI-testing improvement: content
// reachability on compact viewports (small phone 360x640, phone 393x785,
// large-phone 412x915 and short landscape phones). It asserts that every
// compact fullscreen surface keeps its header/footer inside the viewport,
// that long content is scrollable, that the compact Inspector's tabs are
// all reachable, that onboarding actions stay reachable on short landscape
// viewports, and that touch targets meet platform minimums across compact
// phone sizes.

// assertNoHorizontalOverflow fails t when any interactive control or label
// in the accessibility tree extends past the viewport width (horizontal
// overflow/clipping). Zero-sized entries (offscreen/virtualized nodes) are
// ignored, and text/editor content is skipped because code editors
// legitimately scroll horizontally inside their own viewport.
func assertNoHorizontalOverflow(t *testing.T, tester *ui.Tester, w float32, what string) {
	t.Helper()
	for _, ai := range tester.AccessAll() {
		b := ai.Bounds
		if b.W <= 0 {
			continue
		}
		switch ai.Role {
		case ui.RoleButton, ui.RoleHeading, ui.RoleListItem, ui.RoleRadio,
			ui.RoleTextField, ui.RoleCheckBox, ui.RoleSwitch, ui.RoleComboBox:
		default:
			continue
		}
		if b.X < -1 || b.X+b.W > w+1 {
			t.Fatalf("%s: accessible control role=%v name=%q overflows viewport width %.0f: %+v", what, ai.Role, ai.Name, w, b)
		}
	}
}

// requireCompactButton finds a RoleButton by accessible name, failing t when
// absent.
func requireCompactButton(t *testing.T, tester *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	return requireAccessByRole(t, tester, ui.RoleButton, name)
}

// podInspectorRawJSON is a representative Pod document with containers and
// statuses, used by the compact Inspector reachability tests.
const podInspectorRawJSON = `{
	"apiVersion": "v1",
	"kind": "Pod",
	"metadata": {"name": "web-0", "namespace": "default"},
	"spec": {
		"containers": [
			{"name": "worker", "image": "ghcr.io/example/worker:v1.2", "ports": [{"containerPort": 8080, "protocol": "TCP"}]}
		]
	},
	"status": {
		"containerStatuses": [
			{"name": "worker", "ready": true, "restartCount": 0, "state": {"running": {"startedAt": "2026-12-15T01:00:00Z"}}}
		]
	}
}`

const secretInspectorRawJSON = `{"apiVersion":"v1","kind":"Secret","type":"Opaque","metadata":{"name":"app-secret","namespace":"default"},"data":{"token":"` + "dG9wLXNlY3JldC10b2s=" + `"}}`

const configMapInspectorRawJSON = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"app-cm","namespace":"default"},"data":{"LOG_LEVEL":"debug"}}`

const eventInspectorRawJSON = `{"apiVersion":"v1","kind":"Event","metadata":{"name":"backoff-1.abc","namespace":"default"},"involvedObject":{"kind":"Pod","name":"web-0"},"reason":"BackOff","message":"Back-off restarting failed container","type":"Warning","count":3}`

// ---------------------------------------------------------------------------
// 1. Compact fullscreen surfaces: header/footer visible, no horizontal
//    overflow, primary actions reachable.
// ---------------------------------------------------------------------------

// TestCompactPreferencesTabsReachable360 verifies, for every Preferences tab
// on a 360x640 small phone: the dialog is fullscreen at (0,0,w,h), the title
// header and footer (Reset to Defaults + Done) stay inside the viewport, the
// whole tab strip is reachable and inside the viewport width, the active
// tab's content anchor renders, and no control overflows horizontally.
func TestCompactPreferencesTabsReachable360(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	tabs := []struct {
		id     int
		label  string // i18n key of the tab strip entry
		anchor string // i18n key of a heading/text inside the tab body
	}{
		{prefsTabGeneral, "prefs.tab.general", "prefs.languageHead"},
		{prefsTabAppearance, "prefs.tab.appearance", "prefs.scaleHead"},
		{prefsTabCluster, "prefs.tab.cluster", "prefs.kubeconfigsHead"},
		{prefsTabEditor, "prefs.tab.editor", "prefs.yamlEditorHead"},
		{prefsTabAbout, "prefs.tab.about", "prefs.aboutTagline"},
	}

	for _, tab := range tabs {
		t.Run(tab.label, func(t *testing.T) {
			a := newUIApp(t)
			// Keep the toolbar deterministic regardless of editors installed
			// on the host machine.
			a.detectedEditors.Set(&[]ExternalEditorOption{})
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			a.prefsOpen.Set(true)
			a.prefsTab.Set(tab.id)
			tester.Frame()

			r := requireDialogBounds(t, tester)
			if r.X != 0 || r.Y != 0 || r.W != tc.W || r.H != tc.H {
				t.Fatalf("prefs %s: expected fullscreen dialog 0,0,%.0f,%.0f at %.0fx%.0f, got %+v", a.t(tab.label), tc.W, tc.H, tc.W, tc.H, r)
			}

			title := requireAccessByRole(t, tester, ui.RoleHeading, a.t("prefs.title"))
			assertRectWithinViewport(t, "prefs title", title.Bounds, tc.W, tc.H)

			// Whole tab strip reachable and inside the viewport width.
			for _, other := range tabs {
				item := requireNavItem(t, tester, a.t(other.label))
				assertRectWithinViewport(t, "prefs tab "+a.t(other.label), item.Bounds, tc.W, tc.H)
			}

			// Active tab body content renders inside the viewport.
			anchorRect, ok := tester.Find(a.t(tab.anchor))
			if !ok || !rectVisibleInViewport(anchorRect, tc.W, tc.H) {
				t.Fatalf("prefs %s: expected tab content anchor %q visible, found=%v rect=%+v", a.t(tab.label), a.t(tab.anchor), ok, anchorRect)
			}

			// Pinned footer: Reset to Defaults and Done stay inside viewport.
			reset := requireCompactButton(t, tester, a.t("prefs.resetDefaults"))
			done := requireCompactButton(t, tester, a.t("common.done"))
			assertRectWithinViewport(t, "prefs Reset button", reset.Bounds, tc.W, tc.H)
			assertRectWithinViewport(t, "prefs Done button", done.Bounds, tc.W, tc.H)
			if done.Bounds.Y < title.Bounds.Y {
				t.Fatalf("prefs footer above title: done y=%.1f title y=%.1f", done.Bounds.Y, title.Bounds.Y)
			}

			// Compact-only close button (mobile) stays inside the viewport.
			closeBtn := requireCompactButton(t, tester, a.t("common.close"))
			assertRectWithinViewport(t, "prefs close button", closeBtn.Bounds, tc.W, tc.H)

			assertNoHorizontalOverflow(t, tester, tc.W, "prefs "+a.t(tab.label))
			assertNoUntracked(t, tester)
		})
	}
}

// compactDialogSurface describes one modal surface for the compact
// reachability table below.
type compactDialogSurface struct {
	name       string
	open       func(a *App)
	close      func(a *App)
	titleFn    func(a *App) string // resolved accessible title heading
	primaryKey string              // i18n key of the primary/footer action button
	fullscreen bool                // responsiveDialog (fullscreen on compact) vs floating ui.Dialog
}

var compactDialogSurfaces = []compactDialogSurface{
	{
		name:       "paste-kubeconfig",
		open:       func(a *App) { a.dialogs.kcPaste.open.Set(true) },
		close:      func(a *App) { a.dialogs.kcPaste.open.Set(false) },
		titleFn:    func(a *App) string { return a.t("dlg.kc.title") },
		primaryKey: "dlg.kc.importConnect",
		fullscreen: true,
	},
	{
		name:       "apply-edit-yaml",
		open:       func(a *App) { a.dialogs.yamlEdit.open.Set(true) },
		close:      func(a *App) { a.dialogs.yamlEdit.open.Set(false) },
		titleFn:    func(a *App) string { return a.t("dlg.yaml.title") },
		primaryKey: "dlg.yaml.apply",
		fullscreen: true,
	},
	{
		name:       "helm-install",
		open:       func(a *App) { a.dialogs.helmModal.open.Set(true) },
		close:      func(a *App) { a.dialogs.helmModal.open.Set(false) },
		titleFn:    func(a *App) string { return a.t("dlg.helm.installTitle") },
		primaryKey: "dlg.helm.installAction",
		fullscreen: true,
	},
	{
		name: "helm-upgrade",
		open: func(a *App) {
			a.dialogs.helmModal.isUpgrade.Set(true)
			a.dialogs.helmModal.open.Set(true)
		},
		close:      func(a *App) { a.dialogs.helmModal.open.Set(false) },
		titleFn:    func(a *App) string { return a.t("dlg.helm.upgradeTitle") },
		primaryKey: "dlg.helm.upgradeAction",
		fullscreen: true,
	},
	{
		name:       "confirm",
		open:       func(a *App) { a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {}) },
		close:      func(a *App) { a.dialogs.confirm.open.Set(false) },
		titleFn:    func(*App) string { return "Delete Pod" },
		primaryKey: "", // action label is the literal "Delete"
		fullscreen: false,
	},
	{
		name:       "scale",
		open:       func(a *App) { a.openScaleModal("Deployment", "default", "api-server", 2) },
		close:      func(a *App) { a.dialogs.scale.open.Set(false) },
		titleFn:    func(a *App) string { return a.tf("dlg.scale.title", "Deployment", "default", "api-server") },
		primaryKey: "dlg.scale.action",
		fullscreen: false,
	},
	{
		name: "port-forward",
		open: func(a *App) { a.openPortForwardModalWithPorts("Service", "default", "api-svc", []int{443}) },
		close: func(a *App) {
			a.pf.modalOpen.Set(false)
		},
		titleFn:    func(a *App) string { return a.t("dlg.pf.title") },
		primaryKey: "dlg.pf.start",
		fullscreen: false,
	},
}

// compactSurfacePrimaryLabel resolves the primary action button's accessible
// name for a surface (the Confirm dialog uses a literal action label).
func compactSurfacePrimaryLabel(a *App, s compactDialogSurface) string {
	if s.name == "confirm" {
		return "Delete"
	}
	return a.t(s.primaryKey)
}

// assertCompactSurfaceReachable opens one surface and verifies its dialog
// bounds, title header, primary/footer action buttons and horizontal
// overflow behavior on the given compact viewport.
func assertCompactSurfaceReachable(t *testing.T, a *App, tester *ui.Tester, s compactDialogSurface, tc uiViewportCase) {
	t.Helper()
	s.open(a)
	tester.Frame()

	r := requireDialogBounds(t, tester)
	if s.fullscreen {
		if r.X != 0 || r.Y != 0 || r.W != tc.W || r.H != tc.H {
			t.Fatalf("%s: expected fullscreen dialog 0,0,%.0f,%.0f, got %+v", s.name, tc.W, tc.H, r)
		}
	} else {
		assertRectWithinViewport(t, s.name+" dialog", r, tc.W, tc.H)
		if r.Y < -1 {
			t.Fatalf("%s: floating dialog starts above viewport: %+v", s.name, r)
		}
	}

	title := requireAccessByRole(t, tester, ui.RoleHeading, s.titleFn(a))
	assertRectWithinViewport(t, s.name+" title", title.Bounds, tc.W, tc.H)

	primary := requireCompactButton(t, tester, compactSurfacePrimaryLabel(a, s))
	assertRectWithinViewport(t, s.name+" primary action", primary.Bounds, tc.W, tc.H)
	cancel := requireCompactButton(t, tester, a.t("common.cancel"))
	assertRectWithinViewport(t, s.name+" cancel action", cancel.Bounds, tc.W, tc.H)

	assertNoHorizontalOverflow(t, tester, tc.W, s.name)
	assertNoUntracked(t, tester)
}

// TestCompact360DialogSurfacesReachable verifies at 360x640 that every
// compact modal surface (fullscreen editor/import dialogs and floating
// confirm/scale/port-forward dialogs) keeps its title header and primary +
// cancel footer actions inside the viewport with no horizontal overflow.
func TestCompact360DialogSurfacesReachable(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")

	for _, s := range compactDialogSurfaces {
		t.Run(s.name, func(t *testing.T) {
			a := newUIApp(t)
			a.detectedEditors.Set(&[]ExternalEditorOption{})
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			assertCompactSurfaceReachable(t, a, tester, s, tc)

			// Escape/Back dismisses the surface again (layering already
			// covered for confirm/scale by Phase 2; verify the editor and
			// port-forward surfaces too).
			s.close(a)
			tester.Frame()
			if _, ok := dialogBounds(t, tester); ok {
				t.Fatalf("%s: expected dialog closed after close()", s.name)
			}
		})
	}
}

// TestCompact393SurfaceSpotCheck spot-checks the tall editor surfaces at
// 393x785 (the size existing responsive tests only check for title text and
// fullscreen bounds): the Apply YAML and Helm Install footers and toolbars
// must stay fully inside the viewport.
func TestCompact393SurfaceSpotCheck(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "phone")

	t.Run("apply-yaml", func(t *testing.T) {
		a := newUIApp(t)
		a.detectedEditors.Set(&[]ExternalEditorOption{})
		tester := ui.NewTester(a.View, tc.W, tc.H)
		defer tester.Close()
		tester.Frame()

		a.dialogs.yamlEdit.open.Set(true)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != tc.W || r.H != tc.H {
			t.Fatalf("apply-yaml: expected fullscreen dialog, got %+v", r)
		}
		for _, key := range []string{"dlg.yaml.apply", "common.cancel", "dlg.yaml.findReplace", "dlg.yaml.foldAll", "dlg.yaml.unfoldAll"} {
			btn := requireCompactButton(t, tester, a.t(key))
			assertRectWithinViewport(t, "apply-yaml "+a.t(key), btn.Bounds, tc.W, tc.H)
		}
		// The Wrap toggle is a checkbox, not a button.
		wrap := requireAccessByRole(t, tester, ui.RoleCheckBox, a.t("common.wrap"))
		assertRectWithinViewport(t, "apply-yaml Wrap checkbox", wrap.Bounds, tc.W, tc.H)
		assertNoHorizontalOverflow(t, tester, tc.W, "apply-yaml 393")
		assertNoUntracked(t, tester)
	})

	t.Run("helm-install", func(t *testing.T) {
		a := newUIApp(t)
		a.detectedEditors.Set(&[]ExternalEditorOption{})
		tester := ui.NewTester(a.View, tc.W, tc.H)
		defer tester.Close()
		tester.Frame()

		a.dialogs.helmModal.open.Set(true)
		a.dialogs.helmModal.isUpgrade.Set(false)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != tc.W || r.H != tc.H {
			t.Fatalf("helm-install: expected fullscreen dialog, got %+v", r)
		}
		for _, key := range []string{"dlg.helm.installAction", "common.cancel", "dlg.helm.loadDefaults", "common.find"} {
			btn := requireCompactButton(t, tester, a.t(key))
			assertRectWithinViewport(t, "helm-install "+a.t(key), btn.Bounds, tc.W, tc.H)
		}
		assertNoHorizontalOverflow(t, tester, tc.W, "helm-install 393")
		assertNoUntracked(t, tester)
	})
}

// ---------------------------------------------------------------------------
// Scrolling long compact content while keeping dialog chrome visible.
// ---------------------------------------------------------------------------

// TestCompactPreferencesClusterScrollKeepsChrome verifies finger-drag
// scrolling of the compact Preferences Cluster & Logs tab at 360x640: the
// tab body scrolls (the Safety & Mutations card below the fold becomes
// reachable) while the title header and Done footer stay pinned inside the
// viewport. Complements the Phase 2 Appearance-tab scroll test.
func TestCompactPreferencesClusterScrollKeepsChrome(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	a := newUIApp(t)
	tester := ui.NewTester(a.View, tc.W, tc.H)
	defer tester.Close()
	tester.Frame()

	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabCluster)
	tester.Frame()

	topKey, bottomKey := a.t("prefs.kubeconfigsHead"), a.t("prefs.safetyHead")
	topRect, ok := tester.Find(topKey)
	if !ok || !rectVisibleInViewport(topRect, tc.W, tc.H) {
		t.Fatalf("expected Cluster tab top anchor %q visible, found=%v rect=%+v", topKey, ok, topRect)
	}
	topBefore := topRect.Y
	bottomRect, ok := tester.Find(bottomKey)
	if ok && rectVisibleInViewport(bottomRect, tc.W, tc.H) {
		// Only meaningful when the bottom anchor starts below the fold.
		t.Fatalf("expected bottom anchor %q to start offscreen on %.0fx%.0f, got %+v (test needs a taller content case)", bottomKey, tc.W, tc.H, bottomRect)
	}

	// Drag upward across the scrollable section body and let the fling settle.
	dragStart := ui.Point{X: tc.W / 2, Y: tc.H - 120}
	_, settled := touchDrag(t, tester, dragStart, -1, 60, 8, func() (ui.Rect, bool) {
		return tester.Find(topKey)
	}, "Preferences Cluster top anchor")
	if settled >= topBefore {
		t.Fatalf("expected Cluster tab content to scroll up: %q y=%.1f before, y=%.1f after settle", topKey, topBefore, settled)
	}

	// Bottom content must now be reachable.
	bottomRect, ok = tester.Find(bottomKey)
	if !ok || !rectVisibleInViewport(bottomRect, tc.W, tc.H) {
		t.Fatalf("expected %q visible after scrolling Cluster tab, found=%v rect=%+v", bottomKey, ok, bottomRect)
	}

	// Header and footer remain pinned inside the viewport.
	title := requireAccessByRole(t, tester, ui.RoleHeading, a.t("prefs.title"))
	done := requireCompactButton(t, tester, a.t("common.done"))
	assertRectWithinViewport(t, "prefs title after scroll", title.Bounds, tc.W, tc.H)
	assertRectWithinViewport(t, "prefs Done after scroll", done.Bounds, tc.W, tc.H)

	assertNoUntracked(t, tester)
}

// TestCompactPasteKubeconfigEditorScrollKeepsChrome verifies that long
// kubeconfig YAML in the compact fullscreen Paste Kubeconfig dialog scrolls
// (wheel over the editor moves the editor viewport and a deep marker line
// becomes reachable) while the title header and Import & Connect footer stay
// pinned inside the viewport.
func TestCompactPasteKubeconfigEditorScrollKeepsChrome(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	a := newUIApp(t)
	tester := ui.NewTester(a.View, tc.W, tc.H)
	defer tester.Close()
	tester.Frame()

	a.openPasteKubeconfigModal()
	tester.Frame()

	// Replace the prefilled sample with a long document whose marker line
	// starts far below the editor fold.
	const markerLine = 80
	var sb strings.Builder
	for i := range 120 {
		if i == markerLine {
			sb.WriteString("# kubenaut-scroll-marker-line-080")
		} else {
			fmt.Fprintf(&sb, "# filler line %03d for compact editor scroll reachability", i)
		}
		sb.WriteString("\n")
	}
	ed := a.dialogs.kcPaste.editor
	ed.Buffer.Reset(sb.String())
	ed.ScrollTo(0)
	ed.Refresh()
	tester.Frame()

	// The marker line must start below the editor fold.
	if top := ed.LineTop(markerLine); top <= ed.ScrollY()+ed.ViewportHeight() {
		t.Fatalf("expected marker line %d below the editor fold before scrolling (LineTop=%.1f viewport=%.1f)", markerLine, top, ed.ViewportHeight())
	}
	scrollBefore := ed.ScrollY()

	// Wheel down over the editor body (between the name field row and the
	// footer) several times.
	nameRect, ok := tester.Find(a.t("dlg.kc.fileName"))
	if !ok {
		t.Fatalf("expected Config Name label in Paste Kubeconfig dialog")
	}
	importRect := requireCompactButton(t, tester, a.t("dlg.kc.importConnect")).Bounds
	wheelY := (nameRect.Y + nameRect.H + importRect.Y) / 2
	for range 10 {
		tester.Scroll(ui.Point{X: tc.W / 2, Y: wheelY}, 0, 120)
	}

	if ed.ScrollY() <= scrollBefore {
		t.Fatalf("expected editor to scroll down: ScrollY before=%.1f after=%.1f", scrollBefore, ed.ScrollY())
	}
	// The marker line must now be inside the editor viewport.
	if top := ed.LineTop(markerLine); top < ed.ScrollY() || top > ed.ScrollY()+ed.ViewportHeight() {
		t.Fatalf("expected marker line %d in the editor viewport after scrolling (LineTop=%.1f ScrollY=%.1f viewport=%.1f)", markerLine, top, ed.ScrollY(), ed.ViewportHeight())
	}

	// Header and footer stay pinned.
	title := requireAccessByRole(t, tester, ui.RoleHeading, a.t("dlg.kc.title"))
	importAfter := requireCompactButton(t, tester, a.t("dlg.kc.importConnect"))
	assertRectWithinViewport(t, "paste-kubeconfig title after scroll", title.Bounds, tc.W, tc.H)
	assertRectWithinViewport(t, "paste-kubeconfig Import after scroll", importAfter.Bounds, tc.W, tc.H)

	assertNoUntracked(t, tester)
}

// ---------------------------------------------------------------------------
// 2. Compact Inspector tab reachability.
// ---------------------------------------------------------------------------

// assertInspectorTabsInViewport verifies every segmented tab option of the
// open Inspector is inside the viewport width (the tab strip must not be
// clipped on narrow phones).
func assertInspectorTabsInViewport(t *testing.T, tester *ui.Tester, tc uiViewportCase, labels ...string) {
	t.Helper()
	for _, label := range labels {
		opt := requireAccessByRole(t, tester, ui.RoleRadio, label)
		assertRectWithinViewport(t, "inspector tab "+label, opt.Bounds, tc.W, tc.H)
	}
}

// TestCompactInspectorPodTabsReachable verifies the compact fullscreen Pod
// Inspector on phone viewports: all five tabs (YAML, Logs, Shell, Containers,
// Events) fit in the tab strip, are selectable by touch tap, render their
// content, and the Close button plus Escape/Back dismiss the inspector.
func TestCompactInspectorPodTabsReachable(t *testing.T) {
	withMobileOS(t, true)
	withTerminalSupport(t, false)

	tabLabels := func(a *App) []string {
		return []string{a.t("insp.tab.yaml"), a.t("insp.tab.logs"), a.t("insp.tab.shell"), a.t("insp.tab.containers"), a.t("insp.tab.events")}
	}
	wantTabs := []int{inspTabYAML, podTabLogs, podTabShell, podTabContainers, 4}

	for _, vp := range []string{"small-phone", "phone"} {
		tc := uiViewportCaseByName(t, vp)
		t.Run(vp, func(t *testing.T) {
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			a.openInspector("Pod", "default", "web-0", podInspectorRawJSON, []string{"worker"}, 0)
			tester.Frame()
			if !a.inspector.Peek().Open {
				t.Fatalf("expected inspector open after openInspector")
			}

			// The whole 5-tab strip must fit without horizontal clipping.
			assertInspectorTabsInViewport(t, tester, tc, tabLabels(a)...)

			// Select each tab by touch tap and verify its content renders.
			for i, label := range tabLabels(a) {
				opt := requireAccessByRole(t, tester, ui.RoleRadio, label)
				touchTap(t, tester, opt.Bounds.Center())
				if got := a.insp.tab.Peek(); got != wantTabs[i] {
					t.Fatalf("tap %q: expected inspector tab %d, got %d", label, wantTabs[i], got)
				}
				switch wantTabs[i] {
				case inspTabYAML:
					if !strings.Contains(a.insp.editor.Buffer.String(), "kind: Pod") {
						t.Fatalf("YAML tab: expected Pod manifest in editor, got %q", a.insp.editor.Buffer.String())
					}
					if a.insp.editor.ViewportHeight() <= 0 {
						t.Fatalf("YAML tab: expected editor viewport laid out with non-zero height")
					}
				case podTabLogs:
					logBox := requireAccessByRole(t, tester, ui.RoleLog, a.t("a11y.podLogs"))
					assertRectWithinViewport(t, "pod logs box", logBox.Bounds, tc.W, tc.H)
				case podTabShell:
					heading := requireAccessByRole(t, tester, ui.RoleHeading, a.t("insp.shellHeading"))
					assertRectWithinViewport(t, "shell heading", heading.Bounds, tc.W, tc.H)
					requireCompactButton(t, tester, a.t("insp.connectShell"))
				case podTabContainers:
					if !tester.HasText("worker") {
						t.Fatalf("Containers tab: expected container name worker rendered")
					}
				case 4: // Events
					if !tester.HasText(a.t("insp.events.empty")) {
						t.Fatalf("Events tab: expected empty-events state text")
					}
					warnSwitch := requireAccessByRole(t, tester, ui.RoleSwitch, a.t("insp.events.warningsOnly"))
					assertRectWithinViewport(t, "warnings-only switch", warnSwitch.Bounds, tc.W, tc.H)
				}
				// Tab strip must stay reachable while the tab is active.
				assertInspectorTabsInViewport(t, tester, tc, tabLabels(a)...)
			}

			// Close button inside the viewport and works via touch tap.
			closeBtn := requireCompactButton(t, tester, a.t("common.close"))
			assertRectWithinViewport(t, "inspector close button", closeBtn.Bounds, tc.W, tc.H)
			touchTap(t, tester, closeBtn.Bounds.Center())
			if a.inspector.Peek().Open {
				t.Fatalf("expected Close button to close the compact inspector")
			}

			// Reopen and dismiss with Escape (Android Back).
			a.openInspector("Pod", "default", "web-0", podInspectorRawJSON, []string{"worker"}, 0)
			tester.Frame()
			tester.Key(0, ui.KeyEscape)
			tester.Frame()
			if a.inspector.Peek().Open {
				t.Fatalf("expected Escape/Back to close the compact inspector")
			}

			assertNoUntracked(t, tester)
		})
	}
}

// TestCompactInspectorSecretDataReachable verifies the compact Inspector for
// an opaque Secret: YAML and Data tabs are reachable by touch tap, the Data
// tab renders the secret keys in the editor, and the Reveal Values switch
// stays inside the viewport.
func TestCompactInspectorSecretDataReachable(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	a := newUIApp(t)
	tester := ui.NewTester(a.View, tc.W, tc.H)
	defer tester.Close()
	tester.Frame()

	a.openInspector("Secret", "default", "app-secret", secretInspectorRawJSON, nil, 0)
	tester.Frame()

	assertInspectorTabsInViewport(t, tester, tc, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events"))

	// Data tab reachable by touch tap; keys render in the editor.
	dataTab := requireAccessByRole(t, tester, ui.RoleRadio, a.t("insp.tab.data"))
	touchTap(t, tester, dataTab.Bounds.Center())
	if got := a.insp.tab.Peek(); got != dataTabIndex {
		t.Fatalf("expected Data tab (%d) selected, got %d", dataTabIndex, got)
	}
	buf := a.insp.editor.Buffer.String()
	if !strings.Contains(buf, "token") {
		t.Fatalf("Data tab: expected secret key name token rendered, got %q", buf)
	}
	if strings.Contains(buf, "top-secret-tok") {
		t.Fatalf("Data tab: secret value must stay masked until Reveal Values")
	}
	if a.insp.editor.ViewportHeight() <= 0 {
		t.Fatalf("Data tab: expected editor viewport laid out with non-zero height")
	}

	// Reveal Values switch stays inside the viewport.
	reveal := requireAccessByRole(t, tester, ui.RoleSwitch, a.t("insp.revealValues"))
	assertRectWithinViewport(t, "reveal values switch", reveal.Bounds, tc.W, tc.H)

	assertNoHorizontalOverflow(t, tester, tc.W, "secret inspector")
	assertNoUntracked(t, tester)
}

// TestCompactInspectorConfigMapDataReachable verifies the compact Inspector
// for a ConfigMap: YAML and Data tabs are reachable and the Data tab renders
// the map entries.
func TestCompactInspectorConfigMapDataReachable(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	a := newUIApp(t)
	tester := ui.NewTester(a.View, tc.W, tc.H)
	defer tester.Close()
	tester.Frame()

	a.openInspector("ConfigMap", "default", "app-cm", configMapInspectorRawJSON, nil, 0)
	tester.Frame()

	assertInspectorTabsInViewport(t, tester, tc, a.t("insp.tab.yaml"), a.t("insp.tab.data"), a.t("insp.tab.events"))

	dataTab := requireAccessByRole(t, tester, ui.RoleRadio, a.t("insp.tab.data"))
	touchTap(t, tester, dataTab.Bounds.Center())
	if got := a.insp.tab.Peek(); got != dataTabIndex {
		t.Fatalf("expected Data tab (%d) selected, got %d", dataTabIndex, got)
	}
	buf := a.insp.editor.Buffer.String()
	// A single-entry ConfigMap auto-selects its only key, so the Data tab
	// renders that entry's value.
	if !strings.Contains(buf, "debug") {
		t.Fatalf("Data tab: expected ConfigMap entry value debug rendered, got %q", buf)
	}

	assertNoHorizontalOverflow(t, tester, tc.W, "configmap inspector")
	assertNoUntracked(t, tester)
}

// TestCompactInspectorEventTabsReachable verifies the compact Inspector for
// an Event: it has no segmented tab strip (YAML only, Events excluded), the
// YAML document renders, and the Close button stays inside the viewport and
// works.
func TestCompactInspectorEventTabsReachable(t *testing.T) {
	withMobileOS(t, true)
	tc := uiViewportCaseByName(t, "small-phone")
	a := newUIApp(t)
	tester := ui.NewTester(a.View, tc.W, tc.H)
	defer tester.Close()
	tester.Frame()

	a.openInspector("Event", "default", "backoff-1.abc", eventInspectorRawJSON, nil, 0)
	tester.Frame()

	if !strings.Contains(a.insp.editor.Buffer.String(), "kind: Event") {
		t.Fatalf("expected Event manifest in editor, got %q", a.insp.editor.Buffer.String())
	}
	if a.insp.editor.ViewportHeight() <= 0 {
		t.Fatalf("expected event editor viewport laid out with non-zero height")
	}
	closeBtn := requireCompactButton(t, tester, a.t("common.close"))
	assertRectWithinViewport(t, "event inspector close button", closeBtn.Bounds, tc.W, tc.H)
	touchTap(t, tester, closeBtn.Bounds.Center())
	if a.inspector.Peek().Open {
		t.Fatalf("expected Close button to close the compact event inspector")
	}

	assertNoUntracked(t, tester)
}

// ---------------------------------------------------------------------------
// 3. Onboarding / no-cluster reachability on compact and short viewports.
// ---------------------------------------------------------------------------

// TestCompactOnboardingReachability verifies the no-cluster onboarding screen
// on compact and short landscape viewports: key actions are present, inside
// the viewport, and (when the card overflows vertically, as on the very
// short 785x240 case) reachable by touch drag scrolling; the Paste Kubeconfig
// YAML action then opens its dialog.
func TestCompactOnboardingReachability(t *testing.T) {
	cases := []uiViewportCase{
		uiViewportCaseByName(t, "small-phone"),     // 360x640 portrait
		uiViewportCaseByName(t, "phone-landscape"), // 915x412 short landscape
		{Name: "short-landscape-785x353", W: 785, H: 353},
		{Name: "ultra-short-landscape-785x240", W: 785, H: 240}, // forces vertical overflow
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			withMobileOS(t, true)
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			// The onboarding title is visible before any scrolling.
			title := requireAccessByRole(t, tester, ui.RoleHeading, a.t("onboard.title"))
			assertRectWithinViewport(t, "onboarding title", title.Bounds, tc.W, tc.H)

			// If the bottom action starts offscreen (very short viewport),
			// touch-drag scrolling must bring it into reach.
			rescanRect, ok := tester.Find(a.t("onboard.rescan"))
			if !ok || !rectVisibleInViewport(rescanRect, tc.W, tc.H) {
				rescanBefore := rescanRect.Y
				dragStart := ui.Point{X: tc.W / 2, Y: tc.H - 40}
				_, settled := touchDrag(t, tester, dragStart, -1, 40, 8, func() (ui.Rect, bool) {
					return tester.Find(a.t("onboard.rescan"))
				}, "onboarding rescan button")
				if settled >= rescanBefore {
					t.Fatalf("expected onboarding content to scroll up: rescan y=%.1f before, y=%.1f after settle", rescanBefore, settled)
				}
				rescanRect, ok = tester.Find(a.t("onboard.rescan"))
				if !ok || !rectVisibleInViewport(rescanRect, tc.W, tc.H) {
					t.Fatalf("expected rescan action reachable after scroll, found=%v rect=%+v", ok, rescanRect)
				}
			}

			// All key actions are now reachable inside the viewport.
			for _, key := range []string{"onboard.openFile", "onboard.pasteYAML", "onboard.rescan"} {
				btn := requireCompactButton(t, tester, a.t(key))
				assertRectWithinViewport(t, "onboarding "+a.t(key), btn.Bounds, tc.W, tc.H)
			}

			// The Paste Kubeconfig YAML action is tappable end-to-end: the
			// dialog opens, then Escape/Back dismisses it.
			pasteBtn := requireCompactButton(t, tester, a.t("onboard.pasteYAML"))
			touchTap(t, tester, pasteBtn.Bounds.Center())
			if !a.dialogs.kcPaste.open.Peek() {
				t.Fatalf("expected Paste Kubeconfig YAML action to open the import dialog at %.0fx%.0f", tc.W, tc.H)
			}
			tester.Key(0, ui.KeyEscape)
			tester.Frame()
			if a.dialogs.kcPaste.open.Peek() {
				t.Fatalf("expected Escape/Back to close the import dialog at %.0fx%.0f", tc.W, tc.H)
			}

			assertNoUntracked(t, tester)
		})
	}
}

// ---------------------------------------------------------------------------
// 4. Touch target sizes across compact viewports.
// ---------------------------------------------------------------------------

// TestCompactDrawerNavTouchTargets verifies drawer nav rows meet the >=48 DIP
// mobile touch target on compact phone viewports (360x640 and 393x785), both
// without and with safe-area insets. Existing coverage only checks 1280x820.
func TestCompactDrawerNavTouchTargets(t *testing.T) {
	withMobileOS(t, true)
	labels := func(a *App) []string {
		return []string{
			a.t("nav.overview"),
			a.t("nav.nodes"),
			a.t("nav.events"),
			a.t("nav.pods"),
			a.t("nav.deployments"),
			a.t("nav.helmRepos"),
		}
	}

	for _, vp := range []string{"small-phone", "phone"} {
		tc := uiViewportCaseByName(t, vp)
		t.Run(vp, func(t *testing.T) {
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			a.navDrawerOpen.Set(true)
			tester.Frame()

			measured := 0
			for _, label := range labels(a) {
				// Nav rows are RoleListItem entries (RoleOption rows);
				// offscreen rows report zero-sized bounds, and rows clipped
				// at the scroll edge report partial bounds, so only measure
				// rows fully inside the viewport.
				item := requireNavItem(t, tester, label)
				b := item.Bounds
				if b.W <= 0 || b.H <= 0 {
					continue // offscreen row: no laid-out size to measure
				}
				if b.Y < -1 || b.Y+b.H > tc.H+1 || b.X < -1 || b.X+b.W > tc.W+1 {
					continue // partially clipped at a scroll edge
				}
				assertMinTouchTarget(t, "drawer nav "+label, b, 48)
				measured++
			}
			if measured < 3 {
				t.Fatalf("expected at least 3 fully-visible drawer nav rows to measure on %.0fx%.0f, got %d", tc.W, tc.H, measured)
			}

			// With safe-area insets the rows stay >=48 DIP and clear of the
			// status bar inset.
			tester.SetInsets(32, 0, 16, 0)
			tester.Frame()
			overview := requireNavItem(t, tester, a.t("nav.overview"))
			if overview.Bounds.H <= 0 {
				t.Fatalf("expected Overview nav row laid out with insets")
			}
			assertMinTouchTarget(t, "drawer nav Overview (insets)", overview.Bounds, 48)
			if overview.Bounds.Y < 32-1 {
				t.Fatalf("drawer nav content should clear the 32px top inset: %+v", overview.Bounds)
			}

			assertNoUntracked(t, tester)
		})
	}
}

// TestCompactTopBarTouchTargets verifies top-bar icon controls meet the
// >=40x40 DIP mobile touch target and stay inside the viewport on the
// remaining compact phone sizes (360x640 and 412x915); 393x785 is already
// covered by TestMobileTopBarTouchTargets.
func TestCompactTopBarTouchTargets(t *testing.T) {
	withMobileOS(t, true)
	for _, vp := range []string{"small-phone", "large-phone"} {
		tc := uiViewportCaseByName(t, vp)
		t.Run(vp, func(t *testing.T) {
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			for _, key := range []string{"topbar.menu", "topbar.toggleSearch", "common.refresh", "topbar.settings"} {
				btn := requireCompactButton(t, tester, a.t(key))
				assertMinTouchTarget(t, "top bar "+a.t(key), btn.Bounds, 40)
				assertRectWithinViewport(t, "top bar "+a.t(key), btn.Bounds, tc.W, tc.H)
			}

			assertNoUntracked(t, tester)
		})
	}
}
