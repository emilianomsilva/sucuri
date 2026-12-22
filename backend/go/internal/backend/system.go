package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

type Drive struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Free      uint64 `json:"free"`
	Total     uint64 `json:"total"`
	Device    string `json:"device,omitempty"`
	FSType    string `json:"fstype,omitempty"`
	Removable bool   `json:"removable,omitempty"`
}

type Mountable struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Device    string `json:"device,omitempty"`
	Label     string `json:"label,omitempty"`
	FSType    string `json:"fstype,omitempty"`
	Size      uint64 `json:"size,omitempty"`
	Removable bool   `json:"removable,omitempty"`
}

type SystemState struct {
	s *Server

	drivesMu     sync.Mutex
	mountablesMu sync.Mutex
	drivesCache  []Drive
	driveTime    time.Time
	mntCache     []Mountable
	mntTime      time.Time
	monitorOnce  sync.Once
	lastSig      string
}

func newSystemState(s *Server) *SystemState { return &SystemState{s: s} }

func (ss *SystemState) close() {}

func homeDir() string { return store.HomeDir() }

func xdgUserDirs() map[string]string {
	out := map[string]string{}
	cfgRoot := store.ConfigRoot()
	data, err := os.ReadFile(filepath.Join(cfgRoot, "user-dirs.dirs"))
	if err == nil {
		home := homeDir()
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			kv := strings.SplitN(line, "=", 2)
			if len(kv) != 2 {
				continue
			}
			key := strings.TrimSpace(kv[0])
			val := strings.TrimSpace(kv[1])
			if strings.HasPrefix(key, "XDG_") && strings.HasSuffix(key, "_DIR") {
				val = strings.Trim(val, `"'`)
				val = strings.ReplaceAll(val, "$HOME", home)
				val = strings.ReplaceAll(val, "${HOME}", home)
				if strings.HasPrefix(val, "~/") {
					val = filepath.Join(home, val[2:])
				}
				if val != "" {
					out[key] = val
				}
			}
		}
	}
	home := homeDir()
	defaults := map[string]string{
		"XDG_DESKTOP_DIR":     "Desktop",
		"XDG_DOCUMENTS_DIR":   "Documents",
		"XDG_DOWNLOAD_DIR":    "Downloads",
		"XDG_PICTURES_DIR":    "Pictures",
		"XDG_VIDEOS_DIR":      "Videos",
		"XDG_MUSIC_DIR":       "Music",
		"XDG_TEMPLATES_DIR":   "Templates",
		"XDG_PUBLICSHARE_DIR": "Public",
	}
	for k, def := range defaults {
		if _, ok := out[k]; !ok {
			out[k] = filepath.Join(home, def)
		}
	}
	// Honor xdg-user-dir when available and the file was absent.
	if _, err := os.Stat(filepath.Join(cfgRoot, "user-dirs.dirs")); err != nil {
		for k, name := range map[string]string{
			"XDG_DESKTOP_DIR": "DESKTOP", "XDG_DOCUMENTS_DIR": "DOCUMENTS",
			"XDG_DOWNLOAD_DIR": "DOWNLOAD", "XDG_PICTURES_DIR": "PICTURES",
			"XDG_VIDEOS_DIR": "VIDEOS", "XDG_MUSIC_DIR": "MUSIC", "XDG_TEMPLATES_DIR": "TEMPLATES",
		} {
			if v, err := exec.Command("xdg-user-dir", name).Output(); err == nil {
				if p := strings.TrimSpace(string(v)); p != "" && p != home {
					out[k] = p
				}
			}
		}
	}
	return out
}

func (ss *SystemState) places() []map[string]any {
	dirs := xdgUserDirs()
	home := homeDir()
	type place struct{ key, path string }
	list := []place{
		{"home", home},
		{"desktop", dirs["XDG_DESKTOP_DIR"]},
		{"documents", dirs["XDG_DOCUMENTS_DIR"]},
		{"downloads", dirs["XDG_DOWNLOAD_DIR"]},
		{"starred", "starred://"},
		{"recent", "recent://"},
		{"bookmarks", "bookmarks://"},
		{"trash", "trash://"},
	}
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, map[string]any{"key": p.key, "path": p.path})
	}
	return out
}

// ---------- drives ----------

type lsblkNode struct {
	Name        string      `json:"name"`
	Path        string      `json:"path"`
	FSType      *string     `json:"fstype"`
	Label       *string     `json:"label"`
	Size        uint64      `json:"size"`
	RM          bool        `json:"rm"`
	Mountpoint  *string     `json:"mountpoint"`
	Mountpoints []string    `json:"mountpoints"`
	Type        string      `json:"type"`
	Children    []lsblkNode `json:"children"`
}

