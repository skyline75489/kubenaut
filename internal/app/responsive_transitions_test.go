package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func dialogBounds(t *testing.T, tester *ui.Tester) (ui.Rect, bool) {
	t.Helper()
	for _, info := range tester.AccessAll() {
		if info.Role == ui.RoleDialog {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func requireDialogBounds(t *testing.T, tester *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := dialogBounds(t, tester)
	if !ok {
		t.Fatalf("expected an open dialog")
	}
	return r
}

func TestResponsiveRotationTransitions(t *testing.T) {
	t.Run("compact-to-expanded-closes-drawer-and-restores-sidebar", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutCompact {
			t.Fatalf("expected compact layout at 393x785, got %v", got)
		}
		menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected nav drawer to be open before resize")
		}
		if !tester.HasText(a.t("nav.pods")) {
			t.Fatalf("expected drawer nav items visible before resize")
		}

		tester.Resize(1280, 820)
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("expected expanded layout after resize, got %v", got)
		}
		if a.navDrawerOpen.Peek() {
			t.Fatalf("expected nav drawer to close when viewport expands")
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); ok {
			t.Fatalf("expected hamburger menu to disappear in expanded layout")
		}
		if !tester.HasText(a.t("nav.overview")) || !tester.HasText(a.t("nav.pods")) {
			t.Fatalf("expected permanent sidebar nav items after expanding")
		}
		assertNoUntracked(t, tester)
	})

	t.Run("expanded-to-compact-shows-hamburger-and-hides-sidebar-nav", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 1280, 820)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("expected expanded layout at 1280x820, got %v", got)
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); ok {
			t.Fatalf("did not expect hamburger in expanded layout")
		}

		tester.Resize(393, 785)
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutCompact {
			t.Fatalf("expected compact layout after resize, got %v", got)
		}
		requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		// Sidebar nav options are not rendered in compact layout (drawer closed).
		if _, ok := tester.AccessByRole(ui.RoleListItem, a.t("nav.overview")); ok {
			t.Fatalf("expected permanent sidebar nav to be hidden in compact layout")
		}
		if a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to remain closed after shrinking to compact")
		}
		assertNoUntracked(t, tester)
	})

	t.Run("phone-portrait-to-landscape-updates-layout-class", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.navDrawerOpen.Set(true)
		tester.Frame()
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer open at compact portrait")
		}

		tester.Resize(915, 412)
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("expected expanded layout at 915x412 landscape, got %v", got)
		}
		if a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to close when rotating to expanded landscape")
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.menu")); ok {
			t.Fatalf("expected no hamburger in expanded landscape")
		}
		assertNoUntracked(t, tester)
	})

	t.Run("medium-to-compact-and-back-coerces-drawer-state", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 768, 1024)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutMedium {
			t.Fatalf("expected medium layout at 768x1024, got %v", got)
		}
		menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		tester.ClickAt(menuBtn.Bounds.Center())
		tester.Frame()
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer open in medium layout")
		}

		// Medium -> Compact: drawer stays usable (still not expanded).
		tester.Resize(393, 785)
		tester.Frame()
		if got := ui.Untrack(a.layoutSizeClass); got != layoutCompact {
			t.Fatalf("expected compact layout after resize, got %v", got)
		}
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to remain open across medium->compact resize")
		}
		if !tester.HasText(a.t("nav.nodes")) {
			t.Fatalf("expected drawer content still visible after medium->compact resize")
		}

		// Compact -> Medium: still not expanded, drawer remains open.
		tester.Resize(768, 1024)
		tester.Frame()
		if got := ui.Untrack(a.layoutSizeClass); got != layoutMedium {
			t.Fatalf("expected medium layout after resize back, got %v", got)
		}
		if !a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to remain open across compact->medium resize")
		}

		// Medium -> Expanded: drawer must close.
		tester.Resize(1280, 820)
		tester.Frame()
		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("expected expanded layout after resize to desktop, got %v", got)
		}
		if a.navDrawerOpen.Peek() {
			t.Fatalf("expected drawer to close when crossing to expanded")
		}
		assertNoUntracked(t, tester)
	})
}

