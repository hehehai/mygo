//go:build darwin && !ios

package darwin

// The events over a view of a native module's (EmbedView, ui.NativeView)
// that MyGo has a say in. A web view is MyGo's own class, whose overrides
// (webview.go) see its events; a module's view is not, and the events
// AppKit sends it go to views inside it (a PDFView's scroll view, its
// pages), which keep them. The window's sendEvent: sees them first:
//
//   - a touchpad's scrolling, pinches, smart zooms and swipes over the
//     view go to the content as SetViewGestures said, as a web view's go
//     as SetGestures said (webview_gestures.go); the view's scroll view
//     says exactly which edges it is scrolled to (wheelroute's Exact);
//   - where the content paints over the view, the view does not set the
//     cursor (Refto #210): the cursor updates of its tracking areas are
//     dropped there and the content's cursor stays, set again after a
//     move the view heard (a view may set its cursor as the mouse moves);
//   - a mouse's side buttons over a web view or a module's view go to the
//     content, as KeyBack and KeyForward, as over its own elements
//     (sideButtonOverView): WebKit and PDFKit kept them, doing nothing
//     (Refto #236: an article in a web view, the mouse alone could not go
//     back to the list).
//
// A gesture's events held until it is decided go to the view through
// sendEvent: again (replay), which passes them on.

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wheelroute"
)

// NSEventType values the views' events are of.
const (
	evMouseMoved   = 5
	evOtherDown    = 25
	evOtherUp      = 26
	evCursorUpdate = 17
	evScrollWheel  = 22
	evMagnify      = 30
	evSwipe        = 31
	evSmartMagnify = 32
)

// viewSendEvent is the sendEvent: of MyGo's windows of class cls.
func viewSendEvent(cls string) func(id, objc.SEL, id) {
	return func(self id, cmd objc.SEL, ev id) {
		super := func(e id) { sendSuper(self, cls, cmd, uintptr(e)) }
		if !viewEvent(self, ev, super) {
			super(ev)
		}
	}
}

// viewEvent handles ev, an event of the window win, where it concerns a
// view of a native module the window shows, and reports whether it did;
// super sends an event on as the window would.
func viewEvent(win, ev id, super func(id)) bool {
	b := theBackend
	if b == nil || ev == 0 {
		return false
	}
	w := b.byNSWindow[win]
	if w == nil || w.replaying > 0 || w.surface == nil {
		return false
	}
	typ := sendInt(ev, "type")
	if (typ == evOtherDown || typ == evOtherUp) && w.surface.sideButtonOverView(ev, typ == evOtherDown) {
		return true
	}
	if !w.showsViews() {
		return false
	}
	s := w.surface
	switch typ {
	case evMouseMoved:
		super(ev)
		if x, y := s.location(ev); s.coveredView(x, y) != nil {
			s.applyCursor() // the content's, whatever the view set
		}
		return true
	case evCursorUpdate:
		x, y := s.location(ev)
		v := s.coveredView(x, y)
		if v == nil {
			return false
		}
		owner := send(send(ev, "trackingArea"), "owner")
		if owner == s.view || owner != 0 && sendBool(owner, "isKindOfClass:", uintptr(class("NSView"))) && !sendBool(owner, "isDescendantOf:", uintptr(v.web)) {
			return false // the content's, or another view's
		}
		s.applyCursor()
		return true
	case evMagnify:
		v := w.pinching()
		if v == nil {
			v = s.viewAt(s.location(ev))
		}
		return v != nil && v.gest.pinchIn && v.routeMagnify(v.web, sel("magnifyWithEvent:"), ev)
	case evScrollWheel:
		v := s.viewAt(s.location(ev))
		if gestureLogOn() {
			if ph, mo := uint(send(ev, "phase")), uint(send(ev, "momentumPhase")); ph&(wheelroute.PhaseBegan|wheelroute.PhaseEnded) != 0 || mo&(wheelroute.PhaseBegan|wheelroute.PhaseEnded) != 0 {
				gestureLog("view: scroll phase=%#x momentum=%#x over a view %v (routes %v)", ph, mo, v != nil, v != nil && v.gest.routesScroll())
			}
		}
		if v == nil || !v.gest.routesScroll() {
			return false
		}
		v.scrollAt = msgPoint(ev, sel("locationInWindow"))
		v.routeScroll(ev)
		return true
	case evSmartMagnify:
		v := s.viewAt(s.location(ev))
		if v == nil || !v.gest.pinchIn || v.gest.zoom {
			return false
		}
		send(s.view, "smartMagnifyWithEvent:", uintptr(ev))
		return true
	case evSwipe:
		v := s.viewAt(s.location(ev))
		if v == nil || !v.gest.routesScroll() {
			return false
		}
		send(s.view, "swipeWithEvent:", uintptr(ev))
		return true
	}
	return false
}

// sideButtonOverView sends ev, a mouse's other button pressed or let go,
// to the content as a side button, as the surface's own otherMouseDown:
// does, where it is the back or forward button (3 or 4) over a web view
// or a view of a native module, and reports whether it did.
func (s *surface) sideButtonOverView(ev id, down bool) bool {
	n := sendInt(ev, "buttonNumber")
	if n != 3 && n != 4 || len(s.placed) == 0 {
		return false
	}
	if s.webViewAt(s.location(ev)) == nil {
		return false
	}
	kind := platform.PointerUp
	if down {
		kind = platform.PointerDown
	}
	s.sideButton(kind, n == 3, eventMods(ev))
	return true
}