func driveIsVirtual(fstype string) bool {
	switch strings.ToLower(fstype) {
	case "autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs", "cpuset",
		"debugfs", "devpts", "devtmpfs", "fusectl", "hugetlbfs", "mqueue", "nsfs",
		"overlay", "pipefs", "proc", "pstore", "ramfs", "rootfs", "securityfs",
		"sockfs", "squashfs", "sysfs", "tmpfs", "tracefs", "swap", "fuse.portal",
		"fuse.gvfsd-fuse":
		return true
	}
	return false
}

func driveIsSystemMount(mp string) bool {
	if mp == "/" {
		return false
	}
	if strings.HasPrefix(mp, "/run/media/") || strings.HasPrefix(mp, "/media/") || strings.HasPrefix(mp, "/mnt/") {
		return false
	}
	prefixes := []string{"/boot", "/snap", "/sys", "/proc", "/dev", "/run", "/var/lib/docker", "/var/lib/containers", "/var/snap", "/etc", "/nix"}
	for _, p := range prefixes {
		if mp == p || strings.HasPrefix(mp, p+"/") {
			return true
		}
	}
	return false
}

func driveName(mp, device, label string) string {
	if mp == "/" {
		return "System (" + device + ")"
	}
	if l := strings.TrimSpace(label); l != "" {
		return l
	}
	base := filepath.Base(mp)
	if base == "/" || base == "." || base == "" {
		return device
	}
	if len(base) > 0 && base[0] >= 'a' && base[0] <= 'z' {
		base = strings.ToUpper(base[:1]) + base[1:]
	}
	return base
}

func statfsTotals(mp string) (uint64, uint64, bool) {
	var total, free uint64
	var st syscallStatfs
	if err := statfsCall(mp, &st); err != nil {
		return 0, 0, false
	}
	bs := uint64(st.Bsize)
	if st.Frsize > 0 {
		bs = uint64(st.Frsize)
	}
	total = uint64(st.Blocks) * bs
	free = uint64(st.Bavail) * bs
	if free > total {
		free = total
	}
	return free, total, total > 0
}

func (ss *SystemState) parseLsblk(data []byte) ([]Drive, []Mountable) {
	var root struct {
		Blockdevices []lsblkNode `json:"blockdevices"`
	}
	if json.Unmarshal(data, &root) != nil {
		return nil, nil
	}
	var drives []Drive
	var mountables []Mountable
	seenMounts := map[string]bool{}
	seenDevices := map[string]bool{}
	seenMountables := map[string]bool{}

	var walk func(nodes []lsblkNode, inheritedRM bool)
	walk = func(nodes []lsblkNode, inheritedRM bool) {
		for _, n := range nodes {
			rm := n.RM || inheritedRM
			dev := n.Path
			if dev == "" && n.Name != "" {
				dev = "/dev/" + n.Name
			}
			fstype := ""
			if n.FSType != nil {
				fstype = *n.FSType
			}
			label := ""
			if n.Label != nil {
				label = *n.Label
			}
			var mps []string
			if n.Mountpoint != nil && *n.Mountpoint != "" && *n.Mountpoint != "[SWAP]" {
				mps = append(mps, *n.Mountpoint)
			}
			for _, mp := range n.Mountpoints {
				if mp != "" && mp != "[SWAP]" {
					mps = append(mps, mp)
				}
			}
			for _, mp := range mps {
				if driveIsVirtual(fstype) || driveIsSystemMount(mp) {
					continue
				}
				if seenMounts[mp] {
					continue
				}
				if strings.HasPrefix(dev, "/dev/") && seenDevices[dev] {
					continue
				}
				free, total, ok := statfsTotals(mp)
				if !ok {
					continue
				}
				seenMounts[mp] = true
				if strings.HasPrefix(dev, "/dev/") {
					seenDevices[dev] = true
				}
				drives = append(drives, Drive{
					Name: driveName(mp, dev, label), Path: mp, Free: free, Total: total,
					Device: dev, FSType: fstype, Removable: rm,
				})
			}
			if len(mps) == 0 && dev != "" && strings.HasPrefix(dev, "/dev/") &&
				(n.Type == "part" || n.Type == "disk") && fstype != "" && !driveIsVirtual(fstype) &&
				!strings.HasPrefix(n.Name, "loop") && !strings.HasPrefix(n.Name, "ram") &&
				!strings.HasPrefix(n.Name, "zram") && !strings.HasPrefix(n.Name, "sr") {
				if !seenMountables[dev] {
					seenMountables[dev] = true
					mountables = append(mountables, Mountable{
						Name: driveName("/"+n.Name, dev, label), Path: dev, Device: dev,
						Label: label, FSType: fstype, Size: n.Size, Removable: rm,
					})
				}
			}
			walk(n.Children, rm)
		}
	}
	walk(root.Blockdevices, false)
	sort.Slice(drives, func(i, j int) bool { return drives[i].Path < drives[j].Path })
	sort.Slice(mountables, func(i, j int) bool { return mountables[i].Path < mountables[j].Path })
	return drives, mountables
}

