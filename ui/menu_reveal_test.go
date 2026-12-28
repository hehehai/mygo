package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/style"
)

// TestMenuScrolledAsItOpensPaints (Refto #182, #203): a drawn menu too high for
// the room by its button, scrolled to an item by the item's content as
// the menu opens (ScrollIntoView in its first frames, once it is laid
// out), draws its rows where they scrolled to: in the scene painted from
// the last one, and on a screen that draws only where the scenes differ
// (a Differ, as the window's renderers), frame after frame. Painted
// anew whole at the end, nothing changes.
func TestMenuScrolledAsItOpensPaints(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame bool // asked in an OnFrame, else as the row is made
	}{{"OnFrame", true}, {"as made", false}} {
		t.Run(tc.name, func(t *testing.T) {
			asked := 0
			items := func(m *Menu) {
				for i := range 40 {
					label := fmt.Sprintf("Row %d", i)
					it := m.Item(label).OnClick(func() {})
					if i != 30 {
						continue
					}
					it.Content(func(MenuItemContent) {
						el := Text(label)
						if !tc.frame {
							el.ScrollIntoView(ScrollIntoViewOptions{})
							asked++
							return
						}
						OnFrame(func(Frame) bool {
							if el.Bounds().H == 0 {
								return true
							}
							el.ScrollIntoView(ScrollIntoViewOptions{})
							asked++
							return false
						})
					})
				}
			}
			tt := NewTester(func() {
				Column().Style(style.Padding(10)).Children(func() {
					PopoverMenuButton("Button", items)
				})
			}, 320, 300)
			defer tt.Close()
			var part raster.Renderer
			part.Render(tt.scene())
			tt.Click("Button")
			part.Render(tt.scene())
			for f := 0; f < 40; f++ {
				tt.Frame()
				s := tt.scene()
				part.Render(s)
				var whole raster.Image
				whole.Resize(s.Width, s.Height)
				raster.Render(&whole, s)
				if n := differingPixels(part.Image, whole); n != 0 {
					t.Fatalf("frame %d: %d bytes drawn in part differ from the frame drawn whole", f, n)
				}
			}
			if asked == 0 {
				t.Fatal("the row never asked to be shown")
			}
			row, ok := tt.Find("Row 30")
			menu, ok2 := tt.AccessByRole(RoleMenu, "")
			if !ok || !ok2 {
				t.Fatal("no row or no menu")
			}
			// Its label (the row less its padding) in view, as little
			// scrolled as shows it: at the menu's bottom.
			if p := menu.Bounds; row.Y+4 < p.Y || row.Y+row.H-4 > p.Y+p.H+1 || row.Y+row.H-4 < p.Y+p.H-12 {
				t.Errorf("Row 30 %v is not at the bottom of the menu %v", row, p)
			}
			tt.Advance(3 * time.Second) // the scroll bar's flash gone
			s := tt.scene()
			var was raster.Image
			was.Resize(s.Width, s.Height)
			raster.Render(&was, s)
			tt.e.markAll(dirtyPaint)
			tt.Frame()
			s = tt.scene()
			var now raster.Image
			now.Resize(s.Width, s.Height)
			raster.Render(&now, s)
			if n := differingPixels(was, now); n != 0 {
				t.Fatalf("painted anew whole, %d bytes differ from what the menu showed", n)
			}
		})
	}
}
