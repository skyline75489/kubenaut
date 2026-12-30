package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// assertTopBarButtonSize fails t when the labeled top bar button's bounds do
// not match the expected square side length in DIPs.
func assertTopBarButtonSize(t *testing.T, tester *ui.Tester, label string, want float32) {
	t.Helper()
	btn := requireAccessByRole(t, tester, ui.RoleButton, label)
	if btn.Bounds.W != want || btn.Bounds.H != want {
		t.Fatalf("expected top bar button %q to be %.0fx%.0f, got %+v", label, want, want, btn.Bounds)
	}
}

// openPrefsTab opens the Preferences dialog on the given tab and re-renders.
func openPrefsTab(t *testing.T, a *App, tester *ui.Tester, tab int) {
	t.Helper()
	a.prefsOpen.Set(true)
	a.prefsTab.Set(tab)
	tester.Frame()
}

// TestViewportDrivesLayoutIndependentOfOSCapability locks down the separation
// between viewport-driven layout (size class, drawer, dialog shape, sidebar
// visibility) and OS-capability-driven behavior (touch target sizing, platform
// feature gating). Compact/medium viewports on desktop OS keep desktop-sized
// controls and desktop capabilities; expanded/medium viewports on mobile OS
// keep mobile touch targets and mobile capability gating.
func TestViewportDrivesLayoutIndependentOfOSCapability(t *testing.T) {
	// Compact viewport + desktop OS: compact layout/chrome, but desktop-sized
	// controls and desktop capabilities remain available.
	t.Run("compact-desktop", func(t *testing.T) {
		withMobileOS(t, false)
		withTerminalSupport(t, true)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutCompact {
			t.Fatalf("layoutSizeClass = %v, want %v", got, layoutCompact)
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); !ok {
			t.Fatalf("expected hamburger menu button in compact layout on desktop OS")
		}

		// Desktop top-bar icon buttons remain 28x28 on a compact viewport
		// (touch target sizing follows OS, not viewport).
		for _, label := range []string{
			a.t("topbar.menu"),
			a.t("topbar.toggleSearch"),
			a.t("common.refresh"),
			a.t("topbar.settings"),
		} {
			assertTopBarButtonSize(t, tester, label, 28)
		}

		// Drawer opens from the hamburger; nav rows use desktop sizing.
		menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected navDrawerOpen=true after clicking menu button")
		}
		nav := requireNavItem(t, tester, a.t("nav.overview"))
		if nav.Bounds.H >= 48 {
			t.Fatalf("expected desktop nav row to stay compact (<48 DIP) on compact viewport, got %+v", nav.Bounds)
		}
		a.navDrawerOpen.Set(false)
		tester.Frame()

		// Viewport drives dialog shape: compact => fullscreen, even on desktop OS.
		a.prefsOpen.Set(true)
		tester.Frame()
		dialog := requireDialogBounds(t, tester)
		if dialog.X != 0 || dialog.Y != 0 || dialog.W != 393 || dialog.H != 785 {
			t.Fatalf("expected fullscreen compact dialog bounds on desktop OS, got %+v", dialog)
		}

		// Desktop capabilities remain available at compact viewport.
		openPrefsTab(t, a, tester, prefsTabGeneral)
		if !tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference visible on desktop OS at compact viewport")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if !tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector visible on desktop OS at compact viewport")
		}
		if !tester.HasText(a.t("prefs.podShellHead")) {
			t.Fatalf("expected Pod Shell terminal card visible on desktop OS with terminal support")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
		assertNoUntracked(t, tester)
	})

	// Medium viewport + desktop OS: medium layout/chrome, desktop controls.
	t.Run("medium-desktop", func(t *testing.T) {
		withMobileOS(t, false)
		withTerminalSupport(t, true)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 768, 1024)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutMedium {
			t.Fatalf("layoutSizeClass = %v, want %v", got, layoutMedium)
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); !ok {
			t.Fatalf("expected hamburger menu button in medium layout")
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.toggleSearch")); ok {
			t.Fatalf("did not expect compact search-toggle button in medium layout")
		}
		for _, label := range []string{
			a.t("topbar.menu"),
			a.t("common.refresh"),
			a.t("topbar.settings"),
		} {
			assertTopBarButtonSize(t, tester, label, 28)
		}

		// Dialog is centered/non-fullscreen on medium viewport.
		a.prefsOpen.Set(true)
		tester.Frame()
		dialog := requireDialogBounds(t, tester)
		if dialog.W >= 768 || dialog.H >= 1024 {
			t.Fatalf("expected centered non-fullscreen dialog on medium viewport, got %+v", dialog)
		}
		if dialog.X <= 0 || dialog.Y < 0 {
			t.Fatalf("expected centered dialog origin inside viewport, got %+v", dialog)
		}
		assertRectWithinViewport(t, "medium desktop dialog", dialog, 768, 1024)
		a.prefsOpen.Set(false)
		tester.Frame()
		assertNoUntracked(t, tester)
	})

	// Expanded viewport + mobile OS: expanded layout/chrome, but mobile touch
	// targets and mobile capability gating still apply.
	t.Run("expanded-mobile", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, false)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 1280, 820)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("layoutSizeClass = %v, want %v", got, layoutExpanded)
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); ok {
			t.Fatalf("did not expect hamburger menu button in expanded layout")
		}
		// Permanent sidebar is visible on expanded layout; rows follow mobile sizing.
		nav := requireNavItem(t, tester, a.t("nav.overview"))
		assertMinTouchTarget(t, "mobile nav row (expanded sidebar)", nav.Bounds, 48)

		// Mobile OS drives top-bar touch target sizing, not viewport.
		for _, label := range []string{a.t("common.refresh"), a.t("topbar.settings")} {
			btn := requireAccessByRole(t, tester, ui.RoleButton, label)
			assertMinTouchTarget(t, "mobile top bar button "+label, btn.Bounds, 40)
		}

		// Dialog is centered/non-fullscreen on expanded viewport even on mobile OS.
		a.prefsOpen.Set(true)
		tester.Frame()
		dialog := requireDialogBounds(t, tester)
		if dialog.W >= 1280 || dialog.H >= 820 {
			t.Fatalf("expected centered non-fullscreen dialog on expanded mobile viewport, got %+v", dialog)
		}
		if dialog.X <= 0 || dialog.Y < 0 {
			t.Fatalf("expected centered dialog origin inside viewport, got %+v", dialog)
		}
		assertRectWithinViewport(t, "expanded mobile dialog", dialog, 1280, 820)

		// Mobile capability gating applies regardless of expanded viewport.
		openPrefsTab(t, a, tester, prefsTabGeneral)
		if tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference hidden on mobile OS at expanded viewport")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector hidden on mobile OS at expanded viewport")
		}
		if tester.HasText(a.t("prefs.podShellHead")) {
			t.Fatalf("expected Pod Shell terminal card hidden when terminal unsupported on mobile OS")
		}
		if !tester.HasText(a.t("prefs.editorFontLabel")) {
			t.Fatalf("expected built-in editor font size setting to remain visible")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
		assertNoUntracked(t, tester)
	})

	// Medium viewport + mobile OS: medium layout/dialog, mobile touch targets/gating.
	t.Run("medium-mobile", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, false)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 768, 1024)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutMedium {
			t.Fatalf("layoutSizeClass = %v, want %v", got, layoutMedium)
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); !ok {
			t.Fatalf("expected hamburger menu button in medium layout")
		}
		for _, label := range []string{
			a.t("topbar.menu"),
			a.t("common.refresh"),
			a.t("topbar.settings"),
		} {
			btn := requireAccessByRole(t, tester, ui.RoleButton, label)
			assertMinTouchTarget(t, "mobile top bar button "+label, btn.Bounds, 40)
		}

		// Open drawer to inspect mobile-sized nav rows.
		menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		nav := requireNavItem(t, tester, a.t("nav.overview"))
		assertMinTouchTarget(t, "mobile nav row (medium drawer)", nav.Bounds, 48)
		a.navDrawerOpen.Set(false)
		tester.Frame()

		// Dialog centered/non-fullscreen on medium viewport.
		a.dialogs.kcPaste.open.Set(true)
		tester.Frame()
		dialog := requireDialogBounds(t, tester)
		if dialog.W >= 768 || dialog.H >= 1024 {
			t.Fatalf("expected centered non-fullscreen dialog on medium mobile viewport, got %+v", dialog)
		}
		assertRectWithinViewport(t, "medium mobile dialog", dialog, 768, 1024)
		a.dialogs.kcPaste.open.Set(false)
		tester.Frame()

		openPrefsTab(t, a, tester, prefsTabGeneral)
		if tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference hidden on mobile OS at medium viewport")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector hidden on mobile OS at medium viewport")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
		assertNoUntracked(t, tester)
	})
}

