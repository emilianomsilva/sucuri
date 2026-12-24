//go:build !windows

package backend

import "os"

func isHiddenEntry(_ os.FileInfo, name string) bool {
	return isHiddenName(name)
}
