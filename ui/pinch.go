package ui

import "github.com/egoist/mygo/internal/platform"

// GesturePhase is where a touchpad gesture is in its lifecycle.
type GesturePhase uint8

const (
	GestureNone      GesturePhase = GesturePhase(platform.GestureNone)
	GestureBegan     GesturePhase = GesturePhase(platform.GestureBegan)
	GestureChanged   GesturePhase = GesturePhase(platform.GestureChanged)
	GestureEnded     GesturePhase = GesturePhase(platform.GestureEnded)
	GestureSmart     GesturePhase = GesturePhase(platform.GestureSmart)
	GestureCancelled GesturePhase = GesturePhase(platform.GestureEnded)
)

// Pinch is two fingers pinching or turning on a touch screen, or on a
// touchpad (Element.OnPinch).
type Pinch struct {
	// X and Y are where between the fingers it is, in the element's box.
	X, Y float32
	// Scale is how much larger the fingers made it since the last Pinch:
	// above 1 apart, below together. Rotation is how far they turned it
	// since, in radians clockwise, where the system tells.
	Scale, Rotation float32
	// Phase is the touchpad gesture phase (GestureBegan..GestureCancelled),
	// or GestureNone when not reported.
	Phase GesturePhase
	// SmartZoom reports a touchpad two-finger double-tap smart zoom.
	SmartZoom bool
}

// SwipeEvent is a touchpad swipe gesture over an element (Element.OnSwipe).
type SwipeEvent struct {
	// X and Y are where the pointer is, in the element's box.
	X, Y float32
	// DX is 1 when fingers swiped left (forward) or -1 right (back);
	// DY is 1 up or -1 down.
	DX, DY float32
	Mods   Modifiers
}

// OnPinch runs fn as two fingers pinch or turn on the element, or on an
// element inside it, as on a photo or a map: the innermost element hearing
// pinches under them hears them.
func (el Element) OnPinch(fn func(Pinch)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.touchOf(id).onPinch = fn
	e.n(id).flags |= flagHovers
	e.on(platform.PointerZoom, e.pinch)
	return el
}

// OnSwipe runs fn when a touchpad swipe occurs over the element (or inside
// it). Return true if handled to prevent bubbling or browser back/forward.
func (el Element) OnSwipe(fn func(SwipeEvent) bool) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.touchOf(id).onSwipe = fn
	e.n(id).flags |= flagHovers
	e.on(platform.PointerSwipe, e.swipe)
	return el
}

// pinchTargetAlive reports whether the locked pinch target is still live
// and eligible to receive gesture updates.
func (e *engine) pinchTargetAlive(id nodeID, gen uint32) bool {
	if id == 0 || !e.alive(id, gen) || !e.shown(id) || e.inert(id) || e.goingAway(id) || e.disabledIn(id, 0) {
		return false
	}
	xe := e.ext[id]
	return xe != nil && xe.more.touch != nil && xe.more.touch.onPinch != nil
}

func (e *engine) deliverPinch(id nodeID, p Point, ev platform.SurfaceEvent, phase GesturePhase) {
	xe := e.ext[id]
	r := e.absRect(id)
	at := e.unpose(id, p)
	pn := Pinch{
		X:         at.X - r.X,
		Y:         at.Y - r.Y,
		Scale:     float32(ev.Scale),
		Rotation:  float32(ev.Rotation),
		Phase:     phase,
		SmartZoom: phase == GestureSmart,
	}
	if pn.Scale <= 0 {
		pn.Scale = 1
	}
	fn := xe.more.touch.onPinch
	e.handle(func() { fn(pn) })
}

