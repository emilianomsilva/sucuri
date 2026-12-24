//go:build !windows

package backend

import (
	"os"
	"os/exec"
	"strings"
)

func writeClipboardText(text string) bool {
	var cmd *exec.Cmd
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}

func readClipboardText() string {
	try := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if out := try("wl-paste", "--no-newline"); out != "" {
			return out
		}
	}
	if out := try("xclip", "-selection", "clipboard", "-o"); out != "" {
		return out
	}
	if out := try("xsel", "--clipboard", "--output"); out != "" {
		return out
	}
	return ""
}