// showsViews reports whether the window has views of native modules.
func (w *window) showsViews() bool {
	for _, v := range w.webViews {
		if v.foreign && !v.closed {
			return true
		}
	}
	return false
}

// pinching is the view of a native module whose pinch is under way and
// not the view's own: its events stay with it, shown or not.
func (w *window) pinching() *window {
	for _, v := range w.webViews {
		if v.foreign && !v.closed && (v.pinch.route == routeContent || v.pinch.route == routeUndecided) {
			return v
		}
	}
	return nil
}

// viewAt is the view of a native module that takes the pointer at x, y
// in the surface, nil where none does (a web view, the content).
func (s *surface) viewAt(x, y float64) *window {
	if v := s.webViewAt(x, y); v != nil && v.foreign {
		return v
	}
	return nil
}

// coveredView is the view of a native module placed under x, y in the
// surface where the content paints over it, or shows another view there.
func (s *surface) coveredView(x, y float64) *window {
	shown := s.webViewAt(x, y)
	for i := range s.placed {
		p := &s.placed[i]
		if v, ok := p.WebView.(*window); ok && v.foreign && !v.closed && v != shown && p.Clip.Contains(x, y) {
			return v
		}
	}
	return nil
}

// replay sends ev, an event of a gesture held until it was decided, to
// the view under it as the window would have.
func (w *window) replay(ev id) {
	h := w.host
	if h == nil || h.closed || w.closed {
		return
	}
	h.replaying++
	defer func() { h.replaying-- }()
	send(h.win, "sendEvent:", uintptr(ev))
}

// pageEvent gives ev, an event cmd of a gesture over the web view, to its
// page; a view of a native module's, to the view.
func (w *window) pageEvent(cmd objc.SEL, ev id) {
	if w.foreign {
		w.replay(ev)
		return
	}
	sendSuper(w.web, "MyGoWebView", cmd, uintptr(ev))
}

// SetViewGestures says which of a touchpad's gestures over a view of a
// native module go to the content (platform.GestureView). The same again
// leaves a gesture under way as it goes.
func (w *window) SetViewGestures(g platform.ViewGestures) {
	if !w.foreign {
		return
	}
	w.viewZoomed = g.ZoomedIn
	edges := wheelroute.EdgesPage
	if g.Edges {
		edges = wheelroute.EdgesAll
	}
	// The view zooms on its own (zoom): a smart zoom is its.
	ng := gestureRouting{sideways: g.Sideways, pinchIn: g.PinchIn, zoom: true, edges: edges, edgesSideways: g.EdgesSideways}
	if ng == w.gest && w.scroll.Env != nil {
		return
	}
	w.gest = ng
	w.scroll.Env = scrollEnv{w}
	w.scroll.Set(wheelroute.Routing{Sideways: g.Sideways, Edges: edges, EdgesSideways: g.EdgesSideways, Zoomed: w.zoomedIn, Exact: true})
	gestureLog("view: set sideways=%v pinchIn=%v edges=%d edgesSideways=%v", g.Sideways, g.PinchIn, edges, g.EdgesSideways)
}

// viewPinned is the edges the scroll view under the scroll event being
// routed is scrolled to (wheelroute's Pinned…; all four where nothing
// scrolls), for a view of a native module.
func (w *window) viewPinned() (uint, bool) {
	if w.host == nil || w.closed {
		return 0, false
	}
	frame := send(send(w.host.win, "contentView"), "superview")
	if frame == 0 {
		return 0, false
	}
	hit := msgHitTest(frame, sel("hitTest:"), w.scrollAt)
	if hit == 0 || !sendBool(hit, "isDescendantOf:", uintptr(w.web)) {
		return 0, false
	}
	sv := send(hit, "enclosingScrollView")
	if sv == 0 || !sendBool(sv, "isDescendantOf:", uintptr(w.web)) {
		return wheelroute.PinnedLeft | wheelroute.PinnedTop | wheelroute.PinnedRight | wheelroute.PinnedBottom, true
	}
	clip, doc := send(sv, "contentView"), send(sv, "documentView")
	if clip == 0 || doc == 0 {
		return 0, false
	}
	return pinnedEdges(msgRect(clip, sel("bounds")), msgRect(doc, sel("frame")), sendBool(clip, "isFlipped")), true
}

// pinnedEdges is the edges a clip view of bounds b shows of a document of
// frame f (flipped: y grows down).
func pinnedEdges(b, f NSRect, flipped bool) uint {
	const eps = 0.5
	var e uint
	if b.Origin.X <= f.Origin.X+eps {
		e |= wheelroute.PinnedLeft
	}
	if b.Origin.X+b.Size.Width >= f.Origin.X+f.Size.Width-eps {
		e |= wheelroute.PinnedRight
	}
	low, high := b.Origin.Y <= f.Origin.Y+eps, b.Origin.Y+b.Size.Height >= f.Origin.Y+f.Size.Height-eps
	if flipped {
		low, high = high, low
	}
	if high {
		e |= wheelroute.PinnedTop
	}
	if low {
		e |= wheelroute.PinnedBottom
	}
	return e
}
