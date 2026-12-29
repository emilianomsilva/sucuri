package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type Entry struct {
	Name      string
	Path      string
	IsDir     bool
	IsHidden  bool
	Starred   bool
	Size      uint64
	SizeKnown bool
	Modified  int64
	Extension string
	Emoji     string
	Emblems   []string
	IsSymlink bool
	Readonly  bool
	Mode      string
	Owner     string
	Group     string
	Created   int64
	Accessed  int64
	IsZero    bool
}

type Tab struct {
	ID         string
	Path       string
	ViewMode   string
	SortBy     string
	SortOrder  string
	Entries    []Entry
	Selected   map[string]bool
	History    []string
	HistIdx    int
	FileCount  int
	DirCount   int
	Bytes      int64
	Filter     string
	IconScale  float64
	Appearance PaneAppearance
}

func (t *Tab) Title() string {
	return pathTitle(t.Path)
}

type Place struct {
	Key   string
	Label string
	Path  string
	Icon  string
}

type Drive struct {
	Name       string
	Path       string
	FreeBytes  uint64
	TotalBytes uint64
	Mountable  bool
}

type PaneAppearance struct {
	Mode    string `json:"mode,omitempty"`     // inherit | accent | theme
	Accent  string `json:"accent,omitempty"`   // #rrggbb for accent mode
	Tint    int    `json:"tint,omitempty"`     // 0..20 percent
	ThemeID string `json:"theme_id,omitempty"` // theme palette for theme mode
}

type Pane struct {
	ID         string
	Tabs       []*Tab
	Active     int
	NextID     int
	Appearance PaneAppearance
}

func (p *Pane) activeTab() *Tab {
	if p == nil || len(p.Tabs) == 0 {
		return nil
	}
	if p.Active < 0 || p.Active >= len(p.Tabs) {
		p.Active = 0
	}
	return p.Tabs[p.Active]
}

type PaneLayout struct {
	Pane        *Pane
	Orientation string // "horizontal" (side-by-side) or "vertical" (stacked)
	Ratio       float64
	First       *PaneLayout
	Second      *PaneLayout
}

func (n *PaneLayout) isSplit() bool {
	return n != nil && n.Pane == nil && n.First != nil && n.Second != nil
}

type paneState struct {
	pane          *Pane
	leaf          *PaneLeafHandle
	tabs          *TabRows
	files         *FileRows
	grid          *GridRows
	fileTree      *FileTreeRows
	columns       *ColumnPanels
	columnEntries []*ColumnEntries
	crumbs        *BreadcrumbRows
}

type UserAction struct {
	ID    string
	Name  string
	Scope string
}

type App struct {
	ex           *ExplorerView
	settingsView *SettingsView
	bridge       *BridgeClient

	panes        []*Pane
	activePaneID string
	layout       *PaneLayout
	paneUI       map[string]*paneState
	paneByTarget map[uintptr]string
	paneSeq      int
	tabSeq       int

	objs map[string]Obj

	// chrome/settings state
	showHidden       bool
	showSystem       bool
	sortFoldersFirst bool
	showSidebar      bool
	showPreview      bool
	showSearch       bool
	showFinder       bool
	showTransfers    bool
	showTerminal     bool
	toolbarMinimal   bool
	ribbonVisible    bool
	ribbonTab        int
	addressMode      int
	detailsMode      bool
	sections         map[string]bool

	// sidebar data
	places            []Place
	bookmarks         []Place
	drives            []Drive
	mountable         []Drive
	treeCache         map[string][]Entry
	treeExpand        map[string]bool
	folderSizeCache   map[string]uint64
	folderSizeKnown   map[string]bool
	folderSizePending map[string]bool
	home              string

	// widgets handles for rendered dynamic lists
	tabRows       *TabRows
	fileRows      *FileRows
	gridRows      *GridRows
	fileTreeRows  *FileTreeRows
	columnPanels  *ColumnPanels
	columnEntries []*ColumnEntries
	crumbRows     *BreadcrumbRows

	// pointer maps (reset on each render)
	rowHits         map[uintptr]rowHit
	rowLongHits     map[uintptr]rowHit
	gridHits        map[uintptr]rowHit
	gridLongHits    map[uintptr]rowHit
	treeRowHits     map[uintptr]rowHit
	treeRowData     map[uintptr]treeRowRef
	treeToggleHits  map[uintptr]treeToggleRef
	columnHits      map[uintptr]columnHit
	tabHits         map[uintptr]tabHit
	tabCloseHits    map[uintptr]tabHit
	crumbHits       map[uintptr]crumbHit
	sidebarHits     map[uintptr]func()
	sidebarLongHits map[uintptr]sidebarLongHit
	treeHits        map[uintptr]func()
	dynOwners       map[string]map[uintptr]func()

	// thumbnails and preview
	thumbnails     map[string]ImageDsc
	thumbRequested map[string]int
	fileTreeExpand map[string]bool
	previewPath    string
	previewPage    int
	previewCount   int
	previewZoom    float64
	previewImageW  int
	previewImageH  int
	previewPDFW    int
	previewPDFH    int
	previewPDFAt   time.Time

	// deferred workspace persistence (coalesces wheel zoom and drag bursts)
	layoutNotifyDirty bool
	layoutNotifyAt    time.Time

	// resizing / dragging
	sidebarWidth         int
	previewWidth         int
	resizeDrag           string
	resizeStartX         int
	resizeStartW         int
	tabDragIdx           int
	tabDragStartX        int
	splitHandles         []splitHandleRef
	sidebarDropTargets   map[uintptr]dropTarget
	treeDropTargets      map[uintptr]dropTarget
	dnd                  dndState
	dragGhostOverlay     *Overlay
	marqueeOverlay       *Overlay
	suppressNextRowClick bool

	// pane/tab appearance
	appearanceTarget      string
	swatchHits            map[uintptr]string
	paneAccent            string
	paneTint              int
	paneMode              string
	paneThemeID           string
	defaultPaneAppearance PaneAppearance
	themeID               string
	uiThemeKey            string

	// terminal ANSI renderer
	terminalRaw    string
	terminalMarkup string

	// overlays/dialogs
	overlay         *Overlay
	overlayID       string
	overlayOpenedAt time.Time
	promptCB        func(string)
	confirmCB       func()
	paletteAll      []menuCommand
	propsPath       string
	propsEmoji      string
	propSugHits     map[uintptr]string
	emojiRows       *EmojiRows

	// selection/click timing
	lastClickPath string
	lastClickTime time.Time
	clipboard     []string
	clipboardCut          bool
	clipboardAt           time.Time
	clipboardTextSnapshot string
	undoStack     []undoEntry
	redoStack     []undoEntry

	// keyboard/mouse/touch input state
	keyFocus         Obj
	keyFocusRoot     Obj
	editHasSel       bool
	editSelStart     int
	editSelEnd       int
	editAnchor       int
	menuItems        []ActionRowItem
	menuActions      []func()
	menuRows         []Obj
	menuIndex        int
	paletteRows      []Obj
	paletteActions   []func()
	paletteIndex     int
	selAnchorPath    string
	typeAhead        string
	typeAheadAt      time.Time
	suppressNextText bool
	touchDown        bool
	clipboardResults chan clipboardResult
	closedTabPaths   []string
	closedTabIDs     map[string]bool

	// search/finder/transfers
	searchHits    []Entry
	searchJob     string
	finderHits    []string
	finderTimer   time.Time
	finderPending string
	pendingSelect string
	conflictID    string
	selectedEmoji string
	ptyOut        string
	transfers     map[string]map[string]any
	transferOrder []string
	selectedXfer  string
	failures      []string
	ptyStarted    bool
	ptySession    string
	ptyExitCode   int
	termFocused   bool
	termCols      int
	termRows      int

	// backend-wired dialogs/action state
	userActions       []UserAction
	moveCopyMode      string
	moveCopySrcs      []string
	batchRenamePath   []string
	batchRenameSteps  []any
	selectMatchPrev   int
	columnActive      string
	pointerX          int
	pointerY          int
	runProgramPath    string
	openWithPath      string
	openWithMime      string
	openWithApp       string
	columnCols        []string
	menuAnchor        Obj
	extractPath       string
	recordingShortcut string
	shortcutDefaults  map[string]string
	lastPeriodic      time.Time

	// settings controls
	settingsHits map[uintptr]string
	sizeUnit     string
	dateFormat   string

	// hover tooltip state
	tooltipOverlay *Overlay
	tooltipTarget  Obj
	tooltipText    string
	tooltipShown   bool

	// misc
	activeScreen string
	toastMsg     string
	toastUntil   time.Time
	settings     map[string]any
	dirty        bool
	quit         bool
}