func (ss *SystemState) collectDrives() ([]Drive, []Mountable) {
	if drives, ok := platformDrives(); ok {
		return drives, nil
	}
	cmd := exec.Command("lsblk", "--json", "-b", "-o", "NAME,PATH,FSTYPE,LABEL,SIZE,RM,MOUNTPOINT,TYPE")
	data, err := cmd.Output()
	if err == nil && len(data) > 0 {
		drives, mountables := ss.parseLsblk(data)
		if drives != nil || mountables != nil {
			return drives, mountables
		}
	}
	// Fallback: parse /proc/self/mountinfo (Linux).
	return parseProcMountinfo(), nil
}

func unescapeMountInfo(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] >= '0' && s[i+1] <= '7' &&
			s[i+2] >= '0' && s[i+2] <= '7' && s[i+3] >= '0' && s[i+3] <= '7' {
			v := (s[i+1]-'0')*64 + (s[i+2]-'0')*8 + (s[i+3] - '0')
			out = append(out, v)
			i += 3
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}

func parseProcMountinfo() []Drive {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var out []Drive
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		sep := -1
		for i := 6; i < len(fields); i++ {
			if fields[i] == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || sep+2 >= len(fields) {
			continue
		}
		mp := unescapeMountInfo(fields[4])
		fstype := fields[sep+1]
		source := fields[sep+2]
		if driveIsVirtual(fstype) || driveIsSystemMount(mp) || seen[mp] {
			continue
		}
		free, total, ok := statfsTotals(mp)
		if !ok {
			continue
		}
		seen[mp] = true
		out = append(out, Drive{
			Name: driveName(mp, source, ""), Path: mp, Free: free, Total: total,
			Device: source, FSType: fstype,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (ss *SystemState) drives(force bool) []Drive {
	ss.drivesMu.Lock()
	defer ss.drivesMu.Unlock()
	now := time.Now()
	if !force && !ss.driveTime.IsZero() && now.Sub(ss.driveTime) < 5*time.Second && ss.drivesCache != nil {
		return append([]Drive(nil), ss.drivesCache...)
	}
	drives, _ := ss.collectDrives()
	if drives == nil {
		drives = []Drive{}
	}
	ss.drivesCache = drives
	ss.driveTime = now
	return append([]Drive(nil), drives...)
}

func (ss *SystemState) mountables(force bool) []Mountable {
	ss.mountablesMu.Lock()
	defer ss.mountablesMu.Unlock()
	now := time.Now()
	if !force && !ss.mntTime.IsZero() && now.Sub(ss.mntTime) < 5*time.Second && ss.mntCache != nil {
		return append([]Mountable(nil), ss.mntCache...)
	}
	_, mnts := ss.collectDrives()
	if mnts == nil {
		mnts = []Mountable{}
	}
	ss.mntCache = mnts
	ss.mntTime = now
	return append([]Mountable(nil), mnts...)
}

func mountInfoSignature() string {
	if sig, ok := platformDriveSignature(); ok {
		return sig
	}
	h := fnv.New64a()
	data, _ := os.ReadFile("/proc/self/mountinfo")
	_, _ = h.Write(data)
	if entries, err := os.ReadDir("/sys/class/block"); err == nil {
		for _, e := range entries {
			_, _ = h.Write([]byte(e.Name()))
		}
	}
	for _, dir := range []string{"/run/media", "/media", "/mnt"} {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				_, _ = h.Write([]byte(dir + "/" + e.Name()))
			}
		}
	}
	return strconv.FormatUint(h.Sum64(), 16)
}

func (ss *SystemState) ensureMonitor() {
	ss.monitorOnce.Do(func() {
		ss.lastSig = mountInfoSignature()
		interval := 1500 * time.Millisecond
		if v := os.Getenv("SUCURI_DRIVES_POLL_MS"); v != "" {
			if ms, err := strconv.Atoi(v); err == nil && ms >= 20 {
				interval = time.Duration(ms) * time.Millisecond
			}
		}
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ss.s.ctx.Done():
					return
				case <-ticker.C:
					sig := mountInfoSignature()
					if sig == ss.lastSig {
						continue
					}
					ss.lastSig = sig
					// A mount changed: emit fresh data.
					drives := ss.drives(true)
					mnts := ss.mountables(true)
					ss.s.emit("system.drives_changed", nil, nil, map[string]any{
						"drives": drives, "mountable": mnts,
					})
				}
			}
		}()
	})
}

