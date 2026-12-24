package main

/*
#cgo CFLAGS: -DLV_CONF_INCLUDE_SIMPLE
#include <stdlib.h>
#include <string.h>
#include "lvgl.h"
#include "ui_lvgl.h"
#include "runtime.h"
*/
import "C"
import (
	"fmt"
	"unsafe"
)

func cString(s string) *C.char {
	return C.CString(s)
}

func freeC(p *C.char) {
	if p != nil {
		C.free(unsafe.Pointer(p))
	}
}

func asObj(p *C.lv_obj_t) Obj {
	return unsafe.Pointer(p)
}

func asLvObj(o Obj) *C.lv_obj_t {
	return (*C.lv_obj_t)(o)
}

func RuntimeInit() bool {
	return C.sucuri_runtime_init() != 0
}

func RuntimeCheckSDL() bool {
	return C.sucuri_runtime_check_sdl() != 0
}

func RuntimeInitHeadless(w, h int) bool {
	return C.sucuri_runtime_init_headless(C.int(w), C.int(h)) != 0
}

func RuntimePump() uint32 {
	return uint32(C.sucuri_runtime_pump())
}

func RuntimeDelay(ms uint32) {
	C.sucuri_runtime_delay(C.uint32_t(ms))
}

func RuntimeShouldQuit() bool {
	return C.sucuri_runtime_should_quit() != 0
}

func RuntimeShutdown() {
	C.sucuri_runtime_shutdown()
}

func NewRootScreen() Obj {
	screen := C.lv_obj_create(nil)
	C.lv_obj_set_size(screen, C.lv_pct(100), C.lv_pct(100))
	return asObj(screen)
}

func ApplyDefaultFonts(root Obj) {
	font := C.ui_get_font_sans_sm()
	if root != nil {
		C.lv_obj_set_style_text_font(asLvObj(root), font, 0)
	}
	top := C.lv_layer_top()
	C.lv_obj_set_style_text_font(top, font, 0)
}

// ---------- screens ----------

type ExplorerView struct {
	h      C.ui_explorer_t
	screen *C.lv_obj_t
}

func NewExplorerView() *ExplorerView {
	screen := C.lv_obj_create(nil)
	v := &ExplorerView{screen: screen}
	C.ui_create_screen_explorer_ex(screen, &v.h)
	v.ApplyRootFont()
	return v
}

func (v *ExplorerView) ApplyRootFont() {
	if v == nil || v.screen == nil {
		return
	}
	C.lv_obj_set_style_text_font(v.screen, C.ui_get_font_sans_sm(), 0)
}

func (v *ExplorerView) Show() {
	if v != nil && v.screen != nil {
		C.lv_screen_load(v.screen)
	}
}

func (v *ExplorerView) Root() Obj {
	return v.Obj("root")
}

func (v *ExplorerView) Obj(id string) Obj {
	if v == nil {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_explorer_lookup(&v.h, cs))
}

func (v *ExplorerView) SetText(id, text string) {
	SetLabelText(v.Obj(id), text)
}

type SettingsView struct {
	h      C.ui_settings_t
	screen *C.lv_obj_t
}

func NewSettingsView() *SettingsView {
	screen := C.lv_obj_create(nil)
	v := &SettingsView{screen: screen}
	C.ui_create_screen_settings_ex(screen, &v.h)
	C.lv_obj_set_style_text_font(screen, C.ui_get_font_sans_sm(), 0)
	return v
}

func (v *SettingsView) Show() {
	if v != nil && v.screen != nil {
		C.lv_screen_load(v.screen)
	}
}

func (v *SettingsView) Obj(id string) Obj {
	if v == nil {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_settings_lookup(&v.h, cs))
}

func (v *SettingsView) SetText(id, text string) {
	SetLabelText(v.Obj(id), text)
}

// ---------- overlays ----------

type Overlay struct {
	id     string
	handle unsafe.Pointer
}

func OpenOverlay(id string) *Overlay {
	o := &Overlay{id: id}
	switch id {
	case "batch_rename":
		h := new(C.ui_overlay_batch_rename_t)
		C.ui_open_overlay_batch_rename_ex(h)
		o.handle = unsafe.Pointer(h)
	case "column_chooser":
		h := new(C.ui_overlay_column_chooser_t)
		C.ui_open_overlay_column_chooser_ex(h)
		o.handle = unsafe.Pointer(h)
	case "command_palette":
		h := new(C.ui_overlay_command_palette_t)
		C.ui_open_overlay_command_palette_ex(h)
		o.handle = unsafe.Pointer(h)
	case "confirm_delete":
		h := new(C.ui_overlay_confirm_delete_t)
		C.ui_open_overlay_confirm_delete_ex(h)
		o.handle = unsafe.Pointer(h)
	case "connect_server":
		h := new(C.ui_overlay_connect_server_t)
		C.ui_open_overlay_connect_server_ex(h)
		o.handle = unsafe.Pointer(h)
	case "context_menu":
		h := new(C.ui_overlay_context_menu_t)
		C.ui_open_overlay_context_menu_ex(h)
		o.handle = unsafe.Pointer(h)
	case "create_archive":
		h := new(C.ui_overlay_create_archive_t)
		C.ui_open_overlay_create_archive_ex(h)
		o.handle = unsafe.Pointer(h)
	case "emoji_picker":
		h := new(C.ui_overlay_emoji_picker_t)
		C.ui_open_overlay_emoji_picker_ex(h)
		o.handle = unsafe.Pointer(h)
	case "extract_archive":
		h := new(C.ui_overlay_extract_archive_t)
		C.ui_open_overlay_extract_archive_ex(h)
		o.handle = unsafe.Pointer(h)
	case "message_box":
		h := new(C.ui_overlay_message_box_t)
		C.ui_open_overlay_message_box_ex(h)
		o.handle = unsafe.Pointer(h)
	case "move_copy":
		h := new(C.ui_overlay_move_copy_t)
		C.ui_open_overlay_move_copy_ex(h)
		o.handle = unsafe.Pointer(h)
	case "pane_appearance":
		h := new(C.ui_overlay_pane_appearance_t)
		C.ui_open_overlay_pane_appearance_ex(h)
		o.handle = unsafe.Pointer(h)
	case "open_with":
		h := new(C.ui_overlay_open_with_t)
		C.ui_open_overlay_open_with_ex(h)
		o.handle = unsafe.Pointer(h)
	case "properties":
		h := new(C.ui_overlay_properties_t)
		C.ui_open_overlay_properties_ex(h)
		o.handle = unsafe.Pointer(h)
	case "run_program":
		h := new(C.ui_overlay_run_program_t)
		C.ui_open_overlay_run_program_ex(h)
		o.handle = unsafe.Pointer(h)
	case "select_matching":
		h := new(C.ui_overlay_select_matching_t)
		C.ui_open_overlay_select_matching_ex(h)
		o.handle = unsafe.Pointer(h)
	case "text_prompt":
		h := new(C.ui_overlay_text_prompt_t)
		C.ui_open_overlay_text_prompt_ex(h)
		o.handle = unsafe.Pointer(h)
	case "text_result":
		h := new(C.ui_overlay_text_result_t)
		C.ui_open_overlay_text_result_ex(h)
		o.handle = unsafe.Pointer(h)
	case "tooltip":
		h := new(C.ui_overlay_tooltip_t)
		C.ui_open_overlay_tooltip_ex(h)
		o.handle = unsafe.Pointer(h)
	case "drag_ghost":
		h := new(C.ui_overlay_drag_ghost_t)
		C.ui_open_overlay_drag_ghost_ex(h)
		o.handle = unsafe.Pointer(h)
	case "marquee_box":
		h := new(C.ui_overlay_marquee_box_t)
		C.ui_open_overlay_marquee_box_ex(h)
		o.handle = unsafe.Pointer(h)
	}
	return o
}

