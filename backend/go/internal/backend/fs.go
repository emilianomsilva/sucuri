package backend

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

// FSState holds per-worker filesystem state (currently stateless; metadata is
// owned by store.Store).
type FSState struct {
	s *Server
}

func newFSState(s *Server) *FSState { return &FSState{s: s} }

type Entry struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	IsDir        bool     `json:"isDir"`
	IsHidden     bool     `json:"isHidden"`
	Size         uint64   `json:"size"`
	Modified     int64    `json:"modified"`
	Created      int64    `json:"created"`
	Accessed     int64    `json:"accessed"`
	Mode         string   `json:"mode"`
	Owner        string   `json:"owner"`
	Group        string   `json:"group"`
	LinkTarget   string   `json:"linkTarget,omitempty"`
	Extension    string   `json:"extension"`
	Emoji        string   `json:"emoji,omitempty"`
	Starred      bool     `json:"starred,omitempty"`
	Emblems      []string `json:"emblems,omitempty"`
	OriginalPath string   `json:"originalPath,omitempty"`
}

func extensionOf(name string) string {
	base := filepath.Base(name)
	dot := strings.LastIndexByte(base, '.')
	if dot >= 0 && dot+1 < len(base) {
		return base[dot+1:]
	}
	return ""
}

func isHiddenName(name string) bool {
	return strings.HasPrefix(name, ".")
}

func entryFromFileInfo(full, name string, fi os.FileInfo, st *store.Store, starred map[string]bool) Entry {
	mod, acc, cre := fileTimes(fi)
	owner, group := fileOwnerGroup(fi)
	ext := extensionOf(name)
	e := Entry{
		Name:      name,
		Path:      full,
		IsDir:     fi.IsDir(),
		IsHidden:  isHiddenEntry(fi, name),
		Modified:  mod,
		Created:   cre,
		Accessed:  acc,
		Mode:      modeString(fi.Mode()),
		Owner:     owner,
		Group:     group,
		Extension: ext,
		Emoji:     st.Emoji(full),
		Starred:   starred[full],
		Emblems:   st.Emblems(full),
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		e.Size = 0
		if target, err := os.Readlink(full); err == nil {
			e.LinkTarget = target
		}
		// Match the existing backend/UI behaviour: a symlink to a directory
		// is navigable like a directory, while still reporting l-mode.
		if st, err := os.Stat(full); err == nil && st.IsDir() {
			e.IsDir = true
		}
	} else if fi.Mode().IsRegular() {
		e.Size = uint64(fi.Size())
	}
	return e
}

func (st *FSState) entryForPath(full string, starred map[string]bool) (Entry, error) {
	fi, err := os.Lstat(full)
	if err != nil {
		return Entry{}, err
	}
	return entryFromFileInfo(full, filepath.Base(full), fi, st.s.store, starred), nil
}

func isFilesystemRoot(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.Clean(path)
	return filepath.Dir(clean) == clean
}

func isVirtualPath(path string) bool {
	switch strings.TrimRight(path, "/\\") {
	case "starred:", "trash:", "recent:", "bookmarks:", "starred", "trash", "recent", "bookmarks":
		return true
	}
	return path == "starred://" || path == "recent://" || path == "bookmarks://" ||
		strings.HasPrefix(path, "trash://") || strings.HasPrefix(path, "starred://") ||
		strings.HasPrefix(path, "recent://") || strings.HasPrefix(path, "bookmarks://")
}

func virtualRoot(path string) string {
	switch {
	case strings.HasPrefix(path, "trash://"):
		return "trash://"
	case strings.HasPrefix(path, "starred://"):
		return "starred://"
	case strings.HasPrefix(path, "recent://"):
		return "recent://"
	case strings.HasPrefix(path, "bookmarks://"):
		return "bookmarks://"
	}
	return ""
}