func (ss *SystemState) mountDevice(device string) (string, error) {
	if device == "" {
		return "", invalidf("device is required")
	}
	if !strings.HasPrefix(device, "/dev/") {
		device = "/dev/" + device
	}
	cmd := exec.CommandContext(ss.s.ctx, "udisksctl", "mount", "-b", device)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", errf(protocol.ErrIOError, "mount failed: %s", msg)
	}
	// Resolve mounted path.
	mp := ""
	if v, err := exec.CommandContext(ss.s.ctx, "findmnt", "-rn", "-o", "TARGET", "--source", device).Output(); err == nil {
		mp = strings.TrimSpace(strings.Split(string(v), "\n")[0])
	}
	if mp == "" {
		if v, err := exec.CommandContext(ss.s.ctx, "lsblk", "-rn", "-o", "MOUNTPOINT", device).Output(); err == nil {
			for _, line := range strings.Split(string(v), "\n") {
				if p := strings.TrimSpace(line); p != "" {
					mp = p
					break
				}
			}
		}
	}
	ss.driveTime = time.Time{}
	ss.mntTime = time.Time{}
	_ = ss.mountables
	return mp, nil
}

func resolveDeviceForMountpoint(path string) string {
	if strings.HasPrefix(path, "/dev/") {
		return path
	}
	if v, err := exec.Command("findmnt", "-rn", "-o", "SOURCE", path).Output(); err == nil {
		if src := strings.TrimSpace(strings.Split(string(v), "\n")[0]); src != "" {
			return src
		}
	}
	// Match mountpoint from lsblk JSON.
	cmd := exec.Command("lsblk", "--json", "-b", "-o", "PATH,MOUNTPOINT")
	data, err := cmd.Output()
	if err != nil {
		return ""
	}
	var root struct {
		Blockdevices []lsblkNode `json:"blockdevices"`
	}
	if json.Unmarshal(data, &root) != nil {
		return ""
	}
	var find func(nodes []lsblkNode) string
	find = func(nodes []lsblkNode) string {
		for _, n := range nodes {
			if n.Mountpoint != nil && *n.Mountpoint == path {
				return n.Path
			}
			if r := find(n.Children); r != "" {
				return r
			}
		}
		return ""
	}
	return find(root.Blockdevices)
}

func (ss *SystemState) unmount(path string) error {
	if path == "" {
		return invalidf("path is required")
	}
	dev := resolveDeviceForMountpoint(path)
	if dev == "" {
		dev = path
	}
	cmd := exec.CommandContext(ss.s.ctx, "udisksctl", "unmount", "-b", dev)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Fallback to gio.
		if e2 := exec.CommandContext(ss.s.ctx, "gio", "mount", "-u", path).Run(); e2 != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return errf(protocol.ErrIOError, "unmount failed: %s", msg)
		}
	}
	ss.driveTime = time.Time{}
	ss.mntTime = time.Time{}
	return nil
}

func (ss *SystemState) eject(path string) error {
	if path == "" {
		return invalidf("path is required")
	}
	dev := resolveDeviceForMountpoint(path)
	if dev == "" {
		dev = path
	}
	// Unmount first if mounted, then power off.
	_ = ss.unmount(path)
	cmd := exec.CommandContext(ss.s.ctx, "udisksctl", "power-off", "-b", dev)
	if out, err := cmd.CombinedOutput(); err != nil {
		if e2 := exec.CommandContext(ss.s.ctx, "gio", "mount", "-e", dev).Run(); e2 != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return errf(protocol.ErrIOError, "eject failed: %s", msg)
		}
	}
	ss.driveTime = time.Time{}
	ss.mntTime = time.Time{}
	return nil
}

// ---------- placeholders for platform statfs (Linux) ----------
// statfsCall is implemented in statfs_linux.go / statfs_other.go.

// ---------- system dispatch ----------

func (s *Server) dispatchSystem(method string, p Params) (any, error) {
	return s.sysState.dispatch(method, p)
}

// LastStr is a tiny compatibility helper.

