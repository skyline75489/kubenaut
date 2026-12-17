package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestClassifyViewportWidth(t *testing.T) {
	tests := []struct {
		width float32
		want  layoutClass
	}{
		{0, layoutExpanded},
		{-10, layoutExpanded},
		{360, layoutCompact},
		{412, layoutCompact},
		{599, layoutCompact},
		{600, layoutMedium},
		{768, layoutMedium},
		{899, layoutMedium},
		{900, layoutExpanded},
		{1280, layoutExpanded},
	}
	for _, tt := range tests {
		if got := classifyViewportWidth(tt.width); got != tt.want {
			t.Errorf("classifyViewportWidth(%.0f) = %v, want %v", tt.width, got, tt.want)
		}
	}
}

func TestClampModalWidth(t *testing.T) {
	tests := []struct {
		desired  float32
		viewport float32
		want     float32
	}{
		{760, 0, 760},
		{760, 1280, 760},
		{440, 1280, 440},
		{760, 768, 744},
		{440, 768, 440},
		{760, 412, 388},
		{440, 412, 388},
		{390, 412, 388},
		{440, 200, 260},
	}
	for _, tt := range tests {
		if got := clampModalWidth(tt.desired, tt.viewport); got != tt.want {
			t.Errorf("clampModalWidth(%.0f, %.0f) = %.0f, want %.0f", tt.desired, tt.viewport, got, tt.want)
		}
	}
}

func TestResponsivePrefsAndDialogsAcrossViewports(t *testing.T) {
	cases := []struct {
		name string
		w, h float32
		want layoutClass
	}{
		{"expanded-desktop", 1280, 820, layoutExpanded},
		{"medium-tablet-portrait", 768, 1024, layoutMedium},
		{"compact-phone", 412, 915, layoutCompact},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(nil, nil)
			a.autoRefresh.Set(false)
			a.language.Set("en")
			tester := ui.NewTester(a.View, tc.w, tc.h)
			tester.Frame()

			if got := ui.Untrack(a.layoutSizeClass); got != tc.want {
				t.Fatalf("layoutSizeClass at %.0fx%.0f = %v, want %v", tc.w, tc.h, got, tc.want)
			}

			a.prefsOpen.Set(true)
			a.prefsTab.Set(prefsTabGeneral)
			tester.Frame()
			if !tester.HasText(a.t("prefs.title")) {
				t.Fatalf("expected Preferences title at %.0fx%.0f", tc.w, tc.h)
			}
			if !tester.HasText(a.t("prefs.languageLabel")) {
				t.Fatalf("expected Language label in General tab at %.0fx%.0f", tc.w, tc.h)
			}
			if tc.want == layoutCompact {
				subRect, ok := tester.Find(a.t("prefs.languageSub"))
				if !ok {
					t.Fatalf("expected Language description in compact Preferences")
				}
				if subRect.W < 150 || subRect.H > 48 {
					t.Fatalf("compact Language description squeezed: %+v", subRect)
				}
			}
			doneBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
			if !ok {
				t.Fatalf("expected Done button in Preferences at %.0fx%.0f", tc.w, tc.h)
			}
			if doneBtn.Bounds.X+doneBtn.Bounds.W > tc.w+1 || doneBtn.Bounds.Y+doneBtn.Bounds.H > tc.h+1 {
				t.Fatalf("Done button overflows viewport %.0fx%.0f: %+v", tc.w, tc.h, doneBtn.Bounds)
			}

			a.prefsTab.Set(prefsTabAppearance)
			tester.Frame()
			if !tester.HasText(a.t("prefs.scaleHead")) {
				t.Fatalf("expected Appearance tab content at %.0fx%.0f", tc.w, tc.h)
			}

			a.prefsTab.Set(prefsTabCluster)
			tester.Frame()
			if !tester.HasText(a.t("prefs.safetyHead")) {
				t.Fatalf("expected Cluster/Safety tab content at %.0fx%.0f", tc.w, tc.h)
			}
			if tc.want == layoutCompact {
				kcSubRect, ok := tester.Find(a.t("prefs.kubeconfigsSub"))
				if !ok {
					t.Fatalf("expected kubeconfig sources description in compact Preferences")
				}
				if kcSubRect.W < 150 || kcSubRect.H > 70 {
					t.Fatalf("compact kubeconfig sources description squeezed: %+v", kcSubRect)
				}
			}
			a.prefsOpen.Set(false)
			tester.Frame()

			a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {})
			tester.Frame()
			if !tester.HasText("Delete Pod") || !tester.HasText("Delete") {
				t.Fatalf("expected Confirm dialog at %.0fx%.0f", tc.w, tc.h)
			}
			a.dialogs.confirm.open.Set(false)
			tester.Frame()

			if u := tester.Untracked(); len(u) > 0 {
				t.Fatalf("unexpected untracked reads at %.0fx%.0f: %v", tc.w, tc.h, u)
			}
		})
	}
}

