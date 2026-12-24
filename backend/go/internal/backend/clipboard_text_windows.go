//go:build windows

package backend

import (
	"encoding/binary"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const cfUnicodeText = 13

var (
	procGetActiveWindow     = user32.NewProc("GetActiveWindow")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGlobalSize          = kernel32.NewProc("GlobalSize")
)

func clipboardOwnerHWND() uintptr {
	if h, _, _ := procGetActiveWindow.Call(); h != 0 {
		return h
	}
	if h, _, _ := procGetForegroundWindow.Call(); h != 0 {
		return h
	}
	return 0
}

func openClipboardWithRetry() bool {
	hwnd := clipboardOwnerHWND()
	for i := 0; i < 5; i++ {
		if r, _, _ := procOpenClipboard.Call(hwnd); r != 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func writeClipboardText(text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	raw := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(raw[i*2:], v)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !openClipboardWithRetry() {
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	h, ok := allocGlobal(raw)
	if !ok {
		return false
	}
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h)
		return false
	}
	return true
}

func readClipboardText() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !openClipboardWithRetry() {
		return ""
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	size, _, _ := procGlobalSize.Call(h)
	if size < 2 {
		return ""
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(h)
	n := int(size / 2)
	u16 := unsafe.Slice((*uint16)(ptrFromUintptr(ptr)), n)
	return syscall.UTF16ToString(u16)
}