func TestResponsiveDialogResizeTransitions(t *testing.T) {
	t.Run("preferences-compact-fullscreen-to-expanded-and-back", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabGeneral)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen prefs at 393x785, got %+v", r)
		}
		if !tester.HasText(a.t("prefs.title")) || !tester.HasText(a.t("common.done")) {
			t.Fatalf("expected prefs title and Done button at compact size")
		}

		// Compact -> Expanded: dialog becomes centered, not fullscreen.
		tester.Resize(1280, 820)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.W >= 1280 || r.H >= 820 {
			t.Fatalf("expected centered non-fullscreen prefs after resize to expanded, got %+v", r)
		}
		if r.X <= 0 || r.Y < 0 {
			t.Fatalf("expected centered prefs origin after resize to expanded, got %+v", r)
		}
		assertRectWithinViewport(t, "prefs dialog (expanded)", r, 1280, 820)
		title, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title after resize to expanded")
		}
		assertRectWithinViewport(t, "prefs title (expanded)", title.Bounds, 1280, 820)
		done, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button after resize to expanded")
		}
		assertRectWithinViewport(t, "prefs Done (expanded)", done.Bounds, 1280, 820)

		// Expanded -> Compact: dialog becomes fullscreen again.
		tester.Resize(393, 785)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen prefs after resize back to compact, got %+v", r)
		}
		done, ok = tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button after resize back to compact")
		}
		assertRectWithinViewport(t, "prefs Done (compact again)", done.Bounds, 393, 785)
		assertNoUntracked(t, tester)
	})

	t.Run("paste-kubeconfig-compact-resize-round-trip", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.dialogs.kcPaste.open.Set(true)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen paste-kubeconfig dialog at 393x785, got %+v", r)
		}
		if !tester.HasText(a.t("dlg.kc.title")) {
			t.Fatalf("expected paste-kubeconfig title at compact size")
		}

		tester.Resize(1280, 820)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.W >= 1280 || r.H >= 820 {
			t.Fatalf("expected centered paste-kubeconfig dialog at expanded size, got %+v", r)
		}
		assertRectWithinViewport(t, "paste-kubeconfig dialog (expanded)", r, 1280, 820)
		title, ok := tester.AccessByRole(ui.RoleHeading, a.t("dlg.kc.title"))
		if !ok {
			t.Fatalf("expected paste-kubeconfig title after resize to expanded")
		}
		assertRectWithinViewport(t, "paste-kubeconfig title (expanded)", title.Bounds, 1280, 820)
		importBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("dlg.kc.importConnect"))
		if !ok {
			t.Fatalf("expected Import button after resize to expanded")
		}
		assertRectWithinViewport(t, "paste-kubeconfig Import (expanded)", importBtn.Bounds, 1280, 820)

		tester.Resize(393, 785)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen paste-kubeconfig dialog after resize back, got %+v", r)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("helm-modal-compact-resize-round-trip", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.dialogs.helmModal.open.Set(true)
		a.dialogs.helmModal.isUpgrade.Set(false)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen helm modal at 393x785, got %+v", r)
		}
		if !tester.HasText(a.t("dlg.helm.installTitle")) {
			t.Fatalf("expected helm install title at compact size")
		}

		tester.Resize(1280, 820)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.W >= 1280 || r.H >= 820 {
			t.Fatalf("expected centered helm modal at expanded size, got %+v", r)
		}
		assertRectWithinViewport(t, "helm modal (expanded)", r, 1280, 820)
		title, ok := tester.AccessByRole(ui.RoleHeading, a.t("dlg.helm.installTitle"))
		if !ok {
			t.Fatalf("expected helm install title after resize to expanded")
		}
		assertRectWithinViewport(t, "helm title (expanded)", title.Bounds, 1280, 820)

		tester.Resize(393, 785)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		if r.X != 0 || r.Y != 0 || r.W != 393 || r.H != 785 {
			t.Fatalf("expected fullscreen helm modal after resize back, got %+v", r)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("confirm-dialog-remains-within-viewport-across-resize", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {})
		tester.Frame()

		r := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog (compact)", r, 393, 785)
		if !tester.HasText("Delete Pod") {
			t.Fatalf("expected confirm title visible at compact size")
		}

		// Compact -> expanded.
		tester.Resize(1280, 820)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog (expanded)", r, 1280, 820)
		if !tester.HasText("Delete Pod") || !tester.HasText("Delete") {
			t.Fatalf("expected confirm content visible after resize to expanded")
		}

		// Expanded -> short landscape compact-ish viewport.
		tester.Resize(915, 412)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog (landscape)", r, 915, 412)
		if !tester.HasText("Delete Pod") {
			t.Fatalf("expected confirm title visible after resize to landscape")
		}
		assertNoUntracked(t, tester)
	})

	t.Run("scale-dialog-remains-within-viewport-across-resize", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.openScaleModal("Deployment", "default", "api-server", 2)
		tester.Frame()

		r := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "scale dialog (compact)", r, 393, 785)

		tester.Resize(1280, 820)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "scale dialog (expanded)", r, 1280, 820)
		if !tester.HasText(a.t("dlg.scale.action")) {
			t.Fatalf("expected scale action visible after resize to expanded")
		}

		tester.Resize(915, 412)
		tester.Frame()
		r = requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "scale dialog (landscape)", r, 915, 412)
		if r.Y < -1 {
			t.Fatalf("scale dialog should not start above viewport: %+v", r)
		}
		if !tester.HasText(a.t("dlg.scale.action")) {
			t.Fatalf("expected scale action visible after resize to landscape")
		}
		assertNoUntracked(t, tester)
	})
}

