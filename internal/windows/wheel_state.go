package windows

// This file has no build constraint: the surface's wheel and touchpad
// state machine (sticky precise scroll classification, touchpad pinch
// detection, and synthetic GestureBegan/GestureChanged/GestureEnded
// lifecycle) is plain Go, tested on every platform.

import (
	"math"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

const (
	// wheelDelta is Windows' WHEEL_DELTA: one detent of a notched mouse wheel.
	wheelDelta = 120
	// wheelMkShift is MK_SHIFT in WM_MOUSEWHEEL / WM_MOUSEHWHEEL wParam.
	wheelMkShift = 0x0004
	// wheelMkControl is MK_CONTROL in WM_MOUSEWHEEL / WM_MOUSEHWHEEL wParam.
	wheelMkControl = 0x0008

	// preciseStickyWindow keeps wheel messages classified as precise
	// (touchpad) across occasional ±120 frames from Precision Touchpads or
	// VM trackpad forwarding, so two-finger scrolling does not flip into
	// mouse-wheel easing and drop travel on the next sub-detent frame.
	preciseStickyWindow = 300 * time.Millisecond

	// pinchEndTimeout is how long after the last touchpad pinch wheel
	// message the surface waits before synthesizing GestureEnded and
	// stopping its one-shot timer.
	pinchEndTimeout = 180 * time.Millisecond

	// wheelLineDIPs is the DIP distance scrolled per system wheel line:
	// 33 DIPs × default 3 lines ≈ 100 DIPs per detent, matching browsers.
	wheelLineDIPs = 33
)

// wheelTimerAction tells the surface how to update its one-shot pinch-end
// Win32 timer after processing a wheel message.
type wheelTimerAction uint8

const (
	wheelTimerNone  wheelTimerAction = iota
	wheelTimerReset                  // SetTimer(hwnd, timerPinchEnd, pinchEndTimeout)
	wheelTimerKill                   // KillTimer(hwnd, timerPinchEnd)
)

// wheelResult holds the surface events and timer update produced by a
// single WM_MOUSEWHEEL or WM_MOUSEHWHEEL message.
type wheelResult struct {
	events [2]platform.SurfaceEvent
	n      int
	timer  wheelTimerAction
}

// wheelState tracks per-surface touchpad scroll stickiness and synthetic
// pinch gesture phases. Its zero value is ready to use.
type wheelState struct {
	preciseUntil time.Time

	pinching   bool
	pinchX     float64
	pinchY     float64
	pinchMods  platform.Modifiers
	timerArmed bool
}

// isPinch reports whether a wheel message should be treated as a touchpad
// pinch rather than scrolling.
//
// Windows Precision Touchpads (and VM trackpad forwarders such as VMware
// Fusion) report two-finger pinch as WM_MOUSEWHEEL with MK_CONTROL set in
// wParam while no physical keyboard Ctrl or Shift key is held. Rejecting
// physical Ctrl and Shift catches both fine and ±120 pinch frames without
// hijacking physical Ctrl+Wheel or Ctrl+Shift+Wheel from either notched or
// high-resolution smooth-scroll mice.
func (w *wheelState) isPinch(horizontal bool, delta int16, wParamLow uint16, physicalCtrl bool) bool {
	if horizontal || delta == 0 || wParamLow&wheelMkControl == 0 {
		return false
	}
	if physicalCtrl || wParamLow&wheelMkShift != 0 {
		return false
	}
	return true
}

// handleWheel processes a WM_MOUSEWHEEL (horizontal=false) or
// WM_MOUSEHWHEEL (horizontal=true) message at DIP position (x, y).
//
// device is the message's source (INPUT_MESSAGE_SOURCE's deviceType,
// 0 where Windows does not tell). A mouse's vertical wheel with Shift
// scrolls sideways, as on macOS (AppKit turns it so) and in browsers: DX,
// Shift still in Mods.
func (w *wheelState) handleWheel(now time.Time, horizontal bool, delta int16, wParamLow uint16, physicalCtrl bool, device uint32, x, y float64, lines int, mods platform.Modifiers) wheelResult {
	var res wheelResult
	if delta == 0 {
		if ev, kill, ok := w.endPinch(); ok || kill {
			if ok {
				res.events[res.n] = ev
				res.n++
			}
			if kill {
				res.timer = wheelTimerKill
			}
		}
		return res
	}
	if mods&platform.ModShift != 0 {
		wParamLow |= wheelMkShift
	}
	if w.isPinch(horizontal, delta, wParamLow, physicalCtrl) {
		// Strip ModCtrl on synthetic touchpad pinch events: some touchpad
		// drivers leave a synthesized VK_CONTROL in the thread key state
		// even when no physical Ctrl key is held.
		pinchMods := mods &^ platform.ModCtrl
		phase := platform.GestureChanged
		if !w.pinching {
			phase = platform.GestureBegan
			w.pinching = true
		}
		w.pinchX, w.pinchY, w.pinchMods = x, y, pinchMods
		w.timerArmed = true
		res.events[0] = platform.SurfaceEvent{
			Kind:    platform.PointerZoom,
			X:       x,
			Y:       y,
			Scale:   math.Exp(float64(delta) / wheelDelta * math.Ln2 / 3),
			Gesture: phase,
			Mods:    pinchMods,
		}
		res.n = 1
		res.timer = wheelTimerReset
		return res
	}

	// Non-pinch scroll ends any in-progress pinch first.
	if ev, kill, ok := w.endPinch(); ok || kill {
		if ok {
			res.events[res.n] = ev
			res.n++
		}
		if kill {
			res.timer = wheelTimerKill
		}
	}

	fine := wheelPrecise(delta, device)
	if fine {
		w.preciseUntil = now.Add(preciseStickyWindow)
	}
	precise := fine || device != imdtMouse && !w.preciseUntil.IsZero() && !now.After(w.preciseUntil)

	if lines <= 0 {
		lines = 3
	}
	dist := float64(delta) / wheelDelta * float64(lines) * wheelLineDIPs
	ev := platform.SurfaceEvent{
		Kind:    platform.PointerScroll,
		X:       x,
		Y:       y,
		Mods:    mods,
		Precise: precise,
		Device:  scrollDevice(device),
	}
	// A mouse's notches, signed as the distance: a step a notch whatever
	// the system's lines a notch (zooms, volumes).
	notches := 0.0
	if !precise {
		notches = float64(delta) / wheelDelta
	}
	switch {
	case horizontal:
		ev.DX, ev.Notches = dist, notches
	case !precise && wParamLow&wheelMkShift != 0: // Shift: sideways, down to the right
		ev.DX, ev.Notches = -dist, -notches
	default:
		ev.DY, ev.Notches = -dist, -notches
	}
	res.events[res.n] = ev
	res.n++
	return res
}

// The devices of INPUT_MESSAGE_SOURCE (deviceType) a wheel message comes
// from.
const (
	imdtMouse    = 0x02 // IMDT_MOUSE
	imdtTouchpad = 0x10 // IMDT_TOUCHPAD
)

// wheelPrecise reports whether a wheel message of delta from device
// scrolls by pixels, as a touchpad does, rather than by a wheel's notches
// (Precise). A touchpad does, even when its driver sends whole notches
// (multiples of WHEEL_DELTA) as a mouse wheel would: Windows still names
// the touchpad. A mouse's wheel does not, even when it sends fractions of
// a notch: a high-resolution or free-spinning wheel (Logitech's MX, a
// Surface mouse, smooth-scrolling drivers) is still a wheel, which zooms a
// picture, turns a volume, steps a presentation (Refto #238 Top-4). A
// fraction from a device Windows does not name (some touchpad drivers, a
// virtual machine's forwarding, input injected) is a touchpad's, as it
// was.
func wheelPrecise(delta int16, device uint32) bool {
	switch device {
	case imdtTouchpad:
		return true
	case imdtMouse:
		return false
	}
	return int(delta)%wheelDelta != 0
}

// scrollDevice is platform's name of device.
func scrollDevice(device uint32) platform.ScrollDevice {
	switch device {
	case imdtMouse:
		return platform.ScrollDeviceMouse
	case imdtTouchpad:
		return platform.ScrollDeviceTouchpad
	}
	return platform.ScrollDeviceUnknown
}

// endPinch ends an active synthetic pinch gesture (e.g. on focus loss,
// non-pinch input, or surface destruction). When idle it is a zero-cost
// no-op returning ok=false, killTimer=false.
func (w *wheelState) endPinch() (ev platform.SurfaceEvent, killTimer, ok bool) {
	killTimer = w.timerArmed
	w.timerArmed = false
	if !w.pinching {
		return platform.SurfaceEvent{}, killTimer, false
	}
	w.pinching = false
	return platform.SurfaceEvent{
		Kind:    platform.PointerZoom,
		X:       w.pinchX,
		Y:       w.pinchY,
		Scale:   1,
		Gesture: platform.GestureEnded,
		Mods:    w.pinchMods,
	}, killTimer, true
}

// pinchTimeout handles timerPinchEnd firing: it always asks the caller to
// KillTimer (Win32 timers repeat until killed) and emits GestureEnded if a
// pinch gesture was active.
func (w *wheelState) pinchTimeout() (ev platform.SurfaceEvent, killTimer, ok bool) {
	w.timerArmed = false
	if !w.pinching {
		return platform.SurfaceEvent{}, true, false
	}
	w.pinching = false
	return platform.SurfaceEvent{
		Kind:    platform.PointerZoom,
		X:       w.pinchX,
		Y:       w.pinchY,
		Scale:   1,
		Gesture: platform.GestureEnded,
		Mods:    w.pinchMods,
	}, true, true
}