func (ss *SystemState) dispatch(method string, p Params) (any, error) {
	s := ss.s
	switch method {
	case "system.home":
		return map[string]any{"path": homeDir()}, nil
	case "system.places":
		return map[string]any{"places": ss.places()}, nil
	case "system.templates_dir":
		return map[string]any{"path": xdgUserDirs()["XDG_TEMPLATES_DIR"]}, nil
	case "system.bookmarks_dir":
		return map[string]any{"path": store.ConfigDir()}, nil
	case "system.get_bookmarks":
		bms := s.store.Bookmarks()
		out := make([]map[string]any, 0, len(bms))
		for _, b := range bms {
			out = append(out, map[string]any{"path": b.Path, "label": b.Label})
		}
		return map[string]any{"bookmarks": out}, nil
	case "system.set_bookmarks":
		var bms []store.Bookmark
		for _, v := range p.Array("bookmarks") {
			m, ok := asMap(v)
			if !ok {
				continue
			}
			path, _ := asString(m["path"])
			label, _ := asString(m["label"])
			if label == "" {
				label, _ = asString(m["name"])
			}
			if path != "" {
				bms = append(bms, store.Bookmark{Path: path, Label: label})
			}
		}
		if err := s.store.SetBookmarks(bms); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "system.drives":
		ss.ensureMonitor()
		return map[string]any{"drives": ss.drives(false)}, nil
	case "system.mountable":
		ss.ensureMonitor()
		return map[string]any{"devices": ss.mountables(false)}, nil
	case "system.mount":
		ss.ensureMonitor()
		dev := p.FirstStr("device", "path")
		mp, err := ss.mountDevice(dev)
		if err != nil {
			return nil, err
		}
		drives := ss.drives(true)
		mnts := ss.mountables(true)
		s.emit("system.drives_changed", nil, nil, map[string]any{"drives": drives, "mountable": mnts})
		return map[string]any{"path": mp, "ok": true}, nil
	case "system.unmount":
		ss.ensureMonitor()
		if err := ss.unmount(p.FirstStr("path", "device")); err != nil {
			return nil, err
		}
		drives := ss.drives(true)
		mnts := ss.mountables(true)
		s.emit("system.drives_changed", nil, nil, map[string]any{"drives": drives, "mountable": mnts})
		return map[string]any{}, nil
	case "system.eject":
		ss.ensureMonitor()
		if err := ss.eject(p.FirstStr("path", "device")); err != nil {
			return nil, err
		}
		drives := ss.drives(true)
		mnts := ss.mountables(true)
		s.emit("system.drives_changed", nil, nil, map[string]any{"drives": drives, "mountable": mnts})
		return map[string]any{}, nil
	case "system.mount_remote":
		uri := p.Str("uri")
		if uri == "" || !strings.Contains(uri, "://") {
			return nil, errf(protocol.ErrInvalidPath, "invalid remote URI")
		}
		cmd := exec.CommandContext(s.ctx, "gio", "mount", uri)
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return nil, errf(protocol.ErrIOError, "mount failed: %s", msg)
		}
		ss.ensureMonitor()
		drives := ss.drives(true)
		mnts := ss.mountables(true)
		s.emit("system.drives_changed", nil, nil, map[string]any{"drives": drives, "mountable": mnts})
		return map[string]any{"ok": true}, nil
	case "system.list_actions":
		return map[string]any{"actions": ss.userActions(p.Str("config_dir"))}, nil
	case "system.run_action":
		actionID := p.FirstStr("action_id", "id")
		if actionID == "" {
			return nil, invalidf("system.run_action requires action_id")
		}
		act, ok := ss.findUserAction(p.Str("config_dir"), actionID)
		if !ok {
			return nil, errf(protocol.ErrNotFound, "unknown user action %q", actionID)
		}
		paths := p.Strings("paths")
		if len(paths) == 0 {
			if single := p.FirstStr("path"); single != "" {
				paths = []string{single}
			}
		}
		if act.Scope == "directory" && len(paths) == 0 {
			paths = []string{homeDir()}
		}
		if act.Scope != "directory" && len(paths) > 0 && act.Scope == "file" {
			filtered := paths[:0]
			for _, path := range paths {
				if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
					filtered = append(filtered, path)
				}
			}
			paths = filtered
			if len(paths) == 0 {
				return nil, invalidf("action %q requires a file selection", actionID)
			}
		}
		command, args := expandActionCommand(act.Command, act.Args, paths)
		okRun := spawnDetachedIn(command, args, p.Str("dir"))
		return map[string]any{"ok": okRun}, nil
	case "system.open_path":
		return ss.openPath(p.Str("path")), nil
	case "system.open_files":
		var paths []string
		for _, v := range p.Array("paths") {
			if str, ok := asString(v); ok && str != "" {
				paths = append(paths, str)
			}
		}
		for _, path := range paths {
			_ = ss.launchOpen(path)
		}
		return map[string]any{}, nil
	case "system.open_terminal":
		dir := p.Str("dir")
		app := p.Str("app")
		if app == "" {
			app = os.Getenv("TERMINAL")
		}
		if app == "" {
			app = "x-terminal-emulator"
		}
		ok := spawnDetached(app, nil, dir)
		return map[string]any{"ok": ok}, nil
	case "system.open_editor":
		path := p.Str("path")
		app := p.FirstStr("app", "editor")
		if app == "" {
			app = os.Getenv("VISUAL")
		}
		if app == "" {
			app = os.Getenv("EDITOR")
		}
		if app == "" {
			return map[string]any{"ok": ss.launchOpen(path)}, nil
		}
		return map[string]any{"ok": spawnDetached(app, []string{path}, "")}, nil
	case "system.run_program":
		path := p.Str("path")
		return map[string]any{"ok": spawnDetached(path, nil, "")}, nil
	case "system.run_program_in_terminal":
		path := p.Str("path")
		app := p.Str("app")
		if app == "" {
			app = os.Getenv("TERMINAL")
		}
		if app == "" {
			app = "x-terminal-emulator"
		}
		return map[string]any{"ok": spawnDetached(app, []string{"-e", path}, "")}, nil
	case "system.open_with":
		return ss.openWithInfo(p.Str("path"))
	case "system.open_with_app":
		path := p.Str("path")
		appID := p.FirstStr("app_id", "app")
		return map[string]any{"ok": ss.launchWithApp(path, appID)}, nil
	case "system.set_default_app":
		mime := p.Str("mime")
		appID := p.FirstStr("app_id", "app")
		cmd := exec.CommandContext(s.ctx, "xdg-mime", "default", appID, mime)
		ok := cmd.Run() == nil
		return map[string]any{"ok": ok}, nil
	case "system.set_wallpaper":
		path := p.Str("path")
		uri := "file://" + path
		ok1 := exec.CommandContext(s.ctx, "gsettings", "set", "org.gnome.desktop.background", "picture-uri", uri).Run() == nil
		ok2 := exec.CommandContext(s.ctx, "gsettings", "set", "org.gnome.desktop.background", "picture-uri-dark", uri).Run() == nil
		return map[string]any{"ok": ok1 || ok2}, nil
	case "system.is_default_manager":
		out, err := exec.CommandContext(s.ctx, "xdg-mime", "query", "default", "inode/directory").Output()
		cur := strings.TrimSpace(string(out))
		return map[string]any{"is_default": err == nil && cur == "sucuri.desktop"}, nil
	case "system.set_default_manager":
		enable := p.Bool("enable", true)
		ok := false
		if enable {
			dir := filepath.Join(store.DataDir(), "applications")
			// DataDir is <data>/sucuri; applications live in <data>/applications.
			dir = filepath.Join(filepath.Dir(store.DataDir()), "applications")
			_ = os.MkdirAll(dir, 0o700)
			content := "[Desktop Entry]\nType=Application\nName=Sucuri\nExec=sucuri %F\nIcon=sucuri\nTerminal=false\nStartupNotify=false\nStartupWMClass=sucuri\nMimeType=inode/directory;\n"
			if err := store.AtomicWrite(filepath.Join(dir, "sucuri.desktop"), []byte(content), 0o644); err == nil {
				ok = exec.CommandContext(s.ctx, "xdg-mime", "default", "sucuri.desktop", "inode/directory").Run() == nil
			}
		} else {
			ok = exec.CommandContext(s.ctx, "xdg-mime", "default", "org.gnome.Nautilus.desktop", "inode/directory").Run() == nil
		}
		return map[string]any{"ok": ok}, nil
	case "system.log_error":
		ss.logError(p.Str("category"), p.Str("message"))
		return map[string]any{}, nil
	case "system.read_log":
		return map[string]any{"text": ss.readLog()}, nil
	case "system.clipboard_write":
		ok := writeClipboard(p.Str("text"), false)
		return map[string]any{"ok": ok}, nil
	case "system.clipboard_write_files":
		var b strings.Builder
		for _, v := range p.Array("paths") {
			if s, ok := asString(v); ok && s != "" {
				b.WriteString("file://")
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
		ok := writeClipboard(b.String(), true)
		return map[string]any{"ok": ok}, nil
	case "system.clipboard_read_text":
		return map[string]any{"text": readClipboard(false)}, nil
	case "system.clipboard_read_files":
		text := readClipboard(true)
		var paths []string
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "file://") {
				paths = append(paths, store.PercentDecode(strings.TrimPrefix(line, "file://")))
			}
		}
		return map[string]any{"paths": paths, "cut": false}, nil
	case "system.clipboard_save_image":
		return nil, errf(protocol.ErrUnsupportedMethod, "system.clipboard_save_image is not supported")
	case "system.set_undo_status":
		return map[string]any{}, nil
	case "system.search_emojis":
		return searchEmojis(p.Str("query"), p.Str("category"), p.Int("limit", 240)), nil
	case "system.exec_args":
		return nil, errf(protocol.ErrUnsupportedMethod, "system.exec_args is not supported")
	default:
		return nil, unsupported(method)
	}
}

