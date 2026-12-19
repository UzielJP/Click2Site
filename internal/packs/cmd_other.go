//go:build !windows

package packs

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
