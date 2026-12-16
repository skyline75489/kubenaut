package app

import "runtime"

// isMobileOS returns true when running on Android or iOS.
var isMobileOS = func() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

// interactiveTerminalSupported returns true when the platform supports an
// interactive terminal (VT terminal). It returns false on mobile OSes and on
// platforms/architectures that cannot host a proper terminal.
var interactiveTerminalSupported = func() bool {
	// Darwin (macOS) supports terminals, except iOS.
	if runtime.GOOS == "darwin" {
		return runtime.GOOS != "ios"
	}
	// Linux supports terminals on amd64 and arm64.
	if runtime.GOOS == "linux" {
		return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64"
	}
	// Windows supports terminals on amd64 and arm64.
	if runtime.GOOS == "windows" {
		return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64"
	}
	// All other OSes (including Android, iOS) do not support interactive terminals.
	return false
}

// supportsSystemTray returns true when not on a mobile OS.
func supportsSystemTray() bool { return !isMobileOS() }

// supportsExternalEditors returns true when not on a mobile OS.
func supportsExternalEditors() bool { return !isMobileOS() }

// supportsInteractiveTerminal returns true when an interactive terminal is
// supported on the current platform.
func supportsInteractiveTerminal() bool { return interactiveTerminalSupported() }
