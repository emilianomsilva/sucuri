package main

import (
	"fmt"
	"strings"
	"time"
)

func iconGlyph(name string) string {
	if cp, ok := iconCodepoints[name]; ok {
		return string(cp)
	}
	if cp, ok := iconCodepoints["file"]; ok {
		return string(cp)
	}
	return ""
}

func commandIconName(id, explicit string) string {
	if explicit != "" {
		if _, ok := iconCodepoints[explicit]; ok {
			return explicit
		}
	}
	if ic, ok := commandIcons[id]; ok {
		return ic
	}
	low := strings.ToLower(id)
	for _, fb := range commandFallbacks {
		if strings.Contains(low, fb[0]) {
			return fb[1]
		}
	}
	return "command"
}

func entryExt(e Entry) string {
	name := e.Name
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot >= len(name)-1 {
		return ""
	}
	return strings.ToLower(name[dot+1:])
}

var kindByExtension = func() map[string]string {
	groups := map[string]string{
		"image":   "png jpg jpeg gif webp svg bmp ico avif tif tiff heic heif jxl psd",
		"video":   "mp4 mkv avi mov webm m4v flv wmv mpg mpeg ogv 3gp",
		"audio":   "mp3 wav ogg flac m4a aac opus wma aiff midi",
		"code":    "ts tsx js jsx go rs py json css html htm md markdown toml yaml yml sh sql c h cpp hpp java kt cs php rb swift lua vue svelte dart xml ini cfg conf env goose",
		"archive": "zip tar gz 7z rar bz2 xz zst tgz txz tbz2 jar",
		"pdf":     "pdf",
		"doc":     "doc docx docm dotx odt rtf",
		"sheet":   "xls xlsx xlsm csv tsv ods",
		"exec":    "exe bin app appimage msi deb rpm apk dmg run",
		"text":    "txt log text nfo asc",
	}
	out := map[string]string{}
	for kind, list := range groups {
		for _, ext := range strings.Fields(list) {
			if _, exists := out[ext]; !exists {
				out[ext] = kind
			}
		}
	}
	return out
}()

func kindForEntry(e Entry) string {
	if e.IsDir {
		return "folder"
	}
	if ext := entryExt(e); ext != "" {
		if kind, ok := kindByExtension[ext]; ok {
			return kind
		}
	}
	return "file"
}

func iconForEntry(e Entry) string {
	kind := kindForEntry(e)
	if kd, ok := kindIcons[kind]; ok {
		return kd.Icon
	}
	return "file"
}

var fileTypeByExtension = func() map[string]string {
	groups := map[string]string{
		"pdf":        "pdf",
		"word":       "doc docx docm dot dotx odt rtf pages",
		"excel":      "xls xlsx xlsm xlt xltx csv tsv ods numbers",
		"powerpoint": "ppt pptx pptm pps ppsx pot potx odp key",
		"archive":    "zip rar 7z tar gz bz2 xz zst tgz txz tbz2 lz lzma cab jar encryptedzip",
		"image":      "png jpg jpeg gif webp svg bmp ico avif tif tiff heic heif jxl psd raw cr2 nef dng eps xcf",
		"video":      "mp4 mkv avi mov webm m4v flv wmv mpg mpeg 3gp ogv m2ts vob",
		"audio":      "mp3 wav ogg flac m4a aac opus wma aiff aif mid midi oga mka",
		"code":       "ts tsx js jsx mjs cjs go rs py json css scss less html htm h c hpp cc cxx hh java kt kts cs php rb swift m mm sh bash zsh fish ps1 bat cmd lua r dart scala ex exs erl hs ml clj vue svelte astro sql xml yaml yml toml ini cfg conf env mk cmake gradle proto graphql gql goose pl pm",
		"markdown":   "md markdown mdx rst",
		"text":       "txt log text nfo asc readme license",
		"exec":       "exe msi bin app appimage deb rpm apk dmg run out elf com",
		"font":       "ttf otf woff woff2 eot fon fnt",
		"disc":       "iso img vhd vmdk qcow2 toast",
		"database":   "db sqlite sqlite3 sqlitedb mdb accdb parquet",
	}
	out := map[string]string{}
	for kind, list := range groups {
		for _, ext := range strings.Fields(list) {
			if _, exists := out[ext]; !exists {
				out[ext] = kind
			}
		}
	}
	return out
}()

func fileTypeForName(name string) string {
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot >= len(name)-1 {
		return "generic"
	}
	ext := strings.ToLower(name[dot+1:])
	if typ, ok := fileTypeByExtension[ext]; ok {
		return typ
	}
	return "generic"
}