func NewApp(initialPath string, explicit bool) *App {
	p1 := &Pane{ID: "pane-1", Tabs: []*Tab{{ID: "tab-1", ViewMode: "list", SortBy: "name", SortOrder: "asc", Selected: map[string]bool{}}}}
	a := &App{
		objs:              make(map[string]Obj),
		panes:             []*Pane{p1},
		activePaneID:      p1.ID,
		layout:            &PaneLayout{Pane: p1, Ratio: 0.5},
		paneUI:            make(map[string]*paneState),
		paneSeq:           1,
		tabSeq:            1,
		sections:          map[string]bool{"places": true, "bookmarks": true, "folders": true, "drives": true},
		treeCache:         make(map[string][]Entry),
		folderSizeCache:   make(map[string]uint64),
		folderSizeKnown:   map[string]bool{},
		folderSizePending: map[string]bool{},
		treeExpand:        map[string]bool{},
		fileTreeExpand:    make(map[string]bool),
		thumbnails:        make(map[string]ImageDsc),
		thumbRequested:    make(map[string]int),
		dynOwners:         make(map[string]map[uintptr]func()),
		transfers:         make(map[string]map[string]any),
		settingsHits:      make(map[uintptr]string),
		propSugHits:       make(map[uintptr]string),
		sortFoldersFirst:  true,
		toolbarMinimal:    true,
		addressMode:       0,
		activeScreen:      "explorer",
		sidebarWidth:      208,
		previewWidth:      280,
		tabDragIdx:        -1,
		appearanceTarget:  "pane",
		paneAccent:        "#3b82f6",
		paneTint:          8,
		paneMode:          "inherit",
		defaultPaneAppearance: PaneAppearance{
			Mode: "inherit", Accent: "#3b82f6", Tint: 8,
		},
		themeID:          "catppuccin_mocha",
		uiThemeKey:       "catppuccin_mocha",
		previewZoom:      1.0,
		sizeUnit:         "iec",
		dateFormat:       "relative",
		clipboardResults: make(chan clipboardResult, 8),
		closedTabIDs:     make(map[string]bool),
	}
	a.home, _ = os.UserHomeDir()
	if a.home == "" {
		a.home = defaultRootPath()
	}
	a.treeExpand[a.home] = true
	a.ex = NewExplorerView()
	a.ex.Show()
	ApplyDefaultFonts(a.ex.Root())
	a.applyInitialSubjects()
	a.refreshChrome()
	a.updateAppIcon()
	a.applyPaneAppearance()
	a.renderPaneTree()

	if a.bridge == nil {
		b, err := StartBridge("")
		if err != nil {
			fmt.Fprintf(os.Stderr, "sucuri: bridge start failed: %v\n", err)
		} else {
			a.bridge = b
			_, _ = b.Call("protocol.hello", map[string]any{"protocol_version": 1}, 5*time.Second)
			initParams := map[string]any{}
			if explicit && initialPath != "" {
				initParams["initial_path"] = initialPath
			}
			_, _ = b.Call("bridge.init", initParams, 10*time.Second)
		}
	}
	a.requestInitialData()
	return a
}

func (a *App) applyInitialSubjects() {
	SetSubjectBool("show_sidebar", true)
	SetSubjectBool("show_preview", false)
	SetSubjectBool("show_search", false)
	SetSubjectBool("show_finder", false)
	SetSubjectBool("show_transfers", false)
	SetSubjectBool("show_terminal", false)
	SetSubjectBool("places_expanded", true)
	SetSubjectBool("bookmarks_expanded", true)
	SetSubjectBool("folders_expanded", true)
	SetSubjectBool("drives_expanded", true)
	SetSubjectBool("toolbar_minimal", true)
	SetSubjectBool("ribbon_visible", false)
	SetSubjectInt("ribbon_tab", 0)
	SetSubjectInt("address_mode", 0)
	SetSubjectBool("details_mode", false)
	SetSubjectBool("has_selection", false)
	SetSubjectInt("selection_count", 0)
	SetSubjectBool("sizer_calculating", false)
	SetSubjectBool("show_calc_btn", false)
	SetSubjectBool("search_running", false)
	SetSubjectBool("transfer_conflict", false)
	SetSubjectBool("has_failures", false)
	SetSubjectBool("archive_show_pass", false)
	SetSubjectBool("show_hidden", false)
	SetSubjectBool("list_mode", true)
	SetSubjectBool("grid_mode", false)
	SetSubjectBool("tree_mode", false)
	SetSubjectBool("columns_mode", false)
	SetSubjectBool("merge_disabled", true)
	SetSubjectBool("meta_has_poster", false)
	a.applyPaneAppearance()
}

func (a *App) requestInitialData() {
	if a.bridge == nil {
		return
	}
	if a.home != "" {
		a.bridge.Request("ui.tree_list", map[string]any{"path": a.home, "opts": map[string]any{}})
	}
}

func (a *App) activePaneState() *paneState {
	if a.paneUI == nil {
		return nil
	}
	return a.paneUI[a.activePaneID]
}

func (a *App) w(id string) Obj {
	if ps := a.activePaneState(); ps != nil && ps.leaf != nil {
		if o := ps.leaf.Obj(id); o != nil {
			return o
		}
	}
	if o, ok := a.objs[id]; ok {
		return o
	}
	o := a.ex.Obj(id)
	a.objs[id] = o
	return o
}

func (a *App) setText(id, text string) {
	if o := a.w(id); o != nil {
		SetLabelText(o, text)
	}
}

func (a *App) toast(msg string) {
	a.toastMsg = msg
	a.toastUntil = time.Now().Add(4 * time.Second)
	a.updateStatus()
}

func (a *App) activePane() *Pane {
	if p := a.findPane(a.activePaneID); p != nil {
		return p
	}
	panes := a.allPanes()
	if len(panes) > 0 {
		a.activePaneID = panes[0].ID
		return panes[0]
	}
	return nil
}

