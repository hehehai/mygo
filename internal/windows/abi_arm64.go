//go:build windows

package windows

import (
	"strconv"
	"unsafe"
)

// On ARM64, structs of up to 16 bytes are passed in registers.
func putBounds(controller uintptr, r rect) {
	comCall(controller, ctlPutBounds,
		uintptr(uint32(r.Left))|uintptr(uint32(r.Top))<<32,
		uintptr(uint32(r.Right))|uintptr(uint32(r.Bottom))<<32)
}

// putZoomCSS applies a CSS style.zoom multiplier to the current document.
func putZoomCSS(w *window, css float64) {
	w.Eval("document.documentElement.style.zoom=" + strconv.FormatFloat(css, 'f', -1, 64))
}

// Go's Windows ARM64 calls do not set the floating point registers, which
// ICoreWebView2Controller::put_ZoomFactor reads: zoom with CSS instead,
// over the controller's zoom, which the user's Ctrl+wheel sets, so that
// the page shows at f in all.
func putZoom(w *window, f float64) {
	if w.scriptZoom.current() != f {
		w.scriptZoom.setZoom(f)
	}
	putZoomCSS(w, w.scriptZoom.cssZoom())
}

const zoomByScript = true

// userZoomed takes the controller's zoom, which only the user changes
// here (Ctrl+wheel), or WebView2 as the page navigates to another site,
// after it changed, and reports whether it is new.
func (w *window) userZoomed() bool {
	var f float64
	comCall(w.controller, ctlGetZoomFactor, uintptr(unsafe.Pointer(&f)))
	if !w.scriptZoom.controllerZoomChanged(f) {
		return false
	}
	w.zoom = w.scriptZoom.current()
	return true
}
