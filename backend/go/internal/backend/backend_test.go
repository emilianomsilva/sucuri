package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

// ---------- test harness ----------

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) raw() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.b.Bytes()...)
}

func decodeFrames(data []byte) []map[string]any {
	var frames []map[string]any
	for len(data) >= 4 {
		n := binary.BigEndian.Uint32(data[:4])
		if int(n) > len(data)-4 || n == 0 {
			break
		}
		var m map[string]any
		if json.Unmarshal(data[4:4+n], &m) == nil {
			frames = append(frames, m)
		}
		data = data[4+n:]
	}
	return frames
}

func (s *syncBuf) frames() []map[string]any { return decodeFrames(s.raw()) }

func waitFrames(t *testing.T, buf *syncBuf, timeout time.Duration, pred func([]map[string]any) bool) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		frames := buf.frames()
		if pred(frames) {
			return frames
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for frames; got %d frame(s): %v", len(frames), frames)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isolate(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	for _, sub := range []string{"home", "config", "data", "cache"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
}

func newTestServer(t *testing.T, module string) (*Server, *syncBuf) {
	t.Helper()
	isolate(t)
	buf := &syncBuf{}
	conn := protocol.NewConn(strings.NewReader(""), buf)
	srv := NewServer(module, conn, store.New(), context.Background())
	t.Cleanup(func() { srv.Close() })
	return srv, buf
}

func dispatchOK(t *testing.T, s *Server, method string, p Params) map[string]any {
	t.Helper()
	res, err := s.dispatch(method, "req", p)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	m, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("%s: result is not an object: %#v", method, res)
	}
	return m
}

func dispatchErr(t *testing.T, s *Server, method string, p Params) *wireError {
	t.Helper()
	_, err := s.dispatch(method, "req", p)
	if err == nil {
		t.Fatalf("%s: expected error", method)
	}
	return toWireError(err)
}

