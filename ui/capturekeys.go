package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// keyCapture is an element taking the window's keys first (CaptureKeys).
type keyCapture struct {
	el Element
	fn func(KeyEvent) bool
}

// CaptureKeys makes the element take the keys pressed in its window
// before anything else while it shows: fn sees each key first — before
// the element with the focus and those around it, the overlays'
// shortcuts, Escape closing the layer on top (a dialog, a popover), the
// window's shortcuts and, on a Mac, the key equivalents of the menus —,
// and a key it reports taken goes nowhere else. It is a shortcut
// recorder's, listening for new keys in a dialog: Escape cancels the
// recording and leaves the dialog open, wherever the focus is; a key it
// leaves, as Tab, goes on as if there were no capture. The keys no
// shortcut can name (a modifier alone, RawKeyPressed) reach fn too.
//
// The last element made so that shows takes the keys; an element not
// shown, inert, going away or disabled takes none. It lasts as long as
// the element, as OverlayShortcut does: make it only while listening.
//
//	if recording {
//		caps.CaptureKeys(func(k ui.KeyEvent) bool {
//			if k.Key == ui.KeyEscape && k.Mods == 0 {
//				stop()
//				return true
//			}
//			return record(k)
//		})
//	}
func (el Element) CaptureKeys(fn func(KeyEvent) bool) Element {
	id := el.node()
	if id == 0 || fn == nil {
		return el
	}
	e := el.c.e
	st := e.more()
	kc := &keyCapture{el, fn}
	st.captures = append(st.captures, kc)
	e.syncKeyCapture()
	reactive.OnCleanup(func() {
		st.captures = slices.DeleteFunc(st.captures, func(o *keyCapture) bool { return o == kc })
		e.syncKeyCapture()
	})
	return el
}

// captureKey gives k to the element capturing keys, the last made that
// shows, and reports whether it took it.
func (e *engine) captureKey(k KeyEvent) bool {
	st, _ := e.inputs.(*inputState)
	if st == nil || len(st.captures) == 0 {
		return false
	}
	for i := len(st.captures) - 1; i >= 0; i-- {
		kc := st.captures[i]
		id := kc.el.node()
		if id == 0 || !e.shown(id) || e.inertTree(id) || e.inert(id) || e.goingAway(id) || e.disabledIn(id, 0) {
			continue
		}
		took := false
		e.repeat = k.Repeat
		e.handle(func() { took = kc.fn(k) })
		e.repeat = false
		return took
	}
	return false
}

// syncKeyCapture asks the window's host for the keys before the menus
// (the native capture a ShortcutRecorder uses) while an element captures
// keys or a shortcut recorder records, and gives them back after.
func (e *engine) syncKeyCapture() {
	on := false
	if w, _ := e.recorder.(*recorderWindow); w != nil && w.active != nil {
		on = true
	}
	if st, _ := e.inputs.(*inputState); st != nil && len(st.captures) > 0 {
		on = true
	}
	if on == e.keysCaptured {
		return
	}
	e.keysCaptured = on
	if h, ok := e.host.(keyCaptureHost); ok {
		h.captureKeys(on)
	}
}