func (a *App) findPane(id string) *Pane {
	for _, p := range a.panes {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func (a *App) allPanes() []*Pane {
	if a.layout == nil {
		return a.panes
	}
	var out []*Pane
	var walk func(n *PaneLayout)
	walk = func(n *PaneLayout) {
		if n == nil {
			return
		}
		if n.Pane != nil {
			out = append(out, n.Pane)
			return
		}
		walk(n.First)
		walk(n.Second)
	}
	walk(a.layout)
	if len(out) == 0 {
		return a.panes
	}
	return out
}

func (a *App) rebuildPaneOrder() {
	a.panes = a.allPanes()
}

func (a *App) findPaneNode(n *PaneLayout, id string) *PaneLayout {
	if n == nil {
		return nil
	}
	if n.Pane != nil && n.Pane.ID == id {
		return n
	}
	if l := a.findPaneNode(n.First, id); l != nil {
		return l
	}
	return a.findPaneNode(n.Second, id)
}

func (a *App) activeTab() *Tab {
	if p := a.activePane(); p != nil {
		return p.activeTab()
	}
	return nil
}

func (a *App) currentDir() string {
	if t := a.activeTab(); t != nil {
		return t.Path
	}
	return a.home
}

func (a *App) selectedPaths() []string {
	t := a.activeTab()
	if t == nil {
		return nil
	}
	var out []string
	for _, e := range t.Entries {
		if t.Selected[e.Path] {
			out = append(out, e.Path)
		}
	}
	return out
}

func (a *App) selectedPrimary() string {
	sel := a.selectedPaths()
	if len(sel) > 0 {
		return sel[0]
	}
	return ""
}

func (a *App) findTab(id string) *Tab {
	for _, p := range a.panes {
		for _, t := range p.Tabs {
			if t.ID == id {
				return t
			}
		}
	}
	return nil
}

func (a *App) paneForTab(t *Tab) *Pane {
	if t == nil {
		return a.activePane()
	}
	for _, p := range a.panes {
		for _, tab := range p.Tabs {
			if tab == t {
				return p
			}
		}
	}
	return a.activePane()
}

func (a *App) nextPaneID() string {
	for {
		a.paneSeq++
		id := fmt.Sprintf("pane-%d", a.paneSeq)
		if a.findPane(id) == nil {
			return id
		}
	}
}

func (a *App) nextTabID() string {
	for {
		a.tabSeq++
		id := fmt.Sprintf("tab-%d", a.tabSeq)
		if a.findTab(id) == nil {
			return id
		}
	}
}

func (a *App) ensureTab(paneID, id, path string) *Tab {
	pane := a.findPane(paneID)
	if pane == nil {
		if paneID == "" {
			pane = a.activePane()
		}
		if pane == nil {
			pane = &Pane{ID: paneID}
			if pane.ID == "" {
				pane.ID = a.nextPaneID()
			}
			a.panes = append(a.panes, pane)
			if a.layout == nil {
				a.layout = &PaneLayout{Pane: pane, Ratio: 0.5}
			}
		}
	}
	if pane == nil {
		return nil
	}
	if id != "" && a.closedTabIDs[id] {
		// A late backend listing for a tab the user already closed must not
		// resurrect it.
		return nil
	}
	for _, t := range pane.Tabs {
		if t.ID == id {
			return t
		}
	}
	if id == "" {
		id = a.nextTabID()
	}
	t := &Tab{ID: id, Path: path, ViewMode: "list", SortBy: "name", SortOrder: "asc", Selected: map[string]bool{}}
	if t.Path != "" {
		t.History = []string{t.Path}
		t.HistIdx = 0
	}
	pane.Tabs = append(pane.Tabs, t)
	return t
}

func (a *App) navigateTo(path string, record bool) {
	t := a.activeTab()
	if t == nil || path == "" {
		return
	}
	if record {
		if t.HistIdx+1 < len(t.History) {
			t.History = t.History[:t.HistIdx+1]
		}
		if len(t.History) == 0 || t.History[len(t.History)-1] != path {
			t.History = append(t.History, path)
			t.HistIdx = len(t.History) - 1
		}
	} else if len(t.History) == 0 {
		t.History = []string{path}
		t.HistIdx = 0
	}
	t.Path = path
	t.Selected = map[string]bool{}
	a.sendNavigate(t)
}

func (a *App) goBack() {
	t := a.activeTab()
	if t == nil || t.HistIdx <= 0 {
		return
	}
	t.HistIdx--
	t.Path = t.History[t.HistIdx]
	t.Selected = map[string]bool{}
	a.sendNavigate(t)
}

func (a *App) goForward() {
	t := a.activeTab()
	if t == nil || t.HistIdx+1 >= len(t.History) {
		return
	}
	t.HistIdx++
	t.Path = t.History[t.HistIdx]
	t.Selected = map[string]bool{}
	a.sendNavigate(t)
}

func (a *App) goUp() {
	p := a.currentDir()
	if p == "" || isURLPath(p) {
		return
	}
	clean := filepath.Clean(p)
	parent := filepath.Dir(clean)
	if parent == "" || parent == clean {
		return
	}
	if parent != p {
		a.navigateTo(parent, true)
	}
}

func (a *App) navigateHome() {
	a.navigateTo(a.home, true)
}

func (a *App) sendNavigate(t *Tab) {
	pane := a.paneForTab(t)
	if pane != nil {
		a.sendNavigateInPane(pane, t)
	}
}

func (a *App) sendNavigateInPane(pane *Pane, t *Tab) {
	if a.bridge == nil || t == nil || t.Path == "" {
		return
	}
	if pane == nil {
		pane = a.activePane()
	}
	if pane == nil {
		return
	}
	opts := map[string]any{
		"showHidden":       a.showHidden,
		"showSystemFiles":  a.showSystem,
		"sortBy":           t.SortBy,
		"sortOrder":        t.SortOrder,
		"sortFoldersFirst": a.sortFoldersFirst,
	}
	a.bridge.Request("ui.navigate", map[string]any{
		"pane_id": pane.ID, "tab_id": t.ID, "path": t.Path, "opts": opts,
	})
	if ps := a.paneUI[pane.ID]; ps != nil {
		a.renderPaneTabs(ps)
		a.renderPaneBreadcrumbs(ps)
	}
	if pane.ID == a.activePaneID {
		a.syncActiveWidgets()
	}
	a.updateStatus()
	a.notifyLayout()
}

func (a *App) openNewTab(path string) {
	pane := a.activePane()
	if pane == nil {
		return
	}
	if path == "" {
		path = a.currentDir()
	}
	var viewMode, sortBy, sortOrder string
	viewMode, sortBy, sortOrder = "list", "name", "asc"
	if cur := pane.activeTab(); cur != nil {
		if cur.ViewMode != "" {
			viewMode = cur.ViewMode
		}
		if cur.SortBy != "" {
			sortBy = cur.SortBy
		}
		if cur.SortOrder != "" {
			sortOrder = cur.SortOrder
		}
	}
	id := a.nextTabID()
	t := &Tab{ID: id, Path: path, ViewMode: viewMode, SortBy: sortBy, SortOrder: sortOrder,
		Selected: map[string]bool{}, History: []string{path}, HistIdx: 0}
	pane.Tabs = append(pane.Tabs, t)
	pane.Active = len(pane.Tabs) - 1
	a.sendNavigateInPane(pane, t)
	a.renderAll()
}

func (a *App) duplicateTab(paneID string, idx int) {
	pane := a.findPane(paneID)
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) || pane.Tabs[idx] == nil {
		return
	}
	src := pane.Tabs[idx]
	selected := make(map[string]bool, len(src.Selected))
	for k, v := range src.Selected {
		selected[k] = v
	}
	history := append([]string(nil), src.History...)
	viewMode, sortBy, sortOrder := src.ViewMode, src.SortBy, src.SortOrder
	if viewMode == "" {
		viewMode = "list"
	}
	if sortBy == "" {
		sortBy = "name"
	}
	if sortOrder == "" {
		sortOrder = "asc"
	}
	t := &Tab{
		ID: a.nextTabID(), Path: src.Path, ViewMode: viewMode, SortBy: sortBy, SortOrder: sortOrder,
		Selected: selected, History: history, HistIdx: src.HistIdx, Filter: src.Filter,
		Appearance: src.Appearance,
	}
	dst := idx + 1
	pane.Tabs = append(pane.Tabs, nil)
	copy(pane.Tabs[dst+1:], pane.Tabs[dst:])
	pane.Tabs[dst] = t
	pane.Active = dst
	a.sendNavigateInPane(pane, t)
	a.renderAll()
	a.notifyLayout()
}

func (a *App) closeTabAt(idx int) {
	pane := a.activePane()
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) {
		return
	}
	if t := pane.Tabs[idx]; t != nil {
		if t.ID != "" {
			if a.closedTabIDs == nil {
				a.closedTabIDs = make(map[string]bool)
			}
			a.closedTabIDs[t.ID] = true
		}
		if t.Path != "" {
			a.closedTabPaths = append(a.closedTabPaths, t.Path)
			if len(a.closedTabPaths) > 32 {
				a.closedTabPaths = a.closedTabPaths[len(a.closedTabPaths)-32:]
			}
		}
	}
	if len(pane.Tabs) <= 1 {
		if len(a.allPanes()) > 1 {
			a.closePane(pane.ID)
		}
		return
	}
	pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
	if pane.Active >= len(pane.Tabs) {
		pane.Active = len(pane.Tabs) - 1
	}
	if pane.Active > idx {
		pane.Active--
	}
	a.applyActiveTabModeSubjects()
	a.renderAll()
	a.notifyLayout()
	if t := pane.activeTab(); t != nil && len(t.Entries) == 0 && t.Path != "" {
		a.sendNavigateInPane(pane, t)
	}
}