// TestCapabilityGatingIndependentOfViewport verifies the OS-capability matrix
// (system tray, external editors) is independent of viewport width.
func TestCapabilityGatingIndependentOfViewport(t *testing.T) {
	// Mobile OS hides tray/external-editor capabilities at every viewport size.
	mobileViewports := []uiViewportCase{
		uiViewportCaseByName(t, "phone"),
		uiViewportCaseByName(t, "tablet-portrait"),
		uiViewportCaseByName(t, "desktop"),
	}
	for _, tc := range mobileViewports {
		t.Run("mobile-os/"+tc.Name, func(t *testing.T) {
			withMobileOS(t, true)
			withTerminalSupport(t, false)
			a := newUIApp(t)
			tester := ui.NewTester(a.View, tc.W, tc.H)
			defer tester.Close()
			tester.Frame()

			if got := ui.Untrack(a.layoutSizeClass); got != tc.Want {
				t.Fatalf("layoutSizeClass = %v, want %v", got, tc.Want)
			}
			openPrefsTab(t, a, tester, prefsTabGeneral)
			if tester.HasText(a.t("prefs.minimizeToTray")) {
				t.Fatalf("expected system tray preference hidden on mobile OS at %s (%.0fx%.0f)", tc.Name, tc.W, tc.H)
			}
			openPrefsTab(t, a, tester, prefsTabEditor)
			if tester.HasText(a.t("prefs.yamlEditorLabel")) {
				t.Fatalf("expected external YAML editor selector hidden on mobile OS at %s (%.0fx%.0f)", tc.Name, tc.W, tc.H)
			}
			// Negative control: general tab still renders other content.
			openPrefsTab(t, a, tester, prefsTabGeneral)
			if !tester.HasText(a.t("prefs.startupSessionHead")) {
				t.Fatalf("expected general tab content to render on mobile OS at %s", tc.Name)
			}
			a.prefsOpen.Set(false)
			tester.Frame()
		})
	}

	// Desktop OS keeps tray/external-editor capabilities even at a compact viewport.
	t.Run("desktop-os/compact-viewport", func(t *testing.T) {
		withMobileOS(t, false)
		withTerminalSupport(t, true)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		openPrefsTab(t, a, tester, prefsTabGeneral)
		if !tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference visible on desktop OS at compact viewport")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if !tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector visible on desktop OS at compact viewport")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
	})
}

