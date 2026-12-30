//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wheelroute"
)

// TestPinnedEdges: the edges a scroll view shows of its document, its
// document flipped (y down, as a PDFView's) or not, an inset at the top
// (the bounds above the document) counting as at it.
func TestPinnedEdges(t *testing.T) {
	const l, tp, r, b = wheelroute.PinnedLeft, wheelroute.PinnedTop, wheelroute.PinnedRight, wheelroute.PinnedBottom
	doc := NSRect{Size: NSSize{Width: 400, Height: 2000}}
	at := func(x, y float64) NSRect { return NSRect{Origin: NSPoint{x, y}, Size: NSSize{Width: 400, Height: 500}} }
	for _, c := range []struct {
		name    string
		bounds  NSRect
		flipped bool
		want    uint
	}{
		{"flipped, at the top", at(0, 0), true, l | r | tp},
		{"flipped, the top inset", at(0, -40), true, l | r | tp},
		{"flipped, in the middle", at(0, 700), true, l | r},
		{"flipped, at the bottom", at(0, 1500), true, l | r | b},
		{"not flipped, at the top", at(0, 1500), false, l | r | tp},
		{"not flipped, at the bottom", at(0, 0), false, l | r | b},
		{"zoomed in, at the left", NSRect{Size: NSSize{Width: 200, Height: 500}, Origin: NSPoint{0, 700}}, true, l},
		{"zoomed in, at the right", NSRect{Size: NSSize{Width: 200, Height: 500}, Origin: NSPoint{200, 700}}, true, r},
	} {
		if got := pinnedEdges(c.bounds, doc, c.flipped); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
}

// TestSetViewGestures: a view of a native module's routes as asked, its
// pinned state exact; the same again keeps a gesture under way; it does
// nothing to a web view.
func TestSetViewGestures(t *testing.T) {
	v := &window{foreign: true}
	zoomed := false
	v.SetViewGestures(platform.ViewGestures{PinchIn: true, Edges: true, ZoomedIn: func() bool { return zoomed }})
	g := v.scroll.Routing()
	if !g.Exact || g.Edges != wheelroute.EdgesAll || g.Sideways || !v.gest.pinchIn || !v.gest.zoom {
		t.Fatalf("routing %+v, gestures %+v", g, v.gest)
	}
	if v.zoomedIn() {
		t.Error("zoomed in")
	}
	zoomed = true
	if !v.zoomedIn() {
		t.Error("not zoomed in as the view says")
	}
	v.pinch.route = routeUndecided
	v.SetViewGestures(platform.ViewGestures{PinchIn: true, Edges: true})
	if v.pinch.route != routeUndecided {
		t.Error("the same again reset the pinch")
	}
	web := &window{}
	web.SetViewGestures(platform.ViewGestures{Edges: true})
	if web.gest.routesScroll() {
		t.Error("a web view's gestures changed")
	}
}