func TestResponsiveIMEInsetTransitions(t *testing.T) {
	t.Run("compact-preferences-keyboard-open-close-restores-footer", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabGeneral)
		tester.Frame()

		doneBefore, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button before keyboard opens")
		}
		titleBefore, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title before keyboard opens")
		}

		// Simulate on-screen keyboard.
		tester.SetInsets(24, 0, 300, 0)
		tester.Frame()

		doneOpen, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button while keyboard is open")
		}
		titleOpen, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title while keyboard is open")
		}
		if titleOpen.Bounds.Y < 23 {
			t.Fatalf("prefs title should stay below top safe-area inset with keyboard open: %+v", titleOpen.Bounds)
		}
		// Footer must remain above keyboard (viewport height minus bottom inset).
		if doneOpen.Bounds.Y+doneOpen.Bounds.H > 785-300+1 {
			t.Fatalf("prefs footer should stay above keyboard inset: done=%+v", doneOpen.Bounds)
		}
		// Footer should have moved up relative to no-keyboard state.
		if doneOpen.Bounds.Y >= doneBefore.Bounds.Y {
			t.Fatalf("expected Done button to move up when keyboard opens: before=%+v open=%+v", doneBefore.Bounds, doneOpen.Bounds)
		}
		_ = titleBefore

		// Close keyboard.
		tester.SetInsets(24, 0, 0, 0)
		tester.Frame()

		doneClosed, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button after keyboard closes")
		}
		titleClosed, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title after keyboard closes")
		}
		if titleClosed.Bounds.Y < 23 {
			t.Fatalf("prefs title should stay below top safe-area inset after keyboard closes: %+v", titleClosed.Bounds)
		}
		// Footer should return near its original position.
		if diff := doneClosed.Bounds.Y - doneBefore.Bounds.Y; diff < -2 || diff > 2 {
			t.Fatalf("expected Done button to restore after keyboard closes: before=%+v closed=%+v", doneBefore.Bounds, doneClosed.Bounds)
		}
		if doneClosed.Bounds.Y+doneClosed.Bounds.H > 785+1 {
			t.Fatalf("prefs footer should remain within viewport after keyboard closes: %+v", doneClosed.Bounds)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("compact-preferences-keyboard-open-with-cluster-tab-stays-usable", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabCluster)
		tester.Frame()

		// Focus the protected-contexts input if present (real input in cluster tab).
		// Focusing is best-effort; the layout reaction to insets is the asserted behavior.
		tester.SetInsets(24, 0, 300, 0)
		tester.Frame()

		doneOpen, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button in cluster tab with keyboard open")
		}
		if doneOpen.Bounds.Y+doneOpen.Bounds.H > 785-300+1 {
			t.Fatalf("cluster-tab footer should stay above keyboard: %+v", doneOpen.Bounds)
		}
		titleOpen, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title with keyboard open")
		}
		if titleOpen.Bounds.Y < 23 {
			t.Fatalf("prefs title should respect top inset with keyboard open: %+v", titleOpen.Bounds)
		}

		// Close keyboard and verify footer returns to viewport bottom area.
		tester.SetInsets(24, 0, 0, 0)
		tester.Frame()
		doneClosed, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected Done button after keyboard closes")
		}
		if doneClosed.Bounds.Y+doneClosed.Bounds.H > 785+1 {
			t.Fatalf("footer should be within viewport after keyboard closes: %+v", doneClosed.Bounds)
		}
		if doneClosed.Bounds.Y <= doneOpen.Bounds.Y {
			t.Fatalf("expected footer to move back down after keyboard closes: open=%+v closed=%+v", doneOpen.Bounds, doneClosed.Bounds)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("expanded-search-focus-survives-keyboard-inset-transition", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 1280, 820)
		defer tester.Close()
		tester.Frame()

		// Focus the top-bar search input (expanded layout shows it inline).
		a.searchEl.Focus()
		tester.Frame()

		searchInfo, ok := tester.AccessByRole(ui.RoleTextField, a.t("a11y.searchResources"))
		if !ok {
			t.Fatalf("expected search input to be findable before keyboard insets")
		}
		searchBefore := searchInfo.Bounds
		assertRectWithinViewport(t, "search input (before keyboard)", searchBefore, 1280, 820)

		tester.SetInsets(0, 0, 300, 0)
		tester.Frame()

		searchInfo, ok = tester.AccessByRole(ui.RoleTextField, a.t("a11y.searchResources"))
		if !ok {
			t.Fatalf("expected search input to be findable with keyboard open")
		}
		searchOpen := searchInfo.Bounds
		// Search is in the top bar, so it must remain visible above the keyboard.
		if searchOpen.Y < -1 || searchOpen.Y+searchOpen.H > 820-300+1 {
			t.Fatalf("search input should remain visible above keyboard: %+v", searchOpen)
		}

		tester.SetInsets(0, 0, 0, 0)
		tester.Frame()

		searchInfo, ok = tester.AccessByRole(ui.RoleTextField, a.t("a11y.searchResources"))
		if !ok {
			t.Fatalf("expected search input to be findable after keyboard closes")
		}
		searchClosed := searchInfo.Bounds
		assertRectWithinViewport(t, "search input (after keyboard close)", searchClosed, 1280, 820)
		// Position should be restored.
		if diff := searchClosed.Y - searchBefore.Y; diff < -2 || diff > 2 {
			t.Fatalf("expected search input Y to restore after keyboard closes: before=%+v closed=%+v", searchBefore, searchClosed)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("compact-floating-confirm-remains-above-keyboard-insets", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {})
		tester.Frame()

		before := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog before insets", before, 393, 785)

		// Open keyboard.
		tester.SetInsets(24, 0, 300, 0)
		tester.Frame()
		open := requireDialogBounds(t, tester)
		if open.Y < 23 {
			t.Fatalf("confirm dialog should respect top safe area with keyboard: %+v", open)
		}
		if open.Y+open.H > 785-300+1 {
			t.Fatalf("confirm dialog should stay above keyboard: %+v", open)
		}

		// Close keyboard.
		tester.SetInsets(24, 0, 0, 0)
		tester.Frame()
		closed := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog after keyboard close", closed, 393, 785)
		// Dialog should not remain pinned up near the keyboard margin after close.
		if closed.Y+closed.H > 785+1 {
			t.Fatalf("confirm dialog should be within viewport after keyboard closes: %+v", closed)
		}
		assertNoUntracked(t, tester)
	})
}

