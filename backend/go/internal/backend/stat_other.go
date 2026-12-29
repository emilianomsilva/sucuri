//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !windows

package backend

import "os"

func fileTimes(fi os.FileInfo) (modified, accessed, created int64) {
	ms := fi.ModTime().UnixMilli()
	return ms, ms, ms
}

func fileOwnerGroup(fi os.FileInfo) (string, string) { return "", "" }
