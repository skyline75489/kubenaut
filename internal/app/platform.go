package app

import "runtime"

// isMobileOS returns true when running on Android or iOS.
var isMobileOS = func() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

// interactiveTerminalSupported returns true when a published libghostty-vt
// artifact exists for the platform and architecture.
var interactiveTerminalSupported = func() bool {
	return terminalSupportedFor(runtime.GOOS, runtime.GOARCH)
}

func terminalSupportedFor(goos, goarch string) bool {
	switch goos {
	case "darwin":
		return true
	case "android", "linux", "windows":
		return goarch == "amd64" || goarch == "arm64"
	case "ios":
		// The device and Apple Silicon simulator both use arm64.
		return goarch == "arm64"
	default:
		return false
	}
}

// supportsSystemTray returns true when not on a mobile OS.
func supportsSystemTray() bool { return !isMobileOS() }

// supportsExternalEditors returns true when not on a mobile OS.
func supportsExternalEditors() bool { return !isMobileOS() }

// supportsInteractiveTerminal returns true when an interactive terminal is
// supported on the current platform.
func supportsInteractiveTerminal() bool { return interactiveTerminalSupported() }
