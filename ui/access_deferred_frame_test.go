package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestAccessRealizeDeferredNoEmptyFrame verifies that realizing an offscreen
// deferred child inside a scroll container during tellAccess (which runs after
// paint) does not bubble dirtyPaint<<16 up to e.root and schedule a spurious
// empty frame, while still painting the child normally once scrolled into view.
func TestAccessRealizeDeferredNoEmptyFrame(t *testing.T) {
	unfolded := NewSignal(false)
	var sc Element

	tt := NewTester(func() {
		sc = Column().Style(
			style.Width(240),
			style.Height(120),
			style.Overflow(style.Scroll),
			style.Align(style.Stretch),
		).Children(func() {
			for i := range 12 {
				Row().Style(style.Height(40), style.NoShrink(true)).Children(func() {
					Text(fmt.Sprintf("Row %d", i))
				})
			}
			Show(unfolded.Get, func() {
				// Mounted well below the 120px viewport + 128px deferMargin.
				Row().Style(style.Height(40), style.NoShrink(true), style.Background(style.RGB(220, 40, 40))).Children(func() {
					Text("Offscreen Child")
				})
			})
		})
	}, 260, 140)

	tt.UseScreenReader()
	tt.Frame()

	// Unfold an offscreen child; one frame lays it out (deferred) and tellAccess
	// realizes it for the accessibility tree. No extra empty frame may be queued.
	unfolded.Set(true)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("FrameRequested() == true after realizing offscreen deferred node in tellAccess; want false")
	}

	// Accessibility tree should include the realized offscreen child.
	if _, ok := tt.AccessByRole(RoleText, "Offscreen Child"); !ok {
		t.Fatal("Offscreen Child missing from accessibility tree")
	}

	// Scrolling the offscreen child into view must paint it normally.
	sc.ScrollTo(0, 600)
	tt.Frame()
	r, ok := tt.Find("Offscreen Child")
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("Offscreen Child not laid out/painted after scrolling into view: rect=%+v ok=%v", r, ok)
	}
	img := tt.Image()
	cr, cg, _, _ := img.At(int(r.X+2), int(r.Y+2)).RGBA()
	if cr < 0x8000 && cg > 0x6000 {
		t.Fatalf("Offscreen Child row background not painted after scroll: rgba=(%d,%d)", cr, cg)
	}
}
