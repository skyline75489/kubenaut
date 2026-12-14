package brand

import (
	"strings"
	"testing"
)

func TestVersionFormatting(t *testing.T) {
	origV, origC, origD := Version, Commit, BuildDate
	t.Cleanup(func() {
		Version, Commit, BuildDate = origV, origC, origD
	})

	Version = "0.1.0"
	Commit = "68a6357abcdef1234"
	BuildDate = "2026-12-14T10:00:00Z"

	if got := ShortVersion(); got != "v0.1.0" {
		t.Fatalf("ShortVersion() = %q, want v0.1.0", got)
	}
	if got := DisplayVersion(); got != "v0.1.0" {
		t.Fatalf("DisplayVersion() = %q, want v0.1.0", got)
	}
	if got := CommitShort(); got != "68a6357" {
		t.Fatalf("CommitShort() = %q, want 68a6357", got)
	}
	if got := BuildTime(); got != "2026-12-14T10:00:00Z" {
		t.Fatalf("BuildTime() = %q, want 2026-12-14T10:00:00Z", got)
	}
	full := FullVersionString()
	if !strings.HasPrefix(full, "Kubenaut v0.1.0 (68a6357, 2026-12-14T10:00:00Z, go") {
		t.Fatalf("FullVersionString() = %q", full)
	}

	Version = "dev"
	Commit = "abcdef123456"
	if got := DisplayVersion(); got != "dev (abcdef1)" {
		t.Fatalf("DisplayVersion() for dev = %q, want dev (abcdef1)", got)
	}
}