// pinch hands a pinch to the innermost element hearing pinches, locking
// the target across a phased touchpad gesture so shrinking or moving out
// from under the pointer still delivers GestureChanged and GestureEnded.
func (e *engine) pinch(ev platform.SurfaceEvent) bool {
	e.setMods(Modifiers(ev.Mods))
	phase := GesturePhase(ev.Gesture)
	if phase == GestureNone && (ev.Scale <= 0 || ev.Scale == 1 && ev.Rotation == 0) {
		// One that zooms and turns by nothing, as a touchpad tells a
		// magnification of 0.
		return false
	}
	p := evPoint(ev)
	if phase != GestureNone {
		if phase != GestureBegan && phase != GestureSmart {
			if e.pinchTargetAlive(e.zoomer, e.zoomerGen) {
				target := e.zoomer
				if phase == GestureEnded {
					e.zoomer, e.zoomerGen = 0, 0
				}
				e.deliverPinch(target, p, ev, phase)
				return true
			}
			// Distinguish an in-flight gesture whose locked node was replaced
			// by a Dynamic rebuild (hadZoomer == true) from a stray event with
			// no prior locked gesture: preserve the original phase (including
			// GestureEnded) and re-lock on the rebuilt node under p.
			hadZoomer := e.zoomer != 0
			e.zoomer, e.zoomerGen = 0, 0
			if !hadZoomer {
				if phase == GestureEnded {
					return false
				}
				// A pinch whose first event missed (or began outside): lock the
				// element currently under the pointer as GestureBegan.
				phase = GestureBegan
			}
		} else {
			e.zoomer, e.zoomerGen = 0, 0
		}
	}
	// What is disabled hears none, and passes them to what is around
	// it, as scrolls.
	for id := e.aroundDisabled(e.deepHit(p)); id != 0; id = e.n(id).parent {
		if e.disabledIn(id, 0) {
			continue
		}
		xe := e.ext[id]
		if xe == nil || xe.more.touch == nil || xe.more.touch.onPinch == nil {
			continue
		}
		if phase == GestureBegan || phase == GestureChanged {
			e.zoomer, e.zoomerGen = id, e.n(id).gen
		}
		e.deliverPinch(id, p, ev, phase)
		return true
	}
	return false
}

// swipe hands a touchpad swipe to the innermost element under the pointer
// hearing swipes whose handler returns true; if none under the pointer
// takes it, falls back along the focused element and its ancestors.
func (e *engine) swipe(ev platform.SurfaceEvent) bool {
	e.setMods(Modifiers(ev.Mods))
	p := evPoint(ev)
	hit := e.deepHit(p)
	try := func(start, skip nodeID) bool {
		for id := start; id != 0; id = e.n(id).parent {
			if skip != 0 && e.within(skip, id) {
				continue
			}
			if e.disabledIn(id, 0) || !e.shown(id) || e.inert(id) || e.goingAway(id) {
				continue
			}
			xe := e.ext[id]
			if xe == nil || xe.more.touch == nil || xe.more.touch.onSwipe == nil {
				continue
			}
			r := e.absRect(id)
			at := e.unpose(id, p)
			sw := SwipeEvent{
				X:    at.X - r.X,
				Y:    at.Y - r.Y,
				DX:   float32(ev.DX),
				DY:   float32(ev.DY),
				Mods: Modifiers(ev.Mods),
			}
			fn := xe.more.touch.onSwipe
			var took bool
			e.handle(func() { took = fn(sw) })
			if took {
				return true
			}
		}
		return false
	}
	if try(hit, 0) {
		return true
	}
	if f := e.focused; f != 0 && e.shown(f) && !e.inert(f) && !e.goingAway(f) && !e.disabledIn(f, 0) {
		if m := e.topModal(); m < 0 || e.layerIndex(f) >= m {
			return try(f, hit)
		}
	}
	return false
}

// Pinch pinches by scale at p, as two fingers or a touchpad do.
func (t *Tester) Pinch(p Point, scale float32) {
	t.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: float64(p.X), Y: float64(p.Y), Scale: float64(scale)})
}

// PinchGesture sends a pinch event with an explicit gesture phase at p.
func (t *Tester) PinchGesture(p Point, scale float32, phase GesturePhase) {
	t.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: float64(p.X), Y: float64(p.Y), Scale: float64(scale), Gesture: platform.GesturePhase(phase)})
}

// SmartZoom sends a two-finger double-tap smart zoom at p.
func (t *Tester) SmartZoom(p Point) {
	t.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: float64(p.X), Y: float64(p.Y), Scale: 1, Gesture: platform.GestureSmart})
}

// ScrollGesture sends a precise touchpad scroll event with phase and momentum.
func (t *Tester) ScrollGesture(p Point, dx, dy float32, phase GesturePhase, momentum bool) {
	t.send(platform.SurfaceEvent{
		Kind: platform.PointerScroll, X: float64(p.X), Y: float64(p.Y),
		DX: float64(dx), DY: float64(dy), Precise: true, Momentum: momentum,
		Gesture: platform.GesturePhase(phase),
	})
}

// Swipe sends a touchpad swipe event at p and reports whether the view took it.
func (t *Tester) Swipe(p Point, dx, dy float32) bool {
	return t.e.event(platform.SurfaceEvent{
		Kind: platform.PointerSwipe, X: float64(p.X), Y: float64(p.Y),
		DX: float64(dx), DY: float64(dy),
	})
}