func sortEntries(entries []Entry, sortBy string, sortOrder string, foldersFirst bool) {
	desc := false
	switch strings.ToLower(sortOrder) {
	case "desc", "descending", "1":
		desc = true
	}
	less := func(a, b Entry) bool {
		if foldersFirst && a.IsDir != b.IsDir {
			return a.IsDir
		}
		var cmp int
		switch sortBy {
		case "size":
			if a.Size < b.Size {
				cmp = -1
			} else if a.Size > b.Size {
				cmp = 1
			}
		case "modified", "date":
			if a.Modified < b.Modified {
				cmp = -1
			} else if a.Modified > b.Modified {
				cmp = 1
			}
		case "created":
			if a.Created < b.Created {
				cmp = -1
			} else if a.Created > b.Created {
				cmp = 1
			}
		case "accessed":
			if a.Accessed < b.Accessed {
				cmp = -1
			} else if a.Accessed > b.Accessed {
				cmp = 1
			}
		case "type":
			cmp = strings.Compare(strings.ToLower(a.Extension), strings.ToLower(b.Extension))
		case "owner":
			cmp = strings.Compare(a.Owner, b.Owner)
		case "group":
			cmp = strings.Compare(a.Group, b.Group)
		case "permissions":
			cmp = strings.Compare(a.Mode, b.Mode)
		default:
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			if cmp == 0 {
				cmp = strings.Compare(a.Name, b.Name)
			}
		}
		if cmp == 0 {
			cmp = strings.Compare(a.Path, b.Path)
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	}
	sort.SliceStable(entries, func(i, j int) bool { return less(entries[i], entries[j]) })
}

func parseSortSpec(opts Params) (string, string, bool) {
	sortBy := "name"
	sortOrder := "asc"
	switch v := opts["sortBy"].(type) {
	case string:
		if v != "" {
			sortBy = strings.ToLower(v)
		}
	case json.Number:
		if n, err := v.Int64(); err == nil {
			names := []string{"name", "size", "modified", "type", "created", "accessed", "owner", "group", "permissions", "link"}
			if int(n) >= 0 && int(n) < len(names) {
				sortBy = names[n]
			}
		}
	}
	switch v := opts["sortOrder"].(type) {
	case string:
		if strings.EqualFold(v, "desc") || v == "1" {
			sortOrder = "desc"
		} else if strings.EqualFold(v, "asc") || v == "0" {
			sortOrder = "asc"
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n == 1 {
			sortOrder = "desc"
		}
	}
	return sortBy, sortOrder, opts.Bool("sortFoldersFirst", true)
}

func (st *FSState) list(path string, opts Params) (map[string]any, error) {
	if path == "" {
		return nil, invalidf("fs.list requires path")
	}
	showHidden := opts.Bool("showHidden", false)
	sortBy, sortOrder, foldersFirst := parseSortSpec(opts)
	starred := map[string]bool{}
	for _, p := range st.s.store.Starred() {
		starred[p] = true
	}

	var entries []Entry
	if root := virtualRoot(path); root != "" {
		switch root {
		case "starred://":
			entries = st.listingForPaths(st.s.store.Starred(), starred)
		case "recent://":
			entries = st.listingForPaths(st.s.store.Recent(), starred)
		case "bookmarks://":
			bm := st.s.store.Bookmarks()
			paths := make([]string, 0, len(bm))
			for _, b := range bm {
				paths = append(paths, b.Path)
			}
			entries = st.listingForPaths(paths, starred)
		case "trash://":
			entries = st.trashEntries(starred)
		}
		// Virtual listings are not affected by hidden filtering of entries
		// whose real name starts with a dot unless showHidden is off and the
		// user explicitly asked to hide hidden files.
		if !showHidden {
			filtered := entries[:0]
			for _, e := range entries {
				if !e.IsHidden {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		}
		sortEntries(entries, sortBy, sortOrder, foldersFirst)
		return listingResult(path, entries), nil
	}

	if strings.Contains(path, "://") && !strings.HasPrefix(path, "file://") {
		return listingResult(path, nil), nil
	}
	if strings.HasPrefix(path, "file://") {
		if decoded, ok := clipboardFileURIToPath(path); ok {
			path = decoded
		} else {
			path = store.PercentDecode(strings.TrimPrefix(path, "file://"))
		}
	}
	dirEntries, err := os.ReadDir(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errf(protocol.ErrNotFound, "%v", err)
		}
		return nil, err
	}
	entries = make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		full := filepath.Join(path, name)
		fi, err := de.Info()
		if err != nil {
			// The entry may have vanished or its parent is a FUSE mount that
			// rejects stat; skip it rather than failing the whole listing.
			continue
		}
		hidden := isHiddenEntry(fi, name)
		if hidden && !showHidden {
			continue
		}
		e := entryFromFileInfo(full, name, fi, st.s.store, starred)
		entries = append(entries, e)
	}
	sortEntries(entries, sortBy, sortOrder, foldersFirst)
	return listingResult(path, entries), nil
}

func listingResult(path string, entries []Entry) map[string]any {
	fileCount, dirCount := 0, 0
	var directBytes int64
	for _, e := range entries {
		if e.IsDir {
			dirCount++
		} else {
			fileCount++
			directBytes += int64(e.Size)
		}
	}
	if entries == nil {
		entries = []Entry{}
	}
	return map[string]any{
		"path":        path,
		"entries":     entries,
		"fileCount":   fileCount,
		"dirCount":    dirCount,
		"directBytes": directBytes,
	}
}

func (st *FSState) listingForPaths(paths []string, starred map[string]bool) []Entry {
	out := make([]Entry, 0, len(paths))
	seen := make(map[string]bool)
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		if strings.Contains(p, "://") && !strings.HasPrefix(p, "file://") {
			continue
		}
		seen[p] = true
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		out = append(out, entryFromFileInfo(p, filepath.Base(p), fi, st.s.store, starred))
	}
	return out
}

// ---------- trash ----------

func trashBaseDir() string {
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "Trash")
	}
	return filepath.Join(store.HomeDir(), ".local", "share", "Trash")
}