func (o *Overlay) Obj(id string) Obj {
	if o == nil || o.handle == nil {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	switch o.id {
	case "batch_rename":
		return unsafe.Pointer(C.ui_overlay_batch_rename_lookup(
			(*C.ui_overlay_batch_rename_t)(o.handle), cs))
	case "column_chooser":
		return unsafe.Pointer(C.ui_overlay_column_chooser_lookup(
			(*C.ui_overlay_column_chooser_t)(o.handle), cs))
	case "command_palette":
		return unsafe.Pointer(C.ui_overlay_command_palette_lookup(
			(*C.ui_overlay_command_palette_t)(o.handle), cs))
	case "confirm_delete":
		return unsafe.Pointer(C.ui_overlay_confirm_delete_lookup(
			(*C.ui_overlay_confirm_delete_t)(o.handle), cs))
	case "connect_server":
		return unsafe.Pointer(C.ui_overlay_connect_server_lookup(
			(*C.ui_overlay_connect_server_t)(o.handle), cs))
	case "context_menu":
		return unsafe.Pointer(C.ui_overlay_context_menu_lookup(
			(*C.ui_overlay_context_menu_t)(o.handle), cs))
	case "create_archive":
		return unsafe.Pointer(C.ui_overlay_create_archive_lookup(
			(*C.ui_overlay_create_archive_t)(o.handle), cs))
	case "emoji_picker":
		return unsafe.Pointer(C.ui_overlay_emoji_picker_lookup(
			(*C.ui_overlay_emoji_picker_t)(o.handle), cs))
	case "extract_archive":
		return unsafe.Pointer(C.ui_overlay_extract_archive_lookup(
			(*C.ui_overlay_extract_archive_t)(o.handle), cs))
	case "message_box":
		return unsafe.Pointer(C.ui_overlay_message_box_lookup(
			(*C.ui_overlay_message_box_t)(o.handle), cs))
	case "move_copy":
		return unsafe.Pointer(C.ui_overlay_move_copy_lookup(
			(*C.ui_overlay_move_copy_t)(o.handle), cs))
	case "pane_appearance":
		return unsafe.Pointer(C.ui_overlay_pane_appearance_lookup(
			(*C.ui_overlay_pane_appearance_t)(o.handle), cs))
	case "open_with":
		return unsafe.Pointer(C.ui_overlay_open_with_lookup(
			(*C.ui_overlay_open_with_t)(o.handle), cs))
	case "properties":
		return unsafe.Pointer(C.ui_overlay_properties_lookup(
			(*C.ui_overlay_properties_t)(o.handle), cs))
	case "run_program":
		return unsafe.Pointer(C.ui_overlay_run_program_lookup(
			(*C.ui_overlay_run_program_t)(o.handle), cs))
	case "select_matching":
		return unsafe.Pointer(C.ui_overlay_select_matching_lookup(
			(*C.ui_overlay_select_matching_t)(o.handle), cs))
	case "text_prompt":
		return unsafe.Pointer(C.ui_overlay_text_prompt_lookup(
			(*C.ui_overlay_text_prompt_t)(o.handle), cs))
	case "text_result":
		return unsafe.Pointer(C.ui_overlay_text_result_lookup(
			(*C.ui_overlay_text_result_t)(o.handle), cs))
	case "tooltip":
		return unsafe.Pointer(C.ui_overlay_tooltip_lookup(
			(*C.ui_overlay_tooltip_t)(o.handle), cs))
	case "drag_ghost":
		return unsafe.Pointer(C.ui_overlay_drag_ghost_lookup(
			(*C.ui_overlay_drag_ghost_t)(o.handle), cs))
	case "marquee_box":
		return unsafe.Pointer(C.ui_overlay_marquee_box_lookup(
			(*C.ui_overlay_marquee_box_t)(o.handle), cs))
	}
	return nil
}

func (o *Overlay) Close() {
	if o == nil || o.handle == nil {
		return
	}
	switch o.id {
	case "batch_rename":
		C.ui_close_overlay_batch_rename()
	case "column_chooser":
		C.ui_close_overlay_column_chooser()
	case "command_palette":
		C.ui_close_overlay_command_palette()
	case "confirm_delete":
		C.ui_close_overlay_confirm_delete()
	case "connect_server":
		C.ui_close_overlay_connect_server()
	case "context_menu":
		C.ui_close_overlay_context_menu()
	case "create_archive":
		C.ui_close_overlay_create_archive()
	case "emoji_picker":
		C.ui_close_overlay_emoji_picker()
	case "extract_archive":
		C.ui_close_overlay_extract_archive()
	case "message_box":
		C.ui_close_overlay_message_box()
	case "move_copy":
		C.ui_close_overlay_move_copy()
	case "pane_appearance":
		C.ui_close_overlay_pane_appearance()
	case "open_with":
		C.ui_close_overlay_open_with()
	case "properties":
		C.ui_close_overlay_properties()
	case "run_program":
		C.ui_close_overlay_run_program()
	case "select_matching":
		C.ui_close_overlay_select_matching()
	case "text_prompt":
		C.ui_close_overlay_text_prompt()
	case "text_result":
		C.ui_close_overlay_text_result()
	case "tooltip":
		C.ui_close_overlay_tooltip()
	case "drag_ghost":
		C.ui_close_overlay_drag_ghost()
	case "marquee_box":
		C.ui_close_overlay_marquee_box()
	}
	o.handle = nil
}

// ---------- template renderers ----------

type FileRowItem struct {
	Name        string
	Icon        string
	IconColor   string
	TypeAsset   string
	Typical     bool
	IconTint    string
	IconTintOpa int
	Details     bool
	Kind        string
	Size        string
	Modified    string
	Selected    bool
	Starred     bool
	Emoji       string
	Badges      []string
	Thumb       ImageDsc
}

type FileRows struct {
	hs []C.ui_template_file_row_t
}

func RenderFileRows(parent Obj, items []FileRowItem) *FileRows {
	out := &FileRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_file_row_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_file_row_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_file_row_params_t{}))))
	hptr := (*C.ui_template_file_row_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_file_row_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*8)
	for i, it := range items {
		ps[i].name = cString(it.Name)
		ps[i].icon = cString(it.Icon)
		ps[i].kind = cString(it.Kind)
		ps[i].size = cString(it.Size)
		ps[i].modified = cString(it.Modified)
		ps[i].details_hidden = C.bool(!it.Details)
		ps[i].selected = C.bool(it.Selected)
		ps[i].star_hidden = C.bool(!it.Starred)
		ps[i].emoji = cString(it.Emoji)
		ps[i].emoji_hidden = C.bool(it.Emoji == "")
		b := [3]string{}
		for j := 0; j < len(it.Badges) && j < 3; j++ {
			b[j] = it.Badges[j]
		}
		ps[i].badge1 = cString(b[0])
		ps[i].badge1_hidden = C.bool(b[0] == "")
		ps[i].badge2 = cString(b[1])
		ps[i].badge2_hidden = C.bool(b[1] == "")
		ps[i].badge3 = cString(b[2])
		ps[i].badge3_hidden = C.bool(b[2] == "")
		ps[i].thumb_hidden = C.bool(it.Thumb == nil)
		allocs = append(allocs, ps[i].name, ps[i].icon, ps[i].kind, ps[i].size,
			ps[i].modified, ps[i].emoji, ps[i].badge1, ps[i].badge2, ps[i].badge3)
	}
	C.ui_template_file_row_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_file_row_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for i, it := range items {
		if it.Thumb != nil {
			C.lv_image_set_src(out.hs[i].file_row_thumb, it.Thumb)
			C.lv_obj_set_hidden(out.hs[i].file_row_type_img, true)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else if it.Typical && it.TypeAsset != "" {
			SetImageAsset(unsafe.Pointer(out.hs[i].file_row_type_img), it.TypeAsset)
			SetImageTint(unsafe.Pointer(out.hs[i].file_row_type_img), it.IconTint, it.IconTintOpa)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else {
			C.lv_obj_set_hidden(out.hs[i].file_row_type_img, true)
			if it.IconColor != "" {
				SetTextColor(unsafe.Pointer(out.hs[i].root_icon), it.IconColor)
			}
		}
	}
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *FileRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *FileRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

func (r *FileRows) Field(i int, id string) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_template_file_row_lookup(&r.hs[i], cs))
}

