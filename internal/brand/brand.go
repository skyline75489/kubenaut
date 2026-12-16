package brand

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

// Central application identity and naming.
// Update Name and Slug here to rename the application across the UI, window title,
// system tray, Kubernetes API fieldManager, preferences storage, and temp/config paths.
const (
	// Name is the user-visible application name.
	Name = "Kubenaut"

	// Slug is the lowercase ASCII identifier used for machine-facing paths and IDs.
	Slug = "kubenaut"

	// Repository and licensing metadata.
	RepoURL     = "https://github.com/skyline75489/kubenaut"
	ReleasesURL = RepoURL + "/releases"
	License     = "Apache-2.0"

	// Derived identifiers.
	FieldManager   = Slug
	PrefStorageKey = Slug + ".preferences.v1"
	TrayID         = Slug + "-main-tray"
	TempFilePrefix = Slug + "-"
	KubeconfigDir  = Slug
)

// LogDir returns the per-user directory for diagnostic logs such as crash
// reports. It prefers the OS cache directory, falls back to the user config
// directory, and finally to a slugged temp directory so it never returns "".
func LogDir() string {
	if base, err := os.UserCacheDir(); err == nil && strings.TrimSpace(base) != "" {
		return filepath.Join(base, Slug, "logs")
	}
	if base, err := os.UserConfigDir(); err == nil && strings.TrimSpace(base) != "" {
		return filepath.Join(base, Slug, "logs")
	}
	return filepath.Join(os.TempDir(), Slug+"-logs")
}

// Build-time metadata injected via -ldflags:
//
//	-X github.com/skyline75489/kubenaut/internal/brand.Version=v0.1.0
//	-X github.com/skyline75489/kubenaut/internal/brand.Commit=68a6357
//	-X github.com/skyline75489/kubenaut/internal/brand.BuildDate=2026-12-14T00:00:00Z
var (
	Version   = "dev"
	Commit    = ""
	BuildDate = ""
)

// isGoPseudoVersion reports whether v looks like an auto-generated Go module
// VCS pseudo-version (e.g. "v0.1.1-0.20261214040038-ed2de5004c2c+dirty") rather
// than a real release tag.
func isGoPseudoVersion(v string) bool {
	if strings.HasSuffix(v, "+dirty") {
		return true
	}
	base, _, _ := strings.Cut(v, "+")
	// Pseudo-versions end with "-<14-digit timestamp>-<12+ hex chars>" (or ".<14-digit>-<hex>").
	dash := strings.LastIndexByte(base, '-')
	if dash < 15 {
		return false
	}
	hash := base[dash+1:]
	if len(hash) < 12 {
		return false
	}
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	ts := base[dash-14 : dash]
	for i := 0; i < len(ts); i++ {
		if ts[i] < '0' || ts[i] > '9' {
			return false
		}
	}
	sep := base[dash-15]
	return sep == '.' || sep == '-'
}

// ShortVersion returns the concise release version (e.g. "v0.1.0") or "dev".
func ShortVersion() string {
	v := strings.TrimSpace(Version)
	if v != "" && v != "dev" {
		if v[0] >= '0' && v[0] <= '9' {
			return "v" + v
		}
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		mv := strings.TrimSpace(info.Main.Version)
		if mv != "" && mv != "(devel)" && !isGoPseudoVersion(mv) {
			return mv
		}
	}
	return "dev"
}

// CommitShort returns the abbreviated VCS commit hash (up to 7 hex chars, with
// "-dirty" suffix when built from a modified working tree), or "" if unknown.
func CommitShort() string {
	c := strings.TrimSpace(Commit)
	if c != "" {
		return shortenCommit(c, false)
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		var rev string
		var dirty bool
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				rev = strings.TrimSpace(setting.Value)
			case "vcs.modified":
				dirty = setting.Value == "true"
			}
		}
		if rev != "" {
			return shortenCommit(rev, dirty)
		}
	}
	return ""
}

func shortenCommit(rev string, dirty bool) string {
	if len(rev) > 7 && !strings.Contains(rev, "-") {
		rev = rev[:7]
	}
	if dirty && !strings.HasSuffix(rev, "-dirty") {
		rev += "-dirty"
	}
	return rev
}

// BuildTime returns the build timestamp (RFC3339 / UTC), falling back to VCS commit time.
func BuildTime() string {
	if d := strings.TrimSpace(BuildDate); d != "" {
		return d
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.time" && strings.TrimSpace(setting.Value) != "" {
				return strings.TrimSpace(setting.Value)
			}
		}
	}
	return ""
}

// DisplayVersion returns a human-friendly version label such as "v0.1.0" or "dev (68a6357)".
func DisplayVersion() string {
	sv := ShortVersion()
	if sv != "dev" {
		return sv
	}
	if c := CommitShort(); c != "" {
		return fmt.Sprintf("dev (%s)", c)
	}
	return "dev"
}

// RuntimeInfo returns the Go toolchain version and target OS/architecture.
func RuntimeInfo() string {
	return fmt.Sprintf("%s · %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

// FullVersionString returns a single-line diagnostic version string suitable for
// CLI `-version` output and issue reports.
func FullVersionString() string {
	var parts []string
	if c := CommitShort(); c != "" {
		parts = append(parts, c)
	}
	if d := BuildTime(); d != "" {
		parts = append(parts, d)
	}
	parts = append(parts, runtime.Version(), runtime.GOOS+"/"+runtime.GOARCH)
	return fmt.Sprintf("%s %s (%s)", Name, ShortVersion(), strings.Join(parts, ", "))
}
