package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/brand"
)

func useTempCrashLog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "logs", "crash.log")
	SetCrashLogPath(path)
	t.Cleanup(func() { SetCrashLogPath("") })
	return path
}

func TestSafeGoRecoversPanicAndWritesCrashLog(t *testing.T) {
	path := useTempCrashLog(t)
	a := New(nil, nil)
	notified := make(chan string, 1)
	a.crashHook = func(msg string) { notified <- msg }

	done := make(chan struct{})
	a.safeGo("test-worker", func() {
		defer close(done)
		panic("boom-safe-go")
	})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("safeGo closure did not run")
	}

	select {
	case msg := <-notified:
		if !strings.Contains(msg, "test-worker") {
			t.Fatalf("crash toast should name the worker, got %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("safeGo did not invoke crash notification hook")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected crash log at %s: %v", path, err)
	}
	report := string(raw)
	for _, want := range []string{
		crashReportHeader,
		"test-worker",
		"boom-safe-go",
		brand.FullVersionString(),
		runtime.GOOS + "/" + runtime.GOARCH,
		"Stack:",
		"goroutine",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("crash report missing %q:\n%s", want, report)
		}
	}
}

func TestCrashLogRotationAndCap(t *testing.T) {
	path := useTempCrashLog(t)
	stack := []byte(strings.Repeat("runtime/debug.Stack frame\n", 1200)) // ~30 KB per report
	for i := 0; i < 12; i++ {
		if _, err := WriteCrashReport(fmt.Sprintf("worker-%d", i), fmt.Sprintf("panic-value-%d", i), stack); err != nil {
			t.Fatalf("WriteCrashReport %d: %v", i, err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat crash log: %v", err)
	}
	if info.Size() > maxCrashLogBytes {
		t.Fatalf("crash log grew to %d bytes, cap is %d", info.Size(), maxCrashLogBytes)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read crash log: %v", err)
	}
	text := string(raw)
	if !strings.HasPrefix(text, crashReportHeader) {
		t.Fatalf("rotated crash log should start at a report boundary, got %q", text[:min(len(text), 80)])
	}
	if !strings.Contains(text, "panic-value-11") || !strings.Contains(text, "worker-11") {
		t.Fatalf("newest crash report was lost during rotation")
	}
	if strings.Contains(text, "panic-value-0") {
		t.Fatalf("oldest crash report should have been trimmed from the capped log")
	}

	// A single report larger than the cap is truncated in the middle while
	// retaining both its header and newest stack tail.
	bigStack := []byte(strings.Repeat("huge-stack-frame\n", 12000)) // ~200 KB
	if _, err := WriteCrashReport("oversized-worker", "oversized-panic", bigStack); err != nil {
		t.Fatalf("WriteCrashReport oversized: %v", err)
	}
	info, err = os.Stat(path)
	if err != nil {
		t.Fatalf("stat crash log: %v", err)
	}
	if info.Size() > maxCrashLogBytes {
		t.Fatalf("oversized crash report left log at %d bytes (cap %d)", info.Size(), maxCrashLogBytes)
	}
	raw, _ = os.ReadFile(path)
	text = string(raw)
	if !strings.Contains(text, crashReportHeader) || !strings.Contains(text, "oversized-panic") {
		t.Fatalf("oversized crash report lost its header or panic value")
	}
	if !strings.Contains(text, "stack truncated") {
		t.Fatalf("expected explicit truncation marker in oversized crash report")
	}
}

func TestDiagnosticsTextIncludesVersionAndLatestCrash(t *testing.T) {
	path := useTempCrashLog(t)
	a := New(nil, nil)
	a.language.Set("en")

	text := a.diagnosticsText()
	for _, want := range []string{
		brand.FullVersionString(),
		runtime.GOOS + "/" + runtime.GOARCH,
		path,
		"No crashes recorded",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("diagnostics missing %q:\n%s", want, text)
		}
	}

	if _, err := WriteCrashReport("diag-worker", "diagnostic-panic-value", []byte("goroutine 42 [running]:\nmain.main()\n")); err != nil {
		t.Fatalf("WriteCrashReport: %v", err)
	}
	text = a.diagnosticsText()
	for _, want := range []string{
		brand.FullVersionString(),
		path,
		"Latest Crash Report",
		"diag-worker",
		"diagnostic-panic-value",
		"goroutine 42 [running]",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("diagnostics missing crash excerpt %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "No crashes recorded") {
		t.Fatalf("diagnostics should not claim no crashes when a report exists")
	}
}

func TestPreferencesAboutCopyDiagnosticsAction(t *testing.T) {
	path := useTempCrashLog(t)
	if _, err := WriteCrashReport("ui-worker", "ui-panic-value", []byte("goroutine 7 [running]:\nfakeStack()\n")); err != nil {
		t.Fatalf("WriteCrashReport: %v", err)
	}
	a := New(nil, nil)
	a.language.Set("en")
	a.prefsOpen.Set(true)
	a.prefsTab.Set(prefsTabAbout)
	tester := ui.NewTester(a.View, 1280, 820)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("Copy Diagnostics") {
		t.Fatalf("expected Copy Diagnostics button in About tab")
	}
	if err := tester.Click("Copy Diagnostics"); err != nil {
		t.Fatalf("click Copy Diagnostics: %v", err)
	}
	tester.Frame()
	clip := tester.Clipboard()
	for _, want := range []string{brand.FullVersionString(), path, "ui-panic-value"} {
		if !strings.Contains(clip, want) {
			t.Fatalf("clipboard diagnostics missing %q:\n%s", want, clip)
		}
	}
}