// LastStr is a tiny helper used for compatibility keys.
func (p Params) LastStr(key string) string { return p.Str(key) }

type userAction struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Scope   string   `json:"scope,omitempty"`
}

func (ss *SystemState) userActions(configDir string) []userAction {
	if configDir == "" {
		configDir = store.ConfigDir()
	}
	// Look for actions.json in the Sucuri config dir, allowing either
	// {"actions": [...]}, a bare array, or a map keyed by id.
	raw, err := os.ReadFile(filepath.Join(configDir, "actions.json"))
	if err != nil {
		return []userAction{}
	}
	var out []userAction
	var wrapped struct {
		Actions []userAction `json:"actions"`
	}
	if json.Unmarshal(raw, &wrapped) == nil && wrapped.Actions != nil {
		out = wrapped.Actions
	} else if json.Unmarshal(raw, &out) != nil {
		var byID map[string]userAction
		if json.Unmarshal(raw, &byID) == nil {
			for id, a := range byID {
				if a.ID == "" {
					a.ID = id
				}
				out = append(out, a)
			}
		}
	}
	// Also accept the older "user_actions" key.
	if len(out) == 0 {
		var alt struct {
			UserActions []userAction `json:"user_actions"`
		}
		if json.Unmarshal(raw, &alt) == nil {
			out = alt.UserActions
		}
	}
	// Sort for deterministic UI order.
	for i := 0; i < len(out); i++ {
		if out[i].Name == "" {
			out[i].Name = out[i].ID
		}
	}
	return out
}

