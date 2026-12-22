package main

import "unsafe"

// Obj is an opaque LVGL object pointer. Application logic never constructs
// widgets; it only operates on handles returned by generated C functions.
type Obj = unsafe.Pointer

// ImageDsc is an opaque lv_image_dsc_t pointer owned by the C runtime.
type ImageDsc = unsafe.Pointer

const (
	sdlKindMouse     = 1
	sdlKindKey       = 2
	sdlKindDrop      = 3
	sdlKindMouseMove = 4
	sdlKindText      = 5
	sdlKindTouch     = 6
	sdlKindWheel     = 7
	sdlKindLeave     = 8
)

type uiEvent struct {
	Name   string
	Target Obj
	Mod    int
}

type sdlEvent struct {
	Kind   int
	Button int
	Down   int
	X      int
	Y      int
	Sym    int
	Mod    int
	Path   string
	Text   string
	WheelX int
	WheelY int
}

var (
	uiEventQueue  = make(chan uiEvent, 4096)
	sdlEventQueue = make(chan sdlEvent, 256)
)

func pushUIEvent(ev uiEvent) {
	select {
	case uiEventQueue <- ev:
	default:
	}
}

func pushSDLEvent(ev sdlEvent) {
	select {
	case sdlEventQueue <- ev:
	default:
	}
}
