//go:build windows

package backend

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL             = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceExWProc = kernel32DLL.NewProc("GetDiskFreeSpaceExW")
	getDriveTypeWProc       = kernel32DLL.NewProc("GetDriveTypeW")
	getLogicalDrivesProc    = kernel32DLL.NewProc("GetLogicalDrives")
)

func platformDiskSpace(path string) (free uint64, total uint64, ok bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, false
	}
	var avail, totalBytes, totalFree uint64
	r1, _, _ := getDiskFreeSpaceExWProc.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 || totalBytes == 0 {
		return 0, 0, false
	}
	if avail > totalBytes {
		avail = totalBytes
	}
	return avail, totalBytes, true
}

func windowsDriveType(root string) uint32 {
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return 0
	}
	r, _, _ := getDriveTypeWProc.Call(uintptr(unsafe.Pointer(p)))
	return uint32(r)
}

func windowsDriveMask() uint32 {
	r, _, _ := getLogicalDrivesProc.Call()
	return uint32(r)
}

func platformDrives() ([]Drive, bool) {
	mask := windowsDriveMask()
	var out []Drive
	for i := 0; i < 26; i++ {
		if mask != 0 && mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := byte('A' + i)
		root := fmt.Sprintf("%c:\\", letter)
		if _, err := os.Stat(root); err != nil {
			continue
		}
		free, total, ok := platformDiskSpace(root)
		if !ok {
			continue
		}
		dtype := windowsDriveType(root)
		removable := dtype == 2 || dtype == 4 || dtype == 5
		name := fmt.Sprintf("Local Disk (%c:)", letter)
		switch dtype {
		case 2:
			name = fmt.Sprintf("Removable Disk (%c:)", letter)
		case 4:
			name = fmt.Sprintf("Network Drive (%c:)", letter)
		case 5:
			name = fmt.Sprintf("CD Drive (%c:)", letter)
		}
		out = append(out, Drive{
			Name: name, Path: root, Free: free, Total: total,
			Device: root, FSType: "windows", Removable: removable,
		})
	}
	return out, true
}

func platformDriveSignature() (string, bool) {
	mask := windowsDriveMask()
	var b strings.Builder
	fmt.Fprintf(&b, "%x", mask)
	return b.String(), true
}