func (ss *SystemState) findUserAction(configDir, id string) (userAction, bool) {
	for _, a := range ss.userActions(configDir) {
		if a.ID == id {
			return a, true
		}
	}
	return userAction{}, false
}

func expandActionCommand(command string, args []string, paths []string) (string, []string) {
	repl := func(s string) string {
		s = strings.ReplaceAll(s, "{path}", firstOrEmpty(paths))
		s = strings.ReplaceAll(s, "{paths}", strings.Join(paths, " "))
		return s
	}
	command = repl(command)
	out := make([]string, 0, len(args)+len(paths))
	for _, a := range args {
		if a == "{paths}" || a == "{path}" {
			for _, p := range paths {
				out = append(out, p)
			}
			continue
		}
		out = append(out, repl(a))
	}
	return command, out
}

func firstOrEmpty(xs []string) string {
	if len(xs) > 0 {
		return xs[0]
	}
	return ""
}

// spawnDetachedIn launches command with args in dir (or the current directory).
func spawnDetachedIn(command string, args []string, dir string) bool {
	if command == "" {
		return false
	}
	return spawnDetached(command, args, dir)
}

func (ss *SystemState) logError(category, message string) {
	logPath := filepath.Join(store.DataDir(), "error.log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o700)
	line := fmt.Sprintf("%s: %s\n", category, message)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		_, _ = f.WriteString(line)
		_ = f.Close()
	}
}

func (ss *SystemState) readLog() string {
	data, err := os.ReadFile(filepath.Join(store.DataDir(), "error.log"))
	if err != nil {
		return ""
	}
	return string(data)
}

func spawnDetached(program string, args []string, cwd string) bool {
	if program == "" {
		return false
	}
	cmd := exec.Command(program, args...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}

func (ss *SystemState) openPath(path string) map[string]any {
	if path == "" {
		return map[string]any{}
	}
	_ = ss.launchOpen(path)
	return map[string]any{}
}

func (ss *SystemState) launchOpen(path string) bool {
	if path == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		if commandExists("explorer.exe") {
			return spawnDetached("explorer.exe", []string{path}, "")
		}
		return false
	}
	if commandExists("xdg-open") {
		return spawnDetached("xdg-open", []string{path}, "")
	}
	if commandExists("gio") {
		return spawnDetached("gio", []string{"open", path}, "")
	}
	return false
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ---------- desktop application discovery (system.open_with) ----------

type desktopApp struct {
	ID          string
	Name        string
	Exec        string
	MimeTypes   []string
	DesktopFile string
}

func parseDesktopFile(path string) desktopApp {
	app := desktopApp{ID: filepath.Base(path), DesktopFile: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return app
	}
	inEntry := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		if strings.HasPrefix(line, "Name=") && app.Name == "" {
			app.Name = strings.TrimPrefix(line, "Name=")
		} else if strings.HasPrefix(line, "Exec=") && app.Exec == "" {
			app.Exec = strings.TrimPrefix(line, "Exec=")
		} else if strings.HasPrefix(line, "MimeType=") {
			for _, m := range strings.Split(strings.TrimPrefix(line, "MimeType="), ";") {
				if m = strings.TrimSpace(m); m != "" {
					app.MimeTypes = append(app.MimeTypes, m)
				}
			}
		}
	}
	return app
}

func desktopDirs() []string {
	dataHome := filepath.Join(homeDir(), ".local", "share")
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		dataHome = v
	}
	return []string{
		filepath.Join(dataHome, "applications"),
		"/usr/local/share/applications",
		"/usr/share/applications",
	}
}

