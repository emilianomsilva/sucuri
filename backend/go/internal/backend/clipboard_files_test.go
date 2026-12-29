package backend

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestClipboardURIParsingAndEncoding(t *testing.T) {
	dir := t.TempDir()
	paths := []string{
		filepath.Join(dir, "My File é.txt"),
		filepath.Join(dir, "second#file&name.txt"),
	}
	uris := filePathsToList(paths)
	if !strings.Contains(uris, "%") {
		t.Fatalf("expected percent-encoded URI list, got %q", uris)
	}
	got := parseClipboardURIs(uris)
	if len(got) != len(paths) {
		t.Fatalf("parseClipboardURIs(%q) = %q, want %d paths", uris, got, len(paths))
	}
	for i := range paths {
		if got[i] != paths[i] {
			t.Errorf("round-trip path[%d] = %q, want %q", i, got[i], paths[i])
		}
	}
	// text/uri-list comments, GNOME copy/cut headers and CRLF are tolerated.
	withHeader := "cut\r\n# comment\r\n" + uris
	if len(parseClipboardURIs(withHeader)) != len(paths) {
		t.Fatalf("parseClipboardURIs did not ignore headers/comments: %q", parseClipboardURIs(withHeader))
	}
	if cut, ok := clipboardGNOMECut(withHeader); !ok || !cut {
		t.Fatalf("clipboardGNOMECut cut = %v/%v", cut, ok)
	}
	if cut, ok := clipboardGNOMECut("copy\n" + uris); !ok || cut {
		t.Fatalf("clipboardGNOMECut copy = %v/%v", cut, ok)
	}
	if _, ok := clipboardGNOMECut("# comment\n" + uris); ok {
		t.Fatal("clipboardGNOMECut accepted URI without intent header")
	}
}
