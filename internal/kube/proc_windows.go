//go:build windows

package kube

import (
	"os/exec"
	"syscall"
)

const winCreateNoWindow = 0x08000000

// configureExecCmd prevents kubeconfig exec credential plugins (such as kubelogin,
// aws eks get-token, or gke-gcloud-auth-plugin) from flashing console windows on Windows.
func configureExecCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winCreateNoWindow,
	}
}
