//go:build !windows

package bridge

import "os/exec"

func hideWindow(_ *exec.Cmd) {}
