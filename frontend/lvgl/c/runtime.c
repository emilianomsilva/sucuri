/* Minimal SDL2/LVGL runtime glue for the Go frontend. No UI is built here. */
#include "runtime.h"

#include "lvgl.h"
#include "ui_lvgl.h"
#include "ui_assets.h"
#include "ui_fonts.h"
#include "ui_icons.h"
#include <SDL2/SDL.h>
#include <stdbool.h>
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include <time.h>
#ifdef _WIN32
#include <windows.h>
#endif

extern void sucuri_go_sdl_mouse(int button, int down, int x, int y, int mod);
extern void sucuri_go_sdl_mouse_move(int x, int y);
extern void sucuri_go_sdl_key(int sym, int mod, int down);
extern void sucuri_go_sdl_drop(const char *path);
extern void sucuri_go_sdl_text(const char *text);
extern void sucuri_go_sdl_touch(int phase, int x, int y);
extern void sucuri_go_sdl_wheel(int dx, int dy, int x, int y, int mod);
extern void sucuri_go_sdl_leave(void);
/* Exported by the LVGL SDL window driver (LV_USE_SDL). */
extern float lv_sdl_window_get_zoom(lv_display_t *disp);

static SDL_Window *g_window = NULL;
static lv_display_t *g_display = NULL;
static lv_indev_t *g_mouse_indev = NULL;
static volatile int g_pointer_capture = 0;
static volatile int g_quit = 0;
static bool g_headless = false;
static void *g_headless_buf = NULL;
static int g_mouse_x = 0;
static int g_mouse_y = 0;
static int g_touch_active = 0;
static SDL_FingerID g_touch_id = 0;

static bool debug_display_enabled(void)
{
    const char *v = getenv("SUCURI_DEBUG_DISPLAY");
    return v != NULL && v[0] != '\0' && strcmp(v, "0") != 0 && strcmp(v, "false") != 0;
}

static void log_display_diagnostics(const char *reason)
{
    if(!debug_display_enabled()) return;
    SDL_version compiled;
    SDL_version linked;
    SDL_VERSION(&compiled);
    SDL_GetVersion(&linked);
    const char *driver = SDL_GetCurrentVideoDriver();
    int display = g_window != NULL ? SDL_GetWindowDisplayIndex(g_window) : 0;
    if(display < 0) display = 0;
    SDL_DisplayMode mode;
    SDL_zero(mode);
    SDL_GetDesktopDisplayMode(display, &mode);
    SDL_Rect usable;
    SDL_zero(usable);
    SDL_GetDisplayUsableBounds(display, &usable);
    float ddpi = 0.0f, hdpi = 0.0f, vdpi = 0.0f;
    int dpi_ok = SDL_GetDisplayDPI(display, &ddpi, &hdpi, &vdpi) == 0;
    int win_w = 0, win_h = 0, px_w = 0, px_h = 0, out_w = 0, out_h = 0;
    if(g_window != NULL) {
        SDL_GetWindowSize(g_window, &win_w, &win_h);
        px_w = win_w;
        px_h = win_h;
#if SDL_VERSION_ATLEAST(2, 26, 0)
        SDL_GetWindowSizeInPixels(g_window, &px_w, &px_h);
#endif
    }
    const char *renderer_name = "none";
    const char *renderer_driver = "none";
    SDL_Renderer *renderer = g_display != NULL ? (SDL_Renderer *)lv_sdl_window_get_renderer(g_display) : NULL;
    if(renderer != NULL) {
        SDL_RendererInfo info;
        if(SDL_GetRendererInfo(renderer, &info) == 0) {
            if(info.name != NULL) renderer_name = info.name;
            if(info.flags & SDL_RENDERER_SOFTWARE) renderer_driver = "software";
            else if(info.flags & SDL_RENDERER_ACCELERATED) renderer_driver = "accelerated";
        }
        SDL_GetRendererOutputSize(renderer, &out_w, &out_h);
    }
    double ratio = (win_w > 0) ? (double)out_w / (double)win_w : 0.0;
    double pixel_ratio = (win_w > 0) ? (double)px_w / (double)win_w : 0.0;
    fprintf(stderr,
            "sucuri[display] %s: SDL %u.%u.%u (linked %u.%u.%u) driver=%s display=%d mode=%dx%d@%d usable=%d,%d %dx%d dpi=%s(%.1f/%.1f/%.1f) "
            "window=%dx%d pixels=%dx%d renderer=%s/%s output=%dx%d lvgl=%dx%d zoom=%.2f ratio=%.2f pixel_ratio=%.2f dpi_aware=%s\n",
            reason != NULL ? reason : "info",
            compiled.major, compiled.minor, compiled.patch,
            linked.major, linked.minor, linked.patch,
            driver != NULL ? driver : "unknown", display,
            mode.w, mode.h, mode.refresh_rate,
            usable.x, usable.y, usable.w, usable.h,
            dpi_ok ? "ok" : "unavailable", ddpi, hdpi, vdpi,
            win_w, win_h, px_w, px_h, renderer_name, renderer_driver, out_w, out_h,
            g_display != NULL ? lv_display_get_horizontal_resolution(g_display) : 0,
            g_display != NULL ? lv_display_get_vertical_resolution(g_display) : 0,
            g_display != NULL ? (double)lv_sdl_window_get_zoom(g_display) : 0.0,
            ratio, pixel_ratio,
#ifdef _WIN32
            SDL_GetHint("SDL_WINDOWS_DPI_AWARENESS") != NULL ? SDL_GetHint("SDL_WINDOWS_DPI_AWARENESS") : "default"
#else
            "n/a"
#endif
    );
    fflush(stderr);
}

static void headless_flush(lv_display_t *disp, const lv_area_t *area, uint8_t *px_map)
{
    (void)area;
    (void)px_map;
    lv_display_flush_ready(disp);
}

static uint32_t headless_tick(void)
{
#ifdef _WIN32
    static LARGE_INTEGER freq = {0};
    static LARGE_INTEGER start = {0};
    if(freq.QuadPart == 0) {
        QueryPerformanceFrequency(&freq);
        QueryPerformanceCounter(&start);
    }
    if(freq.QuadPart <= 0) return 0;
    LARGE_INTEGER now;
    QueryPerformanceCounter(&now);
    return (uint32_t)(((now.QuadPart - start.QuadPart) * 1000LL) / freq.QuadPart);
#else
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint32_t)(ts.tv_sec * 1000ULL + ts.tv_nsec / 1000000ULL);
#endif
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
        log_display_diagnostics("resolution-changed");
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
            /* Go owns keyboard focus/editing; do not let LVGL's SDL keypad
             * driver consume the same key a second time. */
            return 0;
        case SDL_MOUSEBUTTONDOWN:
        case SDL_MOUSEBUTTONUP:
            g_mouse_x = (int)event->button.x;
            g_mouse_y = (int)event->button.y;
            sucuri_go_sdl_mouse((int)event->button.button,
                                event->type == SDL_MOUSEBUTTONDOWN ? 1 : 0,
                                g_mouse_x, g_mouse_y,
                                (int)SDL_GetModState());
            if(event->type == SDL_MOUSEBUTTONUP && g_pointer_capture) {
                g_pointer_capture = 0;
                return 0;
            }
            return g_pointer_capture ? 0 : 1;
        case SDL_MOUSEMOTION:
            g_mouse_x = (int)event->motion.x;
            g_mouse_y = (int)event->motion.y;
            sucuri_go_sdl_mouse_move(g_mouse_x, g_mouse_y);
            return g_pointer_capture ? 0 : 1;
        case SDL_MOUSEWHEEL: {
            int dx = (int)event->wheel.x;
            int dy = (int)event->wheel.y;
            int mod = (int)SDL_GetModState();
            if((mod & KMOD_CTRL) == 0 && (mod & KMOD_SHIFT) != 0) {
                dx = dy;
                dy = 0;
            }
            sucuri_go_sdl_wheel(dx, dy, g_mouse_x, g_mouse_y, mod);
            return 0;
        }
        case SDL_FINGERDOWN:
        case SDL_FINGERUP:
        case SDL_FINGERMOTION: {
            int hor = lv_display_get_horizontal_resolution(g_display);
            int ver = lv_display_get_vertical_resolution(g_display);
            if(hor <= 0) hor = 1;
            if(ver <= 0) ver = 1;
            int x = (int)(event->tfinger.x * (float)hor);
            int y = (int)(event->tfinger.y * (float)ver);
            if(event->type == SDL_FINGERDOWN) {
                if(!g_touch_active) {
                    g_touch_active = 1;
                    g_touch_id = event->tfinger.fingerId;
                    sucuri_go_sdl_touch(1, x, y);
                    return 1;
                }
                /* Ignore additional fingers so LVGL's single-pointer driver
                 * does not jump between touch points. */
                return 0;
            }
            else if(event->type == SDL_FINGERMOTION) {
                if(g_touch_active && event->tfinger.fingerId == g_touch_id) {
                    sucuri_go_sdl_touch(2, x, y);
                    return 1;
                }
                return 0;
            }
            else {
                if(g_touch_active && event->tfinger.fingerId == g_touch_id) {
                    g_touch_active = 0;
                    sucuri_go_sdl_touch(0, x, y);
                    return 1;
                }
                return 0;
            }
        }
        case SDL_TEXTINPUT:
            if(event->text.text[0] != '\0') sucuri_go_sdl_text(event->text.text);
            return 0;
        case SDL_DROPFILE:
            if(event->drop.file != NULL) {
                sucuri_go_sdl_drop(event->drop.file);
                SDL_free(event->drop.file);
                event->drop.file = NULL;
            }
            return 0;
        case SDL_WINDOWEVENT:
            if(event->window.event == SDL_WINDOWEVENT_CLOSE) {
                /* Shut down through the Go main loop so session state, window
                 * geometry and settings are flushed before lv_deinit(); letting
                 * LVGL's SDL handler delete the display first crashes the
                 * following pump. */
                g_quit = 1;
                return 0;
            }
            if(event->window.event == SDL_WINDOWEVENT_LEAVE) {
                sucuri_go_sdl_leave();
            }
            if(event->window.event == SDL_WINDOWEVENT_SIZE_CHANGED ||
               event->window.event == SDL_WINDOWEVENT_MAXIMIZED ||
               event->window.event == SDL_WINDOWEVENT_RESTORED ||
               event->window.event == SDL_WINDOWEVENT_MOVED ||
               event->window.event == SDL_WINDOWEVENT_EXPOSED) {
                sync_display_resolution();
                if(event->window.event == SDL_WINDOWEVENT_MOVED) {
                    log_display_diagnostics("moved");
                }
            }
            return 1;
        default:
            return 1;
    }
}

