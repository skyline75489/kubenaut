//go:build windows

package kube

import (
	"os/exec"
	"testing"
)

func TestConfigureExecCmdSetsCreateNoWindow(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "echo", "ok")
	configureExecCmd(cmd)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&winCreateNoWindow == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag on Windows exec command, got %+v", cmd.SysProcAttr)
	}
}
