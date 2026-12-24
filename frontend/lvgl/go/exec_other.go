//go:build !windows

package main

import "os/exec"

func prepareSubprocessCmd(cmd *exec.Cmd) {}
