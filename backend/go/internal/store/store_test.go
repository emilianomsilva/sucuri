package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateEnv(t *testing.T) (home, config, data string) {
	t.Helper()
	root := t.TempDir()
	home = filepath.Join(root, "home")
	config = filepath.Join(root, "config")
	data = filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	for _, d := range []string{home, config, data, cache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CACHE_HOME", cache)
	return
}

func TestAtomicWriteAndJSONState(t *testing.T) {
	isolateEnv(t)
	st := New()
	path := filepath.Join(st.ConfigDir(), "example.json")
	if err := AtomicWrite(path, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != `{"a":1}` {
		t.Fatalf("unexpected content: %q err=%v", data, err)
	}
}

func TestSettingsSessionThemes(t *testing.T) {
	isolateEnv(t)
	st := New()
	dir := st.ConfigDir()

	raw, err := st.LoadSettingsRaw(dir)
	if err != nil || string(raw) != `{}` {
		t.Fatalf("missing settings = %q, %v", raw, err)
	}
	in := json.RawMessage(`{"version":1,"files":{"showHidden":true}}`)
	if err := st.SaveSettingsRaw(dir, in); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadSettingsRaw(dir)
	if err != nil || !strings.Contains(string(got), `"showHidden":true`) {
		t.Fatalf("settings roundtrip = %q err=%v", got, err)
	}
	if err := st.ResetSettings(dir); err != nil {
		t.Fatal(err)
	}
	got, _ = st.LoadSettingsRaw(dir)
	if string(got) != `{}` {
		t.Fatalf("reset settings = %q", got)
	}

	sess := json.RawMessage(`{"tabs":[{"id":"tab-1","path":"/tmp"}]}`)
	if err := st.SaveSessionRaw(dir, sess); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadSessionRaw(dir)
	if err != nil || !strings.Contains(string(loaded), "tab-1") {
		t.Fatalf("session load = %q err=%v", loaded, err)
	}
	if empty, _ := st.LoadSessionRaw(t.TempDir()); empty != nil {
		t.Fatalf("expected nil missing session, got %q", empty)
	}

	theme := json.RawMessage(`{"id":"my_theme-1","tokens":{}}`)
	if _, err := st.ImportTheme(dir, theme); err != nil {
		t.Fatal(err)
	}
	bad := json.RawMessage(`{"id":"../escape","tokens":{}}`)
	if _, err := st.ImportTheme(dir, bad); err == nil {
		t.Fatal("path traversal theme id accepted")
	}
	themes, err := st.ListThemes(dir)
	if err != nil || len(themes) != 1 || !strings.Contains(string(themes[0]), "my_theme-1") {
		t.Fatalf("themes = %v err=%v", themes, err)
	}
}

func TestStarredRecentFolderViewsAndKV(t *testing.T) {
	isolateEnv(t)
	st := New()
	if err := st.SetStarred("/a", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetStarred("/b", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetStarred("/a", false); err != nil {
		t.Fatal(err)
	}
	starred := st.Starred()
	if len(starred) != 1 || starred[0] != "/b" || !st.IsStarred("/b") || st.IsStarred("/a") {
		t.Fatalf("starred = %v", starred)
	}

	for i := 0; i < 55; i++ {
		_ = st.AddRecent(filepath.Join("/p", string(rune('a'+i%26)), string(rune('0'+i%10))))
	}
	if len(st.Recent()) > 50 {
		t.Fatalf("recent not capped: %d", len(st.Recent()))
	}
	_ = st.AddRecent("/p/special")
	if st.Recent()[len(st.Recent())-1] != "/p/special" {
		t.Fatalf("recent tail = %v", st.Recent())
	}
	_ = st.RemoveRecent("/p/special")
	if len(st.Recent()) > 0 && st.Recent()[len(st.Recent())-1] == "/p/special" {
		t.Fatal("recent not removed")
	}

	if err := st.SetFolderView("/dir", "grid"); err != nil {
		t.Fatal(err)
	}
	if st.GetFolderView("/dir") != "grid" {
		t.Fatal("folder view lost")
	}
	_ = st.SetFolderView("/dir", "")
	if st.GetFolderView("/dir") != "" {
		t.Fatal("folder view not cleared")
	}

	if err := st.SetEmoji("/x", "🔥"); err != nil {
		t.Fatal(err)
	}
	if st.Emoji("/x") != "🔥" {
		t.Fatal("emoji lost")
	}
	if err := st.SetEmblems("/x", []string{"star", "lock"}); err != nil {
		t.Fatal(err)
	}
	emb := st.Emblems("/x")
	if len(emb) != 2 || emb[0] != "star" || emb[1] != "lock" {
		t.Fatalf("emblems = %v", emb)
	}
	_ = st.SetEmoji("/x", "")
	if st.Emoji("/x") != "" {
		t.Fatal("emoji not removed")
	}
}

func TestBookmarksGTKSyncAndURIHandling(t *testing.T) {
	home, _, _ := isolateEnv(t)
	st := New()
	gtkDir := filepath.Join(ConfigRoot(), "gtk-3.0")
	if err := os.MkdirAll(gtkDir, 0o700); err != nil {
		t.Fatal(err)
	}
	gtkFile := filepath.Join(gtkDir, "bookmarks")
	foreign := "# keep this comment\n"
	specialPath := filepath.Join(home, "My Documents")
	gtkContent := foreign +
		"file://" + PercentEncodePath(specialPath) + " My Docs\n" +
		"smb://server/share Work Share\n" +
		"file:///tmp/foreign Foreign\n"
	if err := os.WriteFile(gtkFile, []byte(gtkContent), 0o600); err != nil {
		t.Fatal(err)
	}
	st = New()
	bms := st.Bookmarks()
	if len(bms) != 3 {
		t.Fatalf("expected 3 bookmarks, got %+v", bms)
	}
	foundFile, foundSMB := false, false
	for _, b := range bms {
		if b.Path == specialPath && b.Label == "My Docs" {
			foundFile = true
		}
		if b.Path == "smb://server/share" && b.Label == "Work Share" {
			foundSMB = true
		}
	}
	if !foundFile || !foundSMB {
		t.Fatalf("parsed bookmarks = %+v", bms)
	}

	// Replacing bookmarks must preserve foreign GTK lines, preserve non-file
	// URIs intact, and encode paths with spaces.
	if err := st.SetBookmarks([]Bookmark{
		{Path: specialPath, Label: "My Docs Renamed"},
		{Path: "smb://server/share", Label: "Work"},
		{Path: "/tmp/new path", Label: "New"},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(gtkFile)
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	if !strings.Contains(body, "# keep this comment") {
		t.Fatalf("foreign comment lost: %q", body)
	}
	if !strings.Contains(body, "file:///tmp/foreign Foreign") {
		t.Fatalf("unmanaged line lost: %q", body)
	}
	if !strings.Contains(body, "file://"+PercentEncodePath(specialPath)+" My Docs Renamed") {
		t.Fatalf("path encoding wrong: %q", body)
	}
	if !strings.Contains(body, "smb://server/share Work\n") {
		t.Fatalf("non-file URI mangled: %q", body)
	}
	if !strings.Contains(body, "file:///tmp/new%20path New") {
		t.Fatalf("new path encoding wrong: %q", body)
	}
	if !strings.Contains(body, "\n") {
		t.Fatal("empty body")
	}
	rt := New().Bookmarks()
	foundRenamed, foundNew, foundSMB := false, false, false
	for _, b := range rt {
		if b.Path == specialPath && b.Label == "My Docs Renamed" {
			foundRenamed = true
		}
		if b.Path == "/tmp/new path" && b.Label == "New" {
			foundNew = true
		}
		if b.Path == "smb://server/share" && b.Label == "Work" {
			foundSMB = true
		}
	}
	if !foundRenamed || !foundNew || !foundSMB {
		t.Fatalf("roundtrip bookmarks = %+v", rt)
	}
}

func TestPercentEncodeDecodeAndGTKParser(t *testing.T) {
	in := "/tmp/a b/ç %#.png"
	enc := PercentEncodePath(in)
	if !strings.HasPrefix(enc, "/tmp/a%20b/") || strings.Contains(enc, " ") {
		t.Fatalf("encoded = %q", enc)
	}
	if dec := PercentDecode(enc); dec != in {
		t.Fatalf("decoded = %q want %q", dec, in)
	}
	path, label, ok := ParseGTKBookmarkLine("file:///home/u/My%20Docs Label with spaces")
	if !ok || path != "/home/u/My Docs" || label != "Label with spaces" {
		t.Fatalf("parsed = %q %q %v", path, label, ok)
	}
	if _, _, ok := ParseGTKBookmarkLine("# comment"); ok {
		t.Fatal("comment parsed as bookmark")
	}
	if path, _, ok := ParseGTKBookmarkLine("sftp://host/path"); !ok || path != "sftp://host/path" {
		t.Fatal("non-file uri rejected")
	}
}

func TestDataAndCacheDirs(t *testing.T) {
	home, _, _ := isolateEnv(t)
	if HomeDir() != home {
		t.Fatalf("HomeDir = %q", HomeDir())
	}
	if filepath.Base(DataDir()) != "sucuri" || filepath.Base(CacheDir()) != "sucuri" {
		t.Fatalf("dirs = %q %q", DataDir(), CacheDir())
	}
}
