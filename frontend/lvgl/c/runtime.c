/* Minimal SDL2/LVGL runtime glue for the Go frontend. No UI is built here. */
#include "runtime.h"

#include "lvgl.h"
#include "ui_lvgl.h"
#include "ui_assets.h"
#include <SDL2/SDL.h>
#include <stdbool.h>
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include <time.h>

extern void sucuri_go_sdl_mouse(int button, int down, int x, int y);
extern void sucuri_go_sdl_mouse_move(int x, int y);
extern void sucuri_go_sdl_key(int sym, int mod, int down);
extern void sucuri_go_sdl_drop(const char *path);
extern void sucuri_go_sdl_text(const char *text);

static SDL_Window *g_window = NULL;
static lv_display_t *g_display = NULL;
static volatile int g_quit = 0;
static bool g_headless = false;
static void *g_headless_buf = NULL;

static void headless_flush(lv_display_t *disp, const lv_area_t *area, uint8_t *px_map)
{
    (void)area;
    (void)px_map;
    lv_display_flush_ready(disp);
}

static uint32_t headless_tick(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint32_t)(ts.tv_sec * 1000ULL + ts.tv_nsec / 1000000ULL);
}

static void sync_display_resolution(void)
{
    if(g_display == NULL || g_headless) return;
    int ww = 0, wh = 0;
    SDL_Renderer *renderer = (SDL_Renderer *)lv_sdl_window_get_renderer(g_display);
    if(renderer != NULL && SDL_GetRendererOutputSize(renderer, &ww, &wh) != 0) {
        ww = 0;
        wh = 0;
    }
    if((ww <= 0 || wh <= 0) && g_window != NULL) SDL_GetWindowSize(g_window, &ww, &wh);
    if(ww <= 0 || wh <= 0) return;
    if(ww != lv_display_get_horizontal_resolution(g_display) ||
       wh != lv_display_get_vertical_resolution(g_display)) {
        lv_display_set_resolution(g_display, ww, wh);
    }
}

static int SDLCALL sucuri_sdl_event_filter(void *userdata, SDL_Event *event)
{
    (void)userdata;
    switch(event->type) {
        case SDL_QUIT:
            g_quit = 1;
            return 0;
        case SDL_KEYDOWN:
        case SDL_KEYUP:
            sucuri_go_sdl_key((int)event->key.keysym.sym, (int)event->key.keysym.mod,
                              event->type == SDL_KEYDOWN ? 1 : 0);
            return 1;
        case SDL_MOUSEBUTTONDOWN:
        case SDL_MOUSEBUTTONUP:
            sucuri_go_sdl_mouse((int)event->button.button,
                                event->type == SDL_MOUSEBUTTONDOWN ? 1 : 0,
                                (int)event->button.x, (int)event->button.y);
            return 1;
        case SDL_MOUSEMOTION:
            sucuri_go_sdl_mouse_move((int)event->motion.x, (int)event->motion.y);
            return 1;
        case SDL_TEXTINPUT:
            if(event->text.text[0] != '\0') sucuri_go_sdl_text(event->text.text);
            return 1;
        case SDL_DROPFILE:
            if(event->drop.file != NULL) {
                sucuri_go_sdl_drop(event->drop.file);
                SDL_free(event->drop.file);
                event->drop.file = NULL;
            }
            return 0;
        case SDL_WINDOWEVENT:
            if(event->window.event == SDL_WINDOWEVENT_SIZE_CHANGED ||
               event->window.event == SDL_WINDOWEVENT_MAXIMIZED ||
               event->window.event == SDL_WINDOWEVENT_RESTORED) {
                sync_display_resolution();
            }
            return 1;
        default:
            return 1;
    }
}

