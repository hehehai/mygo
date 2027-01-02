//go:build darwin && !ios

package text

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestDeferredGlyphsMatchOneAtATime checks a layout's new glyphs,
// rasterized together on the cores, are placed as rasterized one after
// another: the same boxes, the same pixels.
func TestDeferredGlyphsMatchOneAtATime(t *testing.T) {
	text := "繁體與简体 mixed Latin text, 数字 12345 和标点——还有 emoji 😀🎉 再重复一次 mixed Latin"
	glyphs := func(deferred bool) ([]scene.Glyph, *System) {
		old := deferGlyphs
		deferGlyphs = deferred
		defer func() { deferGlyphs = old }()
		s := newSystem()
		l := s.Layout(Params{Text: text, Style: Style{Family: "system-ui", Size: 15}, Width: 180})
		var out []scene.Glyph
		for _, scale := range []float32{2, 2.37} {
			out, _ = s.AppendGlyphs(out, l, 3.3, 5, scale, 0, 0, -1e9, 1e9, 0, false, true, scene.Color{A: 1}, 0)
		}
		return out, s
	}
	want, ws := glyphs(false)
	got, gs := glyphs(true)
	if len(want) == 0 || len(got) != len(want) {
		t.Fatalf("%d glyphs, want %d", len(got), len(want))
	}
	px := func(s *System, g scene.Glyph) []byte {
		a := s.MaskAtlas
		if g.Colored {
			a = s.ColorAtlas
		}
		var b []byte
		for y := int(g.V); y < int(g.V)+int(g.VH); y++ {
			row := y*a.W*a.BPP + int(g.U)*a.BPP
			b = append(b, a.Pix[row:row+int(g.UW)*a.BPP]...)
		}
		return b
	}
	for i := range want {
		w, g := want[i], got[i]
		if w.X != g.X || w.Y != g.Y || w.W != g.W || w.H != g.H || w.Colored != g.Colored {
			t.Fatalf("glyph %d: %+v, want %+v", i, g, w)
		}
		if !bytes.Equal(px(gs, g), px(ws, w)) {
			t.Fatalf("glyph %d: other pixels", i)
		}
	}
}