type trashInfo struct {
	Original string
	Deleted  string
}

func trashInfoPath(trashPath string) string {
	name := filepath.Base(trashPath)
	return filepath.Join(trashBaseDir(), "info", name+".trashinfo")
}

func readTrashInfo(trashPath string) trashInfo {
	var ti trashInfo
	data, err := os.ReadFile(trashInfoPath(trashPath))
	if err != nil {
		return ti
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Path=") {
			ti.Original = store.PercentDecode(strings.TrimPrefix(line, "Path="))
			if !filepath.IsAbs(ti.Original) {
				ti.Original = filepath.Join(store.HomeDir(), ti.Original)
			}
		} else if strings.HasPrefix(line, "DeletionDate=") {
			ti.Deleted = strings.TrimPrefix(line, "DeletionDate=")
		}
	}
	return ti
}

func (st *FSState) trashEntries(starred map[string]bool) []Entry {
	filesDir := filepath.Join(trashBaseDir(), "files")
	des, err := os.ReadDir(filesDir)
	if err != nil {
		return nil
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		full := filepath.Join(filesDir, de.Name())
		fi, err := de.Info()
		if err != nil {
			continue
		}
		e := entryFromFileInfo(full, de.Name(), fi, st.s.store, starred)
		ti := readTrashInfo(full)
		e.OriginalPath = ti.Original
		if e.IsDir {
			e.Size = 0
		}
		// Mark entries as hidden only by their actual name; trash lists
		// everything so users can restore/empty dotfiles too.
		e.IsHidden = false
		out = append(out, e)
	}
	return out
}

