package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
)

// NativeGestures says which of a touchpad's gestures over a view that
// NativeView shows go to the window's view, as if the pointer were on the
// element showing it (its OnScroll, OnPinch, OnSwipe and those of the
// elements around it hear them), rather than to the view, as
// mygo.WebViewGestures says for a web view's page. The zero value leaves
// them all to the view.
type NativeGestures struct {
	// Sideways: a gesture that goes sideways first, with its glide,
	// while the view is not zoomed in; a three-finger swipe too.
	Sideways bool
	// PinchIn: a pinch whose fingers close first while the view is not
	// zoomed in, with the rest of the gesture (a view that closes on a
	// pinch in). A pinch out, and any while zoomed in, stays the view's.
	PinchIn bool
	// Edges: a gesture that goes first toward an edge the view's scroll
	// view under the pointer is scrolled to (or toward any, where nothing
	// scrolls), with its glide; one that reaches an edge stays the view's
	// to its end. EdgesSideways makes them the left and right edges, else
	// the top and the bottom.
	Edges, EdgesSideways bool
	// ZoomedIn, when set, reports whether the view is zoomed in (asked on
	// the main thread as a gesture starts).
	ZoomedIn func() bool
}

// SetNativeGestures shares a touchpad's gestures over the view v, which
// NativeView shows, between it and the window's view as g says, in every
// window showing it, now and later. The same again leaves a gesture under
// way as it goes. A mouse wheel's scrolling is the view's. macOS;
// elsewhere it does nothing. Main thread.
func SetNativeGestures(v PlatformView, g NativeGestures) {
	if v == nil {
		return
	}
	if h := v.NativeView(); h != 0 {
		viewGestures.set(h, g)
	}
}

// viewGestures are the gestures set for views of the platform, by their
// handle, and what stands for each in the windows hosting it.
var viewGestures = gestureViews{gest: map[uintptr]NativeGestures{}, hosted: map[uintptr][]platform.WebView{}}

type gestureViews struct {
	gest   map[uintptr]NativeGestures
	hosted map[uintptr][]platform.WebView
}

func (g *gestureViews) set(h uintptr, ng NativeGestures) {
	g.gest[h] = ng
	for _, n := range g.hosted[h] {
		apply(n, ng)
	}
}

// embedded: a window hosts the view h as n.
func (g *gestureViews) embedded(h uintptr, n platform.WebView) {
	g.hosted[h] = append(g.hosted[h], n)
	if ng, ok := g.gest[h]; ok {
		apply(n, ng)
	}
}

// left: the window hosting the view h as n no longer does.
func (g *gestureViews) left(h uintptr, n platform.WebView) {
	g.hosted[h] = slices.DeleteFunc(g.hosted[h], func(m platform.WebView) bool { return m == n })
	if len(g.hosted[h]) == 0 {
		delete(g.hosted, h)
		delete(g.gest, h) // the view is gone; its handle may be another's
	}
}

func apply(n platform.WebView, ng NativeGestures) {
	if gv, ok := n.(platform.GestureView); ok {
		gv.SetViewGestures(platform.ViewGestures{Sideways: ng.Sideways, PinchIn: ng.PinchIn, Edges: ng.Edges, EdgesSideways: ng.EdgesSideways, ZoomedIn: ng.ZoomedIn})
	}
}
