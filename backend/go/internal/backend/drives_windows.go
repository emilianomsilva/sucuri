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
	kernel32DLL               = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceExWProc   = kernel32DLL.NewProc("GetDiskFreeSpaceExW")
	getDriveTypeWProc         = kernel32DLL.NewProc("GetDriveTypeW")
	getLogicalDrivesProc      = kernel32DLL.NewProc("GetLogicalDrives")
	getVolumeInformationWProc = kernel32DLL.NewProc("GetVolumeInformationW")
	setErrorModeProc          = kernel32DLL.NewProc("SetErrorMode")
)

const semFailCriticalErrors = 0x0001

func windowsVolumeInfo(root string) (label, fsType string) {
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return "", ""
	}
	volName := make([]uint16, 261)
	fsName := make([]uint16, 261)
	var serial, maxComp, flags uint32
	r, _, _ := getVolumeInformationWProc.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&volName[0])),
		uintptr(len(volName)),
		uintptr(unsafe.Pointer(&serial)),
		uintptr(unsafe.Pointer(&maxComp)),
		uintptr(unsafe.Pointer(&flags)),
		uintptr(unsafe.Pointer(&fsName[0])),
		uintptr(len(fsName)),
	)
	if r == 0 {
		return "", ""
	}
	return syscall.UTF16ToString(volName), syscall.UTF16ToString(fsName)
}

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
	prevMode, _, _ := setErrorModeProc.Call(semFailCriticalErrors)
	defer setErrorModeProc.Call(prevMode)

	mask := windowsDriveMask()
	if mask == 0 {
		return nil, true
	}
	var out []Drive
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := byte('A' + i)
		root := fmt.Sprintf("%c:\\", letter)
		dtype := windowsDriveType(root)
		// Avoid stalling on disconnected optical/network drives when empty.
		if _, err := os.Stat(root); err != nil {
			continue
		}
		free, total, ok := platformDiskSpace(root)
		if !ok {
			continue
		}
		removable := dtype == 2 || dtype == 4 || dtype == 5
		volLabel, fsType := windowsVolumeInfo(root)
		if fsType == "" {
			fsType = "windows"
		}
		name := fmt.Sprintf("Local Disk (%c:)", letter)
		switch dtype {
		case 2:
			name = fmt.Sprintf("Removable Disk (%c:)", letter)
		case 4:
			name = fmt.Sprintf("Network Drive (%c:)", letter)
		case 5:
			name = fmt.Sprintf("CD Drive (%c:)", letter)
		}
		if volLabel != "" {
			name = fmt.Sprintf("%s (%c:)", volLabel, letter)
		}
		out = append(out, Drive{
			Name: name, Path: root, Free: free, Total: total,
			Device: root, FSType: fsType, Removable: removable,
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
