package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skyline75489/kubenaut/internal/app"
)

func TestRunProtectedRecoversTopLevelPanic(t *testing.T) {
	crashPath := filepath.Join(t.TempDir(), "logs", "crash.log")
	app.SetCrashLogPath(crashPath)
	t.Cleanup(func() { app.SetCrashLogPath("") })

	code := runProtected(func() error {
		panic("top-level-boom")
	})
	if code != 1 {
		t.Fatalf("expected exit code 1 after top-level panic, got %d", code)
	}
	raw, err := os.ReadFile(crashPath)
	if err != nil {
		t.Fatalf("expected top-level panic to be written to crash log: %v", err)
	}
	text := string(raw)
	for _, want := range []string{"Source: main", "top-level-boom", "Stack:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("top-level crash log missing %q:\n%s", want, text)
		}
	}
}

func TestRunProtectedReturnsError(t *testing.T) {
	if code := runProtected(func() error { return nil }); code != 0 {
		t.Fatalf("expected 0 for successful run, got %d", code)
	}
	if code := runProtected(func() error { return errors.New("run failed") }); code != 1 {
		t.Fatalf("expected 1 for returned error, got %d", code)
	}
}