func (r *FileRows) NameText(i int) string {
	return GetLabelText(r.Field(i, "file_row_name"))
}

type TabItem struct {
	Title  string
	Active bool
}

type TabRows struct {
	hs []C.ui_template_tab_item_t
}

func RenderTabs(parent Obj, items []TabItem) *TabRows {
	out := &TabRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_tab_item_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_tab_item_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_tab_item_params_t{}))))
	hptr := (*C.ui_template_tab_item_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_tab_item_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n)
	for i, it := range items {
		ps[i].title = cString(it.Title)
		ps[i].active = C.bool(it.Active)
		allocs = append(allocs, ps[i].title)
	}
	C.ui_template_tab_item_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_tab_item_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *TabRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *TabRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

func (r *TabRows) Close(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].tab_close)
}

func (r *TabRows) TitleText(i int) string {
	if r == nil || i < 0 || i >= len(r.hs) {
		return ""
	}
	return GetLabelText(unsafe.Pointer(r.hs[i].tab_title))
}

type BreadcrumbItem struct {
	Label   string
	Icon    string
	Current bool
}

type BreadcrumbRows struct {
	hs []C.ui_template_breadcrumb_seg_t
}

func RenderBreadcrumbs(parent Obj, items []BreadcrumbItem) *BreadcrumbRows {
	out := &BreadcrumbRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_breadcrumb_seg_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_breadcrumb_seg_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_breadcrumb_seg_params_t{}))))
	hptr := (*C.ui_template_breadcrumb_seg_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_breadcrumb_seg_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].icon = cString(it.Icon)
		ps[i].current = C.bool(it.Current)
		ps[i].home_hidden = C.bool(it.Icon == "")
		ps[i].sep_hidden = C.bool(i == 0)
		allocs = append(allocs, ps[i].label, ps[i].icon)
	}
	C.ui_template_breadcrumb_seg_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_breadcrumb_seg_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *BreadcrumbRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *BreadcrumbRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

type SidebarItem struct {
	Label  string
	Icon   string
	Active bool
}

type SidebarRows struct {
	hs []C.ui_template_sidebar_item_t
}