func TestTerminalSupportedPlatforms(t *testing.T) {
	for _, tc := range []struct {
		goos, goarch string
		want         bool
	}{
		{"android", "arm64", true},
		{"android", "amd64", true},
		{"android", "arm", false},
		{"android", "386", false},
		{"ios", "arm64", true},
		{"ios", "amd64", false},
		{"linux", "arm64", true},
		{"linux", "amd64", true},
		{"linux", "arm", false},
		{"windows", "arm64", true},
		{"windows", "amd64", true},
		{"windows", "386", false},
		{"darwin", "arm64", true},
		{"darwin", "amd64", true},
		{"js", "wasm", false},
	} {
		if got := terminalSupportedFor(tc.goos, tc.goarch); got != tc.want {
			t.Errorf("terminalSupportedFor(%q, %q) = %t, want %t", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

// TestTerminalCapabilityIndependentOfMobileAndViewport verifies the terminal
// capability toggle is orthogonal to mobile OS and viewport size.
func TestTerminalCapabilityIndependentOfMobileAndViewport(t *testing.T) {
	// Fast unit-level assertions: capability helpers compose independently.
	t.Run("helpers", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, true)
		if supportsSystemTray() {
			t.Fatalf("expected system tray unsupported on mobile OS")
		}
		if supportsExternalEditors() {
			t.Fatalf("expected external editors unsupported on mobile OS")
		}
		if !supportsInteractiveTerminal() {
			t.Fatalf("expected interactive terminal support to follow terminal capability, not mobile OS")
		}

		withTerminalSupport(t, false)
		if supportsInteractiveTerminal() {
			t.Fatalf("expected interactive terminal unsupported when terminal capability is false")
		}

		withMobileOS(t, false)
		withTerminalSupport(t, true)
		if !supportsSystemTray() || !supportsExternalEditors() || !supportsInteractiveTerminal() {
			t.Fatalf("expected desktop OS + terminal support to enable all capabilities")
		}
	})

	// Mobile OS + terminal supported: pod shell card follows terminal support,
	// while tray/external editor remain hidden because of mobile OS.
	t.Run("mobile-os-terminal-supported", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, true)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 768, 1024)
		defer tester.Close()
		tester.Frame()

		openPrefsTab(t, a, tester, prefsTabGeneral)
		if tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference hidden on mobile OS even when terminal supported")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector hidden on mobile OS even when terminal supported")
		}
		if !tester.HasText(a.t("prefs.podShellHead")) {
			t.Fatalf("expected Pod Shell terminal card visible when terminal capability is supported")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
	})

	// Mobile OS + terminal unsupported: pod shell card hidden; built-in editor font remains.
	t.Run("mobile-os-terminal-unsupported", func(t *testing.T) {
		withMobileOS(t, true)
		withTerminalSupport(t, false)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		openPrefsTab(t, a, tester, prefsTabEditor)
		if tester.HasText(a.t("prefs.podShellHead")) {
			t.Fatalf("expected Pod Shell terminal card hidden when terminal unsupported")
		}
		if !tester.HasText(a.t("prefs.editorFontLabel")) {
			t.Fatalf("expected built-in editor font size setting to remain visible")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
	})

	// Desktop OS + terminal unsupported: pod shell hidden, but tray/external editor still shown.
	t.Run("desktop-os-terminal-unsupported", func(t *testing.T) {
		withMobileOS(t, false)
		withTerminalSupport(t, false)
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 1280, 820)
		defer tester.Close()
		tester.Frame()

		openPrefsTab(t, a, tester, prefsTabGeneral)
		if !tester.HasText(a.t("prefs.minimizeToTray")) {
			t.Fatalf("expected system tray preference visible on desktop OS")
		}
		openPrefsTab(t, a, tester, prefsTabEditor)
		if tester.HasText(a.t("prefs.podShellHead")) {
			t.Fatalf("expected Pod Shell terminal card hidden when terminal unsupported on desktop OS")
		}
		if !tester.HasText(a.t("prefs.yamlEditorLabel")) {
			t.Fatalf("expected external YAML editor selector visible on desktop OS even when terminal unsupported")
		}
		if !tester.HasText(a.t("prefs.editorFontLabel")) {
			t.Fatalf("expected built-in editor font size setting to remain visible")
		}
		a.prefsOpen.Set(false)
		tester.Frame()
	})
}