int sucuri_runtime_init(void)
{
    lv_init();
    if(SDL_Init(SDL_INIT_VIDEO) != 0) {
        fprintf(stderr, "sucuri-lvgl: SDL video init failed: %s\n", SDL_GetError());
        return 0;
    }
    SDL_SetHint(SDL_HINT_RENDER_SCALE_QUALITY, "0");
    int win_w = 1280;
    int win_h = 800;
    SDL_Rect usable = {0, 0, 0, 0};
    bool have_usable = SDL_GetDisplayUsableBounds(0, &usable) == 0 &&
                       usable.w >= 320 && usable.h >= 240;
    if(!have_usable) {
        SDL_DisplayMode mode;
        SDL_zero(mode);
        if(SDL_GetDesktopDisplayMode(0, &mode) == 0 && mode.w >= 320 && mode.h >= 240) {
            usable.x = 0;
            usable.y = 0;
            usable.w = mode.w;
            usable.h = mode.h;
            have_usable = true;
        }
    }
    if(have_usable) {
        win_w = usable.w;
        win_h = usable.h;
    }
    g_display = lv_sdl_window_create(win_w, win_h);
    if(g_display == NULL) {
        fprintf(stderr, "sucuri-lvgl: failed to create SDL display (is DISPLAY set?)\n");
        return 0;
    }
    lv_sdl_window_set_title(g_display, "Sucuri");
    lv_sdl_window_set_resizeable(g_display, true);
    g_window = lv_sdl_window_get_window(g_display);
    if(g_window != NULL) {
        if(have_usable) SDL_SetWindowPosition(g_window, usable.x, usable.y);
        SDL_MaximizeWindow(g_window);
    }
    SDL_EventState(SDL_DROPFILE, SDL_ENABLE);
    lv_sdl_mouse_create();
    lv_sdl_mousewheel_create();
    lv_sdl_keyboard_create();
    g_quit = 0;
    SDL_SetEventFilter(sucuri_sdl_event_filter, NULL);
    return 1;
}

int sucuri_runtime_init_headless(int width, int height)
{
    if(width < 320) width = 320;
    if(height < 240) height = 240;
    lv_init();
    lv_tick_set_cb(headless_tick);
    lv_display_t *disp = lv_display_create(width, height);
    if(disp == NULL) return 0;
    size_t sz = (size_t)width * (size_t)height * 4U;
    g_headless_buf = malloc(sz);
    if(g_headless_buf == NULL) return 0;
    lv_display_set_color_format(disp, LV_COLOR_FORMAT_XRGB8888);
    lv_display_set_buffers(disp, g_headless_buf, NULL, sz, LV_DISPLAY_RENDER_MODE_FULL);
    lv_display_set_flush_cb(disp, headless_flush);
    g_display = disp;
    g_window = NULL;
    g_headless = true;
    g_quit = 0;
    return 1;
}

uint32_t sucuri_runtime_pump(void)
{
    sync_display_resolution();
    uint32_t delay = lv_timer_handler();
    sync_display_resolution();
    return delay;
}

void sucuri_runtime_delay(uint32_t ms)
{
    SDL_Delay(ms);
}

int sucuri_runtime_should_quit(void)
{
    return g_quit;
}

void sucuri_runtime_shutdown(void)
{
    if(!g_headless) SDL_SetEventFilter(NULL, NULL);
    if(g_display != NULL) {
        lv_deinit();
        g_display = NULL;
        g_window = NULL;
    }
    if(g_headless_buf != NULL) {
        free(g_headless_buf);
        g_headless_buf = NULL;
    }
    g_headless = false;
}

void *sucuri_event_target(void *event)
{
    if(event == NULL) return NULL;
    return (void *)lv_event_get_target((lv_event_t *)event);
}

void *sucuri_event_current_target(void *event)
{
    if(event == NULL) return NULL;
    return (void *)lv_event_get_current_target((lv_event_t *)event);
}


int sucuri_obj_is_checked(void *obj)
{
    if(obj == NULL) return 0;
    return lv_obj_has_state((lv_obj_t *)obj, LV_STATE_CHECKED) ? 1 : 0;
}

void sucuri_obj_set_checked(void *obj, int checked)
{
    if(obj == NULL) return;
    lv_obj_set_checked((lv_obj_t *)obj, checked != 0);
}