var named3DIconPacks = map[string]bool{
	"neon": true, "candy": true, "ocean": true, "forest": true,
	"ember": true, "grape": true, "crimson": true, "dusk": true, "mono": true,
}

func assetPackFor(pack string) string {
	switch pack {
	case "", "auto", "material":
		return ""
	case "custom":
		return "mono"
	}
	if named3DIconPacks[pack] {
		return pack
	}
	return ""
}

func typeAssetForEntryPack(e Entry, px int, pack string) string {
	name := fileTypeForName(e.Name)
	if e.IsDir {
		name = "folder"
	}
	if p := assetPackFor(pack); p != "" {
		return fmt.Sprintf("ft_%s_%s_%d", p, name, px)
	}
	return fmt.Sprintf("ft_%s_%d", name, px)
}

func typeAssetForEntry(e Entry, px int) string {
	return typeAssetForEntryPack(e, px, "auto")
}

func formatTypeLabel(e Entry) string {
	if e.IsDir {
		return "Folder"
	}
	ext := entryExt(e)
	if ext == "" {
		return "File"
	}
	img := "png jpg jpeg gif webp svg bmp ico avif"
	vid := "mp4 mkv avi mov webm m4v"
	aud := "mp3 wav ogg flac m4a opus"
	arc := "zip tar gz 7z rar bz2 xz"
	code := "py rs c h cpp hpp ts tsx js jsx go json toml yaml yml sh sql css html goose"
	doc := "doc docx odt rtf"
	sheet := "xls xlsx csv ods"
	pres := "ppt pptx odp"
	has := func(list, val string) bool {
		for _, item := range strings.Fields(list) {
			if item == val {
				return true
			}
		}
		return false
	}
	switch {
	case has(img, ext):
		return "Image"
	case has(vid, ext):
		return "Video"
	case has(aud, ext):
		return "Audio"
	case ext == "pdf":
		return "PDF document"
	case ext == "txt" || ext == "log" || ext == "md":
		return "Text"
	case has(arc, ext):
		return "Archive"
	case has(code, ext):
		return "Code"
	case has(doc, ext):
		return "Document"
	case has(sheet, ext):
		return "Spreadsheet"
	case has(pres, ext):
		return "Presentation"
	default:
		return strings.ToUpper(ext) + " file"
	}
}

func iconForPlace(key string) string {
	switch key {
	case "home":
		return "home"
	case "desktop":
		return "monitor"
	case "documents":
		return "file_text"
	case "downloads":
		return "download"
	case "pictures":
		return "image"
	case "videos":
		return "file_video"
	case "music":
		return "file_audio"
	case "trash":
		return "trash"
	case "recent":
		return "clock"
	case "starred":
		return "star"
	case "bookmarks":
		return "folder"
	case "computer", "root":
		return "hard_drive"
	default:
		return "folder"
	}
}

func (a *App) globalPalette() themePalette {
	if p, ok := themePalettes[a.themeID]; ok {
		return p
	}
	return themePalettes["catppuccin_mocha"]
}

func (a *App) typicalFileIcons() bool {
	return a.settingsBool("appearance", "typicalFileIcons", true)
}

func (a *App) iconPack() string {
	v := settingString(a.settings, "appearance", "iconPack", "auto")
	if v == "" {
		return "auto"
	}
	return v
}

