//go:build !windows

package app

import "os/exec"

func configureExternalEditorCmd(_ *exec.Cmd) {}
