//go:build !linux

package backend

import "errors"

func setPTYSize(fd uintptr, cols, rows int64) error { return nil }

func startPTY(id, shell, cwd string, cols, rows int64) (*ptySession, error) {
	return nil, errors.New("PTY is only implemented on Linux in this build")
}

func killProcessGroup(pid int) {}