func (a *App) closeTabAtPane(paneID string, idx int) {
	if pane := a.findPane(paneID); pane != nil {
		a.activePaneID = paneID
		a.closeTabAt(idx)
	}
}

func (a *App) selectTabIndex(idx int) {
	pane := a.activePane()
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) {
		return
	}
	pane.Active = idx
	a.syncActiveWidgets()
	a.applyActiveTabModeSubjects()
	a.renderTabs()
	a.renderBreadcrumbs()
	a.renderRows()
	a.syncActivePaneAppearanceFields()
	a.applyPaneAppearance()
	a.updateStatus()
	a.notifyLayout()
	if t := pane.activeTab(); t != nil && t.Path != "" {
		a.sendNavigateInPane(pane, t)
	}
}

func (a *App) notifyLayout() {
	if a.bridge == nil {
		return
	}
	layout := a.layoutJSON()
	a.bridge.Request("ui.layout_changed", map[string]any{"layout": layout})
}

func (a *App) scheduleLayoutNotify() {
	a.layoutNotifyDirty = true
	a.layoutNotifyAt = time.Now().Add(120 * time.Millisecond)
}

func (a *App) flushLayoutNotify() {
	if !a.layoutNotifyDirty || time.Now().Before(a.layoutNotifyAt) {
		return
	}
	a.layoutNotifyDirty = false
	a.syncWorkspaceSettings()
	a.saveSettings()
	a.notifyLayout()
}

func (a *App) syncWorkspaceSettings() {
	if a.settings == nil {
		a.settings = map[string]any{}
	}
	setNested(a.settings, "layout", "previewWidth", a.previewWidth)
	setNested(a.settings, "layout", "previewZoom", normalizePreviewZoom(a.previewZoom))
}

func (a *App) layoutJSON() map[string]any {
	if a.layout == nil {
		a.layout = &PaneLayout{Pane: a.activePane(), Ratio: 0.5}
	}
	root := a.serializeLayoutNode(a.layout)
	return map[string]any{
		"version": 1, "root": root, "active_pane_id": a.activePaneID,
		"ui": a.workspaceStateJSON(),
	}
}

func (a *App) workspaceStateJSON() map[string]any {
	sections := make(map[string]any, len(a.sections))
	for k, v := range a.sections {
		sections[k] = v
	}
	return map[string]any{
		"toolbar_minimal":         a.toolbarMinimal,
		"ribbon_visible":          a.ribbonVisible,
		"ribbon_tab":              a.ribbonTab,
		"show_sidebar":            a.showSidebar,
		"show_preview":            a.showPreview,
		"show_search":             a.showSearch,
		"show_finder":             a.showFinder,
		"show_transfers":          a.showTransfers,
		"show_terminal":           a.showTerminal,
		"sidebar_width":           a.sidebarWidth,
		"preview_width":           a.previewWidth,
		"preview_zoom":            normalizePreviewZoom(a.previewZoom),
		"sections":                sections,
		"theme_id":                a.themeID,
		"default_pane_appearance": serializePaneAppearance(a.defaultPaneAppearance),
	}
}

func serializePaneAppearance(ap PaneAppearance) map[string]any {
	mode := ap.Mode
	if mode == "" {
		mode = "inherit"
	}
	return map[string]any{
		"mode": mode, "accent": ap.Accent, "tint": ap.Tint, "theme_id": ap.ThemeID,
	}
}

func parsePaneAppearance(v any) PaneAppearance {
	m := asMap(v)
	if m == nil {
		return PaneAppearance{Mode: "inherit"}
	}
	mode := strings.ToLower(asString(m["mode"], "inherit"))
	switch mode {
	case "accent":
		accent := strings.ToLower(strings.TrimSpace(asString(m["accent"], "#3b82f6")))
		if !isHexColor(accent) {
			accent = "#3b82f6"
		}
		tint := int(asInt64(m["tint"], 8))
		if tint < 0 {
			tint = 0
		}
		if tint > 20 {
			tint = 20
		}
		return PaneAppearance{Mode: "accent", Accent: accent, Tint: tint}
	case "theme":
		tid := themeKey(asString(m["theme_id"], ""))
		if _, ok := themePalettes[tid]; ok {
			return PaneAppearance{Mode: "theme", ThemeID: tid}
		}
	}
	return PaneAppearance{Mode: "inherit"}
}

func (a *App) serializeLayoutNode(n *PaneLayout) map[string]any {
	if n == nil {
		return nil
	}
	if n.Pane != nil {
		tabs := make([]any, 0, len(n.Pane.Tabs))
		for _, t := range n.Pane.Tabs {
			hist := make([]any, 0, len(t.History))
			for _, h := range t.History {
				hist = append(hist, h)
			}
			tabs = append(tabs, map[string]any{
				"id": t.ID, "path": t.Path, "view_mode": t.ViewMode, "sort_by": t.SortBy,
				"sort_order": t.SortOrder, "selected": keysOfSelected(t.Selected),
				"filter": t.Filter, "history": hist, "hist_index": t.HistIdx,
				"icon_scale": a.tabIconScale(t),
				"appearance": serializePaneAppearance(t.Appearance),
			})
		}
		activeID := ""
		if t := n.Pane.activeTab(); t != nil {
			activeID = t.ID
		}
		return map[string]any{
			"type": "pane", "id": n.Pane.ID, "tabs": tabs, "active_tab_id": activeID,
			"appearance": serializePaneAppearance(n.Pane.Appearance),
		}
	}
	ori := n.Orientation
	if ori == "" {
		ori = "horizontal"
	}
	dir := "vertical"
	if ori == "vertical" {
		dir = "horizontal"
	}
	ratio := n.Ratio
	if ratio < 0.15 || ratio > 0.85 {
		ratio = 0.5
	}
	return map[string]any{
		"type": "split", "orientation": ori, "direction": dir, "ratio": ratio,
		"first": a.serializeLayoutNode(n.First), "second": a.serializeLayoutNode(n.Second),
	}
}

func keysOfSelected(m map[string]bool) []any {
	var out []any
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	sort.Strings(func() []string {
		ss := make([]string, 0, len(out))
		for _, v := range out {
			ss = append(ss, fmt.Sprint(v))
		}
		return ss
	}())
	return out
}

func (a *App) refreshCurrent() {
	t := a.activeTab()
	if t == nil {
		return
	}
	if t.Path == "" {
		a.navigateHome()
		return
	}
	a.sendNavigate(t)
}

func (a *App) renderAll() {
	a.syncActiveWidgets()
	for _, ps := range a.paneUI {
		a.renderPaneTabs(ps)
		a.renderPaneBreadcrumbs(ps)
		a.renderPaneRows(ps)
	}
	a.renderSidebar()
	a.syncActiveWidgets()
	a.syncActivePaneAppearanceFields()
	a.applyPaneAppearance()
	a.updateStatus()
}

func (a *App) applyFilterAndSort(t *Tab) {
	// Backend already sorts; local filter is applied to visible rows.
	_ = t
}