static void show_fatal_error(const char *msg)
{
    fprintf(stderr, "%s\n", msg);
#ifdef _WIN32
    if(!g_headless) {
        int n = MultiByteToWideChar(CP_UTF8, 0, msg, -1, NULL, 0);
        if(n > 0) {
            wchar_t *wmsg = (wchar_t *)malloc((size_t)n * sizeof(wchar_t));
            if(wmsg != NULL) {
                MultiByteToWideChar(CP_UTF8, 0, msg, -1, wmsg, n);
                MessageBoxW(NULL, wmsg, L"Sucuri", MB_ICONERROR | MB_OK);
                free(wmsg);
            }
        }
    }
#endif
}

int sucuri_runtime_check_sdl(void)
{
    if(SDL_Init(SDL_INIT_VIDEO) != 0) {
        fprintf(stderr, "sucuri: SDL video init failed: %s\n", SDL_GetError());
        return 0;
    }
    SDL_version linked;
    SDL_GetVersion(&linked);
    const char *driver = SDL_GetCurrentVideoDriver();
    printf("SDL %u.%u.%u driver=%s\n",
           linked.major, linked.minor, linked.patch,
           driver != NULL ? driver : "unknown");
    fflush(stdout);
    SDL_Quit();
    return 1;
}

int sucuri_runtime_init(void)
{
    /* Declare per-monitor DPI awareness before SDL initializes video so
     * Windows never virtualizes and bitmap-upscales the LVGL framebuffer. */
    SDL_SetHint("SDL_WINDOWS_DPI_AWARENESS", "permonitorv2");
    SDL_SetHint("SDL_WINDOWS_DPI_SCALING", "0");
    /* Use linear filtering only when the renderer must scale a texture;
     * on 1:1 DPI-aware windows this is a no-op and keeps glyphs sharp. */
    SDL_SetHint(SDL_HINT_RENDER_SCALE_QUALITY, "1");
    SDL_SetHint(SDL_HINT_TOUCH_MOUSE_EVENTS, "0");
    lv_init();
    if(SDL_Init(SDL_INIT_VIDEO) != 0) {
        char buf[512];
        snprintf(buf, sizeof(buf), "sucuri: SDL video init failed: %s", SDL_GetError());
        show_fatal_error(buf);
        return 0;
    }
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
#ifdef _WIN32
        show_fatal_error("sucuri: failed to create application window.");
#else
        show_fatal_error("sucuri: failed to create SDL display (is DISPLAY set?)");
#endif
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
    SDL_StartTextInput();
    g_mouse_indev = lv_sdl_mouse_create();
    g_pointer_capture = 0;
    g_quit = 0;
    SDL_SetEventFilter(sucuri_sdl_event_filter, NULL);
    log_display_diagnostics("init");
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

void sucuri_obj_set_pad_top(void *obj, int value)
{
    if(obj != NULL) lv_obj_set_style_pad_top((lv_obj_t *)obj, (int32_t)value, LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_width(void *obj, int value)
{
    if(obj != NULL) lv_obj_set_width((lv_obj_t *)obj, (int32_t)value);
}

void sucuri_obj_set_height(void *obj, int value)
{
    if(obj != NULL) lv_obj_set_height((lv_obj_t *)obj, (int32_t)value);
}

void sucuri_obj_set_size(void *obj, int width, int height)
{
    if(obj != NULL) lv_obj_set_size((lv_obj_t *)obj, (int32_t)width, (int32_t)height);
}

void sucuri_obj_scroll_to_xy(void *obj, int x, int y)
{
    if(obj != NULL) lv_obj_scroll_to((lv_obj_t *)obj, (int32_t)x, (int32_t)y, LV_ANIM_OFF);
}

void sucuri_obj_set_mono_font(void *obj, int size)
{
    if(obj == NULL) return;
    const lv_font_t *font = ui_get_font_mono();
    switch(size) {
        case 10: font = ui_get_font_mono_10(); break;
        case 11: font = ui_get_font_mono_11(); break;
        case 12: font = ui_get_font_mono(); break;
        case 13: font = ui_get_font_mono_lg(); break;
        case 14: font = ui_get_font_mono_14(); break;
        case 16: font = ui_get_font_mono_16(); break;
        case 18: font = ui_get_font_mono_18(); break;
        case 20: font = ui_get_font_mono_20(); break;
        case 24: font = ui_get_font_mono_24(); break;
        case 28: font = ui_get_font_mono_28(); break;
        case 32: font = ui_get_font_mono_32(); break;
        default: break;
    }
    lv_obj_set_style_text_font((lv_obj_t *)obj, font, LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_icon_font(void *obj, int size)
{
    if(obj == NULL) return;
    const lv_font_t *font = ui_get_icon_font_lucide();
    switch(size) {
        case 10: font = ui_get_icon_font_lucide_10(); break;
        case 11: font = ui_get_icon_font_lucide_11(); break;
        case 12: font = ui_get_icon_font_lucide_12(); break;
        case 13: font = ui_get_icon_font_lucide_13(); break;
        case 14: font = ui_get_icon_font_lucide(); break;
        case 16: font = ui_get_icon_font_lucide_16(); break;
        case 18: font = ui_get_icon_font_lucide_18(); break;
        case 20: font = ui_get_icon_font_lucide_20(); break;
        case 24: font = ui_get_icon_font_lucide_24(); break;
        case 28: font = ui_get_icon_font_lucide_28(); break;
        case 32: font = ui_get_icon_font_lucide_32(); break;
        case 36: font = ui_get_icon_font_lucide_36(); break;
        case 40: font = ui_get_icon_font_lucide_40(); break;
        case 48: font = ui_get_icon_font_lucide_48(); break;
        case 56: font = ui_get_icon_font_lucide_56(); break;
        case 64: font = ui_get_icon_font_lucide_64(); break;
        case 80: font = ui_get_icon_font_lucide_80(); break;
        case 100: font = ui_get_icon_font_lucide_100(); break;
        case 120: font = ui_get_icon_font_lucide_120(); break;
        default: break;
    }
    lv_obj_set_style_text_font((lv_obj_t *)obj, font, LV_PART_MAIN | LV_STATE_DEFAULT);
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
    if(strcmp(name, "app_icon_dark_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &app_icon_dark_64); return; }
    if(strcmp(name, "app_icon_light") == 0) { lv_image_set_src((lv_obj_t *)obj, &app_icon_light); return; }
    if(strcmp(name, "app_icon_light_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &app_icon_light_64); return; }
    if(strcmp(name, "ft_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_18); return; }
    if(strcmp(name, "ft_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_20); return; }
    if(strcmp(name, "ft_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_40); return; }
    if(strcmp(name, "ft_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_18); return; }
    if(strcmp(name, "ft_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_20); return; }
    if(strcmp(name, "ft_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_40); return; }
    if(strcmp(name, "ft_candy_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_archive_18); return; }
    if(strcmp(name, "ft_candy_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_archive_20); return; }
    if(strcmp(name, "ft_candy_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_archive_40); return; }
    if(strcmp(name, "ft_candy_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_audio_18); return; }
    if(strcmp(name, "ft_candy_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_audio_20); return; }
    if(strcmp(name, "ft_candy_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_audio_40); return; }
    if(strcmp(name, "ft_candy_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_code_18); return; }
    if(strcmp(name, "ft_candy_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_code_20); return; }
    if(strcmp(name, "ft_candy_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_code_40); return; }
    if(strcmp(name, "ft_candy_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_database_18); return; }
    if(strcmp(name, "ft_candy_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_database_20); return; }
    if(strcmp(name, "ft_candy_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_database_40); return; }
    if(strcmp(name, "ft_candy_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_disc_18); return; }
    if(strcmp(name, "ft_candy_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_disc_20); return; }
    if(strcmp(name, "ft_candy_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_disc_40); return; }
    if(strcmp(name, "ft_candy_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_excel_18); return; }
    if(strcmp(name, "ft_candy_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_excel_20); return; }
    if(strcmp(name, "ft_candy_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_excel_40); return; }
    if(strcmp(name, "ft_candy_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_exec_18); return; }
    if(strcmp(name, "ft_candy_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_exec_20); return; }
    if(strcmp(name, "ft_candy_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_exec_40); return; }
    if(strcmp(name, "ft_candy_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_folder_18); return; }
    if(strcmp(name, "ft_candy_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_folder_20); return; }
    if(strcmp(name, "ft_candy_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_folder_40); return; }
    if(strcmp(name, "ft_candy_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_font_18); return; }
    if(strcmp(name, "ft_candy_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_font_20); return; }
    if(strcmp(name, "ft_candy_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_font_40); return; }
    if(strcmp(name, "ft_candy_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_generic_18); return; }
    if(strcmp(name, "ft_candy_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_generic_20); return; }
    if(strcmp(name, "ft_candy_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_generic_40); return; }
    if(strcmp(name, "ft_candy_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_image_18); return; }
    if(strcmp(name, "ft_candy_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_image_20); return; }
    if(strcmp(name, "ft_candy_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_image_40); return; }
    if(strcmp(name, "ft_candy_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_markdown_18); return; }
    if(strcmp(name, "ft_candy_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_markdown_20); return; }
    if(strcmp(name, "ft_candy_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_markdown_40); return; }
    if(strcmp(name, "ft_candy_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_pdf_18); return; }
    if(strcmp(name, "ft_candy_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_pdf_20); return; }
    if(strcmp(name, "ft_candy_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_pdf_40); return; }
    if(strcmp(name, "ft_candy_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_powerpoint_18); return; }
    if(strcmp(name, "ft_candy_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_powerpoint_20); return; }
    if(strcmp(name, "ft_candy_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_powerpoint_40); return; }
    if(strcmp(name, "ft_candy_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_text_18); return; }
    if(strcmp(name, "ft_candy_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_text_20); return; }
    if(strcmp(name, "ft_candy_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_text_40); return; }
    if(strcmp(name, "ft_candy_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_video_18); return; }
    if(strcmp(name, "ft_candy_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_video_20); return; }
    if(strcmp(name, "ft_candy_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_video_40); return; }
    if(strcmp(name, "ft_candy_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_word_18); return; }
    if(strcmp(name, "ft_candy_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_word_20); return; }
    if(strcmp(name, "ft_candy_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_word_40); return; }
    if(strcmp(name, "ft_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_18); return; }
    if(strcmp(name, "ft_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_20); return; }
    if(strcmp(name, "ft_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_40); return; }
    if(strcmp(name, "ft_crimson_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_archive_18); return; }
    if(strcmp(name, "ft_crimson_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_archive_20); return; }
    if(strcmp(name, "ft_crimson_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_archive_40); return; }
    if(strcmp(name, "ft_crimson_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_audio_18); return; }
    if(strcmp(name, "ft_crimson_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_audio_20); return; }
    if(strcmp(name, "ft_crimson_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_audio_40); return; }
    if(strcmp(name, "ft_crimson_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_code_18); return; }
    if(strcmp(name, "ft_crimson_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_code_20); return; }
    if(strcmp(name, "ft_crimson_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_code_40); return; }
    if(strcmp(name, "ft_crimson_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_database_18); return; }
    if(strcmp(name, "ft_crimson_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_database_20); return; }
    if(strcmp(name, "ft_crimson_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_database_40); return; }
    if(strcmp(name, "ft_crimson_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_disc_18); return; }
    if(strcmp(name, "ft_crimson_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_disc_20); return; }
    if(strcmp(name, "ft_crimson_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_disc_40); return; }
    if(strcmp(name, "ft_crimson_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_excel_18); return; }
    if(strcmp(name, "ft_crimson_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_excel_20); return; }
    if(strcmp(name, "ft_crimson_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_excel_40); return; }
    if(strcmp(name, "ft_crimson_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_exec_18); return; }
    if(strcmp(name, "ft_crimson_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_exec_20); return; }
    if(strcmp(name, "ft_crimson_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_exec_40); return; }
    if(strcmp(name, "ft_crimson_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_folder_18); return; }
    if(strcmp(name, "ft_crimson_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_folder_20); return; }
    if(strcmp(name, "ft_crimson_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_folder_40); return; }
    if(strcmp(name, "ft_crimson_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_font_18); return; }
    if(strcmp(name, "ft_crimson_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_font_20); return; }
    if(strcmp(name, "ft_crimson_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_font_40); return; }
    if(strcmp(name, "ft_crimson_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_generic_18); return; }
    if(strcmp(name, "ft_crimson_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_generic_20); return; }
    if(strcmp(name, "ft_crimson_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_generic_40); return; }
    if(strcmp(name, "ft_crimson_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_image_18); return; }
    if(strcmp(name, "ft_crimson_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_image_20); return; }
    if(strcmp(name, "ft_crimson_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_image_40); return; }
    if(strcmp(name, "ft_crimson_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_markdown_18); return; }
    if(strcmp(name, "ft_crimson_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_markdown_20); return; }
    if(strcmp(name, "ft_crimson_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_markdown_40); return; }
    if(strcmp(name, "ft_crimson_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_pdf_18); return; }
    if(strcmp(name, "ft_crimson_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_pdf_20); return; }
    if(strcmp(name, "ft_crimson_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_pdf_40); return; }
    if(strcmp(name, "ft_crimson_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_powerpoint_18); return; }
    if(strcmp(name, "ft_crimson_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_powerpoint_20); return; }
    if(strcmp(name, "ft_crimson_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_powerpoint_40); return; }
    if(strcmp(name, "ft_crimson_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_text_18); return; }
    if(strcmp(name, "ft_crimson_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_text_20); return; }
    if(strcmp(name, "ft_crimson_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_text_40); return; }
    if(strcmp(name, "ft_crimson_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_video_18); return; }
    if(strcmp(name, "ft_crimson_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_video_20); return; }
    if(strcmp(name, "ft_crimson_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_video_40); return; }
    if(strcmp(name, "ft_crimson_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_word_18); return; }
    if(strcmp(name, "ft_crimson_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_word_20); return; }
    if(strcmp(name, "ft_crimson_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_word_40); return; }
    if(strcmp(name, "ft_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_18); return; }
    if(strcmp(name, "ft_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_20); return; }
    if(strcmp(name, "ft_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_40); return; }
    if(strcmp(name, "ft_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_18); return; }
    if(strcmp(name, "ft_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_20); return; }
    if(strcmp(name, "ft_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_40); return; }
    if(strcmp(name, "ft_dusk_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_archive_18); return; }
    if(strcmp(name, "ft_dusk_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_archive_20); return; }
    if(strcmp(name, "ft_dusk_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_archive_40); return; }
    if(strcmp(name, "ft_dusk_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_audio_18); return; }
    if(strcmp(name, "ft_dusk_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_audio_20); return; }
    if(strcmp(name, "ft_dusk_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_audio_40); return; }
    if(strcmp(name, "ft_dusk_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_code_18); return; }
    if(strcmp(name, "ft_dusk_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_code_20); return; }
    if(strcmp(name, "ft_dusk_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_code_40); return; }
    if(strcmp(name, "ft_dusk_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_database_18); return; }
    if(strcmp(name, "ft_dusk_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_database_20); return; }
    if(strcmp(name, "ft_dusk_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_database_40); return; }
    if(strcmp(name, "ft_dusk_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_disc_18); return; }
    if(strcmp(name, "ft_dusk_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_disc_20); return; }
    if(strcmp(name, "ft_dusk_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_disc_40); return; }
    if(strcmp(name, "ft_dusk_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_excel_18); return; }
    if(strcmp(name, "ft_dusk_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_excel_20); return; }
    if(strcmp(name, "ft_dusk_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_excel_40); return; }
    if(strcmp(name, "ft_dusk_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_exec_18); return; }
    if(strcmp(name, "ft_dusk_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_exec_20); return; }
    if(strcmp(name, "ft_dusk_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_exec_40); return; }
    if(strcmp(name, "ft_dusk_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_folder_18); return; }
    if(strcmp(name, "ft_dusk_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_folder_20); return; }
    if(strcmp(name, "ft_dusk_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_folder_40); return; }
    if(strcmp(name, "ft_dusk_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_font_18); return; }
    if(strcmp(name, "ft_dusk_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_font_20); return; }
    if(strcmp(name, "ft_dusk_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_font_40); return; }
    if(strcmp(name, "ft_dusk_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_generic_18); return; }
    if(strcmp(name, "ft_dusk_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_generic_20); return; }
    if(strcmp(name, "ft_dusk_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_generic_40); return; }
    if(strcmp(name, "ft_dusk_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_image_18); return; }
    if(strcmp(name, "ft_dusk_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_image_20); return; }
    if(strcmp(name, "ft_dusk_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_image_40); return; }
    if(strcmp(name, "ft_dusk_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_markdown_18); return; }
    if(strcmp(name, "ft_dusk_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_markdown_20); return; }
    if(strcmp(name, "ft_dusk_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_markdown_40); return; }
    if(strcmp(name, "ft_dusk_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_pdf_18); return; }
    if(strcmp(name, "ft_dusk_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_pdf_20); return; }
    if(strcmp(name, "ft_dusk_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_pdf_40); return; }
    if(strcmp(name, "ft_dusk_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_powerpoint_18); return; }
    if(strcmp(name, "ft_dusk_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_powerpoint_20); return; }
    if(strcmp(name, "ft_dusk_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_powerpoint_40); return; }
    if(strcmp(name, "ft_dusk_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_text_18); return; }
    if(strcmp(name, "ft_dusk_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_text_20); return; }
    if(strcmp(name, "ft_dusk_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_text_40); return; }
    if(strcmp(name, "ft_dusk_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_video_18); return; }
    if(strcmp(name, "ft_dusk_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_video_20); return; }
    if(strcmp(name, "ft_dusk_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_video_40); return; }
    if(strcmp(name, "ft_dusk_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_word_18); return; }
    if(strcmp(name, "ft_dusk_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_word_20); return; }
    if(strcmp(name, "ft_dusk_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_word_40); return; }
    if(strcmp(name, "ft_ember_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_archive_18); return; }
    if(strcmp(name, "ft_ember_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_archive_20); return; }
    if(strcmp(name, "ft_ember_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_archive_40); return; }
    if(strcmp(name, "ft_ember_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_audio_18); return; }
    if(strcmp(name, "ft_ember_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_audio_20); return; }
    if(strcmp(name, "ft_ember_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_audio_40); return; }
    if(strcmp(name, "ft_ember_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_code_18); return; }
    if(strcmp(name, "ft_ember_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_code_20); return; }
    if(strcmp(name, "ft_ember_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_code_40); return; }
    if(strcmp(name, "ft_ember_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_database_18); return; }
    if(strcmp(name, "ft_ember_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_database_20); return; }
    if(strcmp(name, "ft_ember_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_database_40); return; }
    if(strcmp(name, "ft_ember_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_disc_18); return; }
    if(strcmp(name, "ft_ember_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_disc_20); return; }
    if(strcmp(name, "ft_ember_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_disc_40); return; }
    if(strcmp(name, "ft_ember_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_excel_18); return; }
    if(strcmp(name, "ft_ember_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_excel_20); return; }
    if(strcmp(name, "ft_ember_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_excel_40); return; }
    if(strcmp(name, "ft_ember_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_exec_18); return; }
    if(strcmp(name, "ft_ember_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_exec_20); return; }
    if(strcmp(name, "ft_ember_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_exec_40); return; }
    if(strcmp(name, "ft_ember_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_folder_18); return; }
    if(strcmp(name, "ft_ember_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_folder_20); return; }
    if(strcmp(name, "ft_ember_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_folder_40); return; }
    if(strcmp(name, "ft_ember_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_font_18); return; }
    if(strcmp(name, "ft_ember_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_font_20); return; }
    if(strcmp(name, "ft_ember_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_font_40); return; }
    if(strcmp(name, "ft_ember_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_generic_18); return; }
    if(strcmp(name, "ft_ember_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_generic_20); return; }
    if(strcmp(name, "ft_ember_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_generic_40); return; }
    if(strcmp(name, "ft_ember_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_image_18); return; }
    if(strcmp(name, "ft_ember_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_image_20); return; }
    if(strcmp(name, "ft_ember_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_image_40); return; }
    if(strcmp(name, "ft_ember_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_markdown_18); return; }
    if(strcmp(name, "ft_ember_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_markdown_20); return; }
    if(strcmp(name, "ft_ember_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_markdown_40); return; }
    if(strcmp(name, "ft_ember_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_pdf_18); return; }
    if(strcmp(name, "ft_ember_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_pdf_20); return; }
    if(strcmp(name, "ft_ember_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_pdf_40); return; }
    if(strcmp(name, "ft_ember_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_powerpoint_18); return; }
    if(strcmp(name, "ft_ember_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_powerpoint_20); return; }
    if(strcmp(name, "ft_ember_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_powerpoint_40); return; }
    if(strcmp(name, "ft_ember_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_text_18); return; }
    if(strcmp(name, "ft_ember_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_text_20); return; }
    if(strcmp(name, "ft_ember_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_text_40); return; }
    if(strcmp(name, "ft_ember_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_video_18); return; }
    if(strcmp(name, "ft_ember_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_video_20); return; }
    if(strcmp(name, "ft_ember_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_video_40); return; }
    if(strcmp(name, "ft_ember_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_word_18); return; }
    if(strcmp(name, "ft_ember_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_word_20); return; }
    if(strcmp(name, "ft_ember_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_word_40); return; }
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
    if(strcmp(name, "ft_forest_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_archive_18); return; }
    if(strcmp(name, "ft_forest_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_archive_20); return; }
    if(strcmp(name, "ft_forest_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_archive_40); return; }
    if(strcmp(name, "ft_forest_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_audio_18); return; }
    if(strcmp(name, "ft_forest_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_audio_20); return; }
    if(strcmp(name, "ft_forest_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_audio_40); return; }
    if(strcmp(name, "ft_forest_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_code_18); return; }
    if(strcmp(name, "ft_forest_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_code_20); return; }
    if(strcmp(name, "ft_forest_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_code_40); return; }
    if(strcmp(name, "ft_forest_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_database_18); return; }
    if(strcmp(name, "ft_forest_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_database_20); return; }
    if(strcmp(name, "ft_forest_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_database_40); return; }
    if(strcmp(name, "ft_forest_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_disc_18); return; }
    if(strcmp(name, "ft_forest_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_disc_20); return; }
    if(strcmp(name, "ft_forest_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_disc_40); return; }
    if(strcmp(name, "ft_forest_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_excel_18); return; }
    if(strcmp(name, "ft_forest_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_excel_20); return; }
    if(strcmp(name, "ft_forest_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_excel_40); return; }
    if(strcmp(name, "ft_forest_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_exec_18); return; }
    if(strcmp(name, "ft_forest_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_exec_20); return; }
    if(strcmp(name, "ft_forest_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_exec_40); return; }
    if(strcmp(name, "ft_forest_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_folder_18); return; }
    if(strcmp(name, "ft_forest_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_folder_20); return; }
    if(strcmp(name, "ft_forest_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_folder_40); return; }
    if(strcmp(name, "ft_forest_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_font_18); return; }
    if(strcmp(name, "ft_forest_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_font_20); return; }
    if(strcmp(name, "ft_forest_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_font_40); return; }
    if(strcmp(name, "ft_forest_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_generic_18); return; }
    if(strcmp(name, "ft_forest_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_generic_20); return; }
    if(strcmp(name, "ft_forest_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_generic_40); return; }
    if(strcmp(name, "ft_forest_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_image_18); return; }
    if(strcmp(name, "ft_forest_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_image_20); return; }
    if(strcmp(name, "ft_forest_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_image_40); return; }
    if(strcmp(name, "ft_forest_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_markdown_18); return; }
    if(strcmp(name, "ft_forest_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_markdown_20); return; }
    if(strcmp(name, "ft_forest_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_markdown_40); return; }
    if(strcmp(name, "ft_forest_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_pdf_18); return; }
    if(strcmp(name, "ft_forest_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_pdf_20); return; }
    if(strcmp(name, "ft_forest_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_pdf_40); return; }
    if(strcmp(name, "ft_forest_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_powerpoint_18); return; }
    if(strcmp(name, "ft_forest_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_powerpoint_20); return; }
    if(strcmp(name, "ft_forest_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_powerpoint_40); return; }
    if(strcmp(name, "ft_forest_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_text_18); return; }
    if(strcmp(name, "ft_forest_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_text_20); return; }
    if(strcmp(name, "ft_forest_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_text_40); return; }
    if(strcmp(name, "ft_forest_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_video_18); return; }
    if(strcmp(name, "ft_forest_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_video_20); return; }
    if(strcmp(name, "ft_forest_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_video_40); return; }
    if(strcmp(name, "ft_forest_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_word_18); return; }
    if(strcmp(name, "ft_forest_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_word_20); return; }
    if(strcmp(name, "ft_forest_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_word_40); return; }
    if(strcmp(name, "ft_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_18); return; }
    if(strcmp(name, "ft_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_20); return; }
    if(strcmp(name, "ft_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_40); return; }
    if(strcmp(name, "ft_grape_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_archive_18); return; }
    if(strcmp(name, "ft_grape_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_archive_20); return; }
    if(strcmp(name, "ft_grape_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_archive_40); return; }
    if(strcmp(name, "ft_grape_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_audio_18); return; }
    if(strcmp(name, "ft_grape_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_audio_20); return; }
    if(strcmp(name, "ft_grape_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_audio_40); return; }
    if(strcmp(name, "ft_grape_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_code_18); return; }
    if(strcmp(name, "ft_grape_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_code_20); return; }
    if(strcmp(name, "ft_grape_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_code_40); return; }
    if(strcmp(name, "ft_grape_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_database_18); return; }
    if(strcmp(name, "ft_grape_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_database_20); return; }
    if(strcmp(name, "ft_grape_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_database_40); return; }
    if(strcmp(name, "ft_grape_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_disc_18); return; }
    if(strcmp(name, "ft_grape_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_disc_20); return; }
    if(strcmp(name, "ft_grape_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_disc_40); return; }
    if(strcmp(name, "ft_grape_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_excel_18); return; }
    if(strcmp(name, "ft_grape_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_excel_20); return; }
    if(strcmp(name, "ft_grape_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_excel_40); return; }
    if(strcmp(name, "ft_grape_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_exec_18); return; }
    if(strcmp(name, "ft_grape_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_exec_20); return; }
    if(strcmp(name, "ft_grape_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_exec_40); return; }
    if(strcmp(name, "ft_grape_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_folder_18); return; }
    if(strcmp(name, "ft_grape_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_folder_20); return; }
    if(strcmp(name, "ft_grape_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_folder_40); return; }
    if(strcmp(name, "ft_grape_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_font_18); return; }
    if(strcmp(name, "ft_grape_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_font_20); return; }
    if(strcmp(name, "ft_grape_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_font_40); return; }
    if(strcmp(name, "ft_grape_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_generic_18); return; }
    if(strcmp(name, "ft_grape_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_generic_20); return; }
    if(strcmp(name, "ft_grape_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_generic_40); return; }
    if(strcmp(name, "ft_grape_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_image_18); return; }
    if(strcmp(name, "ft_grape_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_image_20); return; }
    if(strcmp(name, "ft_grape_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_image_40); return; }
    if(strcmp(name, "ft_grape_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_markdown_18); return; }
    if(strcmp(name, "ft_grape_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_markdown_20); return; }
    if(strcmp(name, "ft_grape_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_markdown_40); return; }
    if(strcmp(name, "ft_grape_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_pdf_18); return; }
    if(strcmp(name, "ft_grape_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_pdf_20); return; }
    if(strcmp(name, "ft_grape_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_pdf_40); return; }
    if(strcmp(name, "ft_grape_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_powerpoint_18); return; }
    if(strcmp(name, "ft_grape_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_powerpoint_20); return; }
    if(strcmp(name, "ft_grape_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_powerpoint_40); return; }
    if(strcmp(name, "ft_grape_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_text_18); return; }
    if(strcmp(name, "ft_grape_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_text_20); return; }
    if(strcmp(name, "ft_grape_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_text_40); return; }
    if(strcmp(name, "ft_grape_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_video_18); return; }
    if(strcmp(name, "ft_grape_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_video_20); return; }
    if(strcmp(name, "ft_grape_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_video_40); return; }
    if(strcmp(name, "ft_grape_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_word_18); return; }
    if(strcmp(name, "ft_grape_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_word_20); return; }
    if(strcmp(name, "ft_grape_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_word_40); return; }
    if(strcmp(name, "ft_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_18); return; }
    if(strcmp(name, "ft_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_20); return; }
    if(strcmp(name, "ft_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_40); return; }
    if(strcmp(name, "ft_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_18); return; }
    if(strcmp(name, "ft_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_20); return; }
    if(strcmp(name, "ft_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_40); return; }
    if(strcmp(name, "ft_mono_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_archive_18); return; }
    if(strcmp(name, "ft_mono_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_archive_20); return; }
    if(strcmp(name, "ft_mono_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_archive_40); return; }
    if(strcmp(name, "ft_mono_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_audio_18); return; }
    if(strcmp(name, "ft_mono_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_audio_20); return; }
    if(strcmp(name, "ft_mono_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_audio_40); return; }
    if(strcmp(name, "ft_mono_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_code_18); return; }
    if(strcmp(name, "ft_mono_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_code_20); return; }
    if(strcmp(name, "ft_mono_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_code_40); return; }
    if(strcmp(name, "ft_mono_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_database_18); return; }
    if(strcmp(name, "ft_mono_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_database_20); return; }
    if(strcmp(name, "ft_mono_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_database_40); return; }
    if(strcmp(name, "ft_mono_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_disc_18); return; }
    if(strcmp(name, "ft_mono_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_disc_20); return; }
    if(strcmp(name, "ft_mono_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_disc_40); return; }
    if(strcmp(name, "ft_mono_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_excel_18); return; }
    if(strcmp(name, "ft_mono_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_excel_20); return; }
    if(strcmp(name, "ft_mono_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_excel_40); return; }
    if(strcmp(name, "ft_mono_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_exec_18); return; }
    if(strcmp(name, "ft_mono_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_exec_20); return; }
    if(strcmp(name, "ft_mono_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_exec_40); return; }
    if(strcmp(name, "ft_mono_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_folder_18); return; }
    if(strcmp(name, "ft_mono_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_folder_20); return; }
    if(strcmp(name, "ft_mono_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_folder_40); return; }
    if(strcmp(name, "ft_mono_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_font_18); return; }
    if(strcmp(name, "ft_mono_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_font_20); return; }
    if(strcmp(name, "ft_mono_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_font_40); return; }
    if(strcmp(name, "ft_mono_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_generic_18); return; }
    if(strcmp(name, "ft_mono_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_generic_20); return; }
    if(strcmp(name, "ft_mono_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_generic_40); return; }
    if(strcmp(name, "ft_mono_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_image_18); return; }
    if(strcmp(name, "ft_mono_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_image_20); return; }
    if(strcmp(name, "ft_mono_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_image_40); return; }
    if(strcmp(name, "ft_mono_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_markdown_18); return; }
    if(strcmp(name, "ft_mono_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_markdown_20); return; }
    if(strcmp(name, "ft_mono_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_markdown_40); return; }
    if(strcmp(name, "ft_mono_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_pdf_18); return; }
    if(strcmp(name, "ft_mono_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_pdf_20); return; }
    if(strcmp(name, "ft_mono_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_pdf_40); return; }
    if(strcmp(name, "ft_mono_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_powerpoint_18); return; }
    if(strcmp(name, "ft_mono_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_powerpoint_20); return; }
    if(strcmp(name, "ft_mono_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_powerpoint_40); return; }
    if(strcmp(name, "ft_mono_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_text_18); return; }
    if(strcmp(name, "ft_mono_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_text_20); return; }
    if(strcmp(name, "ft_mono_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_text_40); return; }
    if(strcmp(name, "ft_mono_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_video_18); return; }
    if(strcmp(name, "ft_mono_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_video_20); return; }
    if(strcmp(name, "ft_mono_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_video_40); return; }
    if(strcmp(name, "ft_mono_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_word_18); return; }
    if(strcmp(name, "ft_mono_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_word_20); return; }
    if(strcmp(name, "ft_mono_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_word_40); return; }
    if(strcmp(name, "ft_neon_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_archive_18); return; }
    if(strcmp(name, "ft_neon_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_archive_20); return; }
    if(strcmp(name, "ft_neon_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_archive_40); return; }
    if(strcmp(name, "ft_neon_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_audio_18); return; }
    if(strcmp(name, "ft_neon_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_audio_20); return; }
    if(strcmp(name, "ft_neon_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_audio_40); return; }
    if(strcmp(name, "ft_neon_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_code_18); return; }
    if(strcmp(name, "ft_neon_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_code_20); return; }
    if(strcmp(name, "ft_neon_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_code_40); return; }
    if(strcmp(name, "ft_neon_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_database_18); return; }
    if(strcmp(name, "ft_neon_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_database_20); return; }
    if(strcmp(name, "ft_neon_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_database_40); return; }
    if(strcmp(name, "ft_neon_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_disc_18); return; }
    if(strcmp(name, "ft_neon_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_disc_20); return; }
    if(strcmp(name, "ft_neon_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_disc_40); return; }
    if(strcmp(name, "ft_neon_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_excel_18); return; }
    if(strcmp(name, "ft_neon_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_excel_20); return; }
    if(strcmp(name, "ft_neon_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_excel_40); return; }
    if(strcmp(name, "ft_neon_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_exec_18); return; }
    if(strcmp(name, "ft_neon_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_exec_20); return; }
    if(strcmp(name, "ft_neon_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_exec_40); return; }
    if(strcmp(name, "ft_neon_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_folder_18); return; }
    if(strcmp(name, "ft_neon_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_folder_20); return; }
    if(strcmp(name, "ft_neon_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_folder_40); return; }
    if(strcmp(name, "ft_neon_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_font_18); return; }
    if(strcmp(name, "ft_neon_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_font_20); return; }
    if(strcmp(name, "ft_neon_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_font_40); return; }
    if(strcmp(name, "ft_neon_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_generic_18); return; }
    if(strcmp(name, "ft_neon_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_generic_20); return; }
    if(strcmp(name, "ft_neon_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_generic_40); return; }
    if(strcmp(name, "ft_neon_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_image_18); return; }
    if(strcmp(name, "ft_neon_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_image_20); return; }
    if(strcmp(name, "ft_neon_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_image_40); return; }
    if(strcmp(name, "ft_neon_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_markdown_18); return; }
    if(strcmp(name, "ft_neon_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_markdown_20); return; }
    if(strcmp(name, "ft_neon_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_markdown_40); return; }
    if(strcmp(name, "ft_neon_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_pdf_18); return; }
    if(strcmp(name, "ft_neon_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_pdf_20); return; }
    if(strcmp(name, "ft_neon_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_pdf_40); return; }
    if(strcmp(name, "ft_neon_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_powerpoint_18); return; }
    if(strcmp(name, "ft_neon_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_powerpoint_20); return; }
    if(strcmp(name, "ft_neon_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_powerpoint_40); return; }
    if(strcmp(name, "ft_neon_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_text_18); return; }
    if(strcmp(name, "ft_neon_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_text_20); return; }
    if(strcmp(name, "ft_neon_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_text_40); return; }
    if(strcmp(name, "ft_neon_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_video_18); return; }
    if(strcmp(name, "ft_neon_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_video_20); return; }
    if(strcmp(name, "ft_neon_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_video_40); return; }
    if(strcmp(name, "ft_neon_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_word_18); return; }
    if(strcmp(name, "ft_neon_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_word_20); return; }
    if(strcmp(name, "ft_neon_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_word_40); return; }
    if(strcmp(name, "ft_ocean_archive_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_archive_18); return; }
    if(strcmp(name, "ft_ocean_archive_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_archive_20); return; }
    if(strcmp(name, "ft_ocean_archive_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_archive_40); return; }
    if(strcmp(name, "ft_ocean_audio_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_audio_18); return; }
    if(strcmp(name, "ft_ocean_audio_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_audio_20); return; }
    if(strcmp(name, "ft_ocean_audio_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_audio_40); return; }
    if(strcmp(name, "ft_ocean_code_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_code_18); return; }
    if(strcmp(name, "ft_ocean_code_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_code_20); return; }
    if(strcmp(name, "ft_ocean_code_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_code_40); return; }
    if(strcmp(name, "ft_ocean_database_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_database_18); return; }
    if(strcmp(name, "ft_ocean_database_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_database_20); return; }
    if(strcmp(name, "ft_ocean_database_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_database_40); return; }
    if(strcmp(name, "ft_ocean_disc_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_disc_18); return; }
    if(strcmp(name, "ft_ocean_disc_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_disc_20); return; }
    if(strcmp(name, "ft_ocean_disc_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_disc_40); return; }
    if(strcmp(name, "ft_ocean_excel_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_excel_18); return; }
    if(strcmp(name, "ft_ocean_excel_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_excel_20); return; }
    if(strcmp(name, "ft_ocean_excel_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_excel_40); return; }
    if(strcmp(name, "ft_ocean_exec_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_exec_18); return; }
    if(strcmp(name, "ft_ocean_exec_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_exec_20); return; }
    if(strcmp(name, "ft_ocean_exec_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_exec_40); return; }
    if(strcmp(name, "ft_ocean_folder_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_folder_18); return; }
    if(strcmp(name, "ft_ocean_folder_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_folder_20); return; }
    if(strcmp(name, "ft_ocean_folder_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_folder_40); return; }
    if(strcmp(name, "ft_ocean_font_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_font_18); return; }
    if(strcmp(name, "ft_ocean_font_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_font_20); return; }
    if(strcmp(name, "ft_ocean_font_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_font_40); return; }
    if(strcmp(name, "ft_ocean_generic_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_generic_18); return; }
    if(strcmp(name, "ft_ocean_generic_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_generic_20); return; }
    if(strcmp(name, "ft_ocean_generic_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_generic_40); return; }
    if(strcmp(name, "ft_ocean_image_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_image_18); return; }
    if(strcmp(name, "ft_ocean_image_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_image_20); return; }
    if(strcmp(name, "ft_ocean_image_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_image_40); return; }
    if(strcmp(name, "ft_ocean_markdown_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_markdown_18); return; }
    if(strcmp(name, "ft_ocean_markdown_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_markdown_20); return; }
    if(strcmp(name, "ft_ocean_markdown_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_markdown_40); return; }
    if(strcmp(name, "ft_ocean_pdf_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_pdf_18); return; }
    if(strcmp(name, "ft_ocean_pdf_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_pdf_20); return; }
    if(strcmp(name, "ft_ocean_pdf_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_pdf_40); return; }
    if(strcmp(name, "ft_ocean_powerpoint_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_powerpoint_18); return; }
    if(strcmp(name, "ft_ocean_powerpoint_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_powerpoint_20); return; }
    if(strcmp(name, "ft_ocean_powerpoint_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_powerpoint_40); return; }
    if(strcmp(name, "ft_ocean_text_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_text_18); return; }
    if(strcmp(name, "ft_ocean_text_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_text_20); return; }
    if(strcmp(name, "ft_ocean_text_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_text_40); return; }
    if(strcmp(name, "ft_ocean_video_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_video_18); return; }
    if(strcmp(name, "ft_ocean_video_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_video_20); return; }
    if(strcmp(name, "ft_ocean_video_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_video_40); return; }
    if(strcmp(name, "ft_ocean_word_18") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_word_18); return; }
    if(strcmp(name, "ft_ocean_word_20") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_word_20); return; }
    if(strcmp(name, "ft_ocean_word_40") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_word_40); return; }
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
    if(strcmp(name, "ft_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_archive_64); return; }
    if(strcmp(name, "ft_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_audio_64); return; }
    if(strcmp(name, "ft_candy_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_archive_64); return; }
    if(strcmp(name, "ft_candy_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_audio_64); return; }
    if(strcmp(name, "ft_candy_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_code_64); return; }
    if(strcmp(name, "ft_candy_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_database_64); return; }
    if(strcmp(name, "ft_candy_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_disc_64); return; }
    if(strcmp(name, "ft_candy_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_excel_64); return; }
    if(strcmp(name, "ft_candy_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_exec_64); return; }
    if(strcmp(name, "ft_candy_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_folder_64); return; }
    if(strcmp(name, "ft_candy_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_font_64); return; }
    if(strcmp(name, "ft_candy_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_generic_64); return; }
    if(strcmp(name, "ft_candy_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_image_64); return; }
    if(strcmp(name, "ft_candy_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_markdown_64); return; }
    if(strcmp(name, "ft_candy_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_pdf_64); return; }
    if(strcmp(name, "ft_candy_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_powerpoint_64); return; }
    if(strcmp(name, "ft_candy_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_text_64); return; }
    if(strcmp(name, "ft_candy_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_video_64); return; }
    if(strcmp(name, "ft_candy_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_candy_word_64); return; }
    if(strcmp(name, "ft_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_code_64); return; }
    if(strcmp(name, "ft_crimson_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_archive_64); return; }
    if(strcmp(name, "ft_crimson_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_audio_64); return; }
    if(strcmp(name, "ft_crimson_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_code_64); return; }
    if(strcmp(name, "ft_crimson_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_database_64); return; }
    if(strcmp(name, "ft_crimson_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_disc_64); return; }
    if(strcmp(name, "ft_crimson_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_excel_64); return; }
    if(strcmp(name, "ft_crimson_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_exec_64); return; }
    if(strcmp(name, "ft_crimson_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_folder_64); return; }
    if(strcmp(name, "ft_crimson_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_font_64); return; }
    if(strcmp(name, "ft_crimson_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_generic_64); return; }
    if(strcmp(name, "ft_crimson_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_image_64); return; }
    if(strcmp(name, "ft_crimson_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_markdown_64); return; }
    if(strcmp(name, "ft_crimson_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_pdf_64); return; }
    if(strcmp(name, "ft_crimson_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_powerpoint_64); return; }
    if(strcmp(name, "ft_crimson_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_text_64); return; }
    if(strcmp(name, "ft_crimson_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_video_64); return; }
    if(strcmp(name, "ft_crimson_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_crimson_word_64); return; }
    if(strcmp(name, "ft_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_database_64); return; }
    if(strcmp(name, "ft_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_disc_64); return; }
    if(strcmp(name, "ft_dusk_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_archive_64); return; }
    if(strcmp(name, "ft_dusk_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_audio_64); return; }
    if(strcmp(name, "ft_dusk_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_code_64); return; }
    if(strcmp(name, "ft_dusk_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_database_64); return; }
    if(strcmp(name, "ft_dusk_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_disc_64); return; }
    if(strcmp(name, "ft_dusk_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_excel_64); return; }
    if(strcmp(name, "ft_dusk_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_exec_64); return; }
    if(strcmp(name, "ft_dusk_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_folder_64); return; }
    if(strcmp(name, "ft_dusk_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_font_64); return; }
    if(strcmp(name, "ft_dusk_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_generic_64); return; }
    if(strcmp(name, "ft_dusk_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_image_64); return; }
    if(strcmp(name, "ft_dusk_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_markdown_64); return; }
    if(strcmp(name, "ft_dusk_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_pdf_64); return; }
    if(strcmp(name, "ft_dusk_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_powerpoint_64); return; }
    if(strcmp(name, "ft_dusk_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_text_64); return; }
    if(strcmp(name, "ft_dusk_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_video_64); return; }
    if(strcmp(name, "ft_dusk_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_dusk_word_64); return; }
    if(strcmp(name, "ft_ember_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_archive_64); return; }
    if(strcmp(name, "ft_ember_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_audio_64); return; }
    if(strcmp(name, "ft_ember_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_code_64); return; }
    if(strcmp(name, "ft_ember_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_database_64); return; }
    if(strcmp(name, "ft_ember_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_disc_64); return; }
    if(strcmp(name, "ft_ember_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_excel_64); return; }
    if(strcmp(name, "ft_ember_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_exec_64); return; }
    if(strcmp(name, "ft_ember_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_folder_64); return; }
    if(strcmp(name, "ft_ember_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_font_64); return; }
    if(strcmp(name, "ft_ember_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_generic_64); return; }
    if(strcmp(name, "ft_ember_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_image_64); return; }
    if(strcmp(name, "ft_ember_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_markdown_64); return; }
    if(strcmp(name, "ft_ember_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_pdf_64); return; }
    if(strcmp(name, "ft_ember_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_powerpoint_64); return; }
    if(strcmp(name, "ft_ember_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_text_64); return; }
    if(strcmp(name, "ft_ember_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_video_64); return; }
    if(strcmp(name, "ft_ember_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ember_word_64); return; }
    if(strcmp(name, "ft_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_excel_64); return; }
    if(strcmp(name, "ft_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_exec_64); return; }
    if(strcmp(name, "ft_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_64); return; }
    if(strcmp(name, "ft_folder_open_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_folder_open_64); return; }
    if(strcmp(name, "ft_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_font_64); return; }
    if(strcmp(name, "ft_forest_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_archive_64); return; }
    if(strcmp(name, "ft_forest_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_audio_64); return; }
    if(strcmp(name, "ft_forest_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_code_64); return; }
    if(strcmp(name, "ft_forest_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_database_64); return; }
    if(strcmp(name, "ft_forest_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_disc_64); return; }
    if(strcmp(name, "ft_forest_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_excel_64); return; }
    if(strcmp(name, "ft_forest_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_exec_64); return; }
    if(strcmp(name, "ft_forest_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_folder_64); return; }
    if(strcmp(name, "ft_forest_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_font_64); return; }
    if(strcmp(name, "ft_forest_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_generic_64); return; }
    if(strcmp(name, "ft_forest_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_image_64); return; }
    if(strcmp(name, "ft_forest_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_markdown_64); return; }
    if(strcmp(name, "ft_forest_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_pdf_64); return; }
    if(strcmp(name, "ft_forest_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_powerpoint_64); return; }
    if(strcmp(name, "ft_forest_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_text_64); return; }
    if(strcmp(name, "ft_forest_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_video_64); return; }
    if(strcmp(name, "ft_forest_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_forest_word_64); return; }
    if(strcmp(name, "ft_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_generic_64); return; }
    if(strcmp(name, "ft_grape_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_archive_64); return; }
    if(strcmp(name, "ft_grape_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_audio_64); return; }
    if(strcmp(name, "ft_grape_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_code_64); return; }
    if(strcmp(name, "ft_grape_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_database_64); return; }
    if(strcmp(name, "ft_grape_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_disc_64); return; }
    if(strcmp(name, "ft_grape_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_excel_64); return; }
    if(strcmp(name, "ft_grape_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_exec_64); return; }
    if(strcmp(name, "ft_grape_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_folder_64); return; }
    if(strcmp(name, "ft_grape_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_font_64); return; }
    if(strcmp(name, "ft_grape_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_generic_64); return; }
    if(strcmp(name, "ft_grape_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_image_64); return; }
    if(strcmp(name, "ft_grape_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_markdown_64); return; }
    if(strcmp(name, "ft_grape_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_pdf_64); return; }
    if(strcmp(name, "ft_grape_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_powerpoint_64); return; }
    if(strcmp(name, "ft_grape_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_text_64); return; }
    if(strcmp(name, "ft_grape_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_video_64); return; }
    if(strcmp(name, "ft_grape_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_grape_word_64); return; }
    if(strcmp(name, "ft_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_image_64); return; }
    if(strcmp(name, "ft_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_markdown_64); return; }
    if(strcmp(name, "ft_mono_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_archive_64); return; }
    if(strcmp(name, "ft_mono_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_audio_64); return; }
    if(strcmp(name, "ft_mono_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_code_64); return; }
    if(strcmp(name, "ft_mono_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_database_64); return; }
    if(strcmp(name, "ft_mono_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_disc_64); return; }
    if(strcmp(name, "ft_mono_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_excel_64); return; }
    if(strcmp(name, "ft_mono_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_exec_64); return; }
    if(strcmp(name, "ft_mono_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_folder_64); return; }
    if(strcmp(name, "ft_mono_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_font_64); return; }
    if(strcmp(name, "ft_mono_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_generic_64); return; }
    if(strcmp(name, "ft_mono_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_image_64); return; }
    if(strcmp(name, "ft_mono_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_markdown_64); return; }
    if(strcmp(name, "ft_mono_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_pdf_64); return; }
    if(strcmp(name, "ft_mono_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_powerpoint_64); return; }
    if(strcmp(name, "ft_mono_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_text_64); return; }
    if(strcmp(name, "ft_mono_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_video_64); return; }
    if(strcmp(name, "ft_mono_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_mono_word_64); return; }
    if(strcmp(name, "ft_neon_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_archive_64); return; }
    if(strcmp(name, "ft_neon_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_audio_64); return; }
    if(strcmp(name, "ft_neon_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_code_64); return; }
    if(strcmp(name, "ft_neon_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_database_64); return; }
    if(strcmp(name, "ft_neon_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_disc_64); return; }
    if(strcmp(name, "ft_neon_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_excel_64); return; }
    if(strcmp(name, "ft_neon_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_exec_64); return; }
    if(strcmp(name, "ft_neon_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_folder_64); return; }
    if(strcmp(name, "ft_neon_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_font_64); return; }
    if(strcmp(name, "ft_neon_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_generic_64); return; }
    if(strcmp(name, "ft_neon_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_image_64); return; }
    if(strcmp(name, "ft_neon_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_markdown_64); return; }
    if(strcmp(name, "ft_neon_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_pdf_64); return; }
    if(strcmp(name, "ft_neon_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_powerpoint_64); return; }
    if(strcmp(name, "ft_neon_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_text_64); return; }
    if(strcmp(name, "ft_neon_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_video_64); return; }
    if(strcmp(name, "ft_neon_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_neon_word_64); return; }
    if(strcmp(name, "ft_ocean_archive_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_archive_64); return; }
    if(strcmp(name, "ft_ocean_audio_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_audio_64); return; }
    if(strcmp(name, "ft_ocean_code_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_code_64); return; }
    if(strcmp(name, "ft_ocean_database_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_database_64); return; }
    if(strcmp(name, "ft_ocean_disc_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_disc_64); return; }
    if(strcmp(name, "ft_ocean_excel_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_excel_64); return; }
    if(strcmp(name, "ft_ocean_exec_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_exec_64); return; }
    if(strcmp(name, "ft_ocean_folder_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_folder_64); return; }
    if(strcmp(name, "ft_ocean_font_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_font_64); return; }
    if(strcmp(name, "ft_ocean_generic_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_generic_64); return; }
    if(strcmp(name, "ft_ocean_image_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_image_64); return; }
    if(strcmp(name, "ft_ocean_markdown_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_markdown_64); return; }
    if(strcmp(name, "ft_ocean_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_pdf_64); return; }
    if(strcmp(name, "ft_ocean_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_powerpoint_64); return; }
    if(strcmp(name, "ft_ocean_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_text_64); return; }
    if(strcmp(name, "ft_ocean_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_video_64); return; }
    if(strcmp(name, "ft_ocean_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_ocean_word_64); return; }
    if(strcmp(name, "ft_pdf_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_pdf_64); return; }
    if(strcmp(name, "ft_powerpoint_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_powerpoint_64); return; }
    if(strcmp(name, "ft_text_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_text_64); return; }
    if(strcmp(name, "ft_video_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_video_64); return; }
    if(strcmp(name, "ft_word_64") == 0) { lv_image_set_src((lv_obj_t *)obj, &ft_word_64); return; }
}

int sucuri_clipboard_set_text(const char *text)
{
    if(text == NULL) return 0;
    if(SDL_WasInit(SDL_INIT_VIDEO) == 0) return 0;
    return SDL_SetClipboardText(text) == 0 ? 1 : 0;
}

char *sucuri_clipboard_get_text(void)
{
    if(SDL_WasInit(SDL_INIT_VIDEO) == 0) return NULL;
    char *src = SDL_GetClipboardText();
    if(src == NULL) return NULL;
    size_t len = strlen(src);
    char *out = (char *)malloc(len + 1);
    if(out != NULL) memcpy(out, src, len + 1);
    SDL_free(src);
    return out;
}

void sucuri_clipboard_free_text(char *text)
{
    if(text != NULL) free(text);
}

int sucuri_dropdown_is_open(void *obj)
{
    if(obj == NULL) return 0;
    return lv_dropdown_is_open((lv_obj_t *)obj) ? 1 : 0;
}

void *sucuri_dropdown_get_list(void *obj)
{
    if(obj == NULL) return NULL;
    return (void *)lv_dropdown_get_list((lv_obj_t *)obj);
}

void sucuri_obj_set_image_tint(void *obj, unsigned int rgb, int opa)
{
    if(obj == NULL) return;
    if(opa <= 0) {
        lv_obj_set_style_image_recolor_opa((lv_obj_t *)obj, LV_OPA_TRANSP, LV_PART_MAIN | LV_STATE_DEFAULT);
        return;
    }
    lv_obj_set_style_image_recolor((lv_obj_t *)obj, lv_color_hex(rgb), LV_PART_MAIN | LV_STATE_DEFAULT);
    lv_obj_set_style_image_recolor_opa((lv_obj_t *)obj, (lv_opa_t)opa, LV_PART_MAIN | LV_STATE_DEFAULT);
}

void sucuri_obj_set_opa(void *obj, int opa)
{
    if(obj == NULL) return;
    if(opa < 0) opa = 0;
    if(opa > 255) opa = 255;
    lv_obj_set_style_opa((lv_obj_t *)obj, (lv_opa_t)opa, LV_PART_MAIN | LV_STATE_DEFAULT);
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
    int ndisp = SDL_GetNumVideoDisplays();
    bool on_screen = false;
    SDL_Rect fallback = {0, 0, 0, 0};
    for(int i = 0; i < ndisp; ++i) {
        SDL_Rect b;
        SDL_zero(b);
        if(SDL_GetDisplayUsableBounds(i, &b) != 0 || b.w <= 0 || b.h <= 0) continue;
        if(i == 0) fallback = b;
        if(x + w > b.x + 64 && x < b.x + b.w - 64 &&
           y + h > b.y + 32 && y < b.y + b.h - 32) {
            on_screen = true;
            break;
        }
    }
    if(!on_screen && fallback.w > 0 && fallback.h > 0) {
        if(w > fallback.w) w = fallback.w;
        if(h > fallback.h) h = fallback.h;
        x = fallback.x;
        y = fallback.y;
    }
    SDL_SetWindowSize(g_window, w, h);
    SDL_SetWindowPosition(g_window, x, y);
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

/* ---------- Generic focus / keyboard / touch helpers ---------- */

static bool sucuri_obj_effectively_hidden(const lv_obj_t *obj)
{
    for(const lv_obj_t *p = obj; p != NULL; p = lv_obj_get_parent(p)) {
        if(lv_obj_is_hidden(p)) return true;
    }
    return false;
}

static bool sucuri_obj_focusable_internal(const lv_obj_t *obj)
{
    if(obj == NULL) return false;
    if(sucuri_obj_effectively_hidden(obj)) return false;
    if(lv_obj_has_state(obj, LV_STATE_DISABLED)) return false;
    if(lv_obj_check_type(obj, &lv_textarea_class)) return true;
    if(lv_obj_is_scroll_on_focus(obj)) return true;
    return false;
}

static void sucuri_collect_focusable(lv_obj_t *obj, lv_obj_t **out, int *count, int cap)
{
    if(obj == NULL || *count >= cap) return;
    if(sucuri_obj_focusable_internal(obj)) out[(*count)++] = obj;
    uint32_t n = lv_obj_get_child_count(obj);
    for(uint32_t i = 0; i < n && *count < cap; ++i) {
        sucuri_collect_focusable(lv_obj_get_child(obj, (int32_t)i), out, count, cap);
    }
}

int sucuri_obj_is_editable(void *obj)
{
    if(obj == NULL) return 0;
    return lv_obj_check_type((lv_obj_t *)obj, &lv_textarea_class) ? 1 : 0;
}

int sucuri_obj_is_focusable(void *obj)
{
    return sucuri_obj_focusable_internal((lv_obj_t *)obj) ? 1 : 0;
}

void *sucuri_find_focusable(void *root, void *current, int backwards)
{
    if(root == NULL) return NULL;
    lv_obj_t *items[512];
    int count = 0;
    sucuri_collect_focusable((lv_obj_t *)root, items, &count, 512);
    if(count == 0) return NULL;
    int idx = -1;
    if(current != NULL) {
        for(int i = 0; i < count; ++i) {
            if(items[i] == (lv_obj_t *)current) {
                idx = i;
                break;
            }
        }
    }
    if(idx < 0) return backwards ? items[count - 1] : items[0];
    int next = backwards ? (idx - 1 + count) % count : (idx + 1) % count;
    return items[next];
}

void *sucuri_find_first_editable(void *root)
{
    if(root == NULL) return NULL;
    lv_obj_t *items[512];
    int count = 0;
    sucuri_collect_focusable((lv_obj_t *)root, items, &count, 512);
    for(int i = 0; i < count; ++i) {
        if(lv_obj_check_type(items[i], &lv_textarea_class)) return items[i];
    }
    return NULL;
}

void *sucuri_find_last_focusable(void *root)
{
    return sucuri_find_focusable(root, NULL, 1);
}

void sucuri_obj_set_focused(void *obj, int focused)
{
    if(obj == NULL) return;
    lv_obj_t *o = (lv_obj_t *)obj;
    if(focused) {
        lv_obj_add_state(o, LV_STATE_FOCUSED);
        if(lv_obj_is_scroll_on_focus(o)) {
            lv_obj_update_layout(o);
            lv_obj_scroll_to_view_recursive(o, LV_ANIM_OFF);
        }
    }
    else {
        lv_obj_remove_state(o, LV_STATE_FOCUSED);
    }
}

void sucuri_obj_scroll_to_view(void *obj)
{
    if(obj == NULL) return;
    lv_obj_t *o = (lv_obj_t *)obj;
    lv_obj_t *scr = lv_obj_get_screen(o);
    if(scr != NULL) lv_obj_update_layout(scr);
    else lv_obj_update_layout(o);
    lv_obj_scroll_to_view_recursive(o, LV_ANIM_OFF);
}

int sucuri_scroll_at(void *root, int x, int y, int dx, int dy)
{
    if(root == NULL || (dx == 0 && dy == 0)) return 0;
    lv_point_t pt;
    pt.x = (int32_t)x;
    pt.y = (int32_t)y;
    lv_obj_t *target = lv_indev_search_obj((lv_obj_t *)root, &pt);
    for(lv_obj_t *o = target; o != NULL; o = lv_obj_get_parent(o)) {
        lv_dir_t dir = lv_obj_get_scroll_dir(o);
        bool can_v = (dir & LV_DIR_VER) != 0;
        bool can_h = (dir & LV_DIR_HOR) != 0;
        if(dy != 0 && can_v) {
            int32_t avail = dy < 0 ? lv_obj_get_scroll_bottom(o) : lv_obj_get_scroll_top(o);
            if(avail > 0) {
                lv_obj_scroll_by_bounded(o, 0, dy, LV_ANIM_OFF);
                return 1;
            }
        }
        if(dx != 0 && can_h) {
            int32_t avail = dx < 0 ? lv_obj_get_scroll_right(o) : lv_obj_get_scroll_left(o);
            if(avail > 0) {
                lv_obj_scroll_by_bounded(o, dx, 0, LV_ANIM_OFF);
                return 1;
            }
        }
    }
    return 0;
}

void sucuri_obj_send_clicked(void *obj)
{
    if(obj == NULL) return;
    lv_obj_t *o = (lv_obj_t *)obj;
    if(lv_obj_has_state(o, LV_STATE_DISABLED)) return;
    lv_obj_send_event(o, LV_EVENT_CLICKED, NULL);
}

void sucuri_obj_send_value_changed(void *obj)
{
    if(obj == NULL) return;
    lv_obj_send_event((lv_obj_t *)obj, LV_EVENT_VALUE_CHANGED, NULL);
}

int sucuri_obj_activate(void *obj)
{
    if(obj == NULL) return 0;
    lv_obj_t *o = (lv_obj_t *)obj;
    if(lv_obj_has_state(o, LV_STATE_DISABLED)) return 1;
    if(lv_obj_is_checkable(o)) {
        bool checked = lv_obj_has_state(o, LV_STATE_CHECKED);
        if(checked) lv_obj_remove_state(o, LV_STATE_CHECKED);
        else lv_obj_add_state(o, LV_STATE_CHECKED);
        lv_obj_send_event(o, LV_EVENT_VALUE_CHANGED, NULL);
        return 1;
    }
    lv_obj_send_event(o, LV_EVENT_CLICKED, NULL);
    return 1;
}

int sucuri_obj_adjust(void *obj, int delta)
{
    if(obj == NULL || delta == 0) return 0;
    lv_obj_t *o = (lv_obj_t *)obj;
    if(lv_obj_has_state(o, LV_STATE_DISABLED)) return 1;
    if(lv_obj_check_type(o, &lv_slider_class)) {
        int32_t cur = lv_slider_get_value(o);
        lv_slider_set_value(o, cur + delta, LV_ANIM_OFF);
        lv_obj_send_event(o, LV_EVENT_VALUE_CHANGED, NULL);
        return 1;
    }
    if(lv_obj_check_type(o, &lv_dropdown_class)) {
        int32_t cur = (int32_t)lv_dropdown_get_selected(o);
        int32_t max = (int32_t)lv_dropdown_get_option_count(o) - 1;
        int32_t next = cur + delta;
        if(next < 0) next = 0;
        if(next > max) next = max;
        if(next != cur) {
            lv_dropdown_set_selected(o, (uint32_t)next);
            lv_obj_send_event(o, LV_EVENT_VALUE_CHANGED, NULL);
        }
        return 1;
    }
    if(lv_obj_check_type(o, &lv_spinbox_class)) {
        lv_spinbox_set_value(o, lv_spinbox_get_value(o) + delta);
        lv_obj_send_event(o, LV_EVENT_VALUE_CHANGED, NULL);
        return 1;
    }
    return 0;
}

int sucuri_textarea_cursor_pos(void *obj)
{
    if(obj == NULL || !lv_obj_check_type((lv_obj_t *)obj, &lv_textarea_class)) return 0;
    return (int)lv_textarea_get_cursor_pos((lv_obj_t *)obj);
}

void sucuri_textarea_set_cursor_pos(void *obj, int pos)
{
    if(obj == NULL || !lv_obj_check_type((lv_obj_t *)obj, &lv_textarea_class)) return;
    if(pos < 0) pos = 0;
    lv_textarea_set_cursor_pos((lv_obj_t *)obj, (int32_t)pos);
}

void sucuri_textarea_set_visual_selection(void *obj, int start, int end)
{
    if(obj == NULL || !lv_obj_check_type((lv_obj_t *)obj, &lv_textarea_class)) return;
    lv_obj_t *ta = (lv_obj_t *)obj;
    lv_obj_t *label = lv_textarea_get_label(ta);
    if(label == NULL) return;
    if(start < 0 || end < 0 || start == end) {
        lv_textarea_clear_selection(ta);
        return;
    }
    if(start > end) {
        int tmp = start;
        start = end;
        end = tmp;
    }
    lv_label_set_text_selection_start(label, (uint32_t)start);
    lv_label_set_text_selection_end(label, (uint32_t)end);
    lv_obj_invalidate(ta);
}

int sucuri_obj_get_scroll_y(void *obj)
{
    if(obj == NULL) return 0;
    return (int)lv_obj_get_scroll_y((lv_obj_t *)obj);
}

int sucuri_obj_get_scroll_x(void *obj)
{
    if(obj == NULL) return 0;
    return (int)lv_obj_get_scroll_x((lv_obj_t *)obj);
}

void sucuri_window_set_icon(int dark)
{
    if(g_window == NULL) return;
    const lv_image_dsc_t *dsc = dark ? &app_icon_dark_64 : &app_icon_light_64;
    if(dsc == NULL || dsc->data == NULL || dsc->header.w <= 0 || dsc->header.h <= 0) return;
    SDL_Surface *surf = SDL_CreateRGBSurfaceWithFormatFrom(
        (void *)dsc->data, dsc->header.w, dsc->header.h, 32, dsc->header.stride,
        SDL_PIXELFORMAT_ARGB8888);
    if(surf == NULL) return;
    SDL_SetWindowIcon(g_window, surf);
    SDL_FreeSurface(surf);
}

const char *sucuri_obj_name(void *obj)
{
    if(obj == NULL) return "";
    const char *name = lv_obj_get_name((lv_obj_t *)obj);
    return name != NULL ? name : "";
}

int sucuri_obj_is_button(void *obj)
{
    if(obj == NULL) return 0;
    return lv_obj_check_type((lv_obj_t *)obj, &lv_button_class) ? 1 : 0;
}

static bool sucuri_text_is_icon(const char *txt)
{
    if(txt == NULL || txt[0] == '\0') return false;
    unsigned char c = (unsigned char)txt[0];
    /* Lucide glyphs live in the BMP private-use area (UTF-8 0xEE/0xEF). */
    return c == 0xEE || c == 0xEF;
}

static const char *sucuri_find_label_text(lv_obj_t *obj, int depth)
{
    if(obj == NULL || depth > 8) return NULL;
    uint32_t n = lv_obj_get_child_count(obj);
    for(uint32_t i = 0; i < n; ++i) {
        lv_obj_t *child = lv_obj_get_child(obj, (int32_t)i);
        if(child == NULL || lv_obj_is_hidden(child)) continue;
        if(lv_obj_check_type(child, &lv_label_class)) {
            const char *txt = lv_label_get_text(child);
            if(txt != NULL && txt[0] != '\0' && !sucuri_text_is_icon(txt)) return txt;
        }
        const char *nested = sucuri_find_label_text(child, depth + 1);
        if(nested != NULL && nested[0] != '\0') return nested;
    }
    return NULL;
}

const char *sucuri_obj_label_text(void *obj)
{
    if(obj == NULL) return "";
    const char *txt = sucuri_find_label_text((lv_obj_t *)obj, 0);
    return txt != NULL ? txt : "";
}

const char *sucuri_translate_text(const char *text)
{
    if(text == NULL) return "";
    if(strncmp(text, "t:", 2) == 0) text += 2;
    if(text[0] == '\0') return "";
    const char *tr = lv_translation_get(text);
    return (tr != NULL && tr[0] != '\0') ? tr : text;
}

void sucuri_obj_set_clickable(void *obj, int enabled)
{
    if(obj != NULL) lv_obj_set_clickable((lv_obj_t *)obj, enabled != 0);
}

void sucuri_obj_set_scrollable(void *obj, int enabled)
{
    if(obj != NULL) lv_obj_set_scrollable((lv_obj_t *)obj, enabled != 0);
}

void sucuri_obj_apply_style_class(void *obj, const char *name)
{
    if(obj != NULL && name != NULL) ui_apply_style_class((lv_obj_t *)obj, name);
}

void sucuri_obj_remove_style_class(void *obj, const char *name)
{
    if(obj != NULL && name != NULL) ui_remove_style_class((lv_obj_t *)obj, name);
}

void sucuri_obj_scroll_by(void *obj, int dx, int dy)
{
    if(obj != NULL) lv_obj_scroll_by_bounded((lv_obj_t *)obj, (int32_t)dx, (int32_t)dy, LV_ANIM_OFF);
}

void sucuri_set_pointer_capture(int enabled)
{
    g_pointer_capture = enabled != 0 ? 1 : 0;
}

void sucuri_indev_reset_pointer(void)
{
    if(g_mouse_indev != NULL) lv_indev_reset(g_mouse_indev, NULL);
}

int sucuri_current_mods(void)
{
    if(g_headless) return 0;
    return (int)SDL_GetModState();
}
