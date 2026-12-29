//go:build windows

package backend

import (
	"os"
	"strings"
	"syscall"
)

func isHiddenEntry(fi os.FileInfo, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if fi == nil {
		return false
	}
	if data, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
		return (data.FileAttributes & syscall.FILE_ATTRIBUTE_HIDDEN) != 0
	}
	return false
}