func (a *App) visibleEntries(t *Tab) []Entry {
	if t == nil {
		return nil
	}
	f := strings.ToLower(strings.TrimSpace(t.Filter))
	if f == "" {
		return t.Entries
	}
	out := make([]Entry, 0, len(t.Entries))
	for _, e := range t.Entries {
		if strings.Contains(strings.ToLower(e.Name), f) {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) updateStatus() {
	t := a.activeTab()
	a.syncActiveWidgets()
	a.setText("app_title_lbl", "Sucuri")
	toastActive := a.toastMsg != "" && time.Now().Before(a.toastUntil)
	for _, ps := range a.paneUI {
		a.renderPaneStatus(ps, ps.pane == a.activePane() && toastActive)
	}
	if t == nil {
		return
	}
	vis := len(a.visibleEntries(t))
	total := len(t.Entries)
	if filterCount := a.w("filter_count"); filterCount != nil {
		SetLabelText(filterCount, fmt.Sprintf("%d/%d", vis, total))
	}
	selected := len(a.selectedPaths())
	SetSubjectBool("has_selection", selected > 0)
	SetSubjectInt("selection_count", selected)
	if selLbl := a.w("st_sel"); selLbl != nil && selected > 0 {
		SetLabelText(selLbl, fmt.Sprintf("%d selected", selected))
	}
	SetSubjectBool("details_mode", a.detailsMode)
	SetSubjectInt("address_mode", a.addressMode)
	a.updateDynamicChrome()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (a *App) updateRowSelection() {
	t := a.activeTab()
	if t == nil {
		return
	}
	vis := a.visibleEntries(t)
	if a.fileRows != nil {
		for i := 0; i < a.fileRows.Len() && i < len(vis); i++ {
			SetChecked(a.fileRows.Root(i), t.Selected[vis[i].Path])
		}
	}
	if a.gridRows != nil {
		for i := 0; i < a.gridRows.Len() && i < len(vis); i++ {
			SetChecked(a.gridRows.Root(i), t.Selected[vis[i].Path])
		}
	}
	if a.fileTreeRows != nil && a.treeRowData != nil {
		for i := 0; i < a.fileTreeRows.Len(); i++ {
			root := a.fileTreeRows.Root(i)
			if ref, ok := a.treeRowData[objKey(root)]; ok {
				SetChecked(root, t.Selected[ref.Entry.Path])
			}
		}
	}
	for j, set := range a.columnEntries {
		if set == nil {
			continue
		}
		for i := 0; i < set.Len(); i++ {
			root := set.Root(i)
			if hit, ok := a.columnHits[objKey(root)]; ok {
				selected := t.Selected[hit.Path]
				if j < len(a.columnEntries)-1 {
					selected = false
				}
				SetChecked(root, selected)
			}
		}
	}
}

func objKey(o Obj) uintptr {
	return uintptr(o)
}

func (a *App) runCommand(id string) {
	switch id {
	case "nav.up":
		a.goUp()
	case "nav.back":
		a.goBack()
	case "nav.forward":
		a.goForward()
	case "nav.home":
		a.navigateHome()
	case "nav.address":
		a.openAddressBar()
	case "nav.bookmarkCurrent":
		a.bookmarkCurrent()
	case "tab.new":
		a.openNewTab("")
	case "tab.close":
		if p := a.activePane(); p != nil {
			a.closeTabAt(p.Active)
		}
	case "tab.restoreClosed":
		a.restoreClosedTab()
	case "tab.next":
		a.stepTab(1)
	case "tab.prev":
		a.stepTab(-1)
	case "pane.close":
		if p := a.activePane(); p != nil {
			a.closePane(p.ID)
		}
	case "pane.next", "pane.swap":
		a.focusNextPane(1)
	case "pane.prev":
		a.focusNextPane(-1)
	case "pane.focusLeft":
		a.focusPaneDirection("left")
	case "pane.focusRight":
		a.focusPaneDirection("right")
	case "pane.focusUp":
		a.focusPaneDirection("up")
	case "pane.focusDown":
		a.focusPaneDirection("down")
	case "split.vertical":
		a.splitActive(true)
	case "split.horizontal":
		a.splitActive(false)
	case "view.list":
		a.setViewMode("list")
	case "view.details":
		a.setViewMode("details")
	case "view.grid":
		a.setViewMode("grid")
	case "view.columns":
		a.setViewMode("columns")
	case "view.tree":
		a.setViewMode("tree")
	case "view.hidden":
		a.toggleHidden()
	case "sort.name":
		a.setSort("name")
	case "sort.size":
		a.setSort("size")
	case "sort.modified":
		a.setSort("modified")
	case "sort.order":
		a.toggleSortOrder()
	case "refresh", "refresh.alt":
		a.refreshCurrent()
	case "nav.filter":
		if a.activeScreen == "explorer" && a.overlay == nil {
			a.addressMode = 2
			SetSubjectInt("address_mode", 2)
			if fe := a.w("filter_edit"); fe != nil {
				a.focusEditable(fe, false)
			}
		}
	case "tools.search":
		a.togglePanel("show_search")
	case "tools.palette":
		a.openPalette()
	case "tools.globalFinder":
		a.togglePanel("show_finder")
	case "tools.ribbon":
		a.toggleToolbarMode()
	case "tools.theme":
		a.cycleTheme()
	case "tools.sidebar":
		a.toggleSidebar()
	case "tools.settings":
		a.openSettings()
	case "tools.quicklook":
		a.togglePreview()
	case "tools.terminal":
		a.toggleTerminal()
	case "toggle_transfers", "tools.transfers":
		a.togglePanel("show_transfers")
	case "app.fullscreen":
		a.toggleFullscreen()
	case "gvfs.connect", "commands.connectServer":
		a.openConnectServer()
	case "file.selectAll":
		a.selectAll()
	case "file.invertSelection":
		a.invertSelection()
	case "file.open":
		a.openSelected()
	case "file.openInNewTab":
		if p := a.selectedPrimary(); p != "" {
			if a.selectedDir(p) {
				a.openNewTab(p)
			} else {
				a.openPreview()
			}
		}
	case "file.newWindow":
		a.newWindow()
	case "file.newFolder":
		a.promptMkdir()
	case "file.newFile":
		a.promptMkfile()
	case "file.rename":
		a.promptRename()
	case "file.trash":
		a.trashSelected()
	case "file.delete":
		a.deleteSelected()
	case "file.properties":
		a.propertiesFor(a.selectedPrimary())
	case "file.copy":
		a.copySelected(false)
	case "file.cut":
		a.copySelected(true)
	case "file.paste":
		a.pasteInto("")
	case "file.copyPath":
		a.copyPathToClipboard()
	case "file.undo":
		a.performUndo()
	case "file.redo", "file.redoAlt":
		a.performRedo()
	case "file.toggleStar":
		if p := a.selectedPrimary(); p != "" && a.bridge != nil {
			a.sendAction("file.toggleStar", map[string]any{"path": p})
		}
	case "file.openEditor":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("file.openEditor", map[string]any{"path": p})
		}
	case "file.openWith":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("file.openWith", map[string]any{"path": p})
		}
	case "file.openLocation":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("file.openLocation", map[string]any{"path": p})
		}
	case "file.selectMatching":
		a.openSelectMatching()
	case "file.batchRename":
		a.openBatchRename()
	case "file.moveTo":
		a.openMoveCopy("move", a.selectedPaths())
	case "file.copyTo":
		a.openMoveCopy("copy", a.selectedPaths())
	case "view.columnsChooser":
		a.openColumnChooser()
	case "tools.openTerminalHere":
		dir := a.currentDir()
		a.sendAction("tools.openTerminalHere", map[string]any{"dir": dir, "path": dir})
	case "system.setWallpaper":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("system.setWallpaper", map[string]any{"path": p})
		}
	case "tools.compress":
		a.openCreateArchive()
	case "tools.hash":
		if p := a.selectedPrimary(); p != "" {
			a.sendAction("tools.hash", map[string]any{"path": p})
		}
	}
}

func (a *App) setViewMode(mode string) {
	t := a.activeTab()
	if t == nil {
		return
	}
	if mode != "details" && mode != "grid" && mode != "columns" && mode != "tree" {
		mode = "list"
	}
	t.ViewMode = mode
	a.applyActiveTabModeSubjects()
	a.renderRows()
	a.updateStatus()
	a.notifyLayout()
	if mode == "tree" {
		for _, e := range a.visibleEntries(t) {
			if e.IsDir && a.fileTreeExpand[e.Path] {
				a.requestTree(e.Path)
			}
		}
	}
	if mode == "columns" && t.Path != "" && !isURLPath(t.Path) {
		clean := filepath.Clean(t.Path)
		parent := filepath.Dir(clean)
		if parent != "" && parent != clean {
			a.requestTree(parent)
		}
	}
}

