package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

func TestDataDragInfoAndScale(t *testing.T) {
	var seen DataDragInfo
	var active bool
	tt := NewTester(func() {
		c := Current()
		Box().Style(style.Width(200), style.Height(200)).OnDataDrop(transfer.DropOptions{
			Formats: []transfer.Format{transfer.Text, transfer.PromisedFiles},
		}, func(transfer.Drop) {})
		Effect(func() {
			seen, active = c.DataDrag()
			if active {
				c.ScaleDataDrag(0.5)
			}
		})
	}, 200, 200)

	ev := &platform.DataDragEvent{
		Offer: transfer.Offer{
			Formats:    []transfer.Format{transfer.Text, transfer.PromisedFiles},
			Operations: transfer.Copy,
		},
		Local: "local-item",
	}
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 40, Y: 50, Drag: ev})
	if !active || seen.At != (Point{X: 40, Y: 50}) || seen.Local != "local-item" {
		t.Fatalf("DataDrag = %+v (active=%v)", seen, active)
	}
	if tt.DragScale() != 0.5 {
		t.Fatalf("DragScale = %v, want 0.5", tt.DragScale())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragLeave})
	if active {
		t.Fatal("DataDrag still active after leave")
	}

	// Verify area-averaged rounded scaling helper.
	src := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	dst, hot := scalePreviewImage(src, image.Point{X: 20, Y: 10}, 8, 0.5)
	if dst.Rect.Dx() != 20 || dst.Rect.Dy() != 20 || hot != (image.Point{X: 10, Y: 5}) {
		t.Fatalf("scaled = %v hot=%v", dst.Rect, hot)
	}
	if dst.RGBAAt(0, 0).A != 0 || dst.RGBAAt(10, 10).A != 255 {
		t.Fatalf("rounded mask failed: corner=%v center=%v", dst.RGBAAt(0, 0), dst.RGBAAt(10, 10))
	}
}
