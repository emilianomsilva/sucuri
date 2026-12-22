package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func isURLPath(p string) bool {
	return strings.Contains(p, "://")
}

func isLocalAbsPath(p string) bool {
	return p != "" && !isURLPath(p) && filepath.IsAbs(p)
}

func isFilesystemRoot(p string) bool {
	if p == "" {
		return false
	}
	clean := filepath.Clean(p)
	return filepath.Dir(clean) == clean
}

func defaultRootPath() string {
	if runtime.GOOS == "windows" {
		if vol := filepath.VolumeName(os.TempDir()); vol != "" {
			return vol + string(filepath.Separator)
		}
		return `C:\`
	}
	return "/"
}

func localPathTitle(p string) string {
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if isFilesystemRoot(clean) {
		if vol := filepath.VolumeName(clean); vol != "" {
			return vol + string(filepath.Separator)
		}
		return clean
	}
	base := filepath.Base(clean)
	if base == "." || base == string(filepath.Separator) {
		return clean
	}
	return base
}

func urlPathTitle(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndexAny(p, "/:"); i >= 0 && i+1 < len(p) {
		return p[i+1:]
	}
	if p != "" {
		return p
	}
	return "Home"
}

func pathTitle(p string) string {
	if p == "" {
		return "Home"
	}
	if isURLPath(p) {
		return urlPathTitle(p)
	}
	return localPathTitle(p)
}