func (a *App) setSort(by string) {
	if t := a.activeTab(); t != nil {
		t.SortBy = by
		a.renderTabs()
		a.sendNavigate(t)
		a.updateStatus()
	}
}

func (a *App) toggleSortOrder() {
	if t := a.activeTab(); t != nil {
		if t.SortOrder == "asc" {
			t.SortOrder = "desc"
		} else {
			t.SortOrder = "asc"
		}
		a.sendNavigate(t)
	}
}

func (a *App) selectAll() {
	t := a.activeTab()
	if t == nil {
		return
	}
	t.Selected = map[string]bool{}
	for _, e := range a.visibleEntries(t) {
		t.Selected[e.Path] = true
	}
	a.updateRowSelection()
	a.updateStatus()
}

func (a *App) invertSelection() {
	t := a.activeTab()
	if t == nil {
		return
	}
	for _, e := range a.visibleEntries(t) {
		t.Selected[e.Path] = !t.Selected[e.Path]
	}
	a.updateRowSelection()
	a.updateStatus()
}

func (a *App) openSelected() {
	sel := a.selectedPaths()
	if len(sel) == 0 {
		return
	}
	if len(sel) == 1 && a.selectedDir(sel[0]) {
		a.navigateTo(sel[0], true)
		return
	}
	if a.bridge != nil {
		paths := make([]any, 0, len(sel))
		for _, s := range sel {
			paths = append(paths, s)
		}
		a.bridge.Request("ui.open_paths", map[string]any{"paths": paths})
	}
}

func (a *App) selectedDir(path string) bool {
	t := a.activeTab()
	if t == nil {
		return false
	}
	for _, e := range t.Entries {
		if e.Path == path {
			return e.IsDir
		}
	}
	return false
}

func (a *App) newWindow() {
	a.sendAction("file.newWindow", map[string]any{"path": a.selectedPrimary(), "dir": a.currentDir()})
}

func (a *App) sendAction(actionID string, payload map[string]any) {
	if a.bridge == nil {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload["pane_id"]; !ok {
		if p := a.activePane(); p != nil {
			payload["pane_id"] = p.ID
		}
	}
	if _, ok := payload["dir"]; !ok {
		payload["dir"] = a.currentDir()
	}
	a.bridge.Request("ui.action", map[string]any{"action_id": actionID, "payload": payload})
}

func (a *App) sendBookmarks() {
	if a.bridge == nil {
		return
	}
	arr := make([]any, 0, len(a.bookmarks))
	for _, b := range a.bookmarks {
		arr = append(arr, map[string]any{"path": b.Path, "label": b.Label})
	}
	a.bridge.Request("ui.bookmarks_changed", map[string]any{"bookmarks": arr})
}

func (a *App) bookmarkCurrent() {
	p := a.currentDir()
	if p == "" {
		return
	}
	for _, b := range a.bookmarks {
		if b.Path == p {
			a.toast("Already bookmarked")
			return
		}
	}
	label := pathTitle(p)
	if label == "" || label == "." {
		label = p
	}
	a.bookmarks = append(a.bookmarks, Place{Key: p, Label: label, Path: p, Icon: "folder"})
	a.renderSidebar()
	a.sendBookmarks()
	a.toast("Added to bookmarks")
}

func (a *App) copySelected(cut bool) {
	sel := a.selectedPaths()
	if len(sel) == 0 {
		return
	}
	logClipboard("copySelected: cut=%v count=%d paths=%q", cut, len(sel), sel)
	a.clipboard = sel
	a.clipboardCut = cut
	a.clipboardAt = time.Now()
	uriList := pathsToFileURIList(sel, runtime.GOOS)
	if uriList != "" && a.setClipboardText(uriList) {
		a.clipboardTextSnapshot = uriList
	} else {
		a.clipboardTextSnapshot = ""
	}
	paths := make([]any, 0, len(sel))
	for _, s := range sel {
		paths = append(paths, s)
	}
	a.sendAction("clipboard.write_files", map[string]any{"paths": paths, "cut": cut})
	a.renderRows()
	if cut {
		a.toast("Cut to clipboard")
	} else {
		a.toast("Copied to clipboard")
	}
}

// copyPathToClipboard is implemented in clipboard.go together with the other
// clipboard text helpers.

// pasteInto is implemented in clipboard_uri.go together with URI/path parsing.

func (a *App) trashSelected() {
	if strings.HasPrefix(a.currentDir(), "trash://") {
		a.deleteSelected()
		return
	}
	sel := a.selectedPaths()
	if len(sel) == 0 {
		return
	}
	paths := make([]any, 0, len(sel))
	for _, s := range sel {
		paths = append(paths, s)
	}
	a.sendAction("fs.trash", map[string]any{"paths": paths})
}

func (a *App) deleteSelected() {
	sel := a.selectedPaths()
	if len(sel) == 0 {
		return
	}
	doDelete := func() {
		paths := make([]any, 0, len(sel))
		for _, s := range sel {
			paths = append(paths, s)
		}
		a.sendAction("fs.delete", map[string]any{"paths": paths})
	}
	if a.settingsBool("files", "confirmPermanentDelete", true) {
		a.openConfirm("Permanently delete", fmt.Sprintf("Permanently delete %d item(s)? This cannot be undone.", len(sel)), doDelete)
	} else {
		doDelete()
	}
}

func (a *App) promptMkdir() {
	dir := a.currentDir()
	a.openTextPrompt("Folder name:", "", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		a.sendAction("fs.mutate", map[string]any{"kind": "mkdir", "path": dir, "target": name})
		a.recordCreateUndo("mkdir", dir, name)
	})
}

func (a *App) promptMkfile() {
	dir := a.currentDir()
	a.openTextPrompt("File name:", "", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		a.sendAction("fs.mutate", map[string]any{"kind": "mkfile", "path": dir, "target": name})
		a.recordCreateUndo("mkfile", dir, name)
	})
}

func (a *App) promptRename() {
	p := a.selectedPrimary()
	if p == "" {
		return
	}
	base := filepath.Base(p)
	a.openTextPrompt("New name:", base, func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || name == base {
			return
		}
		a.sendAction("fs.rename", map[string]any{"path": p, "target": name})
		a.recordRenameUndo(p, name)
	})
}

func (a *App) propertiesFor(path string) {
	if path == "" {
		return
	}
	a.sendAction("file.properties", map[string]any{"path": path})
}

func (a *App) openPreview() {
	a.sendAction("file.properties", map[string]any{"path": a.selectedPrimary()})
}