func (ss *SystemState) findDesktopFile(appID string) string {
	if appID == "" {
		return ""
	}
	if filepath.IsAbs(appID) {
		return appID
	}
	for _, dir := range desktopDirs() {
		for _, name := range []string{appID, appID + ".desktop"} {
			p := filepath.Join(dir, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

func (ss *SystemState) launchWithApp(path, appID string) bool {
	df := ss.findDesktopFile(appID)
	if df != "" {
		if commandExists("gio") {
			if err := exec.CommandContext(ss.s.ctx, "gio", "launch", df, path).Run(); err == nil {
				return true
			}
		}
		if commandExists("gtk-launch") {
			if err := exec.CommandContext(ss.s.ctx, "gtk-launch", strings.TrimSuffix(filepath.Base(df), ".desktop"), path).Run(); err == nil {
				return true
			}
		}
	}
	return ss.launchOpen(path)
}

func queryMime(path string) string {
	if out, err := exec.Command("xdg-mime", "query", "filetype", path).Output(); err == nil {
		if m := strings.TrimSpace(string(out)); m != "" {
			return m
		}
	}
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return "inode/directory"
	}
	if ext := filepath.Ext(path); ext != "" {
		// lightweight fallback table
		switch strings.ToLower(ext) {
		case ".txt", ".md", ".log":
			return "text/plain"
		case ".png":
			return "image/png"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".pdf":
			return "application/pdf"
		case ".zip":
			return "application/zip"
		}
	}
	return "application/octet-stream"
}

func (ss *SystemState) openWithInfo(path string) (map[string]any, error) {
	if path == "" {
		return nil, invalidf("path is required")
	}
	mime := queryMime(path)
	defaultID := ""
	if out, err := exec.CommandContext(ss.s.ctx, "xdg-mime", "query", "default", mime).Output(); err == nil {
		defaultID = strings.TrimSpace(string(out))
	}
	var apps []desktopApp
	for _, dir := range desktopDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			app := parseDesktopFile(filepath.Join(dir, e.Name()))
			if app.Name == "" {
				continue
			}
			exact, wildcard := false, false
			for _, mt := range app.MimeTypes {
				if mt == mime {
					exact = true
				}
				if strings.HasSuffix(mt, "/*") && strings.HasPrefix(mime, strings.TrimSuffix(mt, "*")) {
					wildcard = true
				}
			}
			if exact || wildcard {
				apps = append(apps, app)
			}
		}
	}
	sort.SliceStable(apps, func(i, j int) bool {
		ei, ej := containsStr(apps[i].MimeTypes, mime), containsStr(apps[j].MimeTypes, mime)
		if ei != ej {
			return ei
		}
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})
	outApps := make([]map[string]any, 0, len(apps))
	seen := map[string]bool{}
	for _, a := range apps {
		if seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		exact := containsStr(a.MimeTypes, mime)
		wild := false
		for _, mt := range a.MimeTypes {
			if strings.HasSuffix(mt, "/*") && strings.HasPrefix(mime, strings.TrimSuffix(mt, "*")) {
				wild = true
			}
		}
		outApps = append(outApps, map[string]any{
			"id": a.ID, "name": a.Name, "default": a.ID == defaultID, "recommended": exact || wild,
		})
	}
	return map[string]any{"mime": mime, "apps": outApps}, nil
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ---------- clipboard ----------

func writeClipboard(text string, files bool) bool {
	if runtime.GOOS == "windows" {
		if files {
			return false
		}
		cmd := exec.Command("clip.exe")
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			cmd = exec.Command("clip")
			cmd.Stdin = strings.NewReader(text)
			return cmd.Run() == nil
		}
		return true
	}
	useWayland := os.Getenv("WAYLAND_DISPLAY") != ""
	var cmd *exec.Cmd
	if useWayland {
		args := []string{}
		if files {
			args = append(args, "--type", "text/uri-list")
		}
		cmd = exec.Command("wl-copy", args...)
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

func readClipboard(files bool) string {
	if runtime.GOOS == "windows" {
		if files {
			return ""
		}
		out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
			"[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-Clipboard -Raw").Output()
		if err != nil {
			return ""
		}
		return strings.TrimRight(string(out), "\r\n")
	}
	try := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
	if files {
		if out := try("wl-paste", "--type", "text/uri-list", "--no-newline"); out != "" {
			return out
		}
		return try("xclip", "-selection", "clipboard", "-t", "text/uri-list", "-o")
	}
	if out := try("wl-paste", "--no-newline"); out != "" {
		return out
	}
	return try("xclip", "-selection", "clipboard", "-o")
}

var _ = bytes.MinRead
var _ = context.Background
var _ = errors.Is
var _ = io.EOF
