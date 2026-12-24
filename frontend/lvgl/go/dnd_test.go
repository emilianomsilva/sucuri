package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDnDMoveCopySymlinkAndSelfDrop(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	waitFor := func(cond func() bool, msg string) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			app.pump()
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		app.pump()
		if !cond() {
			t.Fatalf("timed out waiting for: %s", msg)
		}
	}

	rowCenter := func(name string) (int, int) {
		t.Helper()
		UpdateLayout(app.ex.Root())
		vis := app.visibleEntries(app.activeTab())
		for i, e := range vis {
			if e.Name == name && app.fileRows != nil && i < app.fileRows.Len() {
				x, y, w, h := ObjCoords(app.fileRows.Root(i))
				return x + w/2, y + h/2
			}
		}
		t.Fatalf("row not found: %s", name)
		return 0, 0
	}

	sub := filepath.Join(folder, "subdir")

	// 1. Multi-item move: select alpha.jpg & beta.jpg, drag onto subdir.
	alphaPath := filepath.Join(folder, "alpha.jpg")
	betaPath := filepath.Join(folder, "beta.jpg")
	app.activeTab().Selected = map[string]bool{alphaPath: true, betaPath: true}
	ax, ay := rowCenter("alpha.jpg")
	sx, sy := rowCenter("subdir")
	app.handleMouseButtonMods(1, 1, ax, ay, 0)
	if !app.handleDnDMouseMove(ax+16, ay+8, 0) || app.dnd.Mode != "item_drag" {
		t.Fatalf("expected item_drag mode, got %q", app.dnd.Mode)
	}
	app.handleDnDMouseMove(sx, sy, 0)
	app.handleMouseButtonMods(1, 0, sx, sy, 0)
	waitFor(func() bool {
		_, errA := os.Stat(filepath.Join(sub, "alpha.jpg"))
		_, errB := os.Stat(filepath.Join(sub, "beta.jpg"))
		_, errOldA := os.Stat(alphaPath)
		return errA == nil && errB == nil && os.IsNotExist(errOldA)
	}, "multi-item move into subdir")

	// 2. Ctrl+drag copy: gamma.txt copied into subdir, original kept.
	gammaPath := filepath.Join(folder, "gamma.txt")
	gx, gy := rowCenter("gamma.txt")
	sx, sy = rowCenter("subdir")
	app.handleMouseButtonMods(1, 1, gx, gy, modCtrl)
	app.handleDnDMouseMove(gx+16, gy+6, modCtrl)
	app.handleDnDMouseMove(sx, sy, modCtrl)
	app.handleMouseButtonMods(1, 0, sx, sy, modCtrl)
	waitFor(func() bool {
		_, errCopy := os.Stat(filepath.Join(sub, "gamma.txt"))
		_, errOrig := os.Stat(gammaPath)
		return errCopy == nil && errOrig == nil
	}, "Ctrl+drag copy gamma.txt into subdir")

	// 3. Shift+drag symlink: link_me.txt linked in subdir.
	linkSrc := filepath.Join(folder, "link_me.txt")
	if err := os.WriteFile(linkSrc, []byte("link"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshCurrent()
	waitFor(func() bool {
		for _, e := range app.activeTab().Entries {
			if e.Name == "link_me.txt" {
				return true
			}
		}
		return false
	}, "link_me.txt visible")
	lx, ly := rowCenter("link_me.txt")
	sx, sy = rowCenter("subdir")
	app.handleMouseButtonMods(1, 1, lx, ly, modShift)
	app.handleDnDMouseMove(lx+16, ly+6, modShift)
	app.handleDnDMouseMove(sx, sy, modShift)
	app.handleMouseButtonMods(1, 0, sx, sy, modShift)
	waitFor(func() bool {
		fi, err := os.Lstat(filepath.Join(sub, "link_me.txt"))
		return err == nil && fi.Mode()&os.ModeSymlink != 0
	}, "Shift+drag symlink in subdir")

	// 4. Self-drop guard: dragging subdir onto itself leaves it intact.
	sx, sy = rowCenter("subdir")
	app.handleMouseButtonMods(1, 1, sx, sy, 0)
	app.handleDnDMouseMove(sx+14, sy, 0)
	app.handleDnDMouseMove(sx, sy, 0)
	app.handleMouseButtonMods(1, 0, sx, sy, 0)
	if fi, err := os.Stat(sub); err != nil || !fi.IsDir() {
		t.Fatalf("self-drop broke subdir: err=%v", err)
	}

	// 5. External drop copies file into active folder.
	extSrc := filepath.Join(filepath.Dir(folder), "ext_drop.txt")
	if err := os.WriteFile(extSrc, []byte("ext"), 0o644); err != nil {
		t.Fatal(err)
	}
	ps := app.activePaneState()
	px, py, pw, ph := ObjCoords(ps.leaf.Obj("file_list_scroll"))
	app.handleExternalDrop(extSrc, px+pw/2, py+ph-12, modCtrl)
	waitFor(func() bool {
		_, err := os.Stat(filepath.Join(folder, "ext_drop.txt"))
		return err == nil
	}, "external drop copies ext_drop.txt")
}

func TestMarqueeSelectionAndSplitDividerDrag(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	ps := app.activePaneState()
	if ps == nil || ps.leaf == nil || app.fileRows == nil || app.fileRows.Len() < 2 {
		t.Fatal("expected at least 2 rows for marquee test")
	}
	UpdateLayout(app.ex.Root())
	sx, sy, sw, sh := ObjCoords(ps.leaf.Obj("file_list_scroll"))
	emptyX := sx + sw/2
	emptyY := sy + sh - 10
	r0x, r0y, _, r0h := ObjCoords(app.fileRows.Root(0))

	// Single empty-space click clears selection.
	app.activeTab().Selected = map[string]bool{filepath.Join(folder, "alpha.jpg"): true}
	app.handleMouseButtonMods(1, 1, emptyX, emptyY, 0)
	app.handleMouseButtonMods(1, 0, emptyX, emptyY, 0)
	if len(app.activeTab().Selected) != 0 {
		t.Fatalf("empty click did not clear selection: %#v", app.activeTab().Selected)
	}

	// Marquee drag selects multiple entries; Escape restores prior empty selection.
	app.handleMouseButtonMods(1, 1, emptyX, emptyY, 0)
	if !app.handleDnDMouseMove(r0x+20, r0y+r0h/2, 0) || app.dnd.Mode != "marquee" {
		t.Fatalf("expected marquee mode, got %q", app.dnd.Mode)
	}
	if len(app.activeTab().Selected) < 2 {
		t.Fatalf("expected marquee to select >= 2 entries, got %#v", app.activeTab().Selected)
	}
	app.handleExplorerKey(sdlEvent{Kind: sdlKindKey, Sym: keyEscape, Down: 1})
	if app.dnd.Mode != "" || len(app.activeTab().Selected) != 0 {
		t.Fatalf("Escape did not cancel marquee & restore selection: mode=%q sel=%#v", app.dnd.Mode, app.activeTab().Selected)
	}

	// Marquee release retains selection.
	app.handleMouseButtonMods(1, 1, emptyX, emptyY, 0)
	app.handleDnDMouseMove(r0x+20, r0y+r0h/2, 0)
	app.handleMouseButtonMods(1, 0, r0x+20, r0y+r0h/2, 0)
	if len(app.activeTab().Selected) < 2 {
		t.Fatalf("marquee release lost selection: %#v", app.activeTab().Selected)
	}

	// Split divider drag updates ratio.
	app.splitActive(true)
	UpdateLayout(app.ex.Root())
	if len(app.splitHandles) == 0 {
		t.Fatal("expected split handle after splitting pane")
	}
	h := app.splitHandles[0]
	hx, hy, hw, hh := ObjCoords(h.Obj)
	r0 := app.layout.Ratio
	app.handleMouseButtonMods(1, 1, hx+hw/2, hy+hh/2, 0)
	if app.dnd.Mode != "split_resize" {
		t.Fatalf("expected split_resize mode, got %q", app.dnd.Mode)
	}
	app.handleDnDMouseMove(hx+hw/2+120, hy+hh/2, 0)
	app.handleMouseButtonMods(1, 0, hx+hw/2+120, hy+hh/2, 0)
	if app.layout.Ratio <= r0+0.05 {
		t.Fatalf("split ratio did not increase: before=%.3f after=%.3f", r0, app.layout.Ratio)
	}
}