func (a *App) openCreateArchive() {
	sel := a.selectedPaths()
	if len(sel) == 0 {
		a.toast("Select items to compress first")
		return
	}
	a.openOverlay("create_archive")
	if a.overlay != nil {
		name := "archive"
		if len(sel) == 1 {
			base := filepath.Base(sel[0])
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		SetTextareaText(a.overlay.Obj("ca_name"), name)
		SetTextareaText(a.overlay.Obj("ca_pass"), "")
		SetTextareaText(a.overlay.Obj("ca_confirm"), "")
		if fmt := a.w("ca_fmt"); fmt != nil {
			idx := 0
			switch asString(nestedVal(a.settings, "files", "defaultCompressionFormat"), "zip") {
			case "tar.gz":
				idx = 1
			case "tar.xz":
				idx = 2
			case "7z":
				idx = 3
			case "encryptedZip":
				idx = 4
			}
			SetDropdownSelected(fmt, idx)
			SetSubjectBool("archive_show_pass", idx >= 3)
		}
	}
}

func (a *App) openConnectServer() {
	a.openOverlay("connect_server")
}

func (a *App) openSettings() {
	a.hideTooltip()
	if a.settingsView == nil {
		a.settingsView = NewSettingsView()
	}
	a.initSettingsHits()
	a.setSettingsNav(0)
	a.updateSettingsControls()
	a.activeScreen = "settings"
	a.clearKeyFocus()
	a.keyFocusRoot = nil
	a.settingsView.Show()
	a.syncInputFocus()
}

func (a *App) closeSettings() {
	a.hideTooltip()
	a.clearKeyFocus()
	a.keyFocusRoot = nil
	a.activeScreen = "explorer"
	a.ex.Show()
	a.ex.ApplyRootFont()
	a.refreshAllWidgets()
}

func (a *App) refreshAllWidgets() {
	// Handles remain valid because the explorer screen persists; only repaint
	// dynamic lists after switching back.
	a.renderAll()
}

func (a *App) toggleSidebar() {
	a.showSidebar = !a.showSidebar
	SetSubjectBool("show_sidebar", a.showSidebar)
	a.setSettingsChoice("layout", "showSidebar", a.showSidebar)
	a.saveSettings()
	a.notifyLayout()
}

func (a *App) togglePreview() {
	a.showPreview = !a.showPreview
	SetSubjectBool("show_preview", a.showPreview)
	if a.showPreview {
		a.updatePreviewSelection()
	}
	a.notifyLayout()
}

func (a *App) toggleHidden() {
	a.showHidden = !a.showHidden
	SetSubjectBool("show_hidden", a.showHidden)
	a.setSettingsChoice("files", "showHidden", a.showHidden)
	a.saveSettings()
	for _, p := range a.panes {
		for _, t := range p.Tabs {
			if t.Path != "" {
				a.sendNavigate(t)
			}
		}
	}
	a.toast("Hidden files " + onOff(a.showHidden))
}

func onOff(v bool) string {
	if v {
		return "shown"
	}
	return "hidden"
}

func (a *App) toggleToolbarMode() {
	if a.toolbarMinimal {
		a.setToolbarMode("ribbon")
	} else {
		a.setToolbarMode("minimal")
	}
}

func (a *App) togglePanel(name string) {
	switch name {
	case "show_search":
		a.showSearch = !a.showSearch
		SetSubjectBool("show_search", a.showSearch)
		if a.showSearch {
			a.focusEditable(a.w("search_query"), true)
		} else if a.focusedEditable() == a.w("search_query") {
			a.clearKeyFocus()
		}
		a.notifyLayout()
	case "show_finder":
		a.showFinder = !a.showFinder
		SetSubjectBool("show_finder", a.showFinder)
		if a.showFinder {
			a.focusEditable(a.w("finder_input"), false)
		} else if a.focusedEditable() == a.w("finder_input") {
			a.clearKeyFocus()
		}
		a.notifyLayout()
	case "show_transfers":
		a.showTransfers = !a.showTransfers
		SetSubjectBool("show_transfers", a.showTransfers)
		a.notifyLayout()
	case "show_terminal":
		a.toggleTerminal()
	}
}

func (a *App) ensurePTY() {
	if !a.showTerminal || a.ptyStarted || a.bridge == nil {
		return
	}
	a.ptyStarted = true
	if a.ptySession == "" {
		a.ptySession = "main"
	}
	cols, rows := a.termCols, a.termRows
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 24
	}
	a.bridge.Request("ui.pty_open", map[string]any{"session_id": a.ptySession, "cols": cols, "rows": rows, "cwd": a.currentDir()})
}

func (a *App) applyTerminalTheme() {
	tid := settingString(a.settings, "appearance", "terminalTheme", "auto")
	key := a.themeID
	if tid != "" && tid != "auto" {
		key = themeKey(tid)
	}
	pal, ok := themePalettes[key]
	if !ok {
		pal = a.globalPalette()
	}
	if view := a.w("terminal_view"); view != nil {
		SetBgColor(view, pal.BgBase)
	}
	if lbl := a.w("term_text"); lbl != nil {
		SetTextColor(lbl, pal.TextPrimary)
	}
}

func (a *App) applySavedSettings(s map[string]any) {
	if s == nil {
		return
	}
	a.settings = s
	if v := nestedVal(s, "files", "showHidden"); v != nil {
		a.showHidden = asBool(v, a.showHidden)
	}
	if v := nestedVal(s, "files", "showSystemFiles"); v != nil {
		a.showSystem = asBool(v, a.showSystem)
	}
	if v := nestedVal(s, "layout", "showSidebar"); v != nil {
		a.showSidebar = asBool(v, a.showSidebar)
	}
	if v := nestedVal(s, "layout", "showFolderSizes"); v != nil {
		SetSubjectBool("folder_sizes", asBool(v, true))
	}
	if v := nestedVal(s, "layout", "toolbarMode"); v != nil {
		mode := asString(v, "ribbon")
		if mode == "ribbon-collapsed" || mode == "ribbon-pinned" {
			mode = "ribbon"
		}
		a.toolbarMinimal = mode == "minimal"
	}
	if v := nestedVal(s, "layout", "ribbonCollapsed"); v != nil {
		a.ribbonVisible = !asBool(v, true)
	}
	if v := nestedVal(s, "layout", "ribbonTab"); v != nil {
		a.ribbonTab = clampInt(int(asInt64(v, int64(a.ribbonTab))), 0, 3)
	}
	if v := nestedVal(s, "files", "sortFoldersFirst"); v != nil {
		a.sortFoldersFirst = asBool(v, true)
	}
	if v := nestedVal(s, "files", "sizeUnit"); v != nil {
		a.sizeUnit = asString(v, "iec")
	}
	if v := nestedVal(s, "files", "dateFormat"); v != nil {
		a.dateFormat = asString(v, "relative")
	}
	sidebarPos := "left"
	if v := nestedVal(s, "layout", "sidebarPosition"); v != nil {
		sidebarPos = asString(v, "left")
	}
	if v := nestedVal(s, "layout", "sidebarWidth"); v != nil {
		w := int(asInt64(v, int64(a.sidebarWidth)))
		if w >= 144 && w <= 480 {
			a.sidebarWidth = w
		}
	}
	if v := nestedVal(s, "layout", "previewWidth"); v != nil {
		w := int(asInt64(v, int64(a.previewWidth)))
		if w >= 120 && w <= 720 {
			a.previewWidth = w
		}
	}
	if v := nestedVal(s, "layout", "previewZoom"); v != nil {
		a.previewZoom = normalizePreviewZoom(asFloat(v))
	}
	if preview := a.w("preview_panel"); preview != nil {
		SetObjWidth(preview, a.previewWidth)
	}
	a.updatePreviewZoomUI()
	if v := nestedVal(s, "appearance", "themeId"); v != nil {
		tid := asString(v, "catppuccin_mocha")
		a.themeID = themeKey(tid)
		if a.uiThemeKey != a.themeID {
			a.uiThemeKey = a.themeID
			SetTheme(a.themeID)
		}
	}
	if v := nestedVal(s, "appearance", "accentOverride"); v != nil {
		if hex := asString(v, ""); hex != "" {
			if red, green, blue, ok := parseHexRGB(hex); ok {
				override := fmt.Sprintf("#%02x%02x%02x", red, green, blue)
				if a.defaultPaneAppearance.Tint <= 0 {
					a.defaultPaneAppearance.Tint = 8
				}
				a.defaultPaneAppearance = a.normalizePaneAppearance(PaneAppearance{
					Mode: "accent", Accent: override, Tint: a.defaultPaneAppearance.Tint,
				})
			}
		} else {
			a.defaultPaneAppearance = a.normalizePaneAppearance(PaneAppearance{Mode: "inherit"})
		}
	}
	if v := nestedVal(s, "appearance", "windowOpacity"); v != nil {
		op := asFloat(v)
		if op > 0 {
			SetWindowOpacity(op)
		}
	}
	if a.w("sidebar") != nil {
		SetObjWidth(a.w("sidebar"), a.sidebarWidth)
		idx := 0
		if sidebarPos == "right" {
			idx = -1
		}
		MoveObjToIndex(a.w("sidebar"), idx)
	}
	if v := nestedVal(s, "appearance", "language"); v != nil {
		if asString(v, "en-US") == "pt-BR" {
			SetLanguage("pt_BR")
		} else {
			SetLanguage("en_US")
		}
	} else if v := s["language"]; v != nil && asString(v, "en-US") == "pt-BR" {
		SetLanguage("pt_BR")
	} else if v := s["language"]; v != nil {
		SetLanguage("en_US")
	}
	SetSubjectBool("show_sidebar", a.showSidebar)
	SetSubjectBool("show_hidden", a.showHidden)
	SetSubjectBool("show_system", a.showSystem)
	SetSubjectBool("toolbar_minimal", a.toolbarMinimal)
	SetSubjectBool("ribbon_visible", a.ribbonVisible)
	SetSubjectInt("ribbon_tab", a.ribbonTab)
	a.updateRibbonTabs()
	a.syncActivePaneAppearanceFields()
	a.updateAppIcon()
	a.applyPaneAppearance()
	a.applyTerminalTheme()
}