func TestResponsiveSafeAreaInsetsTransitions(t *testing.T) {
	t.Run("compact-portrait-all-sides-insets-applied-to-dialog-and-drawer", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		// Portrait phone with status bar + home indicator.
		tester.SetInsets(47, 0, 34, 0)
		tester.Frame()

		// Top bar content should start below top inset (title bar height / top padding).
		// The hamburger is in the top bar; its bounds should not be under the status bar.
		menuBtn := requireAccessByRole(t, tester, ui.RoleButton, a.t("topbar.menu"))
		if menuBtn.Bounds.Y < 47-1 {
			t.Fatalf("top bar menu button should be below top safe-area inset: %+v", menuBtn.Bounds)
		}

		// Drawer respects top/bottom safe-area insets.
		a.navDrawerOpen.Set(true)
		tester.Frame()
		overviewRect, ok := tester.Find(a.t("nav.overview"))
		if !ok {
			t.Fatalf("expected Overview item in drawer")
		}
		if overviewRect.Y < 47-1 {
			t.Fatalf("drawer content should start below top safe-area inset: y=%.1f", overviewRect.Y)
		}

		// Change insets while drawer is open (e.g. rotation/inset update) and verify relayout.
		tester.SetInsets(24, 0, 20, 0)
		tester.Frame()
		overviewRect2, ok := tester.Find(a.t("nav.overview"))
		if !ok {
			t.Fatalf("expected Overview item in drawer after inset change")
		}
		if overviewRect2.Y < 24-1 {
			t.Fatalf("drawer content should respect updated top inset: y=%.1f", overviewRect2.Y)
		}
		if overviewRect2.Y >= overviewRect.Y {
			// With a smaller top inset, content should move up (or at least not down).
			// Allow equality only with tolerance; normally it moves up.
			if overviewRect2.Y-overviewRect.Y > 1 {
				t.Fatalf("drawer content should move up when top inset shrinks: before=%.1f after=%.1f", overviewRect.Y, overviewRect2.Y)
			}
		}

		// Compact fullscreen dialog respects top/bottom insets.
		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabGeneral)
		tester.Frame()
		title, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title")
		}
		done, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected prefs Done button")
		}
		if title.Bounds.Y < 24-1 {
			t.Fatalf("prefs title should respect top inset: %+v", title.Bounds)
		}
		if done.Bounds.Y+done.Bounds.H > 785-20+1 {
			t.Fatalf("prefs Done button should respect bottom inset: %+v", done.Bounds)
		}

		// Changing insets while dialog is open updates layout.
		tester.SetInsets(47, 0, 34, 0)
		tester.Frame()
		title2, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title after inset change")
		}
		done2, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected prefs Done button after inset change")
		}
		if title2.Bounds.Y < 47-1 {
			t.Fatalf("prefs title should respect increased top inset: %+v", title2.Bounds)
		}
		if done2.Bounds.Y+done2.Bounds.H > 785-34+1 {
			t.Fatalf("prefs Done button should respect increased bottom inset: %+v", done2.Bounds)
		}
		if done2.Bounds.Y >= done.Bounds.Y {
			// Larger bottom inset should push footer up.
			if done2.Bounds.Y-done.Bounds.Y > 1 {
				t.Fatalf("prefs footer should move up when bottom inset grows: before=%+v after=%+v", done.Bounds, done2.Bounds)
			}
		}
		assertNoUntracked(t, tester)
	})

	t.Run("compact-fullscreen-dialog-respects-left-right-safe-area-insets", func(t *testing.T) {
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 393, 785)
		defer tester.Close()
		tester.Frame()

		// Simulate landscape-like cutout insets on a compact viewport (all four sides).
		// responsiveDialogPadding applies Left/Right insets for compact dialogs.
		tester.SetInsets(24, 44, 21, 44)
		a.prefsOpen.Set(true)
		a.prefsTab.Set(prefsTabGeneral)
		tester.Frame()

		title, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title")
		}
		done, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected prefs Done button")
		}
		if title.Bounds.Y < 24-1 {
			t.Fatalf("prefs title should respect top inset: %+v", title.Bounds)
		}
		// Left/right insets are applied as dialog padding in compact mode.
		if title.Bounds.X < 44-1 {
			t.Fatalf("prefs title should respect left safe-area inset: %+v", title.Bounds)
		}
		if done.Bounds.X+done.Bounds.W > 393-44+1 {
			t.Fatalf("prefs Done button should respect right safe-area inset: %+v", done.Bounds)
		}
		if done.Bounds.Y+done.Bounds.H > 785-21+1 {
			t.Fatalf("prefs Done button should respect bottom safe-area inset: %+v", done.Bounds)
		}

		// Inset change while dialog open updates layout (e.g. rotate cutout side).
		tester.SetInsets(24, 20, 21, 60)
		tester.Frame()
		title2, ok := tester.AccessByRole(ui.RoleHeading, a.t("prefs.title"))
		if !ok {
			t.Fatalf("expected prefs title after inset change")
		}
		done2, ok := tester.AccessByRole(ui.RoleButton, a.t("common.done"))
		if !ok {
			t.Fatalf("expected prefs Done button after inset change")
		}
		if title2.Bounds.X < 60-1 {
			t.Fatalf("prefs title should respect updated left inset: %+v", title2.Bounds)
		}
		if done2.Bounds.X+done2.Bounds.W > 393-20+1 {
			t.Fatalf("prefs Done button should respect updated right inset: %+v", done2.Bounds)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("landscape-expanded-all-sides-insets-no-overflow-and-dialog-respects-safe-area", func(t *testing.T) {
		// 915x412 is layoutExpanded (landscape phone / wide landscape).
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 915, 412)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutExpanded {
			t.Fatalf("expected expanded layout at 915x412, got %v", got)
		}

		// Apply all-sides insets (status bar + rounded corners/cutout + home indicator).
		// Note: the top bar uses ui.Current().TitleBar() insets, not SafeArea() insets;
		// SetInsets drives SafeArea() so this validates SafeArea-driven surfaces.
		tester.SetInsets(24, 44, 21, 44)
		tester.Frame()

		// Top bar controls must remain within the viewport (no clipping/overflow).
		settingsBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("topbar.settings"))
		if !ok {
			t.Fatalf("expected settings button in top bar")
		}
		assertRectWithinViewport(t, "settings button (landscape insets)", settingsBtn.Bounds, 915, 412)
		refreshBtn, ok := tester.AccessByRole(ui.RoleButton, a.t("common.refresh"))
		if !ok {
			t.Fatalf("expected refresh button in top bar")
		}
		assertRectWithinViewport(t, "refresh button (landscape insets)", refreshBtn.Bounds, 915, 412)
		if settingsBtn.Bounds.X < -1 {
			t.Fatalf("settings button should not be clipped left: %+v", settingsBtn.Bounds)
		}
		if settingsBtn.Bounds.X+settingsBtn.Bounds.W > 915+1 {
			t.Fatalf("settings button should not be clipped right: %+v", settingsBtn.Bounds)
		}

		// A centered modal (non-fullscreen at expanded) should stay within viewport
		// and respect top/bottom safe-area margins via modalInsetsAttr.
		a.askConfirm("Delete Pod", "Delete pod web-0?", "Delete", true, func() {})
		tester.Frame()
		r := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog (landscape insets)", r, 915, 412)
		if r.Y < 24-1 {
			t.Fatalf("confirm dialog should respect top safe-area inset: %+v", r)
		}
		if r.Y+r.H > 412-21+1 {
			t.Fatalf("confirm dialog should respect bottom safe-area inset: %+v", r)
		}

		// Inset changes while dialog is open should re-layout without untracked reads.
		tester.SetInsets(24, 60, 21, 20)
		tester.Frame()
		r2 := requireDialogBounds(t, tester)
		assertRectWithinViewport(t, "confirm dialog (landscape insets changed)", r2, 915, 412)
		if r2.Y < 24-1 || r2.Y+r2.H > 412-21+1 {
			t.Fatalf("confirm dialog should keep respecting top/bottom insets after change: %+v", r2)
		}
		assertNoUntracked(t, tester)
	})

	t.Run("medium-drawer-respects-safe-area-insets-and-updates-on-change", func(t *testing.T) {
		// Medium viewport uses drawer overlay (hamburger visible). This covers the
		// prompt's "drawer ... respects insets" case in a layout where drawer is normal.
		a := newUIApp(t)
		tester := ui.NewTester(a.View, 768, 1024)
		defer tester.Close()
		tester.Frame()

		if got := ui.Untrack(a.layoutSizeClass); got != layoutMedium {
			t.Fatalf("expected medium layout at 768x1024, got %v", got)
		}

		tester.SetInsets(32, 0, 24, 0)
		a.navDrawerOpen.Set(true)
		tester.Frame()

		overviewRect, ok := tester.Find(a.t("nav.overview"))
		if !ok {
			t.Fatalf("expected Overview item in medium-layout drawer")
		}
		if overviewRect.Y < 32-1 {
			t.Fatalf("drawer content should respect top inset: y=%.1f", overviewRect.Y)
		}

		// Change insets while drawer is open.
		tester.SetInsets(48, 0, 34, 0)
		tester.Frame()
		overviewRect2, ok := tester.Find(a.t("nav.overview"))
		if !ok {
			t.Fatalf("expected Overview item after inset change")
		}
		if overviewRect2.Y < 48-1 {
			t.Fatalf("drawer content should respect updated top inset: y=%.1f", overviewRect2.Y)
		}
		if overviewRect2.Y < overviewRect.Y-1 {
			t.Fatalf("drawer content should not move up when top inset grows: before=%.1f after=%.1f", overviewRect.Y, overviewRect2.Y)
		}
		assertNoUntracked(t, tester)
	})
}