func RenderSidebarItems(parent Obj, items []SidebarItem) *SidebarRows {
	out := &SidebarRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_sidebar_item_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_sidebar_item_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_sidebar_item_params_t{}))))
	hptr := (*C.ui_template_sidebar_item_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_sidebar_item_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*2)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].icon = cString(it.Icon)
		ps[i].active = C.bool(it.Active)
		allocs = append(allocs, ps[i].label, ps[i].icon)
	}
	C.ui_template_sidebar_item_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_sidebar_item_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *SidebarRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *SidebarRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

type TreeRows struct {
	hs []C.ui_template_sidebar_tree_item_t
}

func RenderTreeItems(parent Obj, items []SidebarItem) *TreeRows {
	out := &TreeRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_sidebar_tree_item_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_sidebar_tree_item_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_sidebar_tree_item_params_t{}))))
	hptr := (*C.ui_template_sidebar_tree_item_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_sidebar_tree_item_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*2)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].icon = cString(it.Icon)
		ps[i].active = C.bool(it.Active)
		allocs = append(allocs, ps[i].label, ps[i].icon)
	}
	C.ui_template_sidebar_tree_item_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_sidebar_tree_item_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *TreeRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *TreeRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

type ActionRowItem struct {
	Label  string
	Detail string
	Icon   string
}

type ActionRows struct {
	hs []C.ui_template_action_row_t
}

func RenderActionRows(parent Obj, items []ActionRowItem) *ActionRows {
	out := &ActionRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_action_row_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_action_row_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_action_row_params_t{}))))
	hptr := (*C.ui_template_action_row_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_action_row_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*3)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].detail = cString(it.Detail)
		ps[i].icon = cString(it.Icon)
		allocs = append(allocs, ps[i].label, ps[i].detail, ps[i].icon)
	}
	C.ui_template_action_row_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_action_row_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *ActionRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *ActionRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

type EmojiRows struct {
	hs []C.ui_template_emoji_cell_t
}

func RenderEmojiCells(parent Obj, items []string) *EmojiRows {
	out := &EmojiRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_emoji_cell_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_emoji_cell_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_emoji_cell_params_t{}))))
	hptr := (*C.ui_template_emoji_cell_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_emoji_cell_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n)
	for i, it := range items {
		ps[i].emoji = cString(it)
		allocs = append(allocs, ps[i].emoji)
	}
	C.ui_template_emoji_cell_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_emoji_cell_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *EmojiRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}

func (r *EmojiRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

// ---------- additional explorer templates ----------

type GridItem struct {
	Name        string
	Icon        string
	IconColor   string
	TypeAsset   string
	Typical     bool
	IconTint    string
	IconTintOpa int
	Detail      string
	Selected    bool
	Starred     bool
	Emoji       string
	Thumb       ImageDsc
}

type GridRows struct {
	hs []C.ui_template_grid_item_t
}

func RenderGridItems(parent Obj, items []GridItem) *GridRows {
	out := &GridRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_grid_item_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_grid_item_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_grid_item_params_t{}))))
	hptr := (*C.ui_template_grid_item_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_grid_item_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*4)
	for i, it := range items {
		ps[i].name = cString(it.Name)
		ps[i].icon = cString(it.Icon)
		ps[i].detail = cString(it.Detail)
		ps[i].selected = C.bool(it.Selected)
		ps[i].star_hidden = C.bool(!it.Starred)
		ps[i].emoji = cString(it.Emoji)
		ps[i].emoji_hidden = C.bool(it.Emoji == "")
		ps[i].thumb_hidden = C.bool(it.Thumb == nil)
		allocs = append(allocs, ps[i].name, ps[i].icon, ps[i].detail, ps[i].emoji)
	}
	C.ui_template_grid_item_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_grid_item_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for i, it := range items {
		if it.Thumb != nil {
			C.lv_image_set_src(out.hs[i].grid_item_thumb, it.Thumb)
			C.lv_obj_set_hidden(out.hs[i].grid_item_type_img, true)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else if it.Typical && it.TypeAsset != "" {
			SetImageAsset(unsafe.Pointer(out.hs[i].grid_item_type_img), it.TypeAsset)
			SetImageTint(unsafe.Pointer(out.hs[i].grid_item_type_img), it.IconTint, it.IconTintOpa)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else {
			C.lv_obj_set_hidden(out.hs[i].grid_item_type_img, true)
			if it.IconColor != "" {
				SetTextColor(unsafe.Pointer(out.hs[i].root_icon), it.IconColor)
			}
		}
	}
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *GridRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}
func (r *GridRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}
func (r *GridRows) Field(i int, id string) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_template_grid_item_lookup(&r.hs[i], cs))
}

type TreeRowItem struct {
	Label       string
	Icon        string
	IconColor   string
	TypeAsset   string
	Typical     bool
	IconTint    string
	IconTintOpa int
	Arrow       string
	Detail      string
	Selected    bool
}

type FileTreeRows struct {
	hs []C.ui_template_tree_row_t
}

func RenderFileTreeRows(parent Obj, items []TreeRowItem) *FileTreeRows {
	out := &FileTreeRows{}
	n := len(items)
	if n == 0 {
		C.ui_template_tree_row_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_tree_row_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_tree_row_params_t{}))))
	hptr := (*C.ui_template_tree_row_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_tree_row_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*4)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].icon = cString(it.Icon)
		ps[i].arrow = cString(it.Arrow)
		ps[i].detail = cString(it.Detail)
		ps[i].selected = C.bool(it.Selected)
		allocs = append(allocs, ps[i].label, ps[i].icon, ps[i].arrow, ps[i].detail)
	}
	C.ui_template_tree_row_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_tree_row_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for i, it := range items {
		if it.Typical && it.TypeAsset != "" {
			SetImageAsset(unsafe.Pointer(out.hs[i].tree_row_type_img), it.TypeAsset)
			SetImageTint(unsafe.Pointer(out.hs[i].tree_row_type_img), it.IconTint, it.IconTintOpa)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else {
			C.lv_obj_set_hidden(out.hs[i].tree_row_type_img, true)
			if it.IconColor != "" {
				SetTextColor(unsafe.Pointer(out.hs[i].root_icon), it.IconColor)
			}
		}
	}
	for _, p := range allocs {
		freeC(p)
	}
	return out
}