func themeKey(id string) string {
	switch strings.ReplaceAll(id, "-", "_") {
	case "catppuccin_mocha", "catppuccin_latte", "dracula", "gruvbox", "nord", "rose_pine", "solarized_light", "tokyo_night",
		"one_dark", "kanagawa", "github_light", "gruvbox_light":
		return strings.ReplaceAll(id, "-", "_")
	default:
		return "catppuccin_mocha"
	}
}

func themeQtID(id string) string {
	return strings.ReplaceAll(themeKey(id), "_", "-")
}

func setNested(m map[string]any, section, key string, value any) {
	if m == nil {
		return
	}
	sec := asMap(m[section])
	if sec == nil {
		sec = map[string]any{}
		m[section] = sec
	}
	sec[key] = value
}

func (a *App) settingValue(section, key string) any {
	if a.settings == nil {
		return nil
	}
	return nestedVal(a.settings, section, key)
}

func (a *App) saveSettings() {
	if a.bridge == nil {
		return
	}
	if a.settings == nil {
		a.settings = map[string]any{}
	}
	a.bridge.Request("ui.settings_changed", map[string]any{"settings": a.settings})
}

func (a *App) settingsBool(section, key string, def bool) bool {
	if a.settings == nil {
		return def
	}
	v := nestedVal(a.settings, section, key)
	if v == nil {
		return def
	}
	return asBool(v, def)
}

func (a *App) tickTimers() {
	now := time.Now()
	if a.finderPending != "" && !a.finderTimer.IsZero() && !now.Before(a.finderTimer) {
		query := a.finderPending
		a.finderPending = ""
		a.finderTimer = time.Time{}
		if a.bridge != nil {
			a.bridge.Request("ui.global_find", map[string]any{"query": query})
		}
	}
	if now.Sub(a.lastPeriodic) >= 250*time.Millisecond {
		a.lastPeriodic = now
		a.syncPTYSize(false)
		if a.toastMsg != "" && now.After(a.toastUntil) {
			a.toastMsg = ""
			a.updateStatus()
		}
	}
	a.flushLayoutNotify()
	a.tickDnDTimer()
	if !a.previewPDFAt.IsZero() && !now.Before(a.previewPDFAt) {
		a.previewPDFAt = time.Time{}
		a.refreshPreviewPDF()
	}
}

func (a *App) pump() {
	a.tickTimers()
	a.applyClipboardResults()
	for {
		select {
		case ev := <-uiEventQueue:
			a.handleUIEvent(ev)
		default:
			goto uiDone
		}
	}
uiDone:
	if a.bridge != nil {
		for {
			select {
			case ev, ok := <-a.bridge.Events():
				if !ok {
					goto bridgeDone
				}
				a.handleBridgeEvent(ev)
			default:
				goto bridgeDone
			}
		}
	}
bridgeDone:
	for {
		select {
		case ev := <-sdlEventQueue:
			a.handleSDLEvent(ev)
		default:
			a.tickTimers()
			return
		}
	}
}

func (a *App) shutdown() {
	if a.bridge != nil {
		if a.ptyStarted {
			a.bridge.Request("ui.pty_close", map[string]any{"session_id": a.ptySession})
			a.ptyStarted = false
		}
		x, y, w, h, maximized, fullscreen := WindowState()
		if w <= 0 || h <= 0 {
			w, h = 1200, 800
		}
		win := map[string]any{
			"x": x, "y": y, "width": w, "height": h,
			"maximized": maximized, "fullscreen": fullscreen,
		}
		closeParams := map[string]any{
			"window_state": win, "session_layout": a.layoutJSON(),
		}
		a.syncWorkspaceSettings()
		if a.settings != nil {
			closeParams["settings"] = a.settings
		}
		_, _ = a.bridge.Call("ui.close", closeParams, 2*time.Second)
		a.bridge.Close()
	}
}

func (a *App) refreshChrome() {
	a.applyInitialSubjects()
	a.showSidebar = true
	a.showPreview = false
	a.toolbarMinimal = true
	a.ribbonVisible = false
}

func (a *App) addBookmarkFromPath(p string) {
	if p == "" {
		return
	}
	a.bookmarks = append(a.bookmarks, Place{Key: p, Label: filepath.Base(p), Path: p, Icon: "folder"})
	a.renderSidebar()
}

// value helpers for untyped JSON maps.
func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	}
	return nil
}

func asString(v any, def string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

func asStringSlice(v any) []string {
	switch xs := v.(type) {
	case []string:
		out := make([]string, len(xs))
		copy(out, xs)
		return out
	case []any:
		out := make([]string, 0, len(xs))
		for _, x := range xs {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func asBool(v any, def bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func asInt64(v any, def int64) int64 {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
		if f, err := n.Float64(); err == nil {
			return int64(f)
		}
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case uint64:
		return int64(n)
	}
	return def
}

func asUint64(v any, def uint64) uint64 {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			if i < 0 {
				return 0
			}
			return uint64(i)
		}
		if f, err := n.Float64(); err == nil {
			if f < 0 {
				return 0
			}
			return uint64(f)
		}
	case float64:
		if n < 0 {
			return 0
		}
		return uint64(n)
	case int:
		if n < 0 {
			return 0
		}
		return uint64(n)
	case uint64:
		return n
	}
	return def
}

func nestedVal(m map[string]any, section, key string) any {
	if m == nil {
		return nil
	}
	sec := asMap(m[section])
	if sec == nil {
		return nil
	}
	return sec[key]
}

func entryFromJSON(v any) Entry {
	m := asMap(v)
	if m == nil {
		return Entry{IsZero: true}
	}
	mode := asString(m["mode"], "")
	isDir := asBool(m["isDir"], false)
	return Entry{
		Name:      asString(m["name"], ""),
		Path:      asString(m["path"], ""),
		IsDir:     isDir,
		IsHidden:  asBool(m["isHidden"], false),
		Starred:   asBool(m["starred"], false),
		Size:      asUint64(m["size"], 0),
		SizeKnown: !isDir,
		Modified:  asInt64(m["modified"], 0),
		Extension: asString(m["extension"], ""),
		Emoji:     asString(m["emoji"], ""),
		Emblems:   asStringSlice(m["emblems"]),
		IsSymlink: strings.HasPrefix(mode, "l"),
		Readonly:  len(mode) >= 4 && !strings.ContainsRune(mode[1:4], 'w'),
		Mode:      mode,
		Owner:     asString(m["owner"], ""),
		Group:     asString(m["group"], ""),
		Created:   asInt64(m["created"], 0),
		Accessed:  asInt64(m["accessed"], 0),
	}
}

func formatSize(bytes uint64) string {
	return formatSizeUnit(bytes, "iec")
}

func formatModified(ts int64) string {
	return formatDateMode(ts, "relative")
}
