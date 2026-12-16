package crashlog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/skyline75489/kubenaut/internal/brand"
)

const (
	// ReportHeader starts every crash report block stored in the log file.
	ReportHeader = "===== Kubenaut crash report ====="
	// MaxBytes caps the on-disk crash log to roughly 128 KiB by retaining the
	// newest complete reports.
	MaxBytes = 128 * 1024
)

var (
	logMu        sync.Mutex
	pathMu       sync.RWMutex
	pathOverride string
)

// Path returns the crash log file path. Tests can redirect it with SetPath so
// they never touch the real per-user log directory.
func Path() string {
	pathMu.RLock()
	override := pathOverride
	pathMu.RUnlock()
	if override != "" {
		return override
	}
	return filepath.Join(brand.LogDir(), "crash.log")
}

// SetPath overrides the crash log path (primarily for tests). Passing an empty
// string restores the default per-user path.
func SetPath(path string) {
	pathMu.Lock()
	pathOverride = strings.TrimSpace(path)
	pathMu.Unlock()
}

func formatReport(source string, recovered any, stack []byte) string {
	if strings.TrimSpace(source) == "" {
		source = "unknown"
	}
	var sb strings.Builder
	sb.WriteString(ReportHeader)
	sb.WriteString("\n")
	fmt.Fprintf(&sb, "Time: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&sb, "Version: %s\n", brand.FullVersionString())
	fmt.Fprintf(&sb, "OS/Arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&sb, "Source: %s\n", source)
	fmt.Fprintf(&sb, "Panic: %v\n", recovered)
	sb.WriteString("Stack:\n")
	if len(stack) > 0 {
		sb.Write(stack)
		if stack[len(stack)-1] != '\n' {
			sb.WriteByte('\n')
		}
	} else {
		sb.WriteString("(no stack trace)\n")
	}
	sb.WriteByte('\n')
	return sb.String()
}

func truncateReport(report string, maxBytes int) string {
	if len(report) <= maxBytes {
		return report
	}
	const marker = "\n... (stack truncated) ...\n"
	keepHead := maxBytes / 3
	keepTail := maxBytes - keepHead - len(marker)
	if keepHead < 0 || keepTail < 0 {
		return report[len(report)-maxBytes:]
	}
	return report[:keepHead] + marker + report[len(report)-keepTail:]
}

func trimLog(combined string, maxBytes int) string {
	if len(combined) <= maxBytes {
		return combined
	}
	start := len(combined) - maxBytes
	tail := combined[start:]
	// Prefer cutting at a complete report boundary so the oldest retained
	// report is never a partial stack.
	if idx := strings.Index(tail, ReportHeader); idx >= 0 {
		return tail[idx:]
	}
	if nl := strings.IndexByte(tail, '\n'); nl >= 0 && nl+1 < len(tail) {
		return tail[nl+1:]
	}
	return tail
}

// Write appends a crash report (timestamp, version, OS/arch, panic value, and
// stack) to Path and keeps the file bounded to the newest ~128 KiB. It is safe
// for concurrent use from any goroutine.
func Write(source string, recovered any, stack []byte) (string, error) {
	path := Path()
	report := formatReport(source, recovered, stack)
	if len(report) > MaxBytes {
		report = truncateReport(report, MaxBytes)
	}

	logMu.Lock()
	defer logMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, fmt.Errorf("create crash log directory: %w", err)
	}
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return path, fmt.Errorf("read crash log: %w", err)
	}
	combined := string(existing) + report
	if len(combined) > MaxBytes {
		combined = trimLog(combined, MaxBytes)
	}
	if err := os.WriteFile(path, []byte(combined), 0o600); err != nil {
		return path, fmt.Errorf("write crash log: %w", err)
	}
	return path, nil
}

// Latest returns the most recent crash report block, or "" when no crash has
// been recorded yet.
func Latest() (string, error) {
	b, err := os.ReadFile(Path())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	text := string(b)
	if idx := strings.LastIndex(text, ReportHeader); idx >= 0 {
		text = text[idx:]
	}
	return strings.TrimSpace(text), nil
}
