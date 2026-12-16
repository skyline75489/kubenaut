package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPrefsSafetyTabLayoutNotCollapsed guards the Preferences > Cluster &
// Logs "Safety & Mutations" card against the layout collapse introduced in
// commit 1c4e3ce: a ui.TextInput styled s.Width(s.Fill) inside a horizontal
// Row that also holds a s.Grow(1) column triggers a circular width
// measurement in mygo's layout, collapsing the whole scrollable tab content
// into a ~12px vertical strip (one character per line) in both EN and zh-CN.
//
// The card is now laid out deterministically: checkbox + description stacked,
// and the protected-contexts label + description + full-width input stacked
// vertically, with no Fill-width input inside a Row alongside a Grow(1)
// sibling.
func TestPrefsSafetyTabLayoutNotCollapsed(t *testing.T) {
	for _, lang := range []string{langEN, langZHCN} {
		t.Run(lang, func(t *testing.T) {
			prefs := DefaultPreferences()
			prefs.Language = lang
			prefs.ReadOnlyMode = true
			prefs.ProtectedContexts = "prod, *-cluster"
			store := NewMemoryPrefStore(&prefs)

			a := New(nil, nil)
			a.BindPreferences(store)
			a.autoRefresh.Set(false)
			a.prefsOpen.Set(true)
			a.prefsTab.Set(prefsTabCluster)

			tt := ui.NewTester(a.View, 1280, 820)
			defer tt.Close()
			tt.Frame()
			// Scroll to the bottom of the cluster tab where the Safety card
			// lives, reproducing the user scenario from the bug report.
			for range 12 {
				tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 300)
				tt.Frame()
			}

			// Safety & Mutations card heading: must be found and occupy a
			// sane width, not a ~12px single-character column.
			head, ok := tt.Find(a.t("prefs.safetyHead"))
			if !ok {
				t.Fatalf("safety heading %q not found after scroll (tab collapsed?)", a.t("prefs.safetyHead"))
			}
			if head.W <= 100 || head.H >= 200 {
				t.Fatalf("safety heading collapsed: %+v", head)
			}

			// Read-only mode label and description must be reachable.
			ro, ok := tt.Find(a.t("prefs.readOnly"))
			if !ok {
				t.Fatalf("read-only label %q not found", a.t("prefs.readOnly"))
			}
			if ro.W <= 100 {
				t.Fatalf("read-only label collapsed: %+v", ro)
			}
			if !tt.HasText(a.t("prefs.readOnlySub")) {
				t.Fatalf("read-only description %q missing after scroll", a.t("prefs.readOnlySub"))
			}

			// Protected contexts label, description and full-width input.
			pc, ok := tt.Find(a.t("prefs.protectedContexts"))
			if !ok {
				t.Fatalf("protected contexts label %q not found", a.t("prefs.protectedContexts"))
			}
			if pc.W <= 100 {
				t.Fatalf("protected contexts label collapsed: %+v", pc)
			}
			if !tt.HasText(a.t("prefs.protectedContextsSub")) {
				t.Fatalf("protected contexts description %q missing after scroll", a.t("prefs.protectedContextsSub"))
			}
		})
	}
}
