//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !windows

package backend

type syscallStatfs struct {
	Bsize  int64
	Frsize int64
	Blocks int64
	Bavail int64
}

func statfsCall(path string, st *syscallStatfs) error { return nil }