// TestDialogFullscreenDrivenByViewportNotOS verifies responsiveDialog picks
// fullscreen vs centered purely from viewport size class, not OS capability.
func TestDialogFullscreenDrivenByViewportNotOS(t *testing.T) {
	type dialogCase struct {
		name  string
		open  func(*App)
		title func(*App) string
	}
	cases := []dialogCase{
		{
			name:  "preferences",
			open:  func(a *App) { a.prefsOpen.Set(true) },
			title: func(a *App) string { return a.t("prefs.title") },
		},
		{
			name:  "paste-kubeconfig",
			open:  func(a *App) { a.dialogs.kcPaste.open.Set(true) },
			title: func(a *App) string { return a.t("dlg.kc.title") },
		},
	}

	viewports := []struct {
		name       string
		w, h       float32
		mobile     bool
		wantFull   bool
		wantLayout layoutClass
	}{
		{name: "compact-desktop", w: 393, h: 785, mobile: false, wantFull: true, wantLayout: layoutCompact},
		{name: "expanded-mobile", w: 1280, h: 820, mobile: true, wantFull: false, wantLayout: layoutExpanded},
		{name: "medium-mobile", w: 768, h: 1024, mobile: true, wantFull: false, wantLayout: layoutMedium},
	}

	for _, vp := range viewports {
		t.Run(vp.name, func(t *testing.T) {
			withMobileOS(t, vp.mobile)
			a := newUIApp(t)
			tester := ui.NewTester(a.View, vp.w, vp.h)
			defer tester.Close()
			tester.Frame()

			if got := ui.Untrack(a.layoutSizeClass); got != vp.wantLayout {
				t.Fatalf("layoutSizeClass = %v, want %v", got, vp.wantLayout)
			}
			for _, dc := range cases {
				dc.open(a)
				tester.Frame()

				if !tester.HasText(dc.title(a)) {
					t.Fatalf("%s: expected dialog title %q at %.0fx%.0f", dc.name, dc.title(a), vp.w, vp.h)
				}
				bounds := requireDialogBounds(t, tester)
				if vp.wantFull {
					if bounds.X != 0 || bounds.Y != 0 || bounds.W != vp.w || bounds.H != vp.h {
						t.Fatalf("%s: expected fullscreen bounds 0,0,%.0f,%.0f, got %+v", dc.name, vp.w, vp.h, bounds)
					}
				} else {
					if bounds.W >= vp.w || bounds.H >= vp.h {
						t.Fatalf("%s: expected centered non-fullscreen dialog, got %+v", dc.name, bounds)
					}
					if bounds.X <= 0 || bounds.Y < 0 {
						t.Fatalf("%s: expected centered dialog origin inside viewport, got %+v", dc.name, bounds)
					}
					assertRectWithinViewport(t, dc.name+" centered dialog", bounds, vp.w, vp.h)
				}

				a.prefsOpen.Set(false)
				a.dialogs.kcPaste.open.Set(false)
				tester.Frame()
			}
			assertNoUntracked(t, tester)
		})
	}
}

