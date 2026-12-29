package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

const maxUndoStack = 50

type undoEntry struct {
	label string
	undo  func(a *App)
	redo  func(a *App)
}

func (a *App) pushUndo(label string, undo, redo func(a *App)) {
	if a == nil || undo == nil || redo == nil {
		return
	}
	a.undoStack = append(a.undoStack, undoEntry{label: label, undo: undo, redo: redo})
	if len(a.undoStack) > maxUndoStack {
		a.undoStack = append([]undoEntry(nil), a.undoStack[len(a.undoStack)-maxUndoStack:]...)
	}
	// Recording a new action invalidates the redo branch.
	a.redoStack = nil
}

func (a *App) performUndo() {
	if a == nil || len(a.undoStack) == 0 {
		a.toast("Nothing to undo")
		return
	}
	last := a.undoStack[len(a.undoStack)-1]
	a.undoStack = a.undoStack[:len(a.undoStack)-1]
	last.undo(a)
	a.redoStack = append(a.redoStack, last)
	if len(a.redoStack) > maxUndoStack {
		a.redoStack = append([]undoEntry(nil), a.redoStack[len(a.redoStack)-maxUndoStack:]...)
	}
	a.toast("Undid: " + last.label)
}

func (a *App) performRedo() {
	if a == nil || len(a.redoStack) == 0 {
		a.toast("Nothing to redo")
		return
	}
	last := a.redoStack[len(a.redoStack)-1]
	a.redoStack = a.redoStack[:len(a.redoStack)-1]
	last.redo(a)
	a.undoStack = append(a.undoStack, last)
	a.toast("Redid: " + last.label)
}

func (a *App) recordRenameUndo(oldPath, newName string) {
	oldDir := filepath.Dir(oldPath)
	oldName := filepath.Base(oldPath)
	newPath := filepath.Join(oldDir, newName)
	label := fmt.Sprintf("rename %s", oldName)
	a.pushUndo(label,
		func(app *App) {
			app.sendAction("fs.rename", map[string]any{"path": newPath, "target": oldName})
		},
		func(app *App) {
			app.sendAction("fs.rename", map[string]any{"path": oldPath, "target": newName})
		},
	)
}

func (a *App) recordMoveUndo(srcs []string, destDir string) {
	if len(srcs) == 0 || destDir == "" {
		return
	}
	type movePair struct {
		srcDir string
		src    string
		dst    string
	}
	pairs := make([]movePair, 0, len(srcs))
	for _, s := range srcs {
		if s == "" {
			continue
		}
		srcDir := filepath.Dir(s)
		if filepath.Clean(srcDir) == filepath.Clean(destDir) {
			continue
		}
		pairs = append(pairs, movePair{
			srcDir: srcDir,
			src:    s,
			dst:    filepath.Join(destDir, filepath.Base(s)),
		})
	}
	if len(pairs) == 0 {
		return
	}
	label := fmt.Sprintf("move %d item(s)", len(pairs))
	if len(pairs) == 1 {
		label = "move " + filepath.Base(pairs[0].src)
	}
	a.pushUndo(label,
		func(app *App) {
			byDir := map[string][]string{}
			for _, p := range pairs {
				byDir[p.srcDir] = append(byDir[p.srcDir], p.dst)
			}
			for dir, items := range byDir {
				app.sendAction("transfer.start", map[string]any{
					"srcs":            toAnyStrings(items),
					"dest_dir":        dir,
					"kind":            "move",
					"conflict_policy": "ask",
				})
			}
		},
		func(app *App) {
			items := make([]string, 0, len(pairs))
			for _, p := range pairs {
				items = append(items, p.src)
			}
			app.sendAction("transfer.start", map[string]any{
				"srcs":            toAnyStrings(items),
				"dest_dir":        destDir,
				"kind":            "move",
				"conflict_policy": "ask",
			})
		},
	)
}

func (a *App) recordCopyUndo(srcs []string, destDir string) {
	if len(srcs) == 0 || destDir == "" {
		return
	}
	dsts := make([]string, 0, len(srcs))
	for _, s := range srcs {
		if s == "" {
			continue
		}
		dsts = append(dsts, filepath.Join(destDir, filepath.Base(s)))
	}
	if len(dsts) == 0 {
		return
	}
	label := fmt.Sprintf("copy %d item(s)", len(dsts))
	if len(dsts) == 1 {
		label = "copy " + filepath.Base(srcs[0])
	}
	a.pushUndo(label,
		func(app *App) {
			app.sendAction("fs.trash", map[string]any{"paths": toAnyStrings(dsts)})
		},
		func(app *App) {
			app.sendAction("transfer.start", map[string]any{
				"srcs":            toAnyStrings(srcs),
				"dest_dir":        destDir,
				"kind":            "copy",
				"conflict_policy": "ask",
			})
		},
	)
}

func (a *App) recordCreateUndo(kind, dir, name string) {
	created := filepath.Join(dir, name)
	label := "create " + name
	if kind == "mkdir" {
		label = "new folder " + name
	}
	a.pushUndo(label,
		func(app *App) {
			app.sendAction("fs.trash", map[string]any{"paths": []any{created}})
		},
		func(app *App) {
			app.sendAction("fs.mutate", map[string]any{"kind": kind, "path": dir, "target": name})
		},
	)
}

func (a *App) isCutPath(path string) bool {
	if a == nil || !a.clipboardCut || len(a.clipboard) == 0 || path == "" {
		return false
	}
	clean := filepath.Clean(path)
	for _, p := range a.clipboard {
		if p == "" {
			continue
		}
		pc := filepath.Clean(p)
		if p == path || pc == clean || (runtime.GOOS == "windows" && strings.EqualFold(pc, clean)) {
			return true
		}
	}
	return false
}
