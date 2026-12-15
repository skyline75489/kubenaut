package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPodLogsFindEnterAndShiftEnter(t *testing.T) {
	a := New(nil, nil)
	a.hasClient.Set(true)
	a.podLogs.Set("alpha line 1\nbeta error one\ngamma line 3\ndelta error two\nepsilon error three\n")

	tester := ui.NewTester(a.View, 1280, 800)
	a.openInspector("Pod", "prod", "web-0", `{"kind":"Pod","metadata":{"name":"web-0","namespace":"prod"}}`, []string{"web"}, 0)
	a.inspTab.Set(podTabLogs)
	a.podLogFind.Set("error")
	tester.Frame()

	st0 := a.podLogFindStatus.Peek()

	if err := tester.Focus(a.t("insp.findLogsPh")); err != nil {
		t.Fatalf("could not focus Pod Logs Find input: %v", err)
	}
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if st0.Total >= 2 && a.podLogFindStatus.Peek().Selected == st0.Selected {
		t.Fatalf("expected Enter to advance find match from %d", st0.Selected)
	}
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Frame()
	if st0.Total >= 2 && a.podLogFindStatus.Peek().Selected != st0.Selected {
		t.Fatalf("expected Shift+Enter to return to match %d, got %d", st0.Selected, a.podLogFindStatus.Peek().Selected)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if a.podLogFind.Peek() != "" {
		t.Fatalf("expected Escape to still clear Find field, got %q", a.podLogFind.Peek())
	}

	if untracked := tester.Untracked(); len(untracked) > 0 {
		t.Fatalf("untracked signal reads: %v", untracked)
	}
}
