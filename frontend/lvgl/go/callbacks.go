package main

/*
#cgo CFLAGS: -DLV_CONF_INCLUDE_SIMPLE
#include "lvgl.h"
#include "runtime.h"
*/
import "C"
import "unsafe"

//export sucuri_dispatch_event
func sucuri_dispatch_event(handler *C.char, event *C.lv_event_t) {
	if handler == nil {
		return
	}
	target := C.sucuri_event_target(unsafe.Pointer(event))
	pushUIEvent(uiEvent{Name: C.GoString(handler), Target: target, Mod: CurrentMods()})
}

//export sucuri_go_sdl_mouse
func sucuri_go_sdl_mouse(button, down, x, y, mod C.int) {
	pushSDLEvent(sdlEvent{Kind: sdlKindMouse, Button: int(button), Down: int(down), X: int(x), Y: int(y), Mod: int(mod)})
}

//export sucuri_go_sdl_mouse_move
func sucuri_go_sdl_mouse_move(x, y C.int) {
	pushSDLEvent(sdlEvent{Kind: sdlKindMouseMove, X: int(x), Y: int(y)})
}

//export sucuri_go_sdl_key
func sucuri_go_sdl_key(sym, mod, down C.int) {
	pushSDLEvent(sdlEvent{Kind: sdlKindKey, Sym: int(sym), Mod: int(mod), Down: int(down)})
}

//export sucuri_go_sdl_text
func sucuri_go_sdl_text(text *C.char) {
	if text == nil {
		return
	}
	pushSDLEvent(sdlEvent{Kind: sdlKindText, Text: C.GoString(text)})
}

//export sucuri_go_sdl_drop
func sucuri_go_sdl_drop(path *C.char) {
	if path == nil {
		return
	}
	pushSDLEvent(sdlEvent{Kind: sdlKindDrop, Path: C.GoString(path)})
}

//export sucuri_go_sdl_touch
func sucuri_go_sdl_touch(phase, x, y C.int) {
	pushSDLEvent(sdlEvent{Kind: sdlKindTouch, Down: int(phase), X: int(x), Y: int(y)})
}

//export sucuri_go_sdl_wheel
func sucuri_go_sdl_wheel(dx, dy, x, y, mod C.int) {
	pushSDLEvent(sdlEvent{Kind: sdlKindWheel, WheelX: int(dx), WheelY: int(dy), X: int(x), Y: int(y), Mod: int(mod)})
}

//export sucuri_go_sdl_leave
func sucuri_go_sdl_leave() {
	pushSDLEvent(sdlEvent{Kind: sdlKindLeave})
}
