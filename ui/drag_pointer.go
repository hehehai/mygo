package ui

import "github.com/egoist/mygo/internal/platform"

// pointerHost tells where the system's pointer is in the window, and
// whether it is over it (Conn.Pointer); ok is false where the host cannot
// tell.
type pointerHost interface {
	systemPointer() (p Point, in, ok bool)
}

func (h *windowHost) systemPointer() (Point, bool, bool) {
	if h.conn.Pointer == nil {
		return Point{}, false, false
	}
	x, y, in := h.conn.Pointer()
	return Point{float32(x), float32(y)}, in, true
}

// repointAfterDrag puts the pointer where the system says it is once a
// drag of data the system ran ends. The window heard none of the
// pointer's moves meanwhile: its hover, and the tooltip waiting on it,
// stayed where the drag began, on the element pressed, until the pointer
// moved again (Refto #241). It looks on the next turn: the drag may end
// in a frame (its source gone) or in an event handler.
func (e *engine) repointAfterDrag() {
	h, ok := e.host.(pointerHost)
	if !ok {
		return
	}
	e.host.post(func() {
		if e.closed || e.pressed != 0 || e.lastTouch {
			return // a finger has no hover
		}
		if d, ok := e.gesture.(*dragger); ok && d.dragging() {
			return // another drag began
		}
		p, in, ok := h.systemPointer()
		if !ok {
			return
		}
		switch {
		case in:
			e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(e.mods)})
		case e.pointerIn:
			e.event(platform.SurfaceEvent{Kind: platform.PointerLeave})
		}
	})
}
