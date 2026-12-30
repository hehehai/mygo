package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/text"
	sty "github.com/egoist/mygo/style"
)

// A capture of a window shows what it shows, though another window drew
// a frame since: windows share the atlases of glyphs and masks, where the
// masks a frame draws for the first time, as a moving gauge's, last that
// frame only (#750).
func TestCaptureAfterAnotherWindowDrew(t *testing.T) {
	a := newHeldHost(t, false, wedge(50))
	b := newHeldHost(t, false, wedge(70))
	a.frame()
	_, _, want := a.capture()
	b.frame()
	if _, _, got := a.capture(); !bytes.Equal(got, want) {
		t.Fatal("the capture shows the masks another window drew since")
	}
}

// wedge is a view of a wedge of angle, whose mask a frame draws for the
// first time.
func wedge(angle float32) func(o *heldHost) {
	return func(o *heldHost) {
		Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Draw(func(p *Painter, r Rect) {
			var path Path
			path.MoveTo(40, 80)
			path.LineTo(120, 80)
			path.LineTo(40, 80-angle)
			path.Close()
			p.FillPath(&path, sty.RGB(20, 60, 230))
		})
	}
}

// A frame built before the window showed it (a capture, input as the
// window comes up) shows the window's own masks once it shows, though
// another window drew a frame in between, maybe over the masks the frame
// put in the atlases' transient room (Pik on Windows: a popup's icons
// drawn as the magnifier's grid of another window).
func TestUnshownFrameAfterAnotherWindowDrew(t *testing.T) {
	// Atlases of their own: what earlier tests left in the shared ones
	// would put the masks elsewhere.
	sys := text.New()
	host := func(angle float32) *heldHost {
		h := newHeldHost(t, false, wedge(angle))
		h.e.text = sys
		return h
	}
	a, b := host(50), host(70)
	a.size()
	a.capture()
	if !a.unshown {
		t.Fatal("no frame waiting to show")
	}
	b.frame()
	a.frame()
	if a.unshown || a.s.presented == 0 {
		t.Fatal("the frame did not show")
	}
	c := host(50) // the same, drawn alone
	c.frame()
	if !bytes.Equal(a.s.pix, c.s.pix) {
		t.Fatal("the frame shows the masks another window drew since it was built")
	}
}
