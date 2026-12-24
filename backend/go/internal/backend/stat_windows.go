//go:build windows

package backend

import (
	"os"
	"syscall"
)

func fileTimes(fi os.FileInfo) (modified, accessed, created int64) {
	mod := fi.ModTime().UnixMilli()
	acc, cre := mod, mod
	if data, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
		if t := data.LastWriteTime.Nanoseconds(); t > 0 {
			mod = t / 1e6
		}
		if t := data.LastAccessTime.Nanoseconds(); t > 0 {
			acc = t / 1e6
		}
		if t := data.CreationTime.Nanoseconds(); t > 0 {
			cre = t / 1e6
		}
	}
	return mod, acc, cre
}

func fileOwnerGroup(fi os.FileInfo) (string, string) { return "", "" }