func (r *FileTreeRows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}
func (r *FileTreeRows) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}

func (r *FileTreeRows) Field(i int, id string) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_template_tree_row_lookup(&r.hs[i], cs))
}

func (r *FileTreeRows) NameText(i int) string {
	if r == nil || i < 0 || i >= len(r.hs) {
		return ""
	}
	cs := cString("tree_row_name")
	defer freeC(cs)
	return GetLabelText(unsafe.Pointer(C.ui_template_tree_row_lookup(&r.hs[i], cs)))
}
func (r *FileTreeRows) Toggle(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].tree_row_toggle)
}

type ColumnPanelItem struct {
	Title string
}
type ColumnPanels struct {
	hs []C.ui_template_column_panel_t
}

func RenderColumnPanels(parent Obj, items []ColumnPanelItem) *ColumnPanels {
	out := &ColumnPanels{}
	n := len(items)
	if n == 0 {
		C.ui_template_column_panel_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_column_panel_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_column_panel_params_t{}))))
	hptr := (*C.ui_template_column_panel_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_column_panel_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n)
	for i, it := range items {
		ps[i].title = cString(it.Title)
		allocs = append(allocs, ps[i].title)
	}
	C.ui_template_column_panel_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_column_panel_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for _, p := range allocs {
		freeC(p)
	}
	return out
}
func (r *ColumnPanels) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}
func (r *ColumnPanels) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}
func (r *ColumnPanels) List(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].column_panel_list)
}

type ColumnEntryItem struct {
	Label       string
	Icon        string
	IconColor   string
	TypeAsset   string
	Typical     bool
	IconTint    string
	IconTintOpa int
	Detail      string
	Selected    bool
}
type ColumnEntries struct {
	hs []C.ui_template_column_entry_t
}

func RenderColumnEntries(parent Obj, items []ColumnEntryItem) *ColumnEntries {
	out := &ColumnEntries{}
	n := len(items)
	if n == 0 {
		C.ui_template_column_entry_clear(asLvObj(parent))
		return out
	}
	pptr := (*C.ui_template_column_entry_params_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_column_entry_params_t{}))))
	hptr := (*C.ui_template_column_entry_t)(C.calloc(C.size_t(n),
		C.size_t(unsafe.Sizeof(C.ui_template_column_entry_t{}))))
	defer C.free(unsafe.Pointer(pptr))
	defer C.free(unsafe.Pointer(hptr))
	ps := unsafe.Slice(pptr, n)
	allocs := make([]*C.char, 0, n*3)
	for i, it := range items {
		ps[i].label = cString(it.Label)
		ps[i].icon = cString(it.Icon)
		ps[i].detail = cString(it.Detail)
		ps[i].selected = C.bool(it.Selected)
		allocs = append(allocs, ps[i].label, ps[i].icon, ps[i].detail)
	}
	C.ui_template_column_entry_render(asLvObj(parent), pptr, C.uint32_t(n), hptr)
	out.hs = make([]C.ui_template_column_entry_t, n)
	copy(out.hs, unsafe.Slice(hptr, n))
	for i, it := range items {
		if it.Typical && it.TypeAsset != "" {
			SetImageAsset(unsafe.Pointer(out.hs[i].column_entry_type_img), it.TypeAsset)
			SetImageTint(unsafe.Pointer(out.hs[i].column_entry_type_img), it.IconTint, it.IconTintOpa)
			C.lv_obj_set_hidden(out.hs[i].root_icon, true)
		} else {
			C.lv_obj_set_hidden(out.hs[i].column_entry_type_img, true)
			if it.IconColor != "" {
				SetTextColor(unsafe.Pointer(out.hs[i].root_icon), it.IconColor)
			}
		}
	}
	for _, p := range allocs {
		freeC(p)
	}
	return out
}
func (r *ColumnEntries) Len() int {
	if r == nil {
		return 0
	}
	return len(r.hs)
}
func (r *ColumnEntries) Root(i int) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	return unsafe.Pointer(r.hs[i].root)
}
func (r *ColumnEntries) Field(i int, id string) Obj {
	if r == nil || i < 0 || i >= len(r.hs) {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_template_column_entry_lookup(&r.hs[i], cs))
}

// ---------- pane/split templates ----------

type PaneLeafHandle struct {
	h C.ui_template_pane_leaf_t
}

func CreatePaneLeaf(parent Obj) *PaneLeafHandle {
	out := &PaneLeafHandle{}
	params := C.ui_template_pane_leaf_params_t{}
	C.ui_template_pane_leaf_create(asLvObj(parent), &params, &out.h)
	return out
}

func (p *PaneLeafHandle) Root() Obj {
	if p == nil {
		return nil
	}
	return unsafe.Pointer(p.h.root)
}

func (p *PaneLeafHandle) Obj(id string) Obj {
	if p == nil || p.h.root == nil {
		return nil
	}
	cs := cString(id)
	defer freeC(cs)
	return unsafe.Pointer(C.ui_template_pane_leaf_lookup(&p.h, cs))
}

func CreateSplitHost(parent Obj, orientation string) Obj {
	if orientation == "vertical" {
		var h C.ui_template_split_col_t
		var params C.ui_template_split_col_params_t
		C.ui_template_split_col_create(asLvObj(parent), &params, &h)
		return unsafe.Pointer(h.root)
	}
	var h C.ui_template_split_row_t
	var params C.ui_template_split_row_params_t
	C.ui_template_split_row_create(asLvObj(parent), &params, &h)
	return unsafe.Pointer(h.root)
}

func CreateSplitHandle(parent Obj, orientation string) Obj {
	if orientation == "vertical" {
		var h C.ui_template_split_handle_v_t
		var params C.ui_template_split_handle_v_params_t
		C.ui_template_split_handle_v_create(asLvObj(parent), &params, &h)
		return unsafe.Pointer(h.root)
	}
	var h C.ui_template_split_handle_h_t
	var params C.ui_template_split_handle_h_params_t
	C.ui_template_split_handle_h_create(asLvObj(parent), &params, &h)
	return unsafe.Pointer(h.root)
}

