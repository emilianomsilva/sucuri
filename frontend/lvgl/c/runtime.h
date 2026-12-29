#ifndef SUCURI_RUNTIME_H
#define SUCURI_RUNTIME_H

#include <stdint.h>
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

int sucuri_runtime_init(void);
int sucuri_runtime_check_sdl(void);
int sucuri_runtime_init_headless(int width, int height);
uint32_t sucuri_runtime_pump(void);
void sucuri_runtime_delay(uint32_t ms);
int sucuri_runtime_should_quit(void);
void sucuri_runtime_shutdown(void);
void *sucuri_event_target(void *event);
void *sucuri_event_current_target(void *event);
int sucuri_obj_is_checked(void *obj);
void sucuri_obj_set_checked(void *obj, int checked);
void sucuri_bar_set_value(void *obj, int value);
void *sucuri_image_dsc_from_png(const uint8_t *data, size_t len);
void *sucuri_image_set_png(void *obj, const uint8_t *data, size_t len);
void *sucuri_image_set_dsc_shared(void *obj, void *dsc);
void sucuri_obj_set_pad_left(void *obj, int value);
void sucuri_obj_set_pad_top(void *obj, int value);
void sucuri_obj_set_width(void *obj, int value);
void sucuri_obj_set_height(void *obj, int value);
void sucuri_obj_set_size(void *obj, int width, int height);
void sucuri_obj_scroll_to_xy(void *obj, int x, int y);
void sucuri_obj_set_mono_font(void *obj, int size);
void sucuri_obj_set_icon_font(void *obj, int size);
void sucuri_set_slider_value(void *obj, int value);
int sucuri_get_slider_value(void *obj);
void sucuri_set_subject_color_by_name(const char *name, unsigned int rgb);
unsigned int sucuri_get_subject_color_by_name(const char *name);
void sucuri_scroll_to_bottom(void *obj);
void sucuri_scroll_to_right(void *obj);
const char *sucuri_obj_child_label_text(void *obj);
void sucuri_image_set_asset(void *obj, const char *name);
void sucuri_obj_set_image_tint(void *obj, unsigned int rgb, int opa);
void sucuri_obj_set_opa(void *obj, int opa);
int sucuri_clipboard_set_text(const char *text);
char *sucuri_clipboard_get_text(void);
void sucuri_clipboard_free_text(char *text);
int sucuri_dropdown_is_open(void *obj);
void *sucuri_dropdown_get_list(void *obj);
void sucuri_obj_set_icon_text(void *obj, const char *text);
void sucuri_obj_set_icon_color(void *obj, unsigned int rgb);
void sucuri_obj_set_text_color(void *obj, unsigned int rgb);
void sucuri_obj_set_border_width(void *obj, int width);
void sucuri_obj_set_bg_color(void *obj, unsigned int rgb);
void sucuri_obj_set_border_color(void *obj, unsigned int rgb);
void sucuri_obj_set_child_label_text(void *obj, const char *text);
int sucuri_spinbox_get_value(void *obj);
void sucuri_spinbox_set_value(void *obj, int value);
void sucuri_window_set_fullscreen(int on);
int sucuri_window_is_fullscreen(void);
void sucuri_window_set_opacity(float opacity);
void sucuri_window_apply_state(int x, int y, int w, int h, int maximized, int fullscreen);
int sucuri_window_get_x(void);
int sucuri_window_get_y(void);
int sucuri_window_get_width(void);
int sucuri_window_get_height(void);
int sucuri_window_is_maximized(void);
void sucuri_window_set_icon(int dark);

/* Generic focus/keyboard/touch helpers (Go drives semantics). */
int sucuri_obj_is_editable(void *obj);
int sucuri_obj_is_focusable(void *obj);
void *sucuri_find_focusable(void *root, void *current, int backwards);
void *sucuri_find_first_editable(void *root);
void *sucuri_find_last_focusable(void *root);
void sucuri_obj_set_focused(void *obj, int focused);
void sucuri_obj_scroll_to_view(void *obj);
int sucuri_scroll_at(void *root, int x, int y, int dx, int dy);
void sucuri_obj_send_clicked(void *obj);
void sucuri_obj_send_value_changed(void *obj);
int sucuri_obj_activate(void *obj);
int sucuri_obj_adjust(void *obj, int delta);
int sucuri_textarea_cursor_pos(void *obj);
void sucuri_textarea_set_cursor_pos(void *obj, int pos);
void sucuri_textarea_set_visual_selection(void *obj, int start, int end);
int sucuri_obj_get_scroll_y(void *obj);
int sucuri_obj_get_scroll_x(void *obj);
const char *sucuri_obj_name(void *obj);
int sucuri_obj_is_button(void *obj);
const char *sucuri_obj_label_text(void *obj);
const char *sucuri_translate_text(const char *text);
void sucuri_obj_set_clickable(void *obj, int enabled);
void sucuri_obj_set_scrollable(void *obj, int enabled);
void sucuri_obj_apply_style_class(void *obj, const char *name);
void sucuri_obj_remove_style_class(void *obj, const char *name);
void sucuri_obj_scroll_by(void *obj, int dx, int dy);
void sucuri_set_pointer_capture(int enabled);
void sucuri_indev_reset_pointer(void);
int sucuri_current_mods(void);

#ifdef __cplusplus
}
#endif

#endif
