package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// gestureNative is a view's native side that hears its gestures.
type gestureNative struct {
	testNative
	got []platform.ViewGestures
}

func (n *gestureNative) SetViewGestures(g platform.ViewGestures) { n.got = append(n.got, g) }

// TestNativeGestures: the gestures set for a view of the platform reach
// what stands for it in the window, set before it is hosted or after;
// once it is gone they are forgotten.
func TestNativeGestures(t *testing.T) {
	TakeTurn(t)
	v := &fakeView{h: 0x4321}
	native := &gestureNative{}
	var gone func()
	SetNativeGestures(v, NativeGestures{PinchIn: true})
	tt := NewTester(func() { NativeView(v) }, 200, 100)
	tt.h.plat.embed = func(h uintptr, g func()) platform.WebView {
		gone = g
		return native
	}
	tt.e.webs().dirty = true
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	if len(native.got) != 1 || !native.got[0].PinchIn {
		t.Fatalf("hosted: %+v", native.got)
	}
	zoomed := func() bool { return true }
	SetNativeGestures(v, NativeGestures{Edges: true, ZoomedIn: zoomed})
	if len(native.got) != 2 || !native.got[1].Edges || native.got[1].ZoomedIn == nil {
		t.Fatalf("set again: %+v", native.got)
	}
	gone()
	tt.Frame()
	if _, ok := viewGestures.gest[v.h]; ok || len(viewGestures.hosted[v.h]) != 0 {
		t.Error("a view gone: its gestures kept")
	}
}
