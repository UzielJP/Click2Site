//go:build !windows

package scaffold

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
