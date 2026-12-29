package main

import (
	"path/filepath"
	"testing"
)

func TestCtrlClickTogglesSelectionAcrossViews(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	indexOf := func(name string) int {
		for i, e := range app.visibleEntries(app.activeTab()) {
			if e.Name == name {
				return i
			}
		}
		return -1
	}
	alpha := indexOf("alpha.jpg")
	beta := indexOf("beta.jpg")
	gamma := indexOf("gamma.txt")
	subdir := indexOf("subdir")
	if alpha < 0 || beta < 0 || gamma < 0 || subdir < 0 || app.fileRows == nil {
		t.Fatalf("test entries missing: alpha=%d beta=%d gamma=%d subdir=%d", alpha, beta, gamma, subdir)
	}
	alphaPath := filepath.Join(folder, "alpha.jpg")
	betaPath := filepath.Join(folder, "beta.jpg")
	gammaPath := filepath.Join(folder, "gamma.txt")
	subPath := filepath.Join(folder, "subdir")

	// Plain click replaces selection.
	app.handleUIEvent(uiEvent{Name: "on_file_row_click", Target: app.fileRows.Root(alpha), Mod: 0})
	if !app.activeTab().Selected[alphaPath] || len(app.activeTab().Selected) != 1 {
		t.Fatalf("plain click selection = %#v", app.activeTab().Selected)
	}

	// Ctrl+click adds and removes items without clearing other selections.
	app.handleUIEvent(uiEvent{Name: "on_file_row_click", Target: app.fileRows.Root(beta), Mod: modCtrl})
	if !app.activeTab().Selected[alphaPath] || !app.activeTab().Selected[betaPath] || len(app.activeTab().Selected) != 2 {
		t.Fatalf("ctrl+click add selection = %#v", app.activeTab().Selected)
	}
	app.handleUIEvent(uiEvent{Name: "on_file_row_click", Target: app.fileRows.Root(alpha), Mod: modCtrl})
	if app.activeTab().Selected[alphaPath] || !app.activeTab().Selected[betaPath] || len(app.activeTab().Selected) != 1 {
		t.Fatalf("ctrl+click deselect selection = %#v", app.activeTab().Selected)
	}

	// Ctrl+click on a folder selects/toggles it without navigating.
	app.handleUIEvent(uiEvent{Name: "on_file_row_click", Target: app.fileRows.Root(subdir), Mod: modCtrl})
	if app.currentDir() != folder || !app.activeTab().Selected[subPath] || !app.activeTab().Selected[betaPath] {
		t.Fatalf("ctrl+click folder navigated or did not select: dir=%q sel=%#v", app.currentDir(), app.activeTab().Selected)
	}

	// Grid view honors Ctrl+click as well.
	app.activeTab().Selected = map[string]bool{}
	app.setViewMode("grid")
	if app.gridRows == nil {
		t.Fatal("grid rows missing after switching to grid")
	}
	app.handleUIEvent(uiEvent{Name: "on_grid_item_click", Target: app.gridRows.Root(indexOf("alpha.jpg")), Mod: modCtrl})
	app.handleUIEvent(uiEvent{Name: "on_grid_item_click", Target: app.gridRows.Root(indexOf("gamma.txt")), Mod: modCtrl})
	if !app.activeTab().Selected[alphaPath] || !app.activeTab().Selected[gammaPath] || len(app.activeTab().Selected) != 2 {
		t.Fatalf("grid ctrl+click selection = %#v", app.activeTab().Selected)
	}
	app.handleUIEvent(uiEvent{Name: "on_grid_item_click", Target: app.gridRows.Root(indexOf("alpha.jpg")), Mod: modCtrl})
	if app.activeTab().Selected[alphaPath] || !app.activeTab().Selected[gammaPath] {
		t.Fatalf("grid ctrl+click deselect = %#v", app.activeTab().Selected)
	}

	// Tree view honors Ctrl+click.
	app.activeTab().Selected = map[string]bool{}
	app.setViewMode("tree")
	ps := app.activePaneState()
	if ps == nil || ps.fileTree == nil {
		t.Fatal("tree rows missing after switching to tree")
	}
	treeIndex := func(name string) int {
		for i := 0; i < ps.fileTree.Len(); i++ {
			if ps.fileTree.NameText(i) == name {
				return i
			}
		}
		return -1
	}
	ti := treeIndex("beta.jpg")
	if ti < 0 {
		t.Fatal("beta.jpg missing from tree rows")
	}
	app.handleUIEvent(uiEvent{Name: "on_tree_row_click", Target: ps.fileTree.Root(ti), Mod: modCtrl})
	if !app.activeTab().Selected[betaPath] {
		t.Fatalf("tree ctrl+click selection = %#v", app.activeTab().Selected)
	}
	app.handleUIEvent(uiEvent{Name: "on_tree_row_click", Target: ps.fileTree.Root(ti), Mod: modCtrl})
	if app.activeTab().Selected[betaPath] {
		t.Fatalf("tree ctrl+click deselect = %#v", app.activeTab().Selected)
	}
}
