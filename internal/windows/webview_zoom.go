package windows

// This file has no build constraint: the Windows ARM64 CSS-compensated
// WebView2 zoom state machine is plain Go, tested on every platform.

import "cmp"

// scriptZoomState tracks effective page zoom on Windows ARM64, where
// ICoreWebView2Controller::put_ZoomFactor cannot be called through Go's
// syscall ABI and SetZoom compensates for the controller's userZoom via
// document.documentElement.style.zoom = zoom / userZoom.
type scriptZoomState struct {
	zoom       float64 // effective target zoom (0 means 1)
	userZoom   float64 // last observed controller ZoomFactor (0 means 1)
	navigating bool    // navigation in flight until navigationCompleted
	appZoomSet bool    // SetZoom target differs from controller or was explicitly set
}

// current returns the effective target zoom (default 1).
func (z *scriptZoomState) current() float64 { return cmp.Or(z.zoom, 1) }

// controller returns the last observed controller ZoomFactor (default 1).
func (z *scriptZoomState) controller() float64 { return cmp.Or(z.userZoom, 1) }

// cssZoom returns the CSS style.zoom multiplier needed over the current
// controller zoom to display at the target zoom.
func (z *scriptZoomState) cssZoom() float64 { return z.current() / z.controller() }

// setZoom records an explicit SetZoom(f) target and returns the CSS
// style.zoom multiplier to apply to the current document.
func (z *scriptZoomState) setZoom(f float64) float64 {
	z.zoom = f
	z.appZoomSet = true
	return z.cssZoom()
}

// beginNavigation marks that a navigation is starting (LoadURL, LoadHTML, or
// NavigationStarting). Until navigationCompleted runs, controller zoom
// resets caused by WebView2 switching origins must not scale z.zoom by the
// previous document's CSS compensation factor.
func (z *scriptZoomState) beginNavigation() {
	z.navigating = true
}

// cancelNavigation clears the in-flight navigation flag when a navigation
// fails to start or is cancelled by WillNavigate, unless another navigation
// is still active or queued.
func (z *scriptZoomState) cancelNavigation(hasOtherNav bool) {
	if !hasOtherNav {
		z.navigating = false
	}
}

// controllerZoomChanged processes a WebView2 ZoomFactorChanged callback with
// controller zoom f, returning true if the effective page zoom changed and
// ZoomChanged should be notified.
func (z *scriptZoomState) controllerZoomChanged(f float64) bool {
	old := z.controller()
	if f <= 0 || f == old {
		return false
	}
	cur := z.current()
	z.userZoom = f
	if z.navigating {
		// WebView2 resets or restores per-origin controller ZoomFactor while
		// navigating to a new document, which starts without the old
		// document's CSS compensation zoom. Never multiply f/old into z.zoom:
		// preserve an explicit app zoom target (e.g. SetZoom(1.0) before
		// switching items), or otherwise adopt the new origin's zoom f.
		if z.appZoomSet {
			return false
		}
		z.zoom = f
		return z.zoom != cur
	}
	// Same loaded document: its existing CSS zoom (cur / old) stays in place,
	// so effective zoom scales by f / old.
	z.zoom = cur * (f / old)
	z.appZoomSet = false
	return z.zoom != cur
}

// navigationCompleted finishes a navigation. When success is true and the
// new document's controller zoom differs from the target zoom, needCSS is
// true and css is the document.documentElement.style.zoom value to apply.
func (z *scriptZoomState) navigationCompleted(success bool) (css float64, needCSS bool) {
	z.navigating = false
	if !success {
		return 1, false
	}
	cur := z.current()
	ctrl := z.controller()
	if cur != ctrl {
		return cur / ctrl, true
	}
	z.appZoomSet = false
	return 1, false
}
