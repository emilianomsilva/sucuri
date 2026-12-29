//go:build windows

package backend

import (
	"encoding/binary"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	cfHDrop             = 15
	dropeffectCopy      = 1
	dropeffectMove      = 2
	gmemMoveable        = 0x0002
	gmemZeroInit        = 0x0040
	dropfilesHeaderSize = 20
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	shell32              = syscall.NewLazyDLL("shell32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procRegisterFormatW  = user32.NewProc("RegisterClipboardFormatW")
	procDragQueryFileW   = shell32.NewProc("DragQueryFileW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
)

// ptrFromUintptr restores a pointer returned by GlobalLock from the uintptr
// that Proc.Call exposes without a direct uintptr-to-pointer conversion.
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func preferredDropEffectFormat() uintptr {
	name, err := syscall.UTF16PtrFromString("Preferred DropEffect")
	if err != nil {
		return 0
	}
	r, _, _ := procRegisterFormatW.Call(uintptr(unsafe.Pointer(name)))
	return r
}

func allocGlobal(data []byte) (uintptr, bool) {
	h, _, _ := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(len(data)))
	if h == 0 {
		return 0, false
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		procGlobalFree.Call(h)
		return 0, false
	}
	dst := unsafe.Slice((*byte)(ptrFromUintptr(ptr)), len(data))
	copy(dst, data)
	procGlobalUnlock.Call(h)
	return h, true
}

func buildHDrop(paths []string) []byte {
	var utf16 []uint16
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		u, err := syscall.UTF16FromString(p)
		if err != nil {
			continue
		}
		utf16 = append(utf16, u...)
	}
	if len(utf16) == 0 {
		return nil
	}
	utf16 = append(utf16, 0) // double-NUL terminates the path list
	buf := make([]byte, dropfilesHeaderSize+len(utf16)*2)
	binary.LittleEndian.PutUint32(buf[0:4], dropfilesHeaderSize)
	// pt.x/pt.y and fNC are already zeroed.
	binary.LittleEndian.PutUint32(buf[16:20], 1) // fWide = TRUE
	for i, v := range utf16 {
		binary.LittleEndian.PutUint16(buf[dropfilesHeaderSize+i*2:], v)
	}
	return buf
}

func writeFileClipboard(paths []string, cut bool) bool {
	drop := buildHDrop(paths)
	if len(drop) == 0 {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !openClipboardWithRetry() {
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	hDrop, ok := allocGlobal(drop)
	if !ok {
		return false
	}
	r, _, _ := procSetClipboardData.Call(cfHDrop, hDrop)
	if r == 0 {
		procGlobalFree.Call(hDrop)
		return false
	}
	if effFmt := preferredDropEffectFormat(); effFmt != 0 {
		effect := uint32(dropeffectCopy)
		if cut {
			effect = dropeffectMove
		}
		var effBytes [4]byte
		binary.LittleEndian.PutUint32(effBytes[:], effect)
		if hEff, ok := allocGlobal(effBytes[:]); ok {
			if r, _, _ := procSetClipboardData.Call(effFmt, hEff); r == 0 {
				procGlobalFree.Call(hEff)
			}
		}
	}
	return true
}

func readFileClipboard() ([]string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !openClipboardWithRetry() {
		return nil, false
	}
	defer procCloseClipboard.Call()

	hDrop, _, _ := procGetClipboardData.Call(cfHDrop)
	if hDrop == 0 {
		return nil, false
	}
	count, _, _ := procDragQueryFileW.Call(hDrop, uintptr(0xFFFFFFFF), 0, 0)
	if count == 0 {
		return nil, false
	}
	paths := make([]string, 0, int(count))
	for i := uintptr(0); i < count; i++ {
		n, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		if n == 0 {
			continue
		}
		buf := make([]uint16, int(n)+1)
		got, _, _ := procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if got == 0 {
			continue
		}
		paths = append(paths, syscall.UTF16ToString(buf[:got]))
	}
	cut := false
	if effFmt := preferredDropEffectFormat(); effFmt != 0 {
		hEff, _, _ := procGetClipboardData.Call(effFmt)
		if hEff != 0 {
			if size, _, _ := procGlobalSize.Call(hEff); size >= 4 {
				ptr, _, _ := procGlobalLock.Call(hEff)
				if ptr != 0 {
					effect := *(*uint32)(ptrFromUintptr(ptr))
					cut = (effect & dropeffectMove) != 0
					procGlobalUnlock.Call(hEff)
				}
			}
		}
	}
	return paths, cut
}