void sucuri_bar_set_value(void *obj, int value)
{
    if(obj != NULL) lv_bar_set_value((lv_obj_t *)obj, (int32_t)value, LV_ANIM_OFF);
}


void *sucuri_image_dsc_from_png(const uint8_t *data, size_t len)
{
    if(data == NULL || len == 0) return NULL;
    lv_image_dsc_t *dsc = (lv_image_dsc_t *)calloc(1, sizeof(lv_image_dsc_t));
    if(dsc == NULL) return NULL;
    uint8_t *copy = (uint8_t *)malloc(len);
    if(copy == NULL) {
        free(dsc);
        return NULL;
    }
    for(size_t i = 0; i < len; ++i) copy[i] = data[i];
    dsc->header.magic = LV_IMAGE_HEADER_MAGIC;
    dsc->header.cf = LV_COLOR_FORMAT_ARGB8888;
    dsc->data_size = (uint32_t)len;
    dsc->data = copy;
    return dsc;
}

void *sucuri_image_set_png(void *obj, const uint8_t *data, size_t len)
{
    void *dsc = sucuri_image_dsc_from_png(data, len);
    if(dsc != NULL && obj != NULL) lv_image_set_src((lv_obj_t *)obj, (const lv_image_dsc_t *)dsc);
    return dsc;
}

void *sucuri_image_set_dsc_shared(void *obj, void *dsc)
{
    if(obj == NULL || dsc == NULL) return dsc;
    lv_image_set_src((lv_obj_t *)obj, (const lv_image_dsc_t *)dsc);
    return dsc;
}

