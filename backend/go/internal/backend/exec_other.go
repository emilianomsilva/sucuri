//go:build !windows

package backend

import "os/exec"

func prepareCmd(cmd *exec.Cmd) {}

func prepareDetachedCmd(cmd *exec.Cmd) {}
