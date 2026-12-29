package backend

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// JobState tracks cancellable jobs for search/sizer modules.
type JobState struct {
	mu   sync.Mutex
	jobs map[string]context.CancelFunc
}

func newJobState() *JobState {
	return &JobState{jobs: make(map[string]context.CancelFunc)}
}

func (js *JobState) add(id string, cancel context.CancelFunc) {
	js.mu.Lock()
	if old, ok := js.jobs[id]; ok {
		old()
	}
	js.jobs[id] = cancel
	js.mu.Unlock()
}

func (js *JobState) remove(id string) {
	js.mu.Lock()
	delete(js.jobs, id)
	js.mu.Unlock()
}

func (js *JobState) cancel(id string) bool {
	js.mu.Lock()
	cancel, ok := js.jobs[id]
	js.mu.Unlock()
	if ok {
		cancel()
	}
	return ok
}

func (js *JobState) cancelAll() {
	js.mu.Lock()
	for _, c := range js.jobs {
		c()
	}
	js.mu.Unlock()
}

// ---------- search ----------

type searchHit struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	IsDir    bool   `json:"isDir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Snippet  string `json:"snippet,omitempty"`
}

var searchTypeExts = map[string]map[string]bool{
	"audio": {
		"mp3": true, "wav": true, "flac": true, "ogg": true, "oga": true, "m4a": true,
		"aac": true, "opus": true, "aif": true, "aiff": true, "wma": true, "ape": true,
	},
	"documents": {
		"doc": true, "docx": true, "docm": true, "odt": true, "odg": true, "rtf": true,
		"txt": true, "md": true, "markdown": true, "epub": true,
	},
	"images": {
		"png": true, "jpg": true, "jpeg": true, "jfif": true, "gif": true, "webp": true,
		"bmp": true, "ico": true, "svg": true, "avif": true, "tif": true, "tiff": true,
		"heic": true, "heif": true, "jxl": true, "ppm": true, "pgm": true, "pbm": true,
		"tga": true, "jp2": true, "dds": true, "exr": true,
	},
	"pdf": {"pdf": true},
	"spreadsheets": {
		"xls": true, "xlsx": true, "xlsm": true, "ods": true, "csv": true,
	},
	"text": {
		"txt": true, "md": true, "markdown": true, "log": true, "csv": true, "json": true,
		"xml": true, "yaml": true, "yml": true, "toml": true, "ini": true, "conf": true,
		"cfg": true, "c": true, "h": true, "cc": true, "cpp": true, "hpp": true, "py": true,
		"go": true, "rs": true, "js": true, "ts": true, "html": true, "css": true, "sh": true,
		"bash": true, "zsh": true, "tex": true,
	},
	"videos": {
		"mp4": true, "mkv": true, "avi": true, "mov": true, "webm": true, "m4v": true,
		"wmv": true, "mpg": true, "mpeg": true, "3gp": true, "ts": true, "m2ts": true,
		"ogv": true, "flv": true,
	},
}

func matchesSearchType(name string, isDir bool, filter string) bool {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" || filter == "all" {
		return true
	}
	if filter == "folders" {
		return isDir
	}
	if isDir {
		return false
	}
	exts, ok := searchTypeExts[filter]
	if !ok {
		return true
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	return exts[ext]
}

func contentSnippet(data []byte, query string) string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if strings.Contains(strings.ToLower(line), q) {
			s := strings.TrimSpace(line)
			if len(s) > 200 {
				s = s[:200]
			}
			return s
		}
	}
	return ""
}

func looksBinary(data []byte) bool {
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	return bytes.IndexByte(data[:limit], 0) >= 0
}

func fuzzyNameMatch(name, query string) bool {
	n := strings.ToLower(name)
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	if strings.Contains(n, q) {
		return true
	}
	qi := 0
	for i := 0; i < len(n) && qi < len(q); i++ {
		if n[i] == q[qi] {
			qi++
		}
	}
	return qi == len(q)
}

func (s *Server) dispatchSearch(method, requestID string, p Params) (any, error) {
	switch method {
	case "search.start":
		jobID := p.FirstStr("job_id", "id")
		if jobID == "" {
			jobID = requestID
		}
		root := p.FirstStr("root", "path")
		if root == "" {
			root = homeDir()
		}
		query := p.Str("query")
		recursive := p.Bool("recursive", true)
		mode := strings.ToLower(strings.TrimSpace(p.Str("mode")))
		if mode != "content" {
			mode = "names"
		}
		typeFilter := strings.ToLower(strings.TrimSpace(p.Str("type_filter")))
		ctx, cancel := context.WithCancel(s.ctx)
		s.searchSt.add(jobID, cancel)
		go s.runSearch(ctx, cancel, jobID, root, query, recursive, mode, typeFilter)
		return map[string]any{"accepted": true}, nil
	case "search.cancel":
		jobID := p.FirstStr("job_id", "id")
		ok := s.searchSt.cancel(jobID)
		return map[string]any{"accepted": true, "cancelled": ok}, nil
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) runSearch(ctx context.Context, cancel context.CancelFunc, jobID, root, query string, recursive bool, mode, typeFilter string) {
	defer cancel()
	defer s.searchSt.remove(jobID)

	var batch []searchHit
	cancelled := false
	emit := func(event string, done bool) {
		params := map[string]any{"hits": batch}
		if done {
			params["done"] = true
		}
		if len(batch) > 0 || done {
			s.emit(event, jobID, nil, params)
		}
		batch = nil
	}

	emitHit := func(path string, name string, isDir bool, size, modified int64, snippet string) {
		batch = append(batch, searchHit{Path: path, Name: name, IsDir: isDir, Size: size, Modified: modified, Snippet: snippet})
		if len(batch) >= 64 {
			emit("search.batch", false)
		}
	}

	visit := func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		select {
		case <-ctx.Done():
			cancelled = true
			return filepath.SkipAll
		default:
		}
		if path == root {
			return nil
		}
		if !matchesSearchType(d.Name(), d.IsDir(), typeFilter) {
			return nil
		}
		info, ierr := d.Info()
		modified := int64(0)
		size := int64(0)
		if ierr == nil {
			modified = info.ModTime().UnixMilli()
			if !info.IsDir() {
				size = info.Size()
			}
		}
		if mode == "content" {
			if d.IsDir() || (ierr == nil && info.Size() > 2*1024*1024) {
				return nil
			}
			data, rerr := os.ReadFile(path)
			if rerr != nil || looksBinary(data) {
				return nil
			}
			q := strings.ToLower(strings.TrimSpace(query))
			if q == "" || !strings.Contains(strings.ToLower(string(data)), q) {
				return nil
			}
			emitHit(path, d.Name(), false, size, modified, contentSnippet(data, query))
			return nil
		}
		if !fuzzyNameMatch(d.Name(), query) {
			return nil
		}
		emitHit(path, d.Name(), d.IsDir(), size, modified, "")
		return nil
	}

	rootInfo, err := os.Lstat(root)
	if err != nil {
		emit("search.batch", true)
		return
	}
	if query == "" {
		emit("search.batch", true)
		return
	}
	if !rootInfo.IsDir() {
		if rootInfo.Mode().IsRegular() && matchesSearchType(filepath.Base(root), false, typeFilter) {
			if mode == "content" {
				if data, rerr := os.ReadFile(root); rerr == nil && !looksBinary(data) &&
					strings.Contains(strings.ToLower(string(data)), strings.ToLower(strings.TrimSpace(query))) {
					emitHit(root, filepath.Base(root), false, rootInfo.Size(), rootInfo.ModTime().UnixMilli(), contentSnippet(data, query))
				}
			} else if fuzzyNameMatch(filepath.Base(root), query) {
				emitHit(root, filepath.Base(root), false, rootInfo.Size(), rootInfo.ModTime().UnixMilli(), "")
			}
		}
		emit("search.batch", true)
		return
	}
	if recursive {
		_ = filepath.WalkDir(root, visit)
	} else {
		entries, err := os.ReadDir(root)
		if err == nil {
			for _, de := range entries {
				select {
				case <-ctx.Done():
					cancelled = true
				default:
				}
				if cancelled {
					break
				}
				_ = visit(filepath.Join(root, de.Name()), de, nil)
			}
		}
	}
	if cancelled || ctx.Err() != nil {
		emit("search.cancelled", true)
		return
	}
	emit("search.batch", true)
}

// ---------- sizer ----------

func sizerIgnored(name string, ignore map[string]bool) bool {
	if name == "." || name == ".." || name == "lost+found" ||
		strings.EqualFold(name, "$RECYCLE.BIN") ||
		strings.EqualFold(name, "System Volume Information") ||
		strings.HasPrefix(name, ".Trash") {
		return true
	}
	return ignore[name]
}

func pseudoPath(path string) bool {
	for _, p := range []string{"/proc", "/sys", "/dev", "/snap", "/run/user", "/run/systemd",
		"/var/lib/docker", "/var/lib/containers"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

type sizerResult struct {
	Path            string `json:"path"`
	TotalBytes      int64  `json:"total_bytes"`
	TotalBytesCamel int64  `json:"totalBytes"`
	FileCount       int64  `json:"file_count"`
	FileCountCamel  int64  `json:"fileCount"`
	DirCount        int64  `json:"dir_count"`
	DirCountCamel   int64  `json:"dirCount"`
	State           string `json:"state"`
}

func scanSize(ctx context.Context, root string, ignore map[string]bool, maxDepth int64, maxEntries int64, deadline time.Time) (total, files, dirs int64, state string) {
	if maxDepth <= 0 || maxDepth > 64 {
		maxDepth = 64
	}
	if maxEntries <= 0 {
		maxEntries = 200000
	}
	if pseudoPath(root) {
		return 0, 0, 0, "done"
	}
	var entriesSeen int64
	var stack []struct {
		path  string
		depth int64
	}
	stack = append(stack, struct {
		path  string
		depth int64
	}{root, 0})

	for len(stack) > 0 {
		select {
		case <-ctx.Done():
			return total, files, dirs, "cancelled"
		default:
		}
		if time.Now().After(deadline) || entriesSeen >= maxEntries {
			state = "truncated"
			break
		}
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		des, err := os.ReadDir(cur.path)
		if err != nil {
			continue
		}
		for _, de := range des {
			select {
			case <-ctx.Done():
				return total, files, dirs, "cancelled"
			default:
			}
			name := de.Name()
			if sizerIgnored(name, ignore) {
				continue
			}
			full := filepath.Join(cur.path, name)
			if pseudoPath(full) {
				continue
			}
			entriesSeen++
			if entriesSeen >= maxEntries || time.Now().After(deadline) {
				state = "truncated"
				break
			}
			fi, err := os.Lstat(full)
			if err != nil {
				continue
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				files++
				continue
			}
			if fi.IsDir() {
				dirs++
				if cur.depth+1 < maxDepth {
					stack = append(stack, struct {
						path  string
						depth int64
					}{full, cur.depth + 1})
				}
			} else {
				files++
				total += fi.Size()
			}
		}
		if state == "truncated" {
			break
		}
	}
	if state == "" {
		state = "done"
	}
	return total, files, dirs, state
}

func (s *Server) dispatchSizer(method, requestID string, p Params) (any, error) {
	switch method {
	case "sizer.start":
		jobID := p.FirstStr("job_id", "id")
		if jobID == "" {
			jobID = requestID
		}
		paths := p.Strings("paths")
		ignore := map[string]bool{}
		for _, d := range p.Strings("ignore_dirs") {
			ignore[d] = true
		}
		maxDepth := p.Int("max_depth", 0)
		maxEntries := p.Int("max_entries", 200000)
		maxMS := p.Int("max_ms", 2000)
		if maxMS <= 0 {
			maxMS = 2000
		}
		if maxMS > 10000 {
			maxMS = 10000
		}
		ctx, cancel := context.WithCancel(s.ctx)
		s.sizerSt.add(jobID, cancel)
		go s.runSizer(ctx, cancel, jobID, paths, ignore, maxDepth, maxEntries, maxMS)
		return map[string]any{"accepted": true}, nil
	case "sizer.stop":
		jobID := p.FirstStr("job_id", "id")
		if jobID != "" {
			s.sizerSt.cancel(jobID)
		} else {
			s.sizerSt.cancelAll()
		}
		return map[string]any{"stopped": true}, nil
	case "sizer.join":
		return map[string]any{"done": true}, nil
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) runSizer(ctx context.Context, cancel context.CancelFunc, jobID string, paths []string, ignore map[string]bool, maxDepth, maxEntries, maxMS int64) {
	defer cancel()
	defer s.sizerSt.remove(jobID)
	deadline := time.Now().Add(time.Duration(maxMS) * time.Millisecond)
	items := make([]sizerResult, 0, len(paths))
	allTruncated := false
	cancelled := false
	for _, path := range paths {
		total, files, dirs, state := scanSize(ctx, path, ignore, maxDepth, maxEntries, deadline)
		if state == "cancelled" {
			cancelled = true
		}
		if state == "truncated" {
			allTruncated = true
		}
		items = append(items, sizerResult{
			Path: path, TotalBytes: total, TotalBytesCamel: total,
			FileCount: files, FileCountCamel: files, DirCount: dirs, DirCountCamel: dirs,
			State: state,
		})
		if cancelled {
			break
		}
	}
	params := map[string]any{"items": items}
	s.emit("sizer.batch", jobID, nil, params)
	if cancelled {
		s.emit("sizer.cancelled", jobID, nil, params)
		return
	}
	if allTruncated {
		// Core treats done/cancelled as terminal; truncated items stay visible.
	}
	s.emit("sizer.done", jobID, nil, params)
}

// ---------- watch ----------

type watcher struct {
	sub      string
	path     string
	stop     chan struct{}
	done     chan struct{}
	lastFile map[string]string
}

// WatchState owns directory watchers. Changes are detected by polling a
// compact directory signature, which works identically on local, FUSE and
// network mounts where inotify is unreliable or unavailable.
type WatchState struct {
	s        *Server
	mu       sync.Mutex
	watchers map[string]*watcher
}

func newWatchState(s *Server) *WatchState {
	return &WatchState{s: s, watchers: make(map[string]*watcher)}
}

func (ws *WatchState) close() {
	ws.mu.Lock()
	for _, w := range ws.watchers {
		close(w.stop)
	}
	ws.watchers = make(map[string]*watcher)
	ws.mu.Unlock()
}

func dirSignature(path string) map[string]string {
	out := map[string]string{}
	des, err := os.ReadDir(path)
	if err != nil {
		return out
	}
	for _, de := range des {
		name := de.Name()
		size := int64(0)
		mtime := int64(0)
		if fi, err := de.Info(); err == nil {
			size = fi.Size()
			mtime = fi.ModTime().UnixNano()
		}
		out[name] = de.Type().String() + "|" + itoa64(size) + "|" + itoa64(mtime)
	}
	return out
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [32]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func sigEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (w *watcher) run(emit func()) {
	defer close(w.done)
	interval := 120 * time.Millisecond
	if v := os.Getenv("SUCURI_WATCH_POLL_MS"); v != "" {
		if n, err := parseIntSimple(v); err == nil && n >= 10 {
			interval = time.Duration(n) * time.Millisecond
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	last := w.lastFile
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			cur := dirSignature(w.path)
			if !sigEqual(last, cur) {
				last = cur
				w.lastFile = cur
				emit()
			}
		}
	}
}

func parseIntSimple(s string) (int, error) {
	n := 0
	if len(s) == 0 {
		return 0, os.ErrInvalid
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, os.ErrInvalid
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, nil
}

func (ws *WatchState) start(sub, path string) bool {
	if sub == "" || path == "" {
		return false
	}
	ws.mu.Lock()
	if old, ok := ws.watchers[sub]; ok {
		close(old.stop)
		delete(ws.watchers, sub)
	}
	w := &watcher{
		sub: sub, path: path,
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		lastFile: dirSignature(path),
	}
	ws.watchers[sub] = w
	ws.mu.Unlock()
	go w.run(func() {
		ws.s.emit("watch.event", sub, nil, map[string]any{"sub": sub, "path": path})
	})
	return true
}

func (ws *WatchState) stop(sub string) bool {
	ws.mu.Lock()
	w, ok := ws.watchers[sub]
	if ok {
		delete(ws.watchers, sub)
	}
	ws.mu.Unlock()
	if ok {
		close(w.stop)
		return true
	}
	return false
}

func (s *Server) dispatchWatch(method string, p Params) (any, error) {
	switch method {
	case "watch.start":
		sub := p.Str("sub")
		path := p.Str("path")
		ok := s.watchSt.start(sub, path)
		return map[string]any{"accepted": ok}, nil
	case "watch.stop":
		ok := s.watchSt.stop(p.Str("sub"))
		return map[string]any{"stopped": ok}, nil
	default:
		return nil, unsupported(method)
	}
}