func (a *App) iconColors() map[string]string {
	out := map[string]string{}
	appearance := asMap(a.settings["appearance"])
	if appearance == nil {
		return out
	}
	raw := asMap(appearance["iconColors"])
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func resolveTwToken(tok string, pal themePalette) string {
	if tok == "fg-muted" {
		return pal.TextMuted
	}
	if tok == "fg-secondary" {
		return pal.TextPrimary
	}
	if hex, ok := twHex[tok]; ok {
		return hex
	}
	return pal.TextMuted
}

func (a *App) iconColorForEntry(e Entry) string {
	pack := a.iconPack()
	pal := a.globalPalette()
	kind := kindForEntry(e)
	if pack == "mono" {
		return pal.TextMuted
	}
	if pack == "custom" {
		if hex := a.iconColors()[kind]; hex != "" && isHexColor(hex) {
			return hex
		}
	}
	if (pack == "auto" || pack == "material") && !e.IsDir {
		if tok, ok := extHues[entryExt(e)]; ok && tok != "" {
			return resolveTwToken(tok, pal)
		}
	}
	if pack != "auto" && pack != "material" && pack != "custom" {
		if kinds, ok := packKinds[pack]; ok {
			if tok, ok := kinds[kind]; ok {
				return resolveTwToken(tok, pal)
			}
		}
	}
	if kd, ok := kindIcons[kind]; ok {
		return kd.Color
	}
	return pal.TextMuted
}

func isHexColor(v string) bool {
	if len(v) != 7 || v[0] != '#' {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (a *App) entryIconFields(e Entry, px int) (icon, color, asset string, typical bool) {
	icon = iconForEntry(e)
	pack := a.iconPack()
	color = a.iconColorForEntry(e)
	// All icon packs render the cohesive 3D asset set. The typical-file-icons
	// switch only controls files; folders always keep their 3D icon.
	useImage := e.IsDir || a.typicalFileIcons()
	if useImage {
		effectivePack := pack
		if pack == "custom" {
			hex := a.iconColors()[kindForEntry(e)]
			if !isHexColor(hex) {
				// Use crisp full-color 3D assets for kinds without an explicit
				// custom color override instead of washed-out monochrome tints.
				effectivePack = "material"
			}
		}
		asset = typeAssetForEntryPack(e, px, effectivePack)
		typical = true
	}
	return icon, color, asset, typical
}

func (a *App) entryIconTint(e Entry) (string, int) {
	if a.iconPack() != "custom" {
		return "", 0
	}
	if !e.IsDir && !a.typicalFileIcons() {
		return "", 0
	}
	kind := kindForEntry(e)
	hex := a.iconColors()[kind]
	if !isHexColor(hex) {
		return "", 0
	}
	return strings.ToLower(hex), 120
}

func formatSizeUnit(bytes uint64, unit string) string {
	base := 1024.0
	names := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	if strings.EqualFold(unit, "si") {
		base = 1000.0
		names = []string{"B", "kB", "MB", "GB", "TB", "PB"}
	}
	if bytes < uint64(base) {
		return fmt.Sprintf("%d B", bytes)
	}
	v := float64(bytes)
	idx := 0
	for v >= base && idx < len(names)-1 {
		v /= base
		idx++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, names[idx])
	}
	return fmt.Sprintf("%.1f %s", v, names[idx])
}

func formatDateMode(ts int64, mode string) string {
	if ts <= 0 {
		return "—"
	}
	ms := ts
	if ms < 1000000000000 {
		ms *= 1000
	}
	t := time.UnixMilli(ms)
	switch mode {
	case "iso":
		return t.Format("2006-01-02 15:04")
	case "dmy":
		return t.Format("02/01/2006 15:04")
	case "dmy_short":
		return t.Format("02/01/06 15:04")
	case "mdy":
		return t.Format("01/02/2006 15:04")
	case "mdy_short":
		return t.Format("01/02/06 15:04")
	case "locale":
		return t.Format("2006-01-02 15:04")
	}
	now := time.Now()
	d := now.Sub(t)
	if d < 0 {
		return t.Format("2006-01-02")
	}
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	if d < 7*24*time.Hour {
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	}
	return t.Format("2006-01-02")
}

func (a *App) updateAppIcon() {
	pref := settingString(a.settings, "appearance", "appIcon", "auto")
	if pref == "" {
		pref = "auto"
	}
	pal := a.globalPalette()
	variant := pref
	if pref != "light" && pref != "dark" {
		if pal.Scheme == "light" {
			variant = "light"
		} else {
			variant = "dark"
		}
	}
	if img := a.w("app_icon_img"); img != nil {
		SetImageAsset(img, "app_icon_"+variant)
	}
	SetWindowIcon(variant == "dark")
}

func (a *App) updateRibbonTabs() {
	active := a.ribbonVisible && !a.toolbarMinimal
	for i := 0; i < 4; i++ {
		if obj := a.w(fmt.Sprintf("ribbon_tab_%d", i)); obj != nil {
			SetChecked(obj, active && i == a.ribbonTab)
		}
	}
}

func (a *App) updateDynamicChrome() {
	a.updateRibbonTabs()
	// View mode button icon matches Qt ExplorerPane::update_view_mode_icon.
	icon := "list"
	mode := "list"
	if t := a.activeTab(); t != nil {
		mode = t.ViewMode
	}
	switch mode {
	case "details":
		icon = "table"
	case "grid":
		icon = "grid"
	case "columns":
		icon = "columns"
	case "tree":
		icon = "tree"
	}
	if btn := a.w("view_mode_btn"); btn != nil {
		SetIconText(btn, iconGlyph(icon))
	}
	// Bookmark/star button uses the accent color when the current folder is
	// favorited and the normal text color otherwise.
	pal := a.globalPalette()
	starColor := pal.TextPrimary
	cur := a.currentDir()
	for _, b := range a.bookmarks {
		if b.Path == cur {
			starColor = pal.Accent
			break
		}
	}
	if btn := a.w("ab_fav"); btn != nil {
		SetIconColor(btn, starColor)
	}
}
