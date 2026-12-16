package app

import (
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/crashlog"
)

const (
	crashReportHeader = crashlog.ReportHeader
	maxCrashLogBytes  = crashlog.MaxBytes
)

// CrashLogPath returns the crash log file path. Tests can redirect it with
// SetCrashLogPath so they never touch the real per-user log directory.
func CrashLogPath() string { return crashlog.Path() }

// SetCrashLogPath overrides the crash log path (primarily for tests). Passing
// an empty string restores the default per-user path.
func SetCrashLogPath(path string) { crashlog.SetPath(path) }

// WriteCrashReport appends a crash report (timestamp, version, OS/arch, panic
// value, and stack) to CrashLogPath and keeps the file bounded.
func WriteCrashReport(source string, recovered any, stack []byte) (string, error) {
	return crashlog.Write(source, recovered, stack)
}

func latestCrashReport() (string, error) { return crashlog.Latest() }

// diagnosticsText builds the clipboard payload for "Copy Diagnostics".
func (a *App) diagnosticsText() string {
	var sb strings.Builder
	sb.WriteString(brand.FullVersionString())
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "%s: %s/%s\n", a.t("prefs.aboutOSArch"), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&sb, "%s: %s\n", a.t("prefs.aboutCrashLog"), CrashLogPath())
	sb.WriteByte('\n')

	report, err := latestCrashReport()
	switch {
	case err != nil:
		fmt.Fprintf(&sb, "%s: %v\n", a.t("prefs.aboutCrashLog"), err)
	case report == "":
		sb.WriteString(a.t("prefs.aboutNoCrashes"))
		sb.WriteByte('\n')
	default:
		sb.WriteString(a.t("prefs.aboutLatestCrash"))
		sb.WriteString(":\n")
		sb.WriteString(report)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// runGuarded runs fn on the current goroutine with panic recovery. It is used
// for callbacks that are already invoked on a foreign goroutine (for example
// time.AfterFunc).
func (a *App) runGuarded(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			a.handleCrash(name, r, debug.Stack())
		}
	}()
	fn()
}

// safeGo launches fn in a new goroutine protected by panic recovery. A panic
// is written to the shared crash log and surfaced as a calm non-blocking toast;
// it never escapes to crash the process.
func (a *App) safeGo(name string, fn func()) {
	go func() {
		a.runGuarded(name, fn)
	}()
}

func (a *App) handleCrash(source string, recovered any, stack []byte) {
	log.Printf("kubenaut: recovered panic in %s: %v", source, recovered)
	if a == nil {
		return
	}
	path, writeErr := WriteCrashReport(source, recovered, stack)
	if writeErr != nil {
		log.Printf("kubenaut: failed to write crash log: %v", writeErr)
	} else if path != "" {
		log.Printf("kubenaut: crash report saved to %s", path)
	}
	if a.language == nil {
		return
	}
	msg := a.tf("toast.backgroundTaskFailed", source)
	if a.crashHook != nil {
		a.crashHook(msg)
		return
	}
	if a.uiCtx == nil && !a.hasWindow {
		return
	}
	a.toast(msg)
}
