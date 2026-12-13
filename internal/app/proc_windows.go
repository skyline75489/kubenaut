//go:build windows

package app

import (
	"os/exec"
	"syscall"
)

const winCreateNoWindow = 0x08000000

// configureExternalEditorCmd prevents CLI shims (like code.cmd or zed.exe) from
// flashing a blank console window on Windows while leaving GUI windows visible.
func configureExternalEditorCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winCreateNoWindow,
	}
}
