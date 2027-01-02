package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestHoldScalesKeepsTheRaster: text a pose grows from 1 to 1.6 while the
// window holds scales rasterizes at 1 all the way, drawn larger, its
// glyphs not rasterized again, asking for no frames of its own; a text
// built under the hold, posed 1.6 from its first frame, rasterizes at
// 1.6 and keeps it; let go, the grown text paints at 1.6 itself, on the
// frame's pixels, as the text built grown does, and the window asks for
// no more frames.
func TestHoldScalesKeepsTheRaster(t *testing.T) {
	grown, late := NewSignal(false), NewSignal(false)
	var box Element
	var ctx *Context
	view := func() {
		ctx = Current()
		box = Box().Style(style.Dynamic(func() style.Attr {
			p := fromCorner(1)
			if grown.Get() {
				p = fromCorner(1.6)
			}
			return style.Of(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Pose(p), Animate(growAnimation))
		})).Children(func() {
			Text("Word by word").Style(style.FontSize(18))
		})
		Dynamic(func() {
			if late.Get() {
				Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(120), style.Pose(fromCorner(1.6))).Children(func() {
					Text("Built grown").Style(style.FontSize(18))
				})
			}
		})
	}
	tt := newScaleTester(view, 400, 260, 1)
	ctx.HoldScales(true)
	grown.Set(true)
	frames := 0
	for more := true; more; frames++ {
		if frames > 60 {
			t.Fatal("the animation does not end")
		}
		more = step(tt)
		k := shownScale(box)
		if q, screen := rasterScaleOf(t, tt.scene(), k); math.Abs(float64(q-1)) > 1e-3 || screen {
			t.Fatalf("frame %d, held, at %v: rasterized at %v, on the frame's pixels %v; want 1, stretched", frames, k, q, screen)
		}
	}
	if k := shownScale(box); math.Abs(float64(k-1.6)) > 1e-4 {
		t.Fatalf("the pose ends at %v", k)
	}
	if step(tt) {
		t.Error("held, at rest, the window asks for frames")
	}
	late.Set(true)
	tt.Frame()
	if ops := glyphOps(tt.scene()); len(ops) != 2 {
		t.Fatalf("%d ops of glyphs, want 2", len(ops))
	} else {
		q := float32(1.6)
		if ops[1].Transform.Set {
			q = 1.6 / transformScale(ops[1].Transform, 0, 0)
		}
		if math.Abs(float64(q-1.6)) > 1e-3 {
			t.Errorf("built under the hold at 1.6: rasterized at %v, want 1.6", q)
		}
	}
	tt.Frame()
	ctx.HoldScales(false)
	for more, n := true, 0; more; n++ {
		if n > 20 {
			t.Fatal("let go, the window keeps asking for frames")
		}
		more = step(tt)
	}
	if q, screen := rasterScaleOf(t, tt.scene(), 1.6); q != 1.6 || !screen {
		t.Errorf("let go, rasterized at %v, on the frame's pixels %v: want 1.6 itself, on them", q, screen)
	}
	late.Set(false)
	tt.Frame()
	still := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Pose(fromCorner(1.6))).Children(func() {
			Text("Word by word").Style(style.FontSize(18))
		})
	}, 400, 260, 1)
	if d := sameImage(tt.Image(), still.Image()); d != "" {
		t.Errorf("let go, the text grown differs from the text built grown: %s", d)
	}
}

// TestHoldScalesKeepsTheLayer: a card kept by Cache, grown by an
// animation while the window holds scales, draws its layer as it was,
// not again; let go, once more, at 1.6.
func TestHoldScalesKeepsTheLayer(t *testing.T) {
	grown := NewSignal(false)
	var card Element
	var ctx *Context
	tt := newScaleTester(func() {
		ctx = Current()
		card = scaleCard(1, func() style.Attr {
			p := fromCorner(1)
			if grown.Get() {
				p = fromCorner(1.6)
			}
			return style.Of(style.Position(style.Absolute), style.Left(20), style.Top(20), style.Pose(p), Animate(growAnimation))
		}).Cache()
	}, 600, 260, 1)
	layer := layerOf(tt, card).img
	ctx.HoldScales(true)
	grown.Set(true)
	v := layer.Version()
	for more, frames := true, 0; more; frames++ {
		if frames > 60 {
			t.Fatal("the animation does not end")
		}
		st := layerOf(tt, card)
		was := [4]float32{st.x0, st.y0, st.scale, float32(st.atlases[0] + st.atlases[1])}
		more = step(tt)
		if layer.Version() != v {
			t.Errorf("frame %d, held: the layer drew again at %v pixels a DIP (corner, scale, atlases %v then %v; dirty %x)", frames, layer.Scene.Scale,
				was, [4]float32{st.x0, st.y0, st.scale, float32(st.atlases[0] + st.atlases[1])}, tt.e.n(card.node()).dirty)
			v = layer.Version()
		}
	}
	if layer.Version() != v || layer.Scene.Scale != 1 {
		t.Errorf("held, the layer drew again (at %v pixels a DIP)", layer.Scene.Scale)
	}
	ctx.HoldScales(false)
	for more, n := true, 0; more; n++ {
		if n > 20 {
			t.Fatal("let go, the window keeps asking for frames")
		}
		more = step(tt)
	}
	if layer := layerOf(tt, card).img; layer.Scene.Scale != 1.6 {
		t.Errorf("let go, the layer renders at %v, want 1.6", layer.Scene.Scale)
	}
}