func SetFlexGrow(o Obj, grow int) {
	if o == nil {
		return
	}
	if grow < 0 {
		grow = 0
	}
	if grow > 255 {
		grow = 255
	}
	C.lv_obj_set_flex_grow(asLvObj(o), C.uint8_t(grow))
}

func UpdateLayout(o Obj) {
	if o != nil {
		C.lv_obj_update_layout(asLvObj(o))
	}
}

func SetBgColor(o Obj, hex string) {
	if o == nil {
		return
	}
	rgb, ok := parseHexColor(hex)
	if !ok {
		return
	}
	C.sucuri_obj_set_bg_color(o, C.uint(rgb))
}

func SetBorderColor(o Obj, hex string) {
	if o == nil {
		return
	}
	rgb, ok := parseHexColor(hex)
	if !ok {
		return
	}
	C.sucuri_obj_set_border_color(o, C.uint(rgb))
}

func SetChildLabelText(o Obj, text string) {
	if o == nil {
		return
	}
	cs := cString(text)
	defer freeC(cs)
	C.sucuri_obj_set_child_label_text(o, cs)
}

func GetSpinboxValue(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.sucuri_spinbox_get_value(o))
}

func SetSpinboxValue(o Obj, v int) {
	if o != nil {
		C.sucuri_spinbox_set_value(o, C.int(v))
	}
}

func SetWindowIcon(dark bool) {
	C.sucuri_window_set_icon(C.int(boolInt(dark)))
}

func SetFullscreen(on bool) {
	C.sucuri_window_set_fullscreen(C.int(boolInt(on)))
}

func IsFullscreen() bool {
	return C.sucuri_window_is_fullscreen() != 0
}

func SetWindowOpacity(opacity float64) {
	C.sucuri_window_set_opacity(C.float(opacity))
}

func ApplyWindowState(x, y, w, h int, maximized, fullscreen bool) {
	C.sucuri_window_apply_state(C.int(x), C.int(y), C.int(w), C.int(h), C.int(boolInt(maximized)), C.int(boolInt(fullscreen)))
}

func WindowState() (x, y, w, h int, maximized, fullscreen bool) {
	return int(C.sucuri_window_get_x()), int(C.sucuri_window_get_y()),
		int(C.sucuri_window_get_width()), int(C.sucuri_window_get_height()),
		C.sucuri_window_is_maximized() != 0, IsFullscreen()
}

func MoveObjToIndex(o Obj, index int) {
	if o != nil {
		C.lv_obj_move_to_index(asLvObj(o), C.int32_t(index))
	}
}

// ---------- widget/subject operations ----------

func SetLabelText(o Obj, text string) {
	if o == nil {
		return
	}
	cs := cString(text)
	defer freeC(cs)
	C.lv_label_set_text(asLvObj(o), cs)
}

func GetLabelText(o Obj) string {
	if o == nil {
		return ""
	}
	return C.GoString(C.lv_label_get_text(asLvObj(o)))
}

func ChildLabelText(o Obj) string {
	if o == nil {
		return ""
	}
	return C.GoString(C.sucuri_obj_child_label_text(o))
}

func SetTextareaText(o Obj, text string) {
	if o == nil {
		return
	}
	cs := cString(text)
	defer freeC(cs)
	C.lv_textarea_set_text(asLvObj(o), cs)
}

func GetTextareaText(o Obj) string {
	if o == nil {
		return ""
	}
	return C.GoString(C.lv_textarea_get_text(asLvObj(o)))
}

func SetHidden(o Obj, hidden bool) {
	if o == nil {
		return
	}
	C.lv_obj_set_hidden(asLvObj(o), C.bool(hidden))
}

func IsHidden(o Obj) bool {
	if o == nil {
		return true
	}
	return bool(C.lv_obj_is_hidden(asLvObj(o)))
}

func SetChecked(o Obj, checked bool) {
	if o == nil {
		return
	}
	C.sucuri_obj_set_checked(o, C.int(boolInt(checked)))
}

func IsChecked(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_is_checked(o) != 0
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func ClearChildren(o Obj) {
	if o == nil {
		return
	}
	C.lv_obj_clean(asLvObj(o))
}

func SetDropdownOptions(o Obj, options []string) {
	if o == nil {
		return
	}
	joined := ""
	for i, opt := range options {
		if i > 0 {
			joined += "\n"
		}
		joined += opt
	}
	cs := cString(joined)
	defer freeC(cs)
	C.lv_dropdown_set_options(asLvObj(o), cs)
}

func SetDropdownSelected(o Obj, idx int) {
	if o == nil {
		return
	}
	C.lv_dropdown_set_selected(asLvObj(o), C.uint32_t(idx))
}

func GetDropdownSelected(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.lv_dropdown_get_selected(asLvObj(o)))
}

func IsDropdownOpen(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_dropdown_is_open(o) != 0
}

func DropdownList(o Obj) Obj {
	if o == nil {
		return nil
	}
	return unsafe.Pointer(C.sucuri_dropdown_get_list(o))
}

func SetBarValue(o Obj, value int) {
	if o == nil {
		return
	}
	C.sucuri_bar_set_value(o, C.int(value))
}

func GetObjPos(o Obj) (int, int) {
	if o == nil {
		return 0, 0
	}
	return int(C.lv_obj_get_x(asLvObj(o))), int(C.lv_obj_get_y(asLvObj(o)))
}

func MoveObj(o Obj, x, y int) {
	if o == nil {
		return
	}
	C.lv_obj_set_pos(asLvObj(o), C.int32_t(x), C.int32_t(y))
}

func HitTest(root Obj, x, y int) Obj {
	if root == nil {
		return nil
	}
	pt := C.lv_point_t{}
	pt.x = C.int32_t(x)
	pt.y = C.int32_t(y)
	return unsafe.Pointer(C.lv_indev_search_obj(asLvObj(root), &pt))
}

func ObjCoords(o Obj) (int, int, int, int) {
	if o == nil {
		return 0, 0, 0, 0
	}
	var area C.lv_area_t
	C.lv_obj_get_coords(asLvObj(o), &area)
	return int(area.x1), int(area.y1), int(area.x2 - area.x1 + 1), int(area.y2 - area.y1 + 1)
}