// TestTouchTargetSizingDrivenByOSCapabilityNotViewport verifies top-bar and
// nav-row touch target sizing follows the OS capability, not the viewport.
func TestTouchTargetSizingDrivenByOSCapabilityNotViewport(t *testing.T) {
	viewports := []struct {
		name string
		w, h float32
	}{
		{name: "compact", w: 393, h: 785},
		{name: "medium", w: 768, h: 1024},
		{name: "expanded", w: 1280, h: 820},
	}

	topBarLabels := func(a *App, class layoutClass) []string {
		var labels []string
		if class != layoutExpanded {
			labels = append(labels, a.t("topbar.menu"))
		}
		if class == layoutCompact {
			labels = append(labels, a.t("topbar.toggleSearch"))
		}
		return append(labels, a.t("common.refresh"), a.t("topbar.settings"))
	}

	for _, vp := range viewports {
		t.Run("mobile/"+vp.name, func(t *testing.T) {
			withMobileOS(t, true)
			a := newUIApp(t)
			tester := ui.NewTester(a.View, vp.w, vp.h)
			defer tester.Close()
			tester.Frame()

			class := ui.Untrack(a.layoutSizeClass)
			for _, label := range topBarLabels(a, class) {
				btn := requireAccessByRole(t, tester, ui.RoleButton, label)
				assertMinTouchTarget(t, "mobile top bar button "+label+" ("+vp.name+")", btn.Bounds, 40)
			}

			// Nav rows follow mobile OS sizing; open drawer on non-expanded layouts.
			if class != layoutExpanded {
				menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
				tester.ClickAt(menuBtn.Bounds.Center())
				tester.Frame()
			}
			nav := requireNavItem(t, tester, a.t("nav.overview"))
			assertMinTouchTarget(t, "mobile nav row ("+vp.name+")", nav.Bounds, 48)
			a.navDrawerOpen.Set(false)
			tester.Frame()
			assertNoUntracked(t, tester)
		})

		t.Run("desktop/"+vp.name, func(t *testing.T) {
			withMobileOS(t, false)
			a := newUIApp(t)
			tester := ui.NewTester(a.View, vp.w, vp.h)
			defer tester.Close()
			tester.Frame()

			class := ui.Untrack(a.layoutSizeClass)
			for _, label := range topBarLabels(a, class) {
				assertTopBarButtonSize(t, tester, label, 28)
			}

			// Desktop nav rows stay compact (<48 DIP) at every viewport.
			if class != layoutExpanded {
				menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
				tester.ClickAt(menuBtn.Bounds.Center())
				tester.Frame()
			}
			nav := requireNavItem(t, tester, a.t("nav.overview"))
			if nav.Bounds.H >= 48 {
				t.Fatalf("expected desktop nav row to stay compact (<48 DIP) at %s, got %+v", vp.name, nav.Bounds)
			}
			a.navDrawerOpen.Set(false)
			tester.Frame()
			assertNoUntracked(t, tester)
		})
	}
}