func TestMobileNavTouchTargets(t *testing.T) {
	label := "Overview"
	navHeight := func(mobile bool) float32 {
		orig := isMobileOS
		isMobileOS = func() bool { return mobile }
		t.Cleanup(func() { isMobileOS = orig })

		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()
		var best float32
		for _, info := range tester.AccessAll() {
			if info.Name == label && info.Bounds.H > best {
				best = info.Bounds.H
			}
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
		return best
	}

	desktopH := navHeight(false)
	mobileH := navHeight(true)
	if desktopH <= 0 {
		t.Fatalf("failed to locate nav item bounds on desktop")
	}
	if desktopH >= 48 {
		t.Fatalf("expected desktop nav item to stay compact (<48 DIP), got %.1f", desktopH)
	}
	if mobileH < 48 {
		t.Fatalf("expected mobile nav item touch target >=48 DIP, got %.1f", mobileH)
	}
	if mobileH <= desktopH {
		t.Fatalf("expected mobile nav item taller than desktop: desktop=%.1f mobile=%.1f", desktopH, mobileH)
	}
}

func TestToastCenteredAndAboveBottomSafeArea(t *testing.T) {
	cases := []struct {
		name        string
		w, h        float32
		bottomInset float32
		wantBottomY float32
	}{
		{"desktop", 1280, 820, 0, 820 - 16},
		{"android-phone", 412, 915, 24, 915 - 16 - 24},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(nil, nil)
			a.autoRefresh.Set(false)
			a.language.Set("en")
			tester := ui.NewTester(a.View, tc.w, tc.h)
			tester.Frame()
			if tc.bottomInset > 0 {
				tester.SetInsets(24, 0, tc.bottomInset, 0)
			}
			a.uiCtx.Toast("Saved")
			tester.Frame()

			info, ok := tester.AccessByRole(ui.RoleStatus, "Saved")
			if !ok {
				t.Fatalf("expected toast status element")
			}
			centerX := info.Bounds.X + info.Bounds.W/2
			if diff := centerX - tc.w/2; diff < -2 || diff > 2 {
				t.Fatalf("expected centered toast at x=%.1f, got bounds %+v", tc.w/2, info.Bounds)
			}
			bottomEdge := info.Bounds.Y + info.Bounds.H
			if bottomEdge > tc.wantBottomY+2 {
				t.Fatalf("expected toast bottom <= %.1f, got %.1f", tc.wantBottomY, bottomEdge)
			}
			if u := tester.Untracked(); len(u) > 0 {
				t.Fatalf("unexpected untracked reads: %v", u)
			}
		})
	}
}

