package main

import (
	"testing"
	"time"
)

func TestTabClickSwitchAndClose(t *testing.T) {
	app, _, folder := setupTestApp(t)
	defer app.shutdown()

	app.openNewTab("")
	waitFor(t, app, 8*time.Second, "second tab", func() bool {
		return len(app.activePane().Tabs) == 2 && app.tabRows != nil && app.tabRows.Len() == 2
	})
	if app.activePane().Active != 1 {
		t.Fatalf("active tab = %d, want 1", app.activePane().Active)
	}
	if len(app.tabHits) == 0 || len(app.tabCloseHits) == 0 {
		t.Fatalf("tab hit maps empty: tabs=%d close=%d", len(app.tabHits), len(app.tabCloseHits))
	}

	// Click the first tab: must switch active tab and trigger navigation.
	SendClicked(app.tabRows.Root(0))
	for i := 0; i < 20 && app.activePane().Active != 0; i++ {
		app.pump()
		RuntimePump()
		RuntimeDelay(5)
	}
	if app.activePane().Active != 0 {
		t.Fatalf("tab click did not switch: active=%d", app.activePane().Active)
	}
	waitFor(t, app, 8*time.Second, "tab click navigation", func() bool {
		return app.currentDir() == folder
	})

	// Keyboard tab switching still works alongside mouse clicks.
	sendKey(app, keyPageDown, modCtrl)
	for i := 0; i < 20 && app.activePane().Active != 1; i++ {
		app.pump()
		RuntimePump()
		RuntimeDelay(5)
	}
	if app.activePane().Active != 1 {
		t.Fatalf("Ctrl+PageDown did not switch tab: active=%d", app.activePane().Active)
	}
	sendKey(app, keyPageUp, modCtrl)
	for i := 0; i < 20 && app.activePane().Active != 0; i++ {
		app.pump()
		RuntimePump()
		RuntimeDelay(5)
	}
	if app.activePane().Active != 0 {
		t.Fatalf("Ctrl+PageUp did not switch tab: active=%d", app.activePane().Active)
	}

	// Click the close button of the second tab: must remove it.
	closeBtn := app.tabRows.Close(1)
	if closeBtn == nil {
		t.Fatal("tab close button missing")
	}
	SendClicked(closeBtn)
	for i := 0; i < 20 && len(app.activePane().Tabs) != 1; i++ {
		app.pump()
		RuntimePump()
		RuntimeDelay(5)
	}
	if len(app.activePane().Tabs) != 1 {
		t.Fatalf("tab close button did not close: tabs=%d", len(app.activePane().Tabs))
	}

	// Breadcrumb clicks must remain clickable after rows re-render.
	sub := folder + "/subdir"
	app.navigateTo(sub, true)
	waitFor(t, app, 8*time.Second, "subdir listing", func() bool {
		return app.currentDir() == sub && app.crumbRows != nil && app.crumbRows.Len() >= 2
	})
	if len(app.crumbHits) == 0 {
		t.Fatal("breadcrumb hit map wiped by row render")
	}
	rootCrumb := app.crumbRows.Root(app.crumbRows.Len() - 2) // parent folder segment
	SendClicked(rootCrumb)
	waitFor(t, app, 8*time.Second, "breadcrumb navigation", func() bool {
		return app.currentDir() == folder
	})
}
