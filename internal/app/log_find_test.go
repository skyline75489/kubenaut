package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPodLogsFindEnterAndShiftEnter(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.logs.text.Set("alpha line 1\nbeta error one\ngamma line 3\ndelta error two\nepsilon error three\n")

	tester := ui.NewTester(a.View, 1280, 800)
	a.openInspector("Pod", "prod", "web-0", `{"kind":"Pod","metadata":{"name":"web-0","namespace":"prod"}}`, []string{"web"}, 0)
	a.insp.tab.Set(podTabLogs)
	a.logs.find.Set("error")
	tester.Frame()

	st0 := a.logs.findStatus.Peek()

	if err := tester.Focus(a.t("insp.findLogsPh")); err != nil {
		t.Fatalf("could not focus Pod Logs Find input: %v", err)
	}
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if st0.Total >= 2 && a.logs.findStatus.Peek().Selected == st0.Selected {
		t.Fatalf("expected Enter to advance find match from %d", st0.Selected)
	}
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Frame()
	if st0.Total >= 2 && a.logs.findStatus.Peek().Selected != st0.Selected {
		t.Fatalf("expected Shift+Enter to return to match %d, got %d", st0.Selected, a.logs.findStatus.Peek().Selected)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if a.logs.find.Peek() != "" {
		t.Fatalf("expected Escape to still clear Find field, got %q", a.logs.find.Peek())
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}

func TestCtrlFFocusesPodLogsFindWhenViewingLogs(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)

	tester := ui.NewTester(a.View, 1280, 800)
	a.openInspector("Pod", "prod", "web-0", `{"kind":"Pod","metadata":{"name":"web-0","namespace":"prod"}}`, []string{"web"}, 0)
	a.insp.tab.Set(podTabLogs)
	tester.Frame()

	// Ctrl+F while on Pod Logs tab should focus the Pod Logs Find field.
	tester.Key(ui.Cmd, ui.KeyF)
	tester.Frame()
	if !a.logs.findEl.Valid() || !ui.Untrack(a.logs.findEl.Focused) {
		t.Fatalf("expected Ctrl+F to focus Pod Logs Find field while viewing Pod logs")
	}

	// Ctrl+K should still focus the top resource filter bar.
	tester.Key(ui.Cmd, ui.KeyK)
	tester.Frame()
	if !a.searchEl.Valid() || !ui.Untrack(a.searchEl.Focused) {
		t.Fatalf("expected Ctrl+K to focus top resource filter field")
	}

	// Switching away from Logs tab: Ctrl+F should focus the top resource filter bar.
	a.insp.tab.Set(inspTabYAML)
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyF)
	tester.Frame()
	if !a.searchEl.Valid() || !ui.Untrack(a.searchEl.Focused) {
		t.Fatalf("expected Ctrl+F to focus top resource filter when not on Pod Logs tab")
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}