func p(kv ...any) Params {
	m := Params{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makePNG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 80, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// ---------- protocol / server lifecycle ----------

func encodeReq(t *testing.T, id, method string, params any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"type": "request", "id": id, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
	out.Write(hdr[:])
	out.Write(body)
	return out.Bytes()
}

func TestProtocolHelloGatingAndPipelining(t *testing.T) {
	isolate(t)
	// Request before hello is rejected.
	input := encodeReq(t, "r1", "config.get_settings", map[string]any{})
	out := &syncBuf{}
	srv := NewServer("config", protocol.NewConn(bytes.NewReader(input), out), store.New(), context.Background())
	if err := srv.Run(); err != nil && err.Error() != "EOF" {
		t.Fatalf("run: %v", err)
	}
	frames := out.frames()
	if len(frames) != 1 || frames[0]["type"] != "error" ||
		frames[0]["error"].(map[string]any)["code"] != protocol.ErrInvalidRequest {
		t.Fatalf("hello gate frames = %v", frames)
	}

	// Wrong protocol version returns unsupported_version.
	input = encodeReq(t, "h", "protocol.hello", map[string]any{"protocol_version": 2})
	out = &syncBuf{}
	srv = NewServer("config", protocol.NewConn(bytes.NewReader(input), out), store.New(), context.Background())
	_ = srv.Run()
	frames = out.frames()
	if len(frames) != 1 || frames[0]["type"] != "error" ||
		frames[0]["error"].(map[string]any)["code"] != protocol.ErrUnsupportedVer {
		t.Fatalf("version error frames = %v", frames)
	}

	// Pipelined requests: hello + get_settings + unknown method.
	var in bytes.Buffer
	in.Write(encodeReq(t, "h", "protocol.hello", map[string]any{"protocol_version": 1}))
	in.Write(encodeReq(t, "a", "config.get_settings", map[string]any{}))
	in.Write(encodeReq(t, "b", "config.no_such_method", map[string]any{}))
	out = &syncBuf{}
	srv = NewServer("config", protocol.NewConn(bytes.NewReader(in.Bytes()), out), store.New(), context.Background())
	if err := srv.Run(); err != nil && err.Error() != "EOF" {
		t.Fatalf("run: %v", err)
	}
	srv.wg.Wait()
	frames = out.frames()
	if len(frames) != 3 {
		t.Fatalf("expected 3 response frames, got %d: %v", len(frames), frames)
	}
	byID := map[string]map[string]any{}
	for _, f := range frames {
		if id, ok := f["id"].(string); ok {
			byID[id] = f
		}
	}
	if byID["h"]["type"] != "response" {
		t.Fatalf("hello response = %v", byID["h"])
	}
	res := byID["h"]["result"].(map[string]any)
	if res["module"] != "config" || res["backend"] != "go" {
		t.Fatalf("hello result = %v", res)
	}
	caps := res["capabilities"].(map[string]any)
	if caps["streaming_events"] != true {
		t.Fatalf("capabilities = %v", caps)
	}
	if byID["a"]["type"] != "response" {
		t.Fatalf("get_settings response = %v", byID["a"])
	}
	if byID["b"]["type"] != "error" || byID["b"]["error"].(map[string]any)["code"] != protocol.ErrUnsupportedMethod {
		t.Fatalf("unknown method response = %v", byID["b"])
	}

	// A method belonging to another module is not served.
	input = append(encodeReq(t, "h", "protocol.hello", map[string]any{"protocol_version": 1}),
		encodeReq(t, "x", "fs.list", map[string]any{"path": "/"})...)
	out = &syncBuf{}
	srv = NewServer("config", protocol.NewConn(bytes.NewReader(input), out), store.New(), context.Background())
	_ = srv.Run()
	srv.wg.Wait()
	frames = out.frames()
	found := false
	for _, f := range frames {
		if f["id"] == "x" {
			found = true
			if f["type"] != "error" || f["error"].(map[string]any)["code"] != protocol.ErrUnsupportedMethod {
				t.Fatalf("wrong-module frame = %v", f)
			}
		}
	}
	if !found {
		t.Fatalf("missing wrong-module frame: %v", frames)
	}
}

func TestProtocolOverPipeAndShutdown(t *testing.T) {
	isolate(t)
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	srv := NewServer("config", protocol.NewConn(serverConn, serverConn), store.New(), context.Background())
	go func() { _ = srv.Run() }()
	client := protocol.NewConn(clientConn, clientConn)
	if err := client.WriteFrame(map[string]any{
		"type": "request", "id": "h", "method": "protocol.hello", "params": map[string]any{"protocol_version": 1},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := client.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil || resp["id"] != "h" {
		t.Fatalf("hello response = %s err=%v", raw, err)
	}
	if err := client.WriteFrame(map[string]any{
		"type": "request", "id": "s", "method": "protocol.shutdown", "params": map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err = client.ReadFrame()
	if err != nil || !strings.Contains(string(raw), `"id":"s"`) {
		t.Fatalf("shutdown response = %s err=%v", raw, err)
	}
	srv.Close()
}

// ---------- store-backed config/session ----------

func TestConfigAndSessionDispatch(t *testing.T) {
	s, _ := newTestServer(t, "config")
	cfgDir := s.store.ConfigDir()
	res := dispatchOK(t, s, "config.get_settings", p("config_dir", cfgDir))
	if string(res["settings"].(json.RawMessage)) != `{}` {
		t.Fatalf("settings = %v", res)
	}
	in := map[string]any{"version": float64(1), "files": map[string]any{"showHidden": true}}
	dispatchOK(t, s, "config.save_settings", p("config_dir", cfgDir, "settings", in))
	res = dispatchOK(t, s, "config.get_settings", p("config_dir", cfgDir))
	if !strings.Contains(string(res["settings"].(json.RawMessage)), `"showHidden":true`) {
		t.Fatalf("saved settings = %v", res)
	}
	dispatchOK(t, s, "config.reset_settings", p("config_dir", cfgDir))
	res = dispatchOK(t, s, "config.get_settings", p("config_dir", cfgDir))
	if string(res["settings"].(json.RawMessage)) != `{}` {
		t.Fatalf("reset = %v", res)
	}
	theme := map[string]any{"id": "custom-theme", "tokens": map[string]any{}}
	dispatchOK(t, s, "config.import_theme", p("config_dir", cfgDir, "theme", theme))
	we := dispatchErr(t, s, "config.import_theme", p("config_dir", cfgDir, "theme", map[string]any{"id": "../evil"}))
	if we.Code != protocol.ErrInvalidRequest {
		t.Fatalf("bad theme code = %v", we.Code)
	}
	themes := dispatchOK(t, s, "config.list_themes", p("config_dir", cfgDir))
	if len(themes["themes"].([]json.RawMessage)) != 1 {
		t.Fatalf("themes = %v", themes)
	}

	ss, _ := newTestServer(t, "session")
	sessDir := ss.store.ConfigDir()
	res = dispatchOK(t, ss, "session.load", p("session_dir", sessDir))
	if res["session"] != nil {
		t.Fatalf("empty session = %v", res)
	}
	dispatchOK(t, ss, "session.save", p("session_dir", sessDir, "session", map[string]any{"tabs": []any{"x"}}))
	res = dispatchOK(t, ss, "session.load", p("session_dir", sessDir))
	if !strings.Contains(string(res["session"].(json.RawMessage)), `"x"`) {
		t.Fatalf("session = %v", res)
	}
}

// ---------- fs ----------

func TestFSListHiddenSortStatAndVirtualRoots(t *testing.T) {
	s, _ := newTestServer(t, "fs")
	root := filepath.Join(store.HomeDir(), "dir")
	writeFile(t, filepath.Join(root, "a.txt"), "1")
	writeFile(t, filepath.Join(root, "b.txt"), "12345")
	writeFile(t, filepath.Join(root, ".secret"), "hidden")
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	res := dispatchOK(t, s, "fs.list", p("path", root, "opts", map[string]any{}))
	entries := res["entries"].([]Entry)
	if len(entries) != 3 {
		t.Fatalf("visible entries = %+v", entries)
	}
	for _, e := range entries {
		if e.Name == ".secret" {
			t.Fatal("hidden file leaked when showHidden=false")
		}
		if len(e.Mode) != 10 || e.Modified < 1_000_000_000_000 {
			t.Fatalf("bad metadata entry = %+v", e)
		}
	}
	res = dispatchOK(t, s, "fs.list", p("path", root, "opts", map[string]any{"showHidden": true}))
	entries = res["entries"].([]Entry)
	if len(entries) != 4 {
		t.Fatalf("hidden entries = %+v", entries)
	}
	res = dispatchOK(t, s, "fs.list", p("path", root, "opts", map[string]any{
		"showHidden": true, "sortBy": "size", "sortOrder": "asc", "sortFoldersFirst": false,
	}))
	entries = res["entries"].([]Entry)
	if entries[0].Name != "sub" || entries[1].Name != "a.txt" || entries[2].Name != "b.txt" || entries[3].Name != ".secret" {
		t.Fatalf("sort order = %+v", entries)
	}
	res = dispatchOK(t, s, "fs.list", p("path", root, "opts", map[string]any{
		"sortBy": "name", "sortOrder": "asc", "sortFoldersFirst": true,
	}))
	entries = res["entries"].([]Entry)
	if !entries[0].IsDir || entries[0].Name != "sub" {
		t.Fatalf("folders-first = %+v", entries)
	}

	stat := dispatchOK(t, s, "fs.stat", p("path", filepath.Join(root, "b.txt")))
	if stat["size"].(uint64) != 5 || stat["name"] != "b.txt" || len(stat["mode"].(string)) != 10 {
		t.Fatalf("stat = %v", stat)
	}
	if we := dispatchErr(t, s, "fs.stat", p("path", filepath.Join(root, "missing"))); we.Code != protocol.ErrNotFound {
		t.Fatalf("missing stat code = %v", we.Code)
	}

	// Starred/recent/bookmarks virtual roots.
	dispatchOK(t, s, "fs.set_starred", p("path", filepath.Join(root, "a.txt"), "starred", true))
	dispatchOK(t, s, "fs.record_recent", p("path", filepath.Join(root, "b.txt")))
	s.store.SetBookmarks([]store.Bookmark{{Path: filepath.Join(root, "sub"), Label: "Sub"}})
	for _, tc := range []struct {
		vr, want string
	}{
		{"starred://", "a.txt"}, {"recent://", "b.txt"}, {"bookmarks://", "sub"},
	} {
		res = dispatchOK(t, s, "fs.list", p("path", tc.vr))
		es := res["entries"].([]Entry)
		if len(es) != 1 || es[0].Name != tc.want {
			t.Fatalf("%s entries = %+v", tc.vr, es)
		}
	}
	// Starred state must be present in normal listing too.
	res = dispatchOK(t, s, "fs.list", p("path", root))
	for _, e := range res["entries"].([]Entry) {
		if e.Name == "a.txt" && !e.Starred {
			t.Fatalf("starred flag missing from listing: %+v", e)
		}
	}
	meta := dispatchOK(t, s, "fs.get_metadata", p("path", filepath.Join(root, "a.txt")))
	if meta["starred"] != true {
		t.Fatalf("get_metadata = %v", meta)
	}
	paths := dispatchOK(t, s, "fs.starred_paths", p())["paths"].([]string)
	if len(paths) != 1 {
		t.Fatalf("starred_paths = %v", paths)
	}
	recent := dispatchOK(t, s, "fs.list_recent", p())["entries"].([]map[string]any)
	if len(recent) != 1 || recent[0]["path"] != filepath.Join(root, "b.txt") {
		t.Fatalf("list_recent = %v", recent)
	}
	dispatchOK(t, s, "fs.remove_recent", p("path", filepath.Join(root, "b.txt")))
	recent = dispatchOK(t, s, "fs.list_recent", p())["entries"].([]map[string]any)
	if len(recent) != 0 {
		t.Fatalf("remove_recent failed: %v", recent)
	}

	// Emoji/emblems/folder view round-trip.
	dispatchOK(t, s, "fs.set_emoji", p("path", filepath.Join(root, "a.txt"), "emoji", "🚀"))
	dispatchOK(t, s, "fs.set_emblems", p("path", filepath.Join(root, "a.txt"), "emblems", []any{"star"}))
	meta = dispatchOK(t, s, "fs.get_metadata", p("path", filepath.Join(root, "a.txt")))
	if meta["emoji"] != "🚀" || len(meta["emblems"].([]string)) != 1 {
		t.Fatalf("metadata = %v", meta)
	}
	dispatchOK(t, s, "fs.set_folder_view", p("path", root, "value", "grid"))
	if dispatchOK(t, s, "fs.get_folder_view", p("path", root))["value"] != "grid" {
		t.Fatal("folder view roundtrip failed")
	}
}

func TestFSMutationsTrashRestoreEmptyAndTextMedia(t *testing.T) {
	s, _ := newTestServer(t, "fs")
	root := filepath.Join(store.HomeDir(), "work")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "mkdir", "path", root, "target", "newdir"))
	if fi, err := os.Stat(filepath.Join(root, "newdir")); err != nil || !fi.IsDir() {
		t.Fatalf("mkdir failed: %v", err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "mkfile", "path", root, "target", "one.txt"))
	writeFile(t, filepath.Join(root, "one.txt"), "hello world")
	dispatchOK(t, s, "fs.mutate", p("kind", "rename", "path", filepath.Join(root, "one.txt"), "target", "two.txt"))
	if _, err := os.Stat(filepath.Join(root, "two.txt")); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "copy", "path", filepath.Join(root, "two.txt"), "target", filepath.Join(root, "newdir")))
	if _, err := os.Stat(filepath.Join(root, "newdir", "two.txt")); err != nil {
		t.Fatalf("copy failed: %v", err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "move", "path", filepath.Join(root, "newdir", "two.txt"), "target", filepath.Join(root, "three.txt")))
	if _, err := os.Stat(filepath.Join(root, "three.txt")); err != nil {
		t.Fatalf("move failed: %v", err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "chmod", "path", filepath.Join(root, "three.txt"), "target", "600"))
	if fi, _ := os.Stat(filepath.Join(root, "three.txt")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("chmod mode = %v", fi.Mode())
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "symlink", "path", filepath.Join(root, "link"), "target", filepath.Join(root, "three.txt")))
	fi, err := os.Lstat(filepath.Join(root, "link"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink failed: %v", err)
	}

	// Trash -> list trash:// -> restore -> trash again -> empty.
	trashed := filepath.Join(root, "three.txt")
	dispatchOK(t, s, "fs.mutate", p("kind", "trash", "path", trashed))
	if _, err := os.Stat(trashed); !os.IsNotExist(err) {
		t.Fatalf("source still exists after trash: %v", err)
	}
	res := dispatchOK(t, s, "fs.list", p("path", "trash://"))
	entries := res["entries"].([]Entry)
	if len(entries) != 1 || entries[0].OriginalPath != trashed {
		t.Fatalf("trash listing = %+v", entries)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "restore", "path", entries[0].Path))
	if _, err := os.Stat(trashed); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	dispatchOK(t, s, "fs.mutate", p("kind", "trash", "path", trashed))
	dispatchOK(t, s, "fs.mutate", p("kind", "empty_trash"))
	res = dispatchOK(t, s, "fs.list", p("path", "trash://"))
	if len(res["entries"].([]Entry)) != 0 {
		t.Fatalf("trash not empty: %v", res)
	}

	// Delete recursive.
	writeFile(t, filepath.Join(root, "newdir", "x.txt"), "x")
	dispatchOK(t, s, "fs.mutate", p("kind", "delete", "path", filepath.Join(root, "newdir")))
	if _, err := os.Stat(filepath.Join(root, "newdir")); !os.IsNotExist(err) {
		t.Fatal("delete failed")
	}

	// read_text truncation + invalid UTF-8 sanitised; extract_text.
	data := append([]byte("abc\xffdef"), make([]byte, 0)...)
	writeFile(t, filepath.Join(root, "text.bin"), string(data))
	rt := dispatchOK(t, s, "fs.read_text", p("path", filepath.Join(root, "text.bin"), "maxBytes", int64(4)))
	if rt["truncated"] != true || len(rt["text"].(string)) == 0 || strings.ContainsRune(rt["text"].(string), '\uFFFD') {
		t.Fatalf("read_text = %v", rt)
	}
	// Office docx-like zip extraction.
	docx := filepath.Join(root, "doc.docx")
	f, _ := os.Create(docx)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0"?><w:document><w:body><w:p><w:t>Hello Office</w:t></w:p></w:body></w:document>`))
	_ = zw.Close()
	_ = f.Close()
	ex := dispatchOK(t, s, "fs.extract_text", p("path", docx))
	if !strings.Contains(ex["text"].(string), "Hello Office") {
		t.Fatalf("extract_text = %v", ex)
	}

	// probe_media image dimensions.
	pngPath := filepath.Join(root, "pic.png")
	makePNG(t, pngPath, 13, 7)
	media := dispatchOK(t, s, "fs.probe_media", p("path", pngPath))
	if media["kind"] != "image" || media["width"].(int64) != 13 || media["height"].(int64) != 7 {
		t.Fatalf("probe_media = %v", media)
	}
	// git_status placeholder.
	gs := dispatchOK(t, s, "fs.git_status", p("path", root))
	if _, ok := gs["statuses"]; !ok {
		t.Fatalf("git_status = %v", gs)
	}
	// admin trash + list_trash.
	writeFile(t, filepath.Join(root, "admin.txt"), "a")
	dispatchOK(t, s, "fs.admin", p("action", "trash", "path", filepath.Join(root, "admin.txt")))
	lt := dispatchOK(t, s, "fs.list_trash", p())
	if len(lt["entries"].([]Entry)) != 1 {
		t.Fatalf("list_trash = %v", lt)
	}
}

// ---------- system ----------

func writeExecutable(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSystemPlacesBookmarksEmojiAndDrives(t *testing.T) {
	s, buf := newTestServer(t, "system")
	home := store.HomeDir()
	cfgRoot := store.ConfigRoot()
	writeFile(t, filepath.Join(cfgRoot, "user-dirs.dirs"),
		"XDG_DESKTOP_DIR=\"$HOME/Área de Trabalho\"\nXDG_DOCUMENTS_DIR=\"$HOME/Docs\"\nXDG_DOWNLOAD_DIR=\"$HOME/Downloads\"\n")
	places := dispatchOK(t, s, "system.places", p())["places"].([]map[string]any)
	foundDesktop := false
	for _, pl := range places {
		if pl["key"] == "desktop" && pl["path"] == filepath.Join(home, "Área de Trabalho") {
			foundDesktop = true
		}
	}
	if !foundDesktop {
		t.Fatalf("localized places = %+v", places)
	}
	dispatchOK(t, s, "system.set_bookmarks", p("bookmarks", []any{
		map[string]any{"path": filepath.Join(home, "Docs"), "label": "Docs"},
		map[string]any{"path": "smb://server/share", "label": "Server"},
	}))
	bm := dispatchOK(t, s, "system.get_bookmarks", p())["bookmarks"].([]map[string]any)
	if len(bm) != 2 || bm[0]["path"] != filepath.Join(home, "Docs") {
		t.Fatalf("bookmarks = %v", bm)
	}
	// Emoji search using repo assets.
	t.Setenv("SUCURI_ASSETS_DIR", filepath.Join("..", "..", "..", "..", "assets"))
	emo := dispatchOK(t, s, "system.search_emojis", p("query", "grinning", "limit", int64(5)))
	if len(emo["emojis"].([]map[string]any)) == 0 {
		t.Fatalf("emoji search empty: %v", emo)
	}
	empty := dispatchOK(t, s, "system.search_emojis", p("category", "smileys", "limit", int64(3)))
	if len(empty["emojis"].([]map[string]any)) != 3 {
		t.Fatalf("emoji category = %v", empty)
	}
	if dispatchOK(t, s, "system.home", p())["path"] != home {
		t.Fatal("system.home mismatch")
	}
	if dispatchOK(t, s, "system.list_actions", p())["actions"] == nil {
		t.Fatal("list_actions missing")
	}

	// Fake lsblk for drives + mountable devices.
	usbMount := filepath.Join(home, "MountedUSB")
	if err := os.MkdirAll(usbMount, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	lsblkJSON := `{"blockdevices":[
	  {"name":"sda","path":"/dev/sda","type":"disk","fstype":null,"label":null,"size":1000,"rm":false,"mountpoint":null,"children":[
	    {"name":"sda1","path":"/dev/sda1","type":"part","fstype":"ext4","label":"boot","size":100,"rm":false,"mountpoint":"/boot"},
	    {"name":"sda2","path":"/dev/sda2","type":"part","fstype":"ext4","label":"root","size":800,"rm":false,"mountpoint":"/"}
	  ]},
	  {"name":"sdb1","path":"/dev/sdb1","type":"part","fstype":"vfat","label":"USB","size":2000,"rm":true,"mountpoint":"` + usbMount + `"},
	  {"name":"sdc1","path":"/dev/sdc1","type":"part","fstype":"exfat","label":"Backup","size":4000,"rm":true,"mountpoint":null},
	  {"name":"loop0","path":"/dev/loop0","type":"loop","fstype":"squashfs","label":null,"size":100,"rm":false,"mountpoint":"/snap/x"}
	]}`
	writeExecutable(t, bin, "lsblk", "cat <<'EOF'\n"+lsblkJSON+"\nEOF")
	writeExecutable(t, bin, "udisksctl", "echo mounted; exit 0")
	writeExecutable(t, bin, "findmnt", "echo "+usbMount+"; exit 0")
	writeExecutable(t, bin, "gio", "exit 0")
	writeExecutable(t, bin, "x-terminal-emulator", "exit 0")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SUCURI_DRIVES_POLL_MS", "50")

	drives := dispatchOK(t, s, "system.drives", p())["drives"].([]Drive)
	// ParseLsblk filters /boot and /; our temp path is included.
	var foundUSB bool
	for _, d := range drives {
		if d.Path == usbMount && d.Name == "USB" {
			foundUSB = true
		}
	}
	if !foundUSB {
		t.Fatalf("USB drive missing: %+v", drives)
	}
	devs := dispatchOK(t, s, "system.mountable", p())["devices"].([]Mountable)
	foundDevice := false
	for _, d := range devs {
		if d.Device == "/dev/sdc1" && d.Label == "Backup" && d.Removable {
			foundDevice = true
		}
	}
	if !foundDevice {
		t.Fatalf("mountable missing: %+v", devs)
	}
	if _, err := s.dispatch("system.mount", "req", p("device", "/dev/sdc1")); err != nil {
		t.Fatalf("mount: %v", err)
	}
	waitFrames(t, buf, 2*time.Second, func(frames []map[string]any) bool {
		for _, f := range frames {
			if f["type"] == "event" && f["event"] == "system.drives_changed" {
				params := f["params"].(map[string]any)
				_, okDrives := params["drives"]
				_, okMnt := params["mountable"]
				return okDrives && okMnt
			}
		}
		return false
	})
	if r := dispatchOK(t, s, "system.mount_remote", p("uri", "sftp://user@host/srv")); r["ok"] != true {
		t.Fatalf("mount_remote = %v", r)
	}
	if we := dispatchErr(t, s, "system.mount_remote", p("uri", "not-a-uri")); we.Code != protocol.ErrInvalidPath {
		t.Fatalf("bad remote URI code = %v", we.Code)
	}
	dispatchOK(t, s, "system.log_error", p("category", "test", "message", "hello log"))
	log := dispatchOK(t, s, "system.read_log", p())["text"].(string)
	if !strings.Contains(log, "test: hello log") {
		t.Fatalf("log = %q", log)
	}
	if dispatchOK(t, s, "system.open_terminal", p("dir", home))["ok"] != true {
		t.Fatal("open_terminal failed (fake terminal expected)")
	}
	// open_with scans .desktop entries and matches MIME types.
	appsDir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "applications")
	writeFile(t, filepath.Join(appsDir, "test.desktop"),
		"[Desktop Entry]\nType=Application\nName=Test App\nExec=true %F\nMimeType=text/plain;\n")
	writeExecutable(t, bin, "xdg-mime", `if [ "$1" = query ] && [ "$2" = filetype ]; then echo text/plain; elif [ "$1" = query ] && [ "$2" = default ]; then echo test.desktop; else exit 0; fi`)
	ow := dispatchOK(t, s, "system.open_with", p("path", filepath.Join(home, "a.txt")))
	foundTestApp := false
	for _, v := range ow["apps"].([]map[string]any) {
		if v["id"] == "test.desktop" && v["default"] == true {
			foundTestApp = true
		}
	}
	if ow["mime"] != "text/plain" || !foundTestApp {
		t.Fatalf("open_with = %v", ow)
	}
}

func TestSystemDrivesParserFiltersAndFallback(t *testing.T) {
	ss := &SystemState{s: &Server{}}
	usb := t.TempDir()
	data := []byte(`{"blockdevices":[
	  {"name":"sda1","path":"/dev/sda1","type":"part","fstype":"ext4","label":"boot","size":1,"rm":false,"mountpoint":"/boot"},
	  {"name":"sdb1","path":"/dev/sdb1","type":"part","fstype":"ext4","label":"MyUSB","size":1,"rm":true,"mountpoint":"` + usb + `"},
	  {"name":"sdc1","path":"/dev/sdc1","type":"part","fstype":"vfat","label":null,"size":1,"rm":true,"mountpoint":null},
	  {"name":"sr0","path":"/dev/sr0","type":"rom","fstype":"iso9660","label":null,"size":1,"rm":true,"mountpoint":"/run/media/u/CD"}
	]}`)
	drives, mnts := ss.parseLsblk(data)
	seenUSB := false
	for _, d := range drives {
		if d.Path == "/boot" {
			t.Fatal("/boot should be filtered")
		}
		if d.Path == usb && d.Name == "MyUSB" && d.Removable {
			seenUSB = true
		}
	}
	if !seenUSB {
		t.Fatalf("drives = %+v", drives)
	}
	if len(mnts) != 1 || mnts[0].Device != "/dev/sdc1" {
		t.Fatalf("mountables = %+v", mnts)
	}
	// Default name when label is empty and mountpoint is /run/media/u/CD.
	if got := driveName("/run/media/u/CD", "/dev/sr0", ""); got != "CD" {
		t.Fatalf("driveName = %q", got)
	}
	if !driveIsVirtual("tmpfs") || !driveIsSystemMount("/proc") || driveIsSystemMount("/media/u/USB") {
		t.Fatal("drive filters wrong")
	}
}

// ---------- search / sizer / watch ----------

func TestSearchSizerWatch(t *testing.T) {
	s, buf := newTestServer(t, "search")
	root := filepath.Join(store.HomeDir(), "tree")
	writeFile(t, filepath.Join(root, "findme.txt"), "abc")
	writeFile(t, filepath.Join(root, "other.txt"), "def")
	writeFile(t, filepath.Join(root, "sub", "findme2.md"), "ghi")

	res := dispatchOK(t, s, "search.start", p("job_id", "job-1", "root", root, "query", "findme", "recursive", true))
	if res["accepted"] != true {
		t.Fatalf("search.start = %v", res)
	}
	frames := waitFrames(t, buf, 3*time.Second, func(fs []map[string]any) bool {
		for _, f := range fs {
			if f["type"] == "event" && f["event"] == "search.batch" && f["job_id"] == "job-1" {
				if params, ok := f["params"].(map[string]any); ok && params["done"] == true {
					return true
				}
			}
		}
		return false
	})
	hits := 0
	for _, f := range frames {
		if f["type"] == "event" && f["event"] == "search.batch" && f["job_id"] == "job-1" {
			hits += len(f["params"].(map[string]any)["hits"].([]any))
		}
	}
	if hits != 2 {
		t.Fatalf("search hits = %d frames=%v", hits, frames)
	}
	if dispatchOK(t, s, "search.cancel", p("job_id", "job-1"))["accepted"] != true {
		t.Fatal("search.cancel")
	}

	// sizer on its own worker, sharing test env root.
	isolate(t)
	buf2 := &syncBuf{}
	s2 := NewServer("sizer", protocol.NewConn(strings.NewReader(""), buf2), store.New(), context.Background())
	t.Cleanup(func() { s2.Close() })
	dir := filepath.Join(store.HomeDir(), "sized")
	writeFile(t, filepath.Join(dir, "a.bin"), strings.Repeat("x", 100))
	writeFile(t, filepath.Join(dir, "nested", "b.bin"), strings.Repeat("y", 40))
	res = dispatchOK(t, s2, "sizer.start", p("job_id", "siz-1", "paths", []any{dir}, "max_ms", int64(5000)))
	if res["accepted"] != true {
		t.Fatalf("sizer.start = %v", res)
	}
	frames = waitFrames(t, buf2, 3*time.Second, func(fs []map[string]any) bool {
		for _, f := range fs {
			if f["type"] == "event" && f["event"] == "sizer.done" && f["job_id"] == "siz-1" {
				return true
			}
		}
		return false
	})
	var sizerItems []any
	for _, f := range frames {
		if f["type"] == "event" && f["event"] == "sizer.batch" && f["job_id"] == "siz-1" {
			sizerItems = f["params"].(map[string]any)["items"].([]any)
		}
	}
	if len(sizerItems) != 1 {
		t.Fatalf("sizer items = %v", sizerItems)
	}
	item := sizerItems[0].(map[string]any)
	if item["total_bytes"].(float64) != 140 || item["file_count"].(float64) != 2 || item["state"] != "done" {
		t.Fatalf("sizer item = %v", item)
	}
	// Stop returns accepted-ish shape.
	if dispatchOK(t, s2, "sizer.stop", p("job_id", "siz-1"))["stopped"] != true {
		t.Fatal("sizer.stop")
	}
	if _, ok := dispatchOK(t, s2, "sizer.join", p())["done"]; !ok {
		t.Fatal("sizer.join")
	}

	// watch on its own worker.
	isolate(t)
	buf3 := &syncBuf{}
	s3 := NewServer("watch", protocol.NewConn(strings.NewReader(""), buf3), store.New(), context.Background())
	t.Cleanup(func() { s3.Close() })
	t.Setenv("SUCURI_WATCH_POLL_MS", "20")
	watched := filepath.Join(store.HomeDir(), "watched")
	if err := os.MkdirAll(watched, 0o755); err != nil {
		t.Fatal(err)
	}
	if dispatchOK(t, s3, "watch.start", p("sub", "sub-1", "path", watched))["accepted"] != true {
		t.Fatal("watch.start failed")
	}
	time.Sleep(50 * time.Millisecond)
	writeFile(t, filepath.Join(watched, "new.txt"), "hi")
	waitFrames(t, buf3, 3*time.Second, func(fs []map[string]any) bool {
		for _, f := range fs {
			if f["type"] == "event" && f["event"] == "watch.event" && f["job_id"] == "sub-1" {
				params := f["params"].(map[string]any)
				return params["sub"] == "sub-1" && params["path"] == watched
			}
		}
		return false
	})
	if dispatchOK(t, s3, "watch.stop", p("sub", "sub-1"))["stopped"] != true {
		t.Fatal("watch.stop")
	}
}

// ---------- transfer ----------

func countEvents(frames []map[string]any, name string) int {
	n := 0
	for _, f := range frames {
		if f["type"] == "event" && f["event"] == name {
			n++
		}
	}
	return n
}

func waitEvents(t *testing.T, buf *syncBuf, name string, want int, timeout time.Duration) []map[string]any {
	t.Helper()
	return waitFrames(t, buf, timeout, func(fs []map[string]any) bool {
		return countEvents(fs, name) >= want
	})
}

func TestTransferCopyMoveConflicts(t *testing.T) {
	s, buf := newTestServer(t, "transfer")
	root := filepath.Join(store.HomeDir(), "xfer")
	src := filepath.Join(root, "src.txt")
	dest := filepath.Join(root, "dest")
	writeFile(t, src, "hello")
	_ = os.MkdirAll(dest, 0o755)

	res := dispatchOK(t, s, "transfer.start", p("kind", "copy", "dest_dir", dest,
		"items", []any{map[string]any{"src": src}}))
	waitEvents(t, buf, "transfer.done", 1, 3*time.Second)
	data, _ := os.ReadFile(filepath.Join(dest, "src.txt"))
	if string(data) != "hello" {
		t.Fatalf("copied data = %q", data)
	}

	// Conflict + overwrite resolution.
	writeFile(t, filepath.Join(dest, "src.txt"), "old")
	res = dispatchOK(t, s, "transfer.start", p("kind", "copy", "dest_dir", dest,
		"items", []any{map[string]any{"src": src}}))
	jobID := res["job_id"].(int64)
	frames := waitEvents(t, buf, "transfer.conflict", 1, 3*time.Second)
	conflictID := ""
	for _, f := range frames {
		if f["type"] == "event" && f["event"] == "transfer.conflict" {
			if f["params"].(map[string]any)["jobId"].(float64) == float64(jobID) {
				conflictID = f["params"].(map[string]any)["conflict_id"].(string)
			}
		}
	}
	if conflictID == "" {
		t.Fatal("missing conflict_id")
	}
	dispatchOK(t, s, "transfer.resolve", p("job_id", jobID, "conflict_id", conflictID, "choice", "overwrite"))
	waitEvents(t, buf, "transfer.done", 2, 3*time.Second)
	data, _ = os.ReadFile(filepath.Join(dest, "src.txt"))
	if string(data) != "hello" {
		t.Fatalf("overwritten data = %q", data)
	}

	// keep_both policy.
	res = dispatchOK(t, s, "transfer.start", p("kind", "copy", "dest_dir", dest,
		"conflict_policy", "keep_both",
		"items", []any{map[string]any{"src": src}}))
	_ = res
	waitEvents(t, buf, "transfer.done", 3, 3*time.Second)
	matches, _ := filepath.Glob(filepath.Join(dest, "src*.txt"))
	if len(matches) < 2 {
		t.Fatalf("keep_both files = %v", matches)
	}

	// Move.
	res = dispatchOK(t, s, "transfer.start", p("kind", "move", "dest_dir", dest,
		"items", []any{map[string]any{"src": src, "destName": "moved.txt"}}))
	_ = res
	waitEvents(t, buf, "transfer.done", 4, 3*time.Second)
	if _, err := os.Stat(filepath.Join(dest, "moved.txt")); err != nil {
		t.Fatalf("move destination missing: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("move source still present: %v", err)
	}
}

// ---------- pty ----------

func TestPTYLifecycle(t *testing.T) {
	s, buf := newTestServer(t, "pty")
	cwd := store.HomeDir()
	res := dispatchOK(t, s, "pty.open", p("id", "sess-1", "cols", int64(80), "rows", int64(24), "cwd", cwd))
	if res["ok"] != true {
		t.Fatalf("pty.open = %v", res)
	}
	dispatchOK(t, s, "pty.write", p("id", "sess-1", "data", "echo marker42\n"))
	frames := waitFrames(t, buf, 5*time.Second, func(fs []map[string]any) bool {
		for _, f := range fs {
			if f["type"] == "event" && f["event"] == "pty.data" && f["stream_id"] == "sess-1" {
				params := f["params"].(map[string]any)
				if chunk, ok := params["chunk"].(string); ok && strings.Contains(chunk, "marker42") {
					return true
				}
			}
		}
		return false
	})
	if len(frames) == 0 {
		t.Fatal("no pty frames")
	}
	dispatchOK(t, s, "pty.resize", p("id", "sess-1", "cols", int64(100), "rows", int64(30)))
	dispatchOK(t, s, "pty.close", p("id", "sess-1"))
	s.ptyState.close()
}

// ---------- archive / hash ----------

func TestArchiveHash(t *testing.T) {
	s, _ := newTestServer(t, "archive")
	root := filepath.Join(store.HomeDir(), "arch")
	writeFile(t, filepath.Join(root, "one.txt"), "one")
	writeFile(t, filepath.Join(root, "sub", "two.txt"), "two")
	archivePath := filepath.Join(root, "out", "probe.zip")
	res := dispatchOK(t, s, "archive.create", p("dest_dir", filepath.Join(root, "out"), "name", "probe", "format", "zip",
		"srcs", []any{filepath.Join(root, "one.txt"), filepath.Join(root, "sub")}))
	if res["path"] != archivePath || res["ok"] != true {
		t.Fatalf("archive.create = %v", res)
	}
	list := dispatchOK(t, s, "archive.list", p("path", archivePath))["entries"].([]map[string]any)
	names := map[string]bool{}
	for _, e := range list {
		names[e["name"].(string)] = true
	}
	if !names["one.txt"] || !names["sub/two.txt"] {
		t.Fatalf("zip entries = %v", list)
	}
	dest := filepath.Join(root, "extracted")
	ex := dispatchOK(t, s, "archive.extract", p("archive", archivePath, "dest_dir", dest))
	if ex["ok"] != true {
		t.Fatalf("extract = %v", ex)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "sub", "two.txt"))
	if string(got) != "two" {
		t.Fatalf("extracted file = %q", got)
	}
	// tar.gz
	tarPath := filepath.Join(root, "out", "probe.tar.gz")
	dispatchOK(t, s, "archive.create", p("dest_dir", filepath.Join(root, "out"), "name", "probe", "format", "tar.gz",
		"srcs", []any{filepath.Join(root, "one.txt")}))
	list = dispatchOK(t, s, "archive.list", p("path", tarPath))["entries"].([]map[string]any)
	if len(list) != 1 || list[0]["name"] != "one.txt" {
		t.Fatalf("tar list = %v", list)
	}
	dest2 := filepath.Join(root, "extracted2")
	dispatchOK(t, s, "archive.extract", p("archive", tarPath, "dest_dir", dest2))
	got, _ = os.ReadFile(filepath.Join(dest2, "one.txt"))
	if string(got) != "one" {
		t.Fatalf("tar extracted = %q", got)
	}
	// Path traversal rejected.
	badZip := filepath.Join(root, "out", "evil.zip")
	f, _ := os.Create(badZip)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../evil.txt")
	_, _ = w.Write([]byte("bad"))
	_ = zw.Close()
	_ = f.Close()
	we := dispatchErr(t, s, "archive.extract", p("archive", badZip, "dest_dir", filepath.Join(root, "evilout")))
	if we.Code != protocol.ErrInvalidPath {
		t.Fatalf("traversal code = %v", we.Code)
	}

	hs, _ := newTestServer(t, "hash")
	hashPath := filepath.Join(store.HomeDir(), "hashme")
	writeFile(t, hashPath, "hello")
	hr := dispatchOK(t, hs, "hash.file", p("path", hashPath, "algorithm", "sha256"))
	sum := sha256.Sum256([]byte("hello"))
	if hr["digest"] != hex.EncodeToString(sum[:]) || hr["bytes_read"].(int64) != 5 {
		t.Fatalf("hash = %v", hr)
	}
	missing := dispatchOK(t, hs, "hash.file", p("path", filepath.Join(store.HomeDir(), "missing")))
	if missing["digest"] != "" || missing["bytes_read"].(int64) != 0 {
		t.Fatalf("missing hash = %v", missing)
	}
}

// ---------- thumb / pdf ----------

func TestThumbAndPDF(t *testing.T) {
	s, _ := newTestServer(t, "thumb")
	root := store.HomeDir()
	pngPath := filepath.Join(root, "img.png")
	raw := makePNG(t, pngPath, 24, 16)
	if dispatchOK(t, s, "thumb.kind", p("path", pngPath))["kind"] != "raster" {
		t.Fatal("thumb.kind raster")
	}
	if dispatchOK(t, s, "thumb.kind", p("path", filepath.Join(root, "x.unknown")))["kind"] != "unsupported" {
		t.Fatal("thumb.kind unsupported")
	}
	keyRes := dispatchOK(t, s, "thumb.freedesktop_name", p("path", pngPath))
	key := keyRes["name"].(string)
	if len(key) != 32 {
		t.Fatalf("thumb key = %v", keyRes)
	}
	put := dispatchOK(t, s, "thumb.cache_put", p("key", key, "data", base64.StdEncoding.EncodeToString(raw)))
	if put["stored"] != true {
		t.Fatal("cache_put failed")
	}
	got := dispatchOK(t, s, "thumb.cache_get", p("key", key))
	if got["found"] != true || got["data"] != base64.StdEncoding.EncodeToString(raw) {
		t.Fatalf("cache_get = %v", got)
	}
	if dispatchOK(t, s, "thumb.cache_total", p())["bytes"].(int64) <= 0 {
		t.Fatal("cache_total <= 0")
	}
	if dispatchOK(t, s, "thumb.cache_evict", p("max_bytes", int64(0)))["evicted"] != 0 {
		t.Fatal("evict 0")
	}
	gen := dispatchOK(t, s, "thumb.generate", p("path", pngPath, "size", int64(64)))
	if gen["supported"] != true || gen["kind"] != "raster" {
		t.Fatalf("generate = %v", gen)
	}
	decoded, err := base64.StdEncoding.DecodeString(gen["data"].(string))
	if err != nil || len(decoded) == 0 {
		t.Fatalf("generate data invalid: %v", err)
	}
	unsupported := dispatchOK(t, s, "thumb.generate", p("path", filepath.Join(root, "foo.zzz")))
	if unsupported["supported"] != false {
		t.Fatalf("unsupported thumb = %v", unsupported)
	}

	ps, _ := newTestServer(t, "pdf")
	we := dispatchErr(t, ps, "pdf.info", p("path", filepath.Join(store.HomeDir(), "none.pdf")))
	if we.Code != protocol.ErrInvalidRequest {
		t.Fatalf("pdf info missing code = %v", we.Code)
	}
	// Unsupported method is rejected.
	if _, err := ps.dispatch("pdf.outline", "req", p("path", "x")); err == nil || toWireError(err).Code != protocol.ErrUnsupportedMethod {
		t.Fatalf("pdf.outline err = %v", err)
	}
	if _, err := exec.LookPath("pdfinfo"); err == nil {
		// Optional live tool smoke test.
		if _, err := exec.LookPath("pdftoppm"); err == nil {
			pdfPath := filepath.Join(store.HomeDir(), "min.pdf")
			writeFile(t, pdfPath, "%PDF-1.1\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n")
			info := dispatchOK(t, ps, "pdf.info", p("path", pdfPath))
			if info["pages"].(int64) < 1 {
				t.Fatalf("pdf info = %v", info)
			}
			render := dispatchOK(t, ps, "pdf.render_page", p("path", pdfPath, "page", int64(0), "zoom", 1.0))
			if render["format"] != "png" || render["data"] == "" {
				t.Fatalf("pdf render = %v", render)
			}
		}
	}
}