func ParentObj(o Obj) Obj {
	if o == nil {
		return nil
	}
	return unsafe.Pointer(C.lv_obj_get_parent(asLvObj(o)))
}

func SetSubjectInt(name string, value int) {
	cs := cString(name)
	defer freeC(cs)
	subj := C.ui_get_subject_by_name(cs)
	if subj != nil {
		C.lv_subject_set_int(subj, C.int(value))
	}
}

func SetSubjectString(name, value string) {
	cs := cString(name)
	defer freeC(cs)
	vals := cString(value)
	defer freeC(vals)
	subj := C.ui_get_subject_by_name(cs)
	if subj != nil {
		C.lv_subject_set_string(subj, vals)
	}
}

func SetSubjectBool(name string, value bool) {
	SetSubjectInt(name, boolInt(value))
}

func GetSubjectInt(name string) int {
	cs := cString(name)
	defer freeC(cs)
	subj := C.ui_get_subject_by_name(cs)
	if subj == nil {
		return 0
	}
	return int(C.lv_subject_get_int(subj))
}

func GetSubjectBool(name string) bool {
	return GetSubjectInt(name) != 0
}

func NewImagePng(png []byte) ImageDsc {
	if len(png) == 0 {
		return nil
	}
	buf := C.CBytes(png)
	defer C.free(buf)
	return C.sucuri_image_dsc_from_png((*C.uint8_t)(buf), C.size_t(len(png)))
}

func SetImagePng(o Obj, png []byte) ImageDsc {
	dsc := NewImagePng(png)
	if o != nil && dsc != nil {
		C.sucuri_image_set_dsc_shared(o, dsc)
	}
	return dsc
}

func SetImageDsc(o Obj, dsc ImageDsc) {
	if o == nil || dsc == nil {
		return
	}
	C.sucuri_image_set_dsc_shared(o, dsc)
}

func SetImageAsset(o Obj, name string) {
	if o == nil || name == "" {
		return
	}
	cs := cString(name)
	defer freeC(cs)
	C.sucuri_image_set_asset(o, cs)
}

func SetClipboardText(text string) bool {
	cs := cString(text)
	defer freeC(cs)
	return C.sucuri_clipboard_set_text(cs) != 0
}

func GetClipboardText() string {
	p := C.sucuri_clipboard_get_text()
	if p == nil {
		return ""
	}
	defer C.sucuri_clipboard_free_text(p)
	return C.GoString(p)
}

func SetImageTint(o Obj, hex string, opa int) {
	if o == nil {
		return
	}
	if hex == "" || opa <= 0 {
		C.sucuri_obj_set_image_tint(o, 0, 0)
		return
	}
	rgb, ok := parseHexColor(hex)
	if !ok {
		C.sucuri_obj_set_image_tint(o, 0, 0)
		return
	}
	C.sucuri_obj_set_image_tint(o, C.uint(rgb), C.int(opa))
}

func SetObjOpa(o Obj, opa int) {
	if o == nil {
		return
	}
	C.sucuri_obj_set_opa(o, C.int(opa))
}

func SetIconText(o Obj, text string) {
	if o == nil {
		return
	}
	cs := cString(text)
	defer freeC(cs)
	C.sucuri_obj_set_icon_text(o, cs)
}

func SetIconColor(o Obj, hex string) {
	if o == nil || hex == "" {
		return
	}
	rgb, ok := parseHexColor(hex)
	if !ok {
		return
	}
	C.sucuri_obj_set_icon_color(o, C.uint(rgb))
}

func SetTextColor(o Obj, hex string) {
	if o == nil || hex == "" {
		return
	}
	rgb, ok := parseHexColor(hex)
	if !ok {
		return
	}
	C.sucuri_obj_set_text_color(o, C.uint(rgb))
}

func SetBorderWidth(o Obj, width int) {
	if o == nil {
		return
	}
	C.sucuri_obj_set_border_width(o, C.int(width))
}

func SetPadLeft(o Obj, v int) {
	if o != nil {
		C.sucuri_obj_set_pad_left(o, C.int(v))
	}
}

func SetPadTop(o Obj, v int) {
	if o != nil {
		C.sucuri_obj_set_pad_top(o, C.int(v))
	}
}

func SetObjWidth(o Obj, w int) {
	if o != nil {
		C.sucuri_obj_set_width(o, C.int(w))
	}
}

func SetObjHeight(o Obj, h int) {
	if o != nil {
		C.sucuri_obj_set_height(o, C.int(h))
	}
}

func SetObjSize(o Obj, w, h int) {
	if o != nil {
		C.sucuri_obj_set_size(o, C.int(w), C.int(h))
	}
}

func ObjScrollTo(o Obj, x, y int) {
	if o != nil {
		C.sucuri_obj_scroll_to_xy(o, C.int(x), C.int(y))
	}
}

func SetMonoFont(o Obj, size int) {
	if o != nil {
		C.sucuri_obj_set_mono_font(o, C.int(size))
	}
}

func SetIconFont(o Obj, size int) {
	if o != nil {
		C.sucuri_obj_set_icon_font(o, C.int(size))
	}
}

func SetSliderValue(o Obj, v int) {
	if o != nil {
		C.sucuri_set_slider_value(o, C.int(v))
	}
}

func GetSliderValue(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.sucuri_get_slider_value(o))
}

func ScrollToBottom(o Obj) {
	if o != nil {
		C.sucuri_scroll_to_bottom(o)
	}
}

func ScrollToRight(o Obj) {
	if o != nil {
		C.sucuri_scroll_to_right(o)
	}
}

func parseHexColor(hex string) (uint32, bool) {
	if len(hex) > 0 && hex[0] == '#' {
		hex = hex[1:]
	}
	if len(hex) != 6 {
		return 0, false
	}
	var rgb uint32
	for i := 0; i < 6; i++ {
		c := hex[i]
		var v uint32
		switch {
		case c >= '0' && c <= '9':
			v = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = uint32(c-'A') + 10
		default:
			return 0, false
		}
		rgb = rgb*16 + v
	}
	return rgb, true
}

