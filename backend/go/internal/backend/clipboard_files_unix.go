//go:build !windows

package backend

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

func clipboardReadCommand(timeout time.Duration, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func readClipboardMime(mime string) string {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if out := clipboardReadCommand(750*time.Millisecond, "wl-paste", "--type", mime, "--no-newline"); out != "" {
			return out
		}
	}
	if out := clipboardReadCommand(750*time.Millisecond, "wl-paste", "--type", mime, "--no-newline"); out != "" {
		return out
	}
	return clipboardReadCommand(750*time.Millisecond, "xclip", "-selection", "clipboard", "-t", mime, "-o")
}

func readFileClipboard() ([]string, bool) {
	if out := readClipboardMime("x-special/gnome-copied-files"); strings.TrimSpace(out) != "" {
		if cut, ok := clipboardGNOMECut(out); ok {
			if paths := parseClipboardURIs(out); len(paths) > 0 {
				return paths, cut
			}
		}
	}
	if out := readClipboardMime("text/uri-list"); strings.TrimSpace(out) != "" {
		if paths := parseClipboardURIs(out); len(paths) > 0 {
			return paths, false
		}
	}
	return nil, false
}

func writeFileClipboard(paths []string, cut bool) bool {
	uris := filePathsToList(paths)
	if strings.TrimSpace(uris) == "" {
		return false
	}
	// GNOME file managers use x-special/gnome-copied-files to carry the
	// copy/cut intent. Publish it alongside text/uri-list where the platform
	// clipboard tool allows it; otherwise the URI list still works for copy.
	writeURIList := func(text string) bool {
		var cmd *exec.Cmd
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			cmd = exec.Command("wl-copy", "--type", "text/uri-list")
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard", "-t", "text/uri-list")
		}
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Start(); err != nil {
			return false
		}
		go func() { _ = cmd.Wait() }()
		return true
	}
	if writeURIList(uris) {
		return true
	}
	// xclip normally succeeds; this is a final fallback for clipboard tools
	// that do not accept an explicit target.
	var cmd *exec.Cmd
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = strings.NewReader(uris)
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	_ = cut
	return true
}