func TestModalStaysAboveKeyboardInsets(t *testing.T) {
	t.Run("floating-modal-stays-within-safe-area", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 412, 915)
		tester.Frame()

		a.dialogs.scale.open.Set(true)
		tester.Frame()
		tester.SetInsets(24, 0, 300, 0)

		found := false
		for _, info := range tester.AccessAll() {
			if info.Role != ui.RoleDialog {
				continue
			}
			found = true
			if info.Bounds.Y < 23 {
				t.Fatalf("floating dialog starts under top safe area inset: %+v", info.Bounds)
			}
			if info.Bounds.Y+info.Bounds.H > 916-300 {
				t.Fatalf("floating dialog extends behind on-screen keyboard: %+v", info.Bounds)
			}
		}
		if !found {
			t.Fatalf("expected an open Scale dialog")
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("fullscreen-compact-prefs-keeps-header-and-footer-clear-of-insets", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 412, 915)
		tester.Frame()

		a.prefsOpen.Set(true)
		tester.Frame()
		tester.SetInsets(24, 0, 300, 0)

		var doneFound, titleFound bool
		for _, info := range tester.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == a.t("common.done") {
				doneFound = true
				if info.Bounds.Y+info.Bounds.H > 916-300 {
					t.Fatalf("fullscreen Preferences footer extends behind on-screen keyboard: %+v", info.Bounds)
				}
			}
			if info.Role == ui.RoleHeading && info.Name == a.t("prefs.title") {
				titleFound = true
				if info.Bounds.Y < 23 {
					t.Fatalf("fullscreen Preferences title starts under top safe area: %+v", info.Bounds)
				}
			}
		}
		if !doneFound {
			t.Fatalf("expected Done button in fullscreen Preferences")
		}
		if !titleFound {
			t.Fatalf("expected Preferences title heading")
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}

func TestNoClusterViewShortViewportScrollable(t *testing.T) {
	a := New(nil, nil)
	a.autoRefresh.Set(false)
	a.language.Set("en")
	tester := ui.NewTester(a.View, 785, 353)
	tester.Frame()

	if !tester.HasText(a.t("onboard.title")) {
		t.Fatalf("expected onboarding title in short landscape viewport")
	}
	if !tester.HasText(a.t("onboard.pasteYAML")) {
		t.Fatalf("expected Paste YAML action in short landscape viewport")
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked reads: %v", u)
	}
}

func TestResponsiveNavigationDrawerAndTopBar(t *testing.T) {
	t.Run("expanded-desktop", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()

		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); ok {
			t.Fatalf("expected no hamburger menu button at 1280x820 expanded layout")
		}
		if !tester.HasText(a.t("nav.overview")) || !tester.HasText(a.t("nav.pods")) {
			t.Fatalf("expected permanent sidebar nav items visible at 1280x820")
		}
		settingsBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.settings"))
		if !ok || settingsBtn.Bounds.X+settingsBtn.Bounds.W > 1281 {
			t.Fatalf("expected Settings button within 1280px bounds, got ok=%v bounds=%+v", ok, settingsBtn.Bounds)
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("medium-tablet-portrait", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 768, 1024)
		tester.Frame()

		menuBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu"))
		if !ok {
			t.Fatalf("expected hamburger menu button at 768x1024 medium layout")
		}
		settingsBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.settings"))
		if !ok || settingsBtn.Bounds.X+settingsBtn.Bounds.W > 769 {
			t.Fatalf("expected Settings button within 768px bounds, got ok=%v bounds=%+v", ok, settingsBtn.Bounds)
		}

		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected navDrawerOpen=true after clicking menu button")
		}
		if !tester.HasText(a.t("nav.pods")) {
			t.Fatalf("expected Pods nav item inside open drawer")
		}
		tester.Click(a.t("nav.pods"))
		tester.Frame()
		if a.section.Peek() != sectionPods {
			t.Fatalf("expected sectionPods after clicking Pods in drawer, got %d", a.section.Peek())
		}
		if a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to close after selecting a section")
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("compact-phone-safe-area-drawer", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 412, 915)
		tester.Frame()
		tester.SetInsets(32, 0, 16, 0)
		a.navDrawerOpen.Set(true)
		tester.Frame()

		rect, ok := tester.Find(a.t("nav.overview"))
		if !ok {
			t.Fatalf("expected Overview item in open drawer with safe-area insets")
		}
		if rect.Y < 32 {
			t.Fatalf("expected drawer nav content below 32px top safe-area inset, got y=%.1f", rect.Y)
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("compact-phone", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 412, 915)
		tester.Frame()

		for _, label := range []string{
			a.t("topbar.menu"),
			a.t("topbar.toggleSearch"),
			a.t("common.refresh"),
			a.t("topbar.settings"),
		} {
			btn, ok := tester.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("expected top bar button %q at 412x915", label)
			}
			if btn.Bounds.X+btn.Bounds.W > 413 {
				t.Fatalf("top bar button %q overflows 412px width: %+v", label, btn.Bounds)
			}
		}

		searchToggle, _ := tester.AccessByRole(ui.RoleButton, a.t("topbar.toggleSearch"))
		tester.ClickAt(searchToggle.Bounds.Center())
		tester.Frame()
		if !a.compactSearchOpen.Peek() {
			t.Fatalf("expected compactSearchOpen=true after clicking search toggle")
		}

		menuBtn, _ := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu"))
		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		if !tester.HasText(a.t("nav.nodes")) {
			t.Fatalf("expected Nodes nav item inside open drawer at 412x915")
		}
		tester.Click(a.t("nav.nodes"))
		tester.Frame()
		if a.section.Peek() != sectionNodes || a.navDrawerOpen.Peek() {
			t.Fatalf("expected sectionNodes and drawer closed, got section=%d open=%v", a.section.Peek(), a.navDrawerOpen.Peek())
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}

func TestResponsiveInspectorCompactAndExpanded(t *testing.T) {
	rawPod := `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"web-0","namespace":"default"}}`

	t.Run("expanded-keeps-splitter", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()

		a.openInspector("Pod", "default", "web-0", rawPod, []string{"app"}, 0)
		tester.Frame()

		if _, ok := tester.AccessByRole(ui.RoleSplitter, a.t("a11y.inspectorDivider")); !ok {
			t.Fatalf("expected inspector drag splitter at 1280x820 expanded layout")
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("compact-fullscreen-and-escape-closes", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 412, 915)
		tester.Frame()

		a.openInspector("Pod", "default", "web-0", rawPod, []string{"app"}, 0)
		tester.Frame()

		if _, ok := tester.AccessByRole(ui.RoleSplitter, a.t("a11y.inspectorDivider")); ok {
			t.Fatalf("expected no drag splitter in 412x915 compact full-screen inspector")
		}
		if !tester.HasText("web-0") {
			t.Fatalf("expected inspected resource name web-0 in compact inspector")
		}
		closeBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("common.close"))
		if !ok {
			t.Fatalf("expected Close button in compact inspector")
		}
		if closeBtn.Bounds.X+closeBtn.Bounds.W > 413 {
			t.Fatalf("Close button overflows 412px compact inspector: %+v", closeBtn.Bounds)
		}

		// Escape (mapped to Android Back) closes the full-screen inspector.
		tester.Key(0, ui.KeyEscape)
		tester.Frame()
		if a.inspector.Peek().Open {
			t.Fatalf("expected Escape/Back to close compact inspector")
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}

func TestResponsiveFullscreenDialogsCompactAndExpanded(t *testing.T) {
	type dialogCase struct {
		name  string
		open  func(*App)
		close func(*App)
		title func(*App) string
	}
	cases := []dialogCase{
		{
			name:  "preferences",
			open:  func(a *App) { a.prefsOpen.Set(true) },
			close: func(a *App) { a.prefsOpen.Set(false) },
			title: func(a *App) string { return a.t("prefs.title") },
		},
		{
			name:  "paste-kubeconfig",
			open:  func(a *App) { a.dialogs.kcPaste.open.Set(true) },
			close: func(a *App) { a.dialogs.kcPaste.open.Set(false) },
			title: func(a *App) string { return a.t("dlg.kc.title") },
		},
		{
			name:  "apply-edit-yaml",
			open:  func(a *App) { a.dialogs.yamlEdit.open.Set(true) },
			close: func(a *App) { a.dialogs.yamlEdit.open.Set(false) },
			title: func(a *App) string { return a.t("dlg.yaml.title") },
		},
		{
			name:  "helm-install-upgrade",
			open:  func(a *App) { a.dialogs.helmModal.open.Set(true) },
			close: func(a *App) { a.dialogs.helmModal.open.Set(false) },
			title: func(a *App) string { return a.t("dlg.helm.installTitle") },
		},
	}

	t.Run("compact-fullscreen", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 393, 785)
		tester.Frame()

		for _, dc := range cases {
			dc.open(a)
			tester.Frame()

			if !tester.HasText(dc.title(a)) {
				t.Fatalf("%s: expected dialog title %q at 393x785", dc.name, dc.title(a))
			}
			found := false
			for _, info := range tester.AccessAll() {
				if info.Role != ui.RoleDialog {
					continue
				}
				found = true
				if info.Bounds.X != 0 || info.Bounds.Y != 0 || info.Bounds.W != 393 || info.Bounds.H != 785 {
					t.Fatalf("%s: expected fullscreen dialog bounds 0,0,393,785 at 393x785, got %+v", dc.name, info.Bounds)
				}
			}
			if !found {
				t.Fatalf("%s: expected dialog role element at 393x785", dc.name)
			}

			dc.close(a)
			tester.Frame()
		}

		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("expanded-centered", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()

		for _, dc := range cases {
			dc.open(a)
			tester.Frame()

			if !tester.HasText(dc.title(a)) {
				t.Fatalf("%s: expected dialog title %q at 1280x820", dc.name, dc.title(a))
			}
			found := false
			for _, info := range tester.AccessAll() {
				if info.Role != ui.RoleDialog {
					continue
				}
				found = true
				if info.Bounds.W >= 1280 || info.Bounds.H >= 820 {
					t.Fatalf("%s: expected centered non-fullscreen dialog at 1280x820, got %+v", dc.name, info.Bounds)
				}
				if info.Bounds.X <= 0 || info.Bounds.Y < 0 {
					t.Fatalf("%s: expected centered dialog with positive origin at 1280x820, got %+v", dc.name, info.Bounds)
				}
				if info.Bounds.X+info.Bounds.W >= 1280 || info.Bounds.Y+info.Bounds.H > 820 {
					t.Fatalf("%s: dialog should fit within viewport at 1280x820, got %+v", dc.name, info.Bounds)
				}
			}
			if !found {
				t.Fatalf("%s: expected dialog role element at 1280x820", dc.name)
			}

			dc.close(a)
			tester.Frame()
		}

		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}

func TestResponsivePreferencesAppearanceSingleColumnCompact(t *testing.T) {
	findCardRect := func(t *testing.T, tester *ui.Tester, name string) (x, y, w, h float32) {
		t.Helper()
		rect, ok := tester.Find(name)
		if !ok {
			t.Fatalf("expected theme card %q", name)
		}
		x, y, w, h = rect.X, rect.Y, rect.W, rect.H
		cx := rect.X + rect.W/2
		cy := rect.Y + rect.H/2
		for _, info := range tester.AccessAll() {
			if info.Role != ui.RoleRadio {
				continue
			}
			b := info.Bounds
			if cx >= b.X && cx <= b.X+b.W && cy >= b.Y && cy <= b.Y+b.H {
				return b.X, b.Y, b.W, b.H
			}
		}
		return x, y, w, h
	}

	t.Run("compact-single-column", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 393, 785)
		tester.Frame()

		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabAppearance)
		tester.Frame()

		leftX, leftY, leftW, leftH := findCardRect(t, tester, "System Default")
		rightX, rightY, _, rightH := findCardRect(t, tester, "Catppuccin")
		if leftH < 40 || rightH < 40 {
			t.Fatalf("expected compact theme cards not to collapse vertically, got leftH=%.1f rightH=%.1f", leftH, rightH)
		}
		if diff := leftX - rightX; diff < -2 || diff > 2 {
			t.Fatalf("expected compact theme cards to share same column X, got leftX=%.1f rightX=%.1f", leftX, rightX)
		}
		if rightY < leftY+leftH {
			t.Fatalf("expected compact theme cards to stack without overlap, got leftY=%.1f leftH=%.1f rightY=%.1f", leftY, leftH, rightY)
		}
		if leftW < 300 {
			t.Fatalf("expected compact theme card to be near full width, got %.1f", leftW)
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("expanded-two-columns", func(t *testing.T) {
		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()

		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabAppearance)
		tester.Frame()

		leftX, leftY, _, _ := findCardRect(t, tester, "System Default")
		rightX, rightY, _, _ := findCardRect(t, tester, "Catppuccin")
		if diff := leftY - rightY; diff < -4 || diff > 4 {
			t.Fatalf("expected expanded theme cards on same row, got leftY=%.1f rightY=%.1f", leftY, rightY)
		}
		if rightX <= leftX+100 {
			t.Fatalf("expected expanded theme cards in two columns, got leftX=%.1f rightX=%.1f", leftX, rightX)
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}

func TestMobileTopBarTouchTargets(t *testing.T) {
	labels := func(a *App) []string {
		return []string{
			a.t("topbar.menu"),
			a.t("topbar.toggleSearch"),
			a.t("common.refresh"),
			a.t("topbar.settings"),
		}
	}

	t.Run("mobile-40dp", func(t *testing.T) {
		orig := isMobileOS
		isMobileOS = func() bool { return true }
		t.Cleanup(func() { isMobileOS = orig })

		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		tester := ui.NewTester(a.View, 393, 785)
		tester.Frame()

		for _, label := range labels(a) {
			btn, ok := tester.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("expected top bar button %q on mobile", label)
			}
			if btn.Bounds.W < 40 || btn.Bounds.H < 40 {
				t.Fatalf("expected mobile top bar button %q to be >= 40x40, got %+v", label, btn.Bounds)
			}
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})

	t.Run("desktop-28dp", func(t *testing.T) {
		orig := isMobileOS
		isMobileOS = func() bool { return false }
		t.Cleanup(func() { isMobileOS = orig })

		a := New(nil, nil)
		a.autoRefresh.Set(false)
		a.language.Set("en")
		// Expanded desktop viewport still shows refresh/settings; menu is hidden and search is inline.
		tester := ui.NewTester(a.View, 1280, 820)
		tester.Frame()

		for _, label := range []string{a.t("common.refresh"), a.t("topbar.settings")} {
			btn, ok := tester.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("expected top bar button %q on desktop", label)
			}
			if btn.Bounds.W != 28 || btn.Bounds.H != 28 {
				t.Fatalf("expected desktop top bar button %q to be 28x28, got %+v", label, btn.Bounds)
			}
		}
		if u := tester.Untracked(); len(u) > 0 {
			t.Fatalf("unexpected untracked reads: %v", u)
		}
	})
}
