//go:build !windows

package engine

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