func SetSubjectColor(name, hex string) {
	rgb, ok := parseHexColor(hex)
	if !ok {
		return
	}
	cs := cString(name)
	defer freeC(cs)
	C.sucuri_set_subject_color_by_name(cs, C.uint(rgb))
}

func GetSubjectColor(name string) string {
	cs := cString(name)
	defer freeC(cs)
	rgb := uint32(C.sucuri_get_subject_color_by_name(cs))
	return fmt.Sprintf("#%06x", rgb&0xFFFFFF)
}

func SetTextareaCursorEnd(o Obj) {
	// no-op placeholder for focus ergonomics
	_ = o
}

func SetTheme(id string) {
	switch id {
	case "catppuccin_latte", "catppuccin-latte":
		C.ui_set_theme(C.UI_THEME_CATPPUCCIN_LATTE)
	case "dracula":
		C.ui_set_theme(C.UI_THEME_DRACULA)
	case "github_light", "github-light":
		C.ui_set_theme(C.UI_THEME_GITHUB_LIGHT)
	case "gruvbox":
		C.ui_set_theme(C.UI_THEME_GRUVBOX)
	case "gruvbox_light", "gruvbox-light":
		C.ui_set_theme(C.UI_THEME_GRUVBOX_LIGHT)
	case "kanagawa":
		C.ui_set_theme(C.UI_THEME_KANAGAWA)
	case "nord":
		C.ui_set_theme(C.UI_THEME_NORD)
	case "one_dark", "one-dark":
		C.ui_set_theme(C.UI_THEME_ONE_DARK)
	case "rose_pine", "rose-pine":
		C.ui_set_theme(C.UI_THEME_ROSE_PINE)
	case "solarized_light", "solarized-light":
		C.ui_set_theme(C.UI_THEME_SOLARIZED_LIGHT)
	case "tokyo_night", "tokyo-night":
		C.ui_set_theme(C.UI_THEME_TOKYO_NIGHT)
	default:
		C.ui_set_theme(C.UI_THEME_CATPPUCCIN_MOCHA)
	}
}

func SetLanguage(lang string) {
	cs := cString(lang)
	defer freeC(cs)
	C.ui_set_language(cs)
}

func IsEditable(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_is_editable(o) != 0
}

func IsFocusable(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_is_focusable(o) != 0
}

func FindFocusable(root, current Obj, backwards bool) Obj {
	if root == nil {
		return nil
	}
	var back C.int
	if backwards {
		back = 1
	}
	return unsafe.Pointer(C.sucuri_find_focusable(root, current, back))
}

func FindFirstEditable(root Obj) Obj {
	if root == nil {
		return nil
	}
	return unsafe.Pointer(C.sucuri_find_first_editable(root))
}

func SetObjFocused(o Obj, focused bool) {
	if o == nil {
		return
	}
	C.sucuri_obj_set_focused(o, C.int(boolInt(focused)))
}

func ScrollToView(o Obj) {
	if o != nil {
		C.sucuri_obj_scroll_to_view(o)
	}
}

func ScrollAt(root Obj, x, y, dx, dy int) bool {
	if root == nil {
		return false
	}
	return C.sucuri_scroll_at(root, C.int(x), C.int(y), C.int(dx), C.int(dy)) != 0
}

func SendClicked(o Obj) {
	if o != nil {
		C.sucuri_obj_send_clicked(o)
	}
}

func SendValueChanged(o Obj) {
	if o != nil {
		C.sucuri_obj_send_value_changed(o)
	}
}

func ActivateObj(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_activate(o) != 0
}

func AdjustObj(o Obj, delta int) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_adjust(o, C.int(delta)) != 0
}

func TextareaCursorPos(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.sucuri_textarea_cursor_pos(o))
}

func SetTextareaCursorPos(o Obj, pos int) {
	if o != nil {
		C.sucuri_textarea_set_cursor_pos(o, C.int(pos))
	}
}

func SetTextareaVisualSelection(o Obj, start, end int) {
	if o != nil {
		C.sucuri_textarea_set_visual_selection(o, C.int(start), C.int(end))
	}
}

func ObjScrollY(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.sucuri_obj_get_scroll_y(o))
}

func ObjScrollX(o Obj) int {
	if o == nil {
		return 0
	}
	return int(C.sucuri_obj_get_scroll_x(o))
}

func ObjName(o Obj) string {
	if o == nil {
		return ""
	}
	return C.GoString(C.sucuri_obj_name(o))
}

func IsButtonObj(o Obj) bool {
	if o == nil {
		return false
	}
	return C.sucuri_obj_is_button(o) != 0
}

func ObjLabelText(o Obj) string {
	if o == nil {
		return ""
	}
	return C.GoString(C.sucuri_obj_label_text(o))
}

func CurrentMods() int {
	return int(C.sucuri_current_mods())
}

func TranslateText(text string) string {
	if text == "" {
		return ""
	}
	cs := cString(text)
	defer freeC(cs)
	return C.GoString(C.sucuri_translate_text(cs))
}

func SetClickable(o Obj, enabled bool) {
	if o != nil {
		C.sucuri_obj_set_clickable(o, C.int(boolInt(enabled)))
	}
}

func SetScrollable(o Obj, enabled bool) {
	if o != nil {
		C.sucuri_obj_set_scrollable(o, C.int(boolInt(enabled)))
	}
}

func ApplyStyleClass(o Obj, name string) {
	if o == nil || name == "" {
		return
	}
	cs := cString(name)
	defer freeC(cs)
	C.sucuri_obj_apply_style_class(o, cs)
}

func RemoveStyleClass(o Obj, name string) {
	if o == nil || name == "" {
		return
	}
	cs := cString(name)
	defer freeC(cs)
	C.sucuri_obj_remove_style_class(o, cs)
}

func ScrollBy(o Obj, dx, dy int) {
	if o != nil {
		C.sucuri_obj_scroll_by(o, C.int(dx), C.int(dy))
	}
}

func SetPointerCapture(enabled bool) {
	C.sucuri_set_pointer_capture(C.int(boolInt(enabled)))
}

func ResetPointerIndev() {
	C.sucuri_indev_reset_pointer()
}