void sucuri_obj_set_pad_left(void *obj, int value)
{
    if(obj != NULL) lv_obj_set_style_pad_left((lv_obj_t *)obj, (int32_t)value, LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_width(void *obj, int value)
{
    if(obj != NULL) lv_obj_set_width((lv_obj_t *)obj, (int32_t)value);
}

void sucuri_set_slider_value(void *obj, int value)
{
    if(obj != NULL) lv_slider_set_value((lv_obj_t *)obj, (int32_t)value, LV_ANIM_OFF);
}

int sucuri_get_slider_value(void *obj)
{
    if(obj == NULL) return 0;
    return (int)lv_slider_get_value((lv_obj_t *)obj);
}

void sucuri_set_subject_color_by_name(const char *name, unsigned int rgb)
{
    if(name == NULL) return;
    lv_subject_t *subj = ui_get_subject_by_name(name);
    if(subj != NULL) lv_subject_set_color(subj, lv_color_hex(rgb));
}

unsigned int sucuri_get_subject_color_by_name(const char *name)
{
    if(name == NULL) return 0;
    lv_subject_t *subj = ui_get_subject_by_name(name);
    if(subj == NULL) return 0;
    return (unsigned int)lv_color_to_u32(lv_subject_get_color(subj)) & 0xFFFFFFu;
}

void sucuri_scroll_to_bottom(void *obj)
{
    if(obj != NULL) lv_obj_scroll_to_y((lv_obj_t *)obj, LV_COORD_MAX, LV_ANIM_OFF);
}

const char *sucuri_obj_child_label_text(void *obj)
{
    if(obj == NULL) return "";
    lv_obj_t *child = lv_obj_get_child((lv_obj_t *)obj, 0);
    if(child == NULL) return "";
    if(lv_obj_check_type(child, &lv_label_class)) return lv_label_get_text(child);
    return "";
}

void sucuri_image_set_asset(void *obj, const char *name)
{
    if(obj == NULL || name == NULL) return;
    if(strcmp(name, "app_icon_dark") == 0) { lv_image_set_src((lv_obj_t *)obj, &app_icon_dark); return; }
    if(strcmp(name, "app_icon_light") == 0) { lv_image_set_src((lv_obj_t *)obj, &app_icon_light); return; }
    if(strcmp(name, "ft_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_18); return; }
    if(strcmp(name, "ft_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_20); return; }
    if(strcmp(name, "ft_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_40); return; }
    if(strcmp(name, "ft_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_18); return; }
    if(strcmp(name, "ft_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_20); return; }
    if(strcmp(name, "ft_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_40); return; }
    if(strcmp(name, "ft_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_18); return; }
    if(strcmp(name, "ft_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_20); return; }
    if(strcmp(name, "ft_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_40); return; }
    if(strcmp(name, "ft_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_18); return; }
    if(strcmp(name, "ft_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_20); return; }
    if(strcmp(name, "ft_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_40); return; }
    if(strcmp(name, "ft_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_18); return; }
    if(strcmp(name, "ft_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_20); return; }
    if(strcmp(name, "ft_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_40); return; }
    if(strcmp(name, "ft_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_excel_18); return; }
    if(strcmp(name, "ft_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_excel_20); return; }
    if(strcmp(name, "ft_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_excel_40); return; }
    if(strcmp(name, "ft_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_exec_18); return; }
    if(strcmp(name, "ft_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_exec_20); return; }
    if(strcmp(name, "ft_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_exec_40); return; }
    if(strcmp(name, "ft_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_18); return; }
    if(strcmp(name, "ft_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_20); return; }
    if(strcmp(name, "ft_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_40); return; }
    if(strcmp(name, "ft_folder_open_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_open_18); return; }
    if(strcmp(name, "ft_folder_open_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_open_20); return; }
    if(strcmp(name, "ft_folder_open_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_open_40); return; }
    if(strcmp(name, "ft_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_font_18); return; }
    if(strcmp(name, "ft_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_font_20); return; }
    if(strcmp(name, "ft_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_font_40); return; }
    if(strcmp(name, "ft_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_18); return; }
    if(strcmp(name, "ft_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_20); return; }
    if(strcmp(name, "ft_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_40); return; }
    if(strcmp(name, "ft_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_18); return; }
    if(strcmp(name, "ft_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_20); return; }
    if(strcmp(name, "ft_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_40); return; }
    if(strcmp(name, "ft_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_18); return; }
    if(strcmp(name, "ft_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_20); return; }
    if(strcmp(name, "ft_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_40); return; }
    if(strcmp(name, "ft_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_pdf_18); return; }
    if(strcmp(name, "ft_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_pdf_20); return; }
    if(strcmp(name, "ft_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_pdf_40); return; }
    if(strcmp(name, "ft_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_powerpoint_18); return; }
    if(strcmp(name, "ft_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_powerpoint_20); return; }
    if(strcmp(name, "ft_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_powerpoint_40); return; }
    if(strcmp(name, "ft_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_text_18); return; }
    if(strcmp(name, "ft_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_text_20); return; }
    if(strcmp(name, "ft_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_text_40); return; }
    if(strcmp(name, "ft_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_video_18); return; }
    if(strcmp(name, "ft_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_video_20); return; }
    if(strcmp(name, "ft_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_video_40); return; }
    if(strcmp(name, "ft_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_word_18); return; }
    if(strcmp(name, "ft_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_word_20); return; }
    if(strcmp(name, "ft_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_word_40); return; }
}

void sucuri_obj_set_icon_text(void *obj, const char *text)
{
    if(obj == NULL || text == NULL) return;
    lv_obj_t *child = lv_obj_get_child((lv_obj_t *)obj, 0);
    if(child != NULL && lv_obj_check_type(child, &lv_label_class)) lv_label_set_text(child, text);
}

void sucuri_obj_set_icon_color(void *obj, unsigned int rgb)
{
    if(obj == NULL) return;
    lv_obj_t *child = lv_obj_get_child((lv_obj_t *)obj, 0);
    if(child != NULL && lv_obj_check_type(child, &lv_label_class)) {
        lv_obj_set_style_text_color(child, lv_color_hex(rgb), LV_PART_MAIN | LV_STATE_DEFAULT);
    }
}

void sucuri_obj_set_text_color(void *obj, unsigned int rgb)
{
    if(obj == NULL) return;
    lv_obj_set_style_text_color((lv_obj_t *)obj, lv_color_hex(rgb), LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_border_width(void *obj, int width)
{
    if(obj == NULL) return;
    lv_obj_set_style_border_width((lv_obj_t *)obj, (int32_t)width, LV_PART_MAIN | LV_STATE_DEFAULT);
}


void sucuri_obj_set_bg_color(void *obj, unsigned int rgb)
{
    if(obj != NULL) lv_obj_set_style_bg_color((lv_obj_t *)obj, lv_color_hex(rgb), LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_border_color(void *obj, unsigned int rgb)
{
    if(obj != NULL) lv_obj_set_style_border_color((lv_obj_t *)obj, lv_color_hex(rgb), LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_child_label_text(void *obj, const char *text)
{
    if(obj == NULL || text == NULL) return;
    lv_obj_t *child = lv_obj_get_child((lv_obj_t *)obj, 0);
    if(child != NULL && lv_obj_check_type(child, &lv_label_class)) lv_label_set_text(child, text);
}

int sucuri_spinbox_get_value(void *obj)
{
    if(obj == NULL) return 0;
    return (int)lv_spinbox_get_value((lv_obj_t *)obj);
}

void sucuri_spinbox_set_value(void *obj, int value)
{
    if(obj != NULL) lv_spinbox_set_value((lv_obj_t *)obj, (int32_t)value);
}

void sucuri_window_set_fullscreen(int on)
{
    if(g_window != NULL) SDL_SetWindowFullscreen(g_window, on ? SDL_WINDOW_FULLSCREEN_DESKTOP : 0);
}

int sucuri_window_is_fullscreen(void)
{
    if(g_window == NULL) return 0;
    return (SDL_GetWindowFlags(g_window) & SDL_WINDOW_FULLSCREEN_DESKTOP) != 0 ? 1 : 0;
}

void sucuri_window_set_opacity(float opacity)
{
    if(g_window == NULL) return;
    if(opacity < 0.2f) opacity = 0.2f;
    if(opacity > 1.0f) opacity = 1.0f;
    SDL_SetWindowOpacity(g_window, opacity);
}

void sucuri_scroll_to_right(void *obj)
{
    if(obj != NULL) lv_obj_scroll_to_x((lv_obj_t *)obj, LV_COORD_MAX, LV_ANIM_OFF);
}

void sucuri_window_apply_state(int x, int y, int w, int h, int maximized, int fullscreen)
{
    if(g_window == NULL) return;
    if(w < 200) w = 200;
    if(h < 200) h = 200;
    SDL_SetWindowSize(g_window, w, h);
    if(x != 0 || y != 0) SDL_SetWindowPosition(g_window, x, y);
    if(fullscreen) SDL_SetWindowFullscreen(g_window, SDL_WINDOW_FULLSCREEN_DESKTOP);
    else {
        SDL_SetWindowFullscreen(g_window, 0);
        if(maximized) SDL_MaximizeWindow(g_window);
    }
    sync_display_resolution();
}

int sucuri_window_get_x(void)
{
    if(g_window == NULL) return 0;
    int x = 0, y = 0;
    SDL_GetWindowPosition(g_window, &x, &y);
    return x;
}

int sucuri_window_get_y(void)
{
    if(g_window == NULL) return 0;
    int x = 0, y = 0;
    SDL_GetWindowPosition(g_window, &x, &y);
    return y;
}

int sucuri_window_get_width(void)
{
    if(g_window == NULL) return 0;
    int w = 0, h = 0;
    SDL_GetWindowSize(g_window, &w, &h);
    return w;
}

int sucuri_window_get_height(void)
{
    if(g_window == NULL) return 0;
    int w = 0, h = 0;
    SDL_GetWindowSize(g_window, &w, &h);
    return h;
}

int sucuri_window_is_maximized(void)
{
    if(g_window == NULL) return 0;
    return (SDL_GetWindowFlags(g_window) & SDL_WINDOW_MAXIMIZED) != 0 ? 1 : 0;
}
