package windows

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestWheelStateStickyPrecise(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	// Pure notched mouse wheel without prior fine deltas stays Precise=false.
	r := ws.handleWheel(t0, false, -120, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || r.timer != wheelTimerNone {
		t.Fatalf("mouse wheel: n=%d timer=%v, want 1, None", r.n, r.timer)
	}
	if ev := r.events[0]; ev.Kind != platform.PointerScroll || ev.Precise || ev.DY != 99 || ev.DX != 0 {
		t.Fatalf("mouse wheel event = %+v, want Precise=false DY=99", ev)
	}

	// Precision Touchpad fine delta enters sticky precise mode.
	t1 := t0.Add(20 * time.Millisecond)
	r = ws.handleWheel(t1, false, -24, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || !r.events[0].Precise {
		t.Fatalf("fine vertical delta: got %+v, want Precise=true", r.events[0])
	}
	if wantDY := 24.0 / 120 * 3 * 33; math.Abs(r.events[0].DY-wantDY) > 1e-9 {
		t.Fatalf("fine vertical DY = %v, want %v", r.events[0].DY, wantDY)
	}

	// An occasional ±120 frame during touchpad scrolling stays Precise=true.
	t2 := t1.Add(16 * time.Millisecond)
	r = ws.handleWheel(t2, false, -120, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || !r.events[0].Precise || r.events[0].DY != 99 {
		t.Fatalf("±120 inside sticky window: got %+v, want Precise=true DY=99", r.events[0])
	}

	// A fine horizontal WM_MOUSEHWHEEL refreshes the sticky window.
	t3 := t1.Add(250 * time.Millisecond)
	r = ws.handleWheel(t3, true, 18, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || !r.events[0].Precise || r.events[0].DY != 0 {
		t.Fatalf("fine horizontal delta: got %+v, want Precise=true", r.events[0])
	}
	if wantDX := 18.0 / 120 * 3 * 33; math.Abs(r.events[0].DX-wantDX) > 1e-9 {
		t.Fatalf("fine horizontal DX = %v, want %v", r.events[0].DX, wantDX)
	}

	// 200ms after the horizontal fine delta (450ms after t1), ±120 on either
	// axis is still inside the refreshed 300ms window.
	t4 := t3.Add(200 * time.Millisecond)
	r = ws.handleWheel(t4, true, 120, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || !r.events[0].Precise || r.events[0].DX != 99 {
		t.Fatalf("horizontal ±120 in refreshed sticky window: got %+v, want Precise=true DX=99", r.events[0])
	}
	r = ws.handleWheel(t4.Add(10*time.Millisecond), false, 120, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || !r.events[0].Precise || r.events[0].DY != -99 {
		t.Fatalf("vertical ±120 in refreshed sticky window: got %+v, want Precise=true DY=-99", r.events[0])
	}

	// Once 300ms pass since the last fine delta (t3), ±120 returns to mouse-wheel mode.
	t5 := t3.Add(preciseStickyWindow + time.Millisecond)
	r = ws.handleWheel(t5, false, -120, 0, false, 0, 50, 60, 3, 0)
	if r.n != 1 || r.events[0].Precise {
		t.Fatalf("±120 after sticky window expired: got %+v, want Precise=false", r.events[0])
	}
}

func TestWheelStateTouchpadDetentIsPrecise(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	// Touchpad reporting IMDT_TOUCHPAD on a whole ±120 frame marks Precise=true
	// even on the first frame (without any prior sub-detent delta) and arms the
	// sticky precise window.
	r := ws.handleWheel(t0, false, -120, 0, false, imdtTouchpad, 40, 50, 3, 0)
	if r.n != 1 || r.timer != wheelTimerNone {
		t.Fatalf("touchpad ±120: n=%d timer=%v, want 1, None", r.n, r.timer)
	}
	if ev := r.events[0]; ev.Kind != platform.PointerScroll || !ev.Precise || ev.DY != 99 {
		t.Fatalf("touchpad ±120 event = %+v, want PointerScroll Precise=true DY=99", ev)
	}

	// Follow-up ±120 frame inside the sticky window stays Precise=true even if
	// the message source is not reported on that frame.
	r = ws.handleWheel(t0.Add(20*time.Millisecond), false, 120, 0, false, 0, 40, 50, 3, 0)
	if r.n != 1 || !r.events[0].Precise || r.events[0].DY != -99 {
		t.Fatalf("sticky follow-up ±120: got %+v, want Precise=true DY=-99", r.events[0])
	}

	// After the sticky window expires, a non-touchpad ±120 returns to Precise=false.
	r = ws.handleWheel(t0.Add(preciseStickyWindow+time.Millisecond), false, -120, 0, false, 0, 40, 50, 3, 0)
	if r.n != 1 || r.events[0].Precise {
		t.Fatalf("post-sticky mouse ±120: got %+v, want Precise=false", r.events[0])
	}
}

func TestWheelStateSmallDeltaSmoothness(t *testing.T) {
	var ws wheelState
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, d := range []int16{1, 6, 12, 40, -18} {
		r := ws.handleWheel(now, false, d, 0, false, 0, 10, 20, 3, 0)
		want := -float64(d) / 120 * 3 * 33
		if r.n != 1 || !r.events[0].Precise || math.Abs(r.events[0].DY-want) > 1e-9 {
			t.Fatalf("delta=%d: got %+v, want Precise=true DY=%v", d, r.events[0], want)
		}
	}
}

func TestWheelStatePinchDetectionAndPhases(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	// Idle endPinch is a zero-cost no-op.
	if _, kill, ok := ws.endPinch(); kill || ok {
		t.Fatalf("idle endPinch: kill=%v ok=%v, want false, false", kill, ok)
	}

	// 1. Physical Ctrl + notched mouse wheel (±120) must remain PointerScroll + ModCtrl.
	r := ws.handleWheel(t0, false, 120, wheelMkControl, true, 0, 100, 80, 3, platform.ModCtrl)
	if r.n != 1 || r.timer != wheelTimerNone {
		t.Fatalf("Ctrl+wheel: n=%d timer=%v, want 1, None", r.n, r.timer)
	}
	if ev := r.events[0]; ev.Kind != platform.PointerScroll || ev.Mods != platform.ModCtrl || ev.Precise {
		t.Fatalf("Ctrl+wheel event = %+v, want PointerScroll ModCtrl Precise=false", ev)
	}

	// 2. VMware / Precision Touchpad ±120 + MK_CONTROL with physical Ctrl NOT down
	// starts a pinch with GestureBegan and arms the one-shot timer.
	r = ws.handleWheel(t0.Add(10*time.Millisecond), false, 120, wheelMkControl, false, imdtTouchpad, 100, 80, 3, 0)
	if r.n != 1 || r.timer != wheelTimerReset {
		t.Fatalf("pinch ±120 start: n=%d timer=%v, want 1, Reset", r.n, r.timer)
	}
	wantScale120 := math.Exp(120.0 / 120 * math.Ln2 / 3)
	if ev := r.events[0]; ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureBegan ||
		math.Abs(ev.Scale-wantScale120) > 1e-9 || ev.X != 100 || ev.Y != 80 {
		t.Fatalf("pinch start event = %+v, want GestureBegan scale=%v at (100,80)", ev, wantScale120)
	}

	// 3. Subsequent fine frame -> GestureChanged, resets timer, updates last coords.
	r = ws.handleWheel(t0.Add(26*time.Millisecond), false, -30, wheelMkControl, false, imdtTouchpad, 112, 94, 3, 0)
	if r.n != 1 || r.timer != wheelTimerReset {
		t.Fatalf("pinch changed: n=%d timer=%v, want 1, Reset", r.n, r.timer)
	}
	wantScaleNeg30 := math.Exp(-30.0 / 120 * math.Ln2 / 3)
	if ev := r.events[0]; ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureChanged ||
		math.Abs(ev.Scale-wantScaleNeg30) > 1e-9 || ev.X != 112 || ev.Y != 94 {
		t.Fatalf("pinch changed event = %+v, want GestureChanged scale=%v at (112,94)", ev, wantScaleNeg30)
	}

	// 4. Mid-session ±120 pinch frame (without physical Ctrl/Shift) stays GestureChanged.
	r = ws.handleWheel(t0.Add(42*time.Millisecond), false, 120, wheelMkControl, false, imdtTouchpad, 115, 96, 3, 0)
	if r.n != 1 || r.timer != wheelTimerReset || r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureChanged {
		t.Fatalf("mid-session ±120: got %+v timer=%v, want GestureChanged Reset", r.events[0], r.timer)
	}

	// 5. Timer fires after inactivity -> GestureEnded at last coords with Scale=1 and KillTimer.
	ev, kill, ok := ws.pinchTimeout()
	if !kill || !ok {
		t.Fatalf("pinchTimeout: kill=%v ok=%v, want true, true", kill, ok)
	}
	if ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureEnded || ev.Scale != 1 || ev.X != 115 || ev.Y != 96 {
		t.Fatalf("pinchTimeout event = %+v, want GestureEnded Scale=1 at (115,96)", ev)
	}

	// 6. Duplicate/stale timer firing emits no second GestureEnded, still kills timer.
	if _, kill, ok := ws.pinchTimeout(); !kill || ok {
		t.Fatalf("stale pinchTimeout: kill=%v ok=%v, want true, false", kill, ok)
	}

	// 7. After pinch ended, physical Ctrl + ±120 mouse wheel goes back to PointerScroll.
	r = ws.handleWheel(t0.Add(300*time.Millisecond), false, -120, wheelMkControl, true, 0, 115, 96, 3, platform.ModCtrl)
	if r.n != 1 || r.timer != wheelTimerNone || r.events[0].Kind != platform.PointerScroll || r.events[0].Mods != platform.ModCtrl {
		t.Fatalf("Ctrl+wheel after pinch ended: got %+v timer=%v, want PointerScroll ModCtrl", r.events[0], r.timer)
	}
}

func TestWheelStatePhysicalCtrlAndShiftNotPinch(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	// High-resolution smooth mouse wheel (delta%120 != 0) + physical Ctrl must
	// remain PointerScroll, never PointerZoom.
	r := ws.handleWheel(t0, false, 30, wheelMkControl, true, 0, 100, 80, 3, platform.ModCtrl)
	if r.n != 1 || r.timer != wheelTimerNone {
		t.Fatalf("Ctrl+fine wheel: n=%d timer=%v, want 1, None", r.n, r.timer)
	}
	if ev := r.events[0]; ev.Kind != platform.PointerScroll || ev.Mods != platform.ModCtrl || !ev.Precise {
		t.Fatalf("Ctrl+fine wheel event = %+v, want PointerScroll ModCtrl Precise=true", ev)
	}

	// High-resolution smooth mouse wheel + physical Ctrl+Shift must remain
	// PointerScroll with ModCtrl|ModShift.
	modsCS := platform.ModCtrl | platform.ModShift
	r = ws.handleWheel(t0.Add(16*time.Millisecond), false, -24, wheelMkControl|wheelMkShift, true, 0, 100, 80, 3, modsCS)
	if r.n != 1 || r.timer != wheelTimerNone {
		t.Fatalf("Ctrl+Shift+fine wheel: n=%d timer=%v, want 1, None", r.n, r.timer)
	}
	if ev := r.events[0]; ev.Kind != platform.PointerScroll || ev.Mods != modsCS || !ev.Precise {
		t.Fatalf("Ctrl+Shift+fine wheel event = %+v, want PointerScroll ModCtrl|ModShift Precise=true", ev)
	}

	// Shift + synthetic MK_CONTROL (physicalCtrl=false) must not start a pinch,
	// whether Shift arrives via MK_SHIFT or via ModShift.
	r = ws.handleWheel(t0.Add(32*time.Millisecond), false, 36, wheelMkControl|wheelMkShift, false, imdtTouchpad, 100, 80, 3, platform.ModShift)
	if r.n != 1 || r.events[0].Kind != platform.PointerScroll || r.events[0].Mods != platform.ModShift {
		t.Fatalf("Shift+MK_CONTROL wheel: got %+v, want PointerScroll ModShift", r.events[0])
	}
	r = ws.handleWheel(t0.Add(48*time.Millisecond), false, 36, wheelMkControl, false, imdtTouchpad, 100, 80, 3, platform.ModShift)
	if r.n != 1 || r.events[0].Kind != platform.PointerScroll || r.events[0].Mods != platform.ModShift {
		t.Fatalf("ModShift+MK_CONTROL wheel: got %+v, want PointerScroll ModShift", r.events[0])
	}

	// Active pinch interrupted by physical Ctrl+Shift+Wheel cleanly emits
	// GestureEnded followed by PointerScroll and kills the pinch timer.
	r = ws.handleWheel(t0.Add(64*time.Millisecond), false, 30, wheelMkControl, false, imdtTouchpad, 50, 60, 3, 0)
	if r.n != 1 || r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureBegan {
		t.Fatalf("start pinch: got %+v", r.events[0])
	}
	r = ws.handleWheel(t0.Add(80*time.Millisecond), false, -20, wheelMkControl|wheelMkShift, true, 0, 55, 65, 3, modsCS)
	if r.n != 2 || r.timer != wheelTimerKill {
		t.Fatalf("Ctrl+Shift interrupting pinch: n=%d timer=%v, want 2, Kill", r.n, r.timer)
	}
	if r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureEnded {
		t.Fatalf("first event = %+v, want GestureEnded", r.events[0])
	}
	if r.events[1].Kind != platform.PointerScroll || r.events[1].Mods != modsCS {
		t.Fatalf("second event = %+v, want PointerScroll ModCtrl|ModShift", r.events[1])
	}
}

func TestWheelStatePinchInterruptedByScrollOrInput(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	// Start a fine touchpad pinch.
	r := ws.handleWheel(t0, false, 40, wheelMkControl, false, imdtTouchpad, 60, 70, 3, 0)
	if r.n != 1 || r.events[0].Gesture != platform.GestureBegan || r.timer != wheelTimerReset {
		t.Fatalf("start pinch: got n=%d ev=%+v timer=%v", r.n, r.events[0], r.timer)
	}

	// Horizontal wheel (never a pinch) interrupts it: GestureEnded first, then PointerScroll, KillTimer.
	r = ws.handleWheel(t0.Add(20*time.Millisecond), true, 30, wheelMkControl, false, imdtTouchpad, 65, 75, 3, 0)
	if r.n != 2 || r.timer != wheelTimerKill {
		t.Fatalf("scroll interrupting pinch: n=%d timer=%v, want 2, Kill", r.n, r.timer)
	}
	if r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureEnded || r.events[0].Scale != 1 || r.events[0].X != 60 || r.events[0].Y != 70 {
		t.Fatalf("first event = %+v, want GestureEnded at (60,70)", r.events[0])
	}
	if r.events[1].Kind != platform.PointerScroll || !r.events[1].Precise || r.events[1].DX <= 0 {
		t.Fatalf("second event = %+v, want precise horizontal PointerScroll", r.events[1])
	}

	// Next pinch starts fresh with GestureBegan.
	r = ws.handleWheel(t0.Add(40*time.Millisecond), false, -20, wheelMkControl, false, imdtTouchpad, 80, 90, 3, 0)
	if r.n != 1 || r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureBegan {
		t.Fatalf("new pinch with fine delta: got %+v", r.events[0])
	}

	// External interruption (focus loss / key down / button press / destroy) ends cleanly.
	ev, kill, ok := ws.endPinch()
	if !kill || !ok || ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureEnded || ev.Scale != 1 {
		t.Fatalf("endPinch: kill=%v ok=%v ev=%+v", kill, ok, ev)
	}
	if _, kill, ok := ws.endPinch(); kill || ok {
		t.Fatalf("second endPinch should be no-op: kill=%v ok=%v", kill, ok)
	}

	// Zero-delta wheel during active pinch ends the pinch cleanly and emits no scroll.
	ws.handleWheel(t0.Add(60*time.Millisecond), false, 30, wheelMkControl, false, imdtTouchpad, 10, 20, 3, 0)
	r = ws.handleWheel(t0.Add(70*time.Millisecond), false, 0, wheelMkControl, false, imdtTouchpad, 10, 20, 3, 0)
	if r.n != 1 || r.timer != wheelTimerKill || r.events[0].Gesture != platform.GestureEnded {
		t.Fatalf("zero delta during pinch: n=%d timer=%v ev=%+v", r.n, r.timer, r.events[0])
	}
}

func TestWheelStateIsPinchPredicate(t *testing.T) {
	var ws wheelState
	cases := []struct {
		name         string
		pinching     bool
		horizontal   bool
		delta        int16
		wParamLow    uint16
		physicalCtrl bool
		want         bool
	}{
		{"plain vertical scroll fine", false, false, 24, 0, false, false},
		{"plain vertical scroll notch", false, false, 120, 0, false, false},
		{"horizontal with MK_CONTROL fine", false, true, 24, wheelMkControl, false, false},
		{"zero delta with MK_CONTROL", false, false, 0, wheelMkControl, false, false},
		{"precision touchpad fine pinch", false, false, 36, wheelMkControl, false, true},
		{"precision/VM ±120 pinch (no physical ctrl)", false, false, -120, wheelMkControl, false, true},
		{"physical ctrl + mouse wheel ±120", false, false, 120, wheelMkControl, true, false},
		{"physical ctrl + fine high-res mouse wheel", false, false, 36, wheelMkControl, true, false},
		{"physical ctrl+shift + fine high-res mouse wheel", false, false, 36, wheelMkControl | wheelMkShift, true, false},
		{"shift + synthetic MK_CONTROL fine", false, false, 36, wheelMkControl | wheelMkShift, false, false},
		{"active pinch + ±120 + physical ctrl", true, false, 120, wheelMkControl, true, false},
		{"active pinch + ±120 + no physical ctrl", true, false, 120, wheelMkControl, false, true},
	}
	for _, tc := range cases {
		ws.pinching = tc.pinching
		if got := ws.isPinch(tc.horizontal, tc.delta, tc.wParamLow, tc.physicalCtrl); got != tc.want {
			t.Errorf("%s: isPinch=%v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWheelStatePinchStripsSyntheticModCtrl(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	// Driver leaves synthetic VK_CONTROL in thread key state (mods includes ModCtrl)
	// even though physicalCtrl is false: PointerZoom must strip ModCtrl.
	r := ws.handleWheel(t0, false, 36, wheelMkControl, false, imdtTouchpad, 100, 80, 3, platform.ModCtrl)
	if r.n != 1 || r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureBegan {
		t.Fatalf("pinch start: got n=%d ev=%+v", r.n, r.events[0])
	}
	if r.events[0].Mods != 0 {
		t.Fatalf("GestureBegan Mods = %v, want 0 (ModCtrl stripped)", r.events[0].Mods)
	}

	// Follow-up frame with ModCtrl|ModAlt strips ModCtrl while keeping ModAlt.
	r = ws.handleWheel(t0.Add(16*time.Millisecond), false, -24, wheelMkControl, false, imdtTouchpad, 105, 85, 3, platform.ModCtrl|platform.ModAlt)
	if r.n != 1 || r.events[0].Kind != platform.PointerZoom || r.events[0].Gesture != platform.GestureChanged {
		t.Fatalf("pinch changed: got n=%d ev=%+v", r.n, r.events[0])
	}
	if r.events[0].Mods != platform.ModAlt {
		t.Fatalf("GestureChanged Mods = %v, want ModAlt", r.events[0].Mods)
	}

	// pinchTimeout emits GestureEnded with ModCtrl still stripped.
	ev, kill, ok := ws.pinchTimeout()
	if !kill || !ok || ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureEnded || ev.Mods != platform.ModAlt {
		t.Fatalf("pinchTimeout = (ev=%+v, kill=%v, ok=%v), want GestureEnded ModAlt", ev, kill, ok)
	}

	// endPinch also emits GestureEnded with ModCtrl stripped.
	ws.handleWheel(t0.Add(40*time.Millisecond), false, 30, wheelMkControl, false, imdtTouchpad, 10, 20, 3, platform.ModCtrl)
	ev, kill, ok = ws.endPinch()
	if !kill || !ok || ev.Kind != platform.PointerZoom || ev.Gesture != platform.GestureEnded || ev.Mods != 0 {
		t.Fatalf("endPinch = (ev=%+v, kill=%v, ok=%v), want GestureEnded Mods=0", ev, kill, ok)
	}

	// Physical Ctrl+Wheel still preserves ModCtrl on PointerScroll.
	r = ws.handleWheel(t0.Add(60*time.Millisecond), false, 120, wheelMkControl, true, 0, 10, 20, 3, platform.ModCtrl)
	if r.n != 1 || r.events[0].Kind != platform.PointerScroll || r.events[0].Mods != platform.ModCtrl {
		t.Fatalf("physical Ctrl+wheel = %+v, want PointerScroll ModCtrl", r.events[0])
	}
}

// A touchpad scrolls precisely even when its driver sends whole notches;
// a mouse wheel does not, even by fractions of a notch (a high-resolution
// or free-spinning wheel, Refto #238 Top-4); a fraction from a device
// Windows does not name is a touchpad's, as before.
func TestWheelPrecise(t *testing.T) {
	for _, c := range []struct {
		delta  int16
		device uint32
		want   bool
	}{
		{120, 0, false},
		{-240, imdtMouse, false},
		{40, 0, true},
		{-7, imdtMouse, false},
		{15, imdtMouse, false},
		{120, imdtTouchpad, true},
		{-360, imdtTouchpad, true},
	} {
		if got := wheelPrecise(c.delta, c.device); got != c.want {
			t.Errorf("wheelPrecise(%d, %#x) = %v, want %v", c.delta, c.device, got, c.want)
		}
	}
}

// A free-spinning mouse wheel's fractions are a wheel's (not Precise,
// nor sticky), named as a mouse's; a touchpad's are Precise.
func TestWheelDevice(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	for i, d := range []int16{-15, -30, -15, -120} {
		r := ws.handleWheel(t0.Add(time.Duration(i)*8*time.Millisecond), false, d, 0, false, imdtMouse, 10, 20, 3, 0)
		ev := r.events[0]
		if r.n != 1 || ev.Precise || ev.Device != platform.ScrollDeviceMouse || ev.DY != -float64(d)/wheelDelta*3*wheelLineDIPs {
			t.Fatalf("mouse %d: %+v, want a wheel's, DY %v", d, ev, -float64(d)/wheelDelta*3*wheelLineDIPs)
		}
	}
	r := ws.handleWheel(t0.Add(time.Second), false, -24, 0, false, imdtTouchpad, 10, 20, 3, 0)
	if ev := r.events[0]; !ev.Precise || ev.Device != platform.ScrollDeviceTouchpad {
		t.Fatalf("touchpad: %+v", ev)
	}
	if ev := ws.handleWheel(t0.Add(time.Second+8*time.Millisecond), false, -120, 0, false, imdtMouse, 10, 20, 3, 0).events[0]; ev.Precise {
		t.Fatalf("a mouse's notch right after a touchpad's scroll: %+v, want not Precise", ev)
	}
}

// Shift turns a mouse wheel's notches sideways, down to the right, as on
// macOS; a touchpad's scroll and the tilt wheel stay as they are.
func TestWheelShiftSideways(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	ev := ws.handleWheel(t0, false, -120, wheelMkShift, false, imdtMouse, 10, 20, 3, platform.ModShift).events[0]
	if ev.DX != 99 || ev.DY != 0 || ev.Mods&platform.ModShift == 0 {
		t.Fatalf("Shift+wheel down: %+v, want DX 99 with Shift", ev)
	}
	ev = ws.handleWheel(t0.Add(50*time.Millisecond), false, 120, 0, false, imdtMouse, 10, 20, 3, platform.ModShift).events[0]
	if ev.DX != -99 || ev.DY != 0 {
		t.Fatalf("Shift (in Mods) +wheel up: %+v, want DX -99", ev)
	}
	ev = ws.handleWheel(t0.Add(time.Second), false, -24, wheelMkShift, false, imdtTouchpad, 10, 20, 3, platform.ModShift).events[0]
	if ev.DY == 0 || ev.DX != 0 {
		t.Fatalf("a touchpad's scroll with Shift: %+v, want DY", ev)
	}
	ev = ws.handleWheel(t0.Add(2*time.Second), true, 120, wheelMkShift, false, imdtMouse, 10, 20, 3, platform.ModShift).events[0]
	if ev.DX != 99 || ev.DY != 0 {
		t.Fatalf("the tilt wheel with Shift: %+v, want DX 99", ev)
	}
}

func TestWheelNotches(t *testing.T) {
	var ws wheelState
	t0 := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	for i, c := range []struct {
		horizontal bool
		delta      int16
		shift      uint16
		device     uint32
		lines      int
		want       float64
		dy         bool
	}{
		{false, 120, 0, imdtMouse, 3, -1, true},   // a notch away from the user: up
		{false, -120, 0, imdtMouse, 10, 1, true},  // the system's 10 lines a notch: still one
		{false, -30, 0, imdtMouse, 3, 0.25, true}, // a high-resolution wheel's quarter
		{false, -240, wheelMkShift, imdtMouse, 3, 2, false},
		{true, 120, 0, imdtMouse, 3, 1, false},
		{false, -24, 0, imdtTouchpad, 3, 0, true}, // a touchpad has none
		{false, -24, 0, 0, 3, 0, true},            // nor an unknown source's fractions (Precise)
	} {
		ev := ws.handleWheel(t0.Add(time.Duration(i)*time.Second), c.horizontal, c.delta, c.shift, false, c.device, 0, 0, c.lines, 0).events[0]
		if ev.Notches != c.want {
			t.Errorf("case %d: Notches %v, want %v (%+v)", i, ev.Notches, c.want, ev)
		}
		if c.want != 0 && c.dy && (ev.DY > 0) != (ev.Notches > 0) || c.want != 0 && !c.dy && (ev.DX > 0) != (ev.Notches > 0) {
			t.Errorf("case %d: Notches %v not signed as the distance (%+v)", i, ev.Notches, ev)
		}
	}
}
