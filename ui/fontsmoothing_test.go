package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TestFontSmoothingPerWindow: a window without font smoothing paints its
// text's glyphs Flat, whatever their color, and another window's text is
// as before; turning it back on paints them as before. Pixels differ only
// where the text engine smooths fonts (Core Text); elsewhere Flat draws
// as the shades.
func TestFontSmoothingPerWindow(t *testing.T) {
	view := func() {
		Column().Style(style.Background(style.RGB(30, 30, 34)), style.Padding(8)).Children(func() {
			Text("Translate 翻译").Style(style.FontSize(15), style.FontWeight(600), style.TextColor(style.RGB(255, 255, 255)))
			Text("Dark text").Style(style.TextColor(style.RGB(20, 20, 20)))
		})
	}
	smooth := NewTester(view, 200, 80)
	smooth.SetScale(2)
	want := bytes.Clone(smooth.Image().Pix)
	flat := NewTester(view, 200, 80)
	flat.SetScale(2)
	flat.SetFontSmoothing(false)
	shades := map[text.Shade]bool{}
	p := &Painter{e: flat.e}
	for _, c := range []style.Color{style.RGB(255, 255, 255), style.RGB(20, 20, 20)} {
		shades[p.shadeOf(c)] = true
	}
	if len(shades) != 1 || !shades[text.Flat] {
		t.Fatalf("unsmoothed window's shades: %v", shades)
	}
	unsmoothed := bytes.Clone(flat.Image().Pix)
	// The other window's text is unchanged.
	smooth.Frame()
	if !bytes.Equal(smooth.Image().Pix, want) {
		t.Fatal("a window with font smoothing drew otherwise after another without")
	}
	flat.SetFontSmoothing(true)
	if !bytes.Equal(flat.Image().Pix, want) {
		t.Fatal("turned back on, the window draws otherwise than one never turned off")
	}
	// Content.FontSmoothing sets the flag on the Content value.
	c := View(view).FontSmoothing(false)
	if !c.unsmoothed {
		t.Fatal("Content.FontSmoothing(false) did not set unsmoothed")
	}
	c.FontSmoothing(true)
	if c.unsmoothed {
		t.Fatal("Content.FontSmoothing(true) did not clear unsmoothed")
	}
	t.Logf("pixels differ without smoothing: %v", !bytes.Equal(unsmoothed, want))
}
