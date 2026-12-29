//go:build linux || darwin || freebsd || openbsd || netbsd

package backend

import "syscall"

type syscallStatfs = syscall.Statfs_t

func statfsCall(path string, st *syscallStatfs) error {
	return syscall.Statfs(path, st)
}
