//go:build !windows

package explorer

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
