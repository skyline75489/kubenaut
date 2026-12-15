//go:build !windows

package kube

import "os/exec"

func configureExecCmd(*exec.Cmd) {}