func (st *FSState) trashPath(path string) error {
	if path == "" || isFilesystemRoot(path) {
		return invalidf("cannot trash root")
	}
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	base := trashBaseDir()
	filesDir := filepath.Join(base, "files")
	infoDir := filepath.Join(base, "info")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return err
	}
	name := filepath.Base(path)
	dst := ""
	for n := 1; n <= 10000; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)", name, n)
		}
		candidatePath := filepath.Join(filesDir, candidate)
		if _, err := os.Lstat(candidatePath); errors.Is(err, os.ErrNotExist) {
			dst = candidatePath
			break
		}
	}
	if dst == "" {
		return errf(protocol.ErrAlreadyExists, "trash is full")
	}
	if err := movePath(path, dst); err != nil {
		return err
	}
	info := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		store.PercentEncodePath(path),
		time.Now().Format("2006-01-02T15:04:05"))
	if err := store.AtomicWrite(filepath.Join(infoDir, filepath.Base(dst)+".trashinfo"), []byte(info), 0o600); err != nil {
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func hasPathPrefix(p, prefix string) bool {
	if runtime.GOOS == "windows" {
		return strings.HasPrefix(strings.ToLower(p), strings.ToLower(prefix))
	}
	return strings.HasPrefix(p, prefix)
}

func (st *FSState) resolveTrashEntry(path string) (trashPath string, ti trashInfo, err error) {
	filesDir := filepath.Join(trashBaseDir(), "files")
	if hasPathPrefix(path, filesDir+string(filepath.Separator)) || samePath(filepath.Dir(path), filesDir) {
		if _, e := os.Lstat(path); e == nil {
			return path, readTrashInfo(path), nil
		}
	}
	// Allow passing the trashed basename.
	candidate := filepath.Join(filesDir, filepath.Base(path))
	if _, e := os.Lstat(candidate); e == nil {
		return candidate, readTrashInfo(candidate), nil
	}
	return "", trashInfo{}, errf(protocol.ErrNotFound, "trash entry not found: %s", path)
}

func (st *FSState) restoreTrashEntry(path string) error {
	src, ti, err := st.resolveTrashEntry(path)
	if err != nil {
		return err
	}
	original := ti.Original
	if original == "" || isFilesystemRoot(original) {
		return invalidf("missing trash metadata for %s", filepath.Base(src))
	}
	if err := os.MkdirAll(filepath.Dir(original), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(original); err == nil {
		return errf(protocol.ErrAlreadyExists, "destination already exists: %s", original)
	}
	if err := movePath(src, original); err != nil {
		return err
	}
	_ = os.Remove(trashInfoPath(src))
	return nil
}

func (st *FSState) emptyTrash() error {
	base := trashBaseDir()
	filesDir := filepath.Join(base, "files")
	infoDir := filepath.Join(base, "info")
	des, err := os.ReadDir(filesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, de := range des {
		if err := removeRecursive(filepath.Join(filesDir, de.Name())); err != nil {
			return err
		}
	}
	infoDes, err := os.ReadDir(infoDir)
	if err == nil {
		for _, de := range infoDes {
			_ = os.RemoveAll(filepath.Join(infoDir, de.Name()))
		}
	}
	_ = os.MkdirAll(filesDir, 0o700)
	_ = os.MkdirAll(infoDir, 0o700)
	return nil
}

// ---------- mutations ----------

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if fi, err := os.Stat(src); err == nil {
		_ = os.Chtimes(dst, time.Now(), fi.ModTime())
	}
	return nil
}

func copyEntry(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		_ = os.Remove(dst)
		return os.Symlink(target, dst)
	}
	if fi.IsDir() {
		if err := os.MkdirAll(dst, fi.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range entries {
			if err := copyEntry(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	return copyFile(src, dst, fi.Mode())
}

func movePath(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyEntry(src, dst); err != nil {
		return err
	}
	return removeRecursive(src)
}

func removeRecursive(path string) error {
	if path == "" || isFilesystemRoot(path) {
		return invalidf("refusing to remove %q", path)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, de := range entries {
			if err := removeRecursive(filepath.Join(path, de.Name())); err != nil {
				return err
			}
		}
		return os.Remove(path)
	}
	return os.Remove(path)
}

// resolveUIDGID resolves numeric or named owner/group values. An empty value
// leaves the corresponding id unchanged (-1).
func resolveUIDGID(owner, group string) (int, int, error) {
	uid, gid := -1, -1
	if owner = strings.TrimSpace(owner); owner != "" {
		if n, err := strconv.Atoi(owner); err == nil {
			uid = n
		} else {
			u, err := user.Lookup(owner)
			if err != nil {
				return -1, -1, invalidf("unknown user %q", owner)
			}
			n, err := strconv.Atoi(u.Uid)
			if err != nil {
				return -1, -1, invalidf("invalid uid for %q", owner)
			}
			uid = n
			if group == "" {
				if ng, err := strconv.Atoi(u.Gid); err == nil {
					gid = ng
				}
			}
		}
	}
	if group = strings.TrimSpace(group); group != "" {
		if n, err := strconv.Atoi(group); err == nil {
			gid = n
		} else {
			g, err := user.LookupGroup(group)
			if err != nil {
				return -1, -1, invalidf("unknown group %q", group)
			}
			n, err := strconv.Atoi(g.Gid)
			if err != nil {
				return -1, -1, invalidf("invalid gid for %q", group)
			}
			gid = n
		}
	}
	return uid, gid, nil
}

func (st *FSState) mutate(p Params) (map[string]any, error) {
	kind := p.FirstStr("kind")
	path := p.Str("path")
	target := p.Str("target")
	targetName := p.FirstStr("target_name", "targetName")
	recursive := p.Bool("recursive", false)
	if targetName == "" {
		targetName = target
	}

	joinName := func(dir, name string) string {
		if name == "" {
			return dir
		}
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(dir, name)
	}

	var err error
	switch kind {
	case "mkdir":
		dest := joinName(path, targetName)
		err = os.MkdirAll(dest, 0o755)
	case "mkfile":
		dest := joinName(path, targetName)
		if _, statErr := os.Lstat(dest); statErr == nil {
			err = errf(protocol.ErrAlreadyExists, "file already exists: %s", dest)
		} else if e := os.MkdirAll(filepath.Dir(dest), 0o755); e != nil {
			err = e
		} else {
			var f *os.File
			f, err = os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err == nil {
				_ = f.Close()
			}
		}
	case "rename":
		if path == "" || targetName == "" {
			return nil, invalidf("rename requires path and target")
		}
		dest := targetName
		if !filepath.IsAbs(dest) && !strings.ContainsAny(dest, `/\`) {
			dest = filepath.Join(filepath.Dir(path), targetName)
		}
		err = os.Rename(path, dest)
	case "trash":
		err = st.trashPath(path)
	case "restore":
		err = st.restoreTrashEntry(path)
	case "restore_all":
		entries := st.trashEntries(nil)
		for _, e := range entries {
			if e2 := st.restoreTrashEntry(e.Path); e2 != nil {
				err = e2
				break
			}
		}
	case "empty_trash":
		err = st.emptyTrash()
	case "delete":
		err = removeRecursive(path)
	case "move", "copy":
		if path == "" || target == "" {
			return nil, invalidf("%s requires path and target", kind)
		}
		var dest string
		if targetName != "" && targetName != target {
			dest = joinName(target, targetName)
		} else if fi, statErr := os.Stat(target); statErr == nil && fi.IsDir() {
			dest = filepath.Join(target, filepath.Base(path))
		} else {
			dest = target
		}
		if kind == "move" {
			err = movePath(path, dest)
		} else {
			err = copyEntry(path, dest)
		}
	case "remove":
		if path == "" || isFilesystemRoot(path) {
			return nil, invalidf("remove requires path")
		}
		err = os.Remove(path)
	case "symlink":
		if e := os.MkdirAll(filepath.Dir(path), 0o755); e != nil {
			err = e
		} else {
			_ = os.Remove(path)
			err = os.Symlink(targetName, path)
		}
	case "hardlink":
		if e := os.MkdirAll(filepath.Dir(path), 0o755); e != nil {
			err = e
		} else {
			_ = os.Remove(path)
			err = os.Link(targetName, path)
		}
	case "chmod":
		m, convErr := strconv.ParseUint(targetName, 8, 32)
		if convErr != nil {
			return nil, invalidf("invalid chmod mode %q", targetName)
		}
		if recursive {
			err = filepath.WalkDir(path, func(p string, d os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				return os.Chmod(p, os.FileMode(m))
			})
		} else {
			err = os.Chmod(path, os.FileMode(m))
		}
	case "chown":
		owner := p.FirstStr("owner", "user")
		group := p.FirstStr("group")
		if owner == "" && group == "" {
			if chunks := strings.SplitN(targetName, ":", 2); len(chunks) == 2 {
				owner, group = chunks[0], chunks[1]
			} else {
				owner = targetName
			}
		}
		uid, gid, convErr := resolveUIDGID(owner, group)
		if convErr != nil {
			return nil, convErr
		}
		if uid < 0 && gid < 0 {
			return nil, invalidf("chown requires owner and/or group")
		}
		if recursive {
			err = filepath.WalkDir(path, func(q string, d os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				return os.Chown(q, uid, gid)
			})
		} else {
			err = os.Chown(path, uid, gid)
		}
	default:
		return nil, invalidf("unknown fs.mutate kind %q", kind)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// ---------- fs dispatch ----------

func (st *FSState) dispatch(method string, p Params) (any, error) {
	s := st.s
	switch method {
	case "fs.list":
		return st.list(p.Str("path"), p.Object("opts"))
	case "fs.stat":
		path := p.Str("path")
		if path == "" {
			return nil, invalidf("fs.stat requires path")
		}
		if strings.Contains(path, "://") {
			return nil, errf(protocol.ErrNotFound, "no stat for virtual path %s", path)
		}
		starred := map[string]bool{path: s.store.IsStarred(path)}
		e, err := st.entryForPath(path, starred)
		if err != nil {
			return nil, err
		}
		out := map[string]any{
			"name": e.Name, "path": e.Path, "isDir": e.IsDir, "isHidden": e.IsHidden,
			"size": e.Size, "modified": e.Modified, "created": e.Created, "accessed": e.Accessed,
			"mode": e.Mode, "owner": e.Owner, "group": e.Group, "extension": e.Extension,
			"starred": e.Starred, "emoji": e.Emoji,
		}
		if e.LinkTarget != "" {
			out["linkTarget"] = e.LinkTarget
		}
		if e.Emblems != nil {
			out["emblems"] = e.Emblems
		}
		return out, nil
	case "fs.read_text":
		return st.readText(p.Str("path"), p.Int("maxBytes", 0), p.Float("max_bytes", 0))
	case "fs.extract_text":
		return st.extractText(p.Str("path"), p.Int("maxBytes", 0), p.Float("max_bytes", 0))
	case "fs.mutate":
		return st.mutate(p)
	case "fs.set_starred":
		if err := s.store.SetStarred(p.Str("path"), p.Bool("starred", false)); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.starred_paths":
		return map[string]any{"paths": s.store.Starred()}, nil
	case "fs.set_emblems":
		var emblems []string
		if raw, ok := p["emblems"]; ok {
			emblems = asStrings(raw)
		}
		if err := s.store.SetEmblems(p.Str("path"), emblems); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.set_emoji":
		if err := s.store.SetEmoji(p.Str("path"), p.Str("emoji")); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.get_metadata":
		path := p.Str("path")
		emb := s.store.Emblems(path)
		if emb == nil {
			emb = []string{}
		}
		return map[string]any{
			"path":    path,
			"starred": s.store.IsStarred(path),
			"emblems": emb,
			"emoji":   s.store.Emoji(path),
		}, nil
	case "fs.set_metadata":
		if raw, ok := p["metadata"]; ok {
			b, _ := json.Marshal(raw)
			if err := s.store.KVSetRaw("metadata:"+p.Str("path"), b, false); err != nil {
				return nil, err
			}
		}
		return map[string]any{}, nil
	case "fs.get_folder_view":
		return map[string]any{"value": s.store.GetFolderView(p.Str("path"))}, nil
	case "fs.set_folder_view":
		if err := s.store.SetFolderView(p.Str("path"), p.Str("value")); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.remove_recent":
		if err := s.store.RemoveRecent(p.Str("path")); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.record_recent":
		if err := s.store.AddRecent(p.Str("path")); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "fs.list_recent":
		entries := make([]map[string]any, 0)
		for _, path := range s.store.Recent() {
			entries = append(entries, map[string]any{"path": path})
		}
		return map[string]any{"entries": entries}, nil
	case "fs.list_trash":
		entries := st.trashEntries(nil)
		if entries == nil {
			entries = []Entry{}
		}
		return map[string]any{"entries": entries}, nil
	case "fs.probe_media":
		return st.probeMedia(p.Str("path")), nil
	case "fs.git_status":
		return map[string]any{"statuses": map[string]any{}}, nil
	case "fs.admin":
		if p.Str("action") == "trash" {
			if err := st.trashPath(p.Str("path")); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
		}
		return map[string]any{"ok": false}, nil
	case "fs.xbel_entries":
		return map[string]any{"entries": []any{}}, nil
	case "fs.import_xbel":
		return map[string]any{}, nil
	case "fs.hash_file":
		return st.hashFile(p.Str("path"))
	case "fs.zip_paths":
		dest := p.Str("destDir")
		name := p.Str("name")
		if name == "" {
			name = "archive.zip"
		}
		return map[string]any{"path": filepath.Join(dest, name)}, nil
	case "fs.archive_create":
		// Legacy alias delegated to archive module logic is not available here.
		return nil, unsupported(method)
	case "fs.folder_size":
		return nil, unsupported(method)
	default:
		return nil, unsupported(method)
	}
}

func sanitizeUTF8(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for i := 0; i < len(data); {
		c := data[i]
		if c < 0x80 {
			b.WriteByte(c)
			i++
			continue
		}
		var need int
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need = 1
		case c >= 0xE0 && c <= 0xEF:
			need = 2
		case c >= 0xF0 && c <= 0xF4:
			need = 3
		default:
			i++
			continue
		}
		if i+need >= len(data) {
			i++
			continue
		}
		valid := true
		for j := 1; j <= need; j++ {
			if data[i+j]&0xC0 != 0x80 {
				valid = false
				break
			}
		}
		if !valid {
			i++
			continue
		}
		b.Write(data[i : i+need+1])
		i += need + 1
	}
	return b.String()
}

func readTextFile(path string, maxBytes int64) (string, bool, error) {
	if path == "" {
		return "", false, invalidf("path is required")
	}
	if maxBytes <= 0 || maxBytes > 16*1024*1024 {
		maxBytes = 262144
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return "", false, err
	}
	truncated := int64(len(data)) > maxBytes
	if truncated {
		data = data[:maxBytes]
	}
	return sanitizeUTF8(data), truncated, nil
}

func (st *FSState) readText(path string, maxBytes int64, maxBytesAlt float64) (map[string]any, error) {
	if maxBytes == 0 && maxBytesAlt > 0 {
		maxBytes = int64(maxBytesAlt)
	}
	text, truncated, err := readTextFile(path, maxBytes)
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": text, "truncated": truncated}, nil
}

func officeText(path string) (string, bool) {
	switch strings.ToLower(extensionOf(path)) {
	case "docx", "docm", "xlsx", "xlsm", "pptx", "pptm", "odt", "ods", "odp", "odg":
	default:
		return "", false
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", false
	}
	defer zr.Close()
	var out strings.Builder
	for _, f := range zr.File {
		name := strings.ToLower(f.Name)
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		if !(strings.HasPrefix(name, "word/") || strings.HasPrefix(name, "ppt/") ||
			strings.HasPrefix(name, "xl/") || name == "content.xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		dec := xml.NewDecoder(rc)
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if cd, ok := tok.(xml.CharData); ok {
				s := strings.TrimSpace(string(cd))
				if s != "" {
					if out.Len() > 0 {
						out.WriteByte(' ')
					}
					out.WriteString(s)
				}
			}
		}
		_ = rc.Close()
	}
	return out.String(), true
}

func (st *FSState) extractText(path string, maxBytes int64, maxBytesAlt float64) (map[string]any, error) {
	if maxBytes == 0 && maxBytesAlt > 0 {
		maxBytes = int64(maxBytesAlt)
	}
	if maxBytes <= 0 || maxBytes > 16*1024*1024 {
		maxBytes = 262144
	}
	if text, ok := officeText(path); ok {
		data := []byte(text)
		truncated := int64(len(data)) > maxBytes
		if truncated {
			data = data[:maxBytes]
		}
		return map[string]any{"text": sanitizeUTF8(data), "truncated": truncated}, nil
	}
	text, truncated, err := readTextFile(path, maxBytes)
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": text, "truncated": truncated}, nil
}

func mediaKind(ext string) string {
	switch strings.ToLower(ext) {
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".m4v", ".wmv", ".mpg", ".mpeg", ".3gp", ".ts", ".m2ts", ".ogv", ".flv":
		return "video"
	case ".mp3", ".wav", ".flac", ".ogg", ".oga", ".m4a", ".aac", ".opus", ".aif", ".aiff", ".wma", ".ape":
		return "audio"
	case ".jpg", ".jpeg", ".jfif", ".png", ".gif", ".bmp", ".tif", ".tiff", ".webp", ".svg", ".ico", ".avif", ".heic", ".heif", ".jxl", ".ppm", ".pgm", ".pbm", ".tga", ".jp2", ".dds", ".exr":
		return "image"
	}
	return "other"
}

func (st *FSState) probeMedia(path string) map[string]any {
	out := map[string]any{
		"kind": "other", "width": int64(0), "height": int64(0), "duration_ms": int64(0),
		"codec": "", "bitrate": int64(0), "title": "", "artist": "", "album": "",
	}
	kind := mediaKind(filepath.Ext(path))
	out["kind"] = kind
	if kind == "image" {
		f, err := os.Open(path)
		if err == nil {
			defer f.Close()
			if cfg, _, err := image.DecodeConfig(f); err == nil {
				out["width"] = int64(cfg.Width)
				out["height"] = int64(cfg.Height)
			}
		}
		return out
	}
	if kind == "video" || kind == "audio" {
		ctx, cancel := context.WithTimeout(st.s.ctx, 8*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, toolPath("SUCURI_TOOL_FFPROBE", "ffprobe"),
			"-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path)
		prepareCmd(cmd)
		data, err := cmd.Output()
		if err == nil {
			var doc struct {
				Format struct {
					Duration string `json:"duration"`
					BitRate  string `json:"bit_rate"`
					Tags     struct {
						Title  string `json:"title"`
						Artist string `json:"artist"`
						Album  string `json:"album"`
					} `json:"tags"`
				} `json:"format"`
				Streams []struct {
					CodecType string `json:"codec_type"`
					CodecName string `json:"codec_name"`
					Width     int64  `json:"width"`
					Height    int64  `json:"height"`
				} `json:"streams"`
			}
			if json.Unmarshal(data, &doc) == nil {
				if f, err := strconv.ParseFloat(doc.Format.Duration, 64); err == nil {
					out["duration_ms"] = int64(f * 1000)
				}
				if n, err := strconv.ParseInt(doc.Format.BitRate, 10, 64); err == nil {
					out["bitrate"] = n
				}
				out["title"] = doc.Format.Tags.Title
				out["artist"] = doc.Format.Tags.Artist
				out["album"] = doc.Format.Tags.Album
				for _, stream := range doc.Streams {
					if kind == "video" && stream.CodecType == "video" {
						out["codec"] = stream.CodecName
						out["width"] = stream.Width
						out["height"] = stream.Height
						break
					}
					if kind == "audio" && stream.CodecType == "audio" && out["codec"] == "" {
						out["codec"] = stream.CodecName
					}
				}
			}
		}
	}
	return out
}

func toolPath(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	return fallback
}

func (st *FSState) hashFile(path string) (map[string]any, error) {
	return computeHash(st.s.ctx, path, "sha256")
}

// dispatchFS is wired from Server.dispatch.
func (s *Server) dispatchFS(method string, p Params) (any, error) {
	return s.fsState.dispatch(method, p)
}
