package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestAlignFirstLinesAndCursorImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	pin := NewImageCursor(img, 2, 4, 4)

	var textEl, iconEl Element
	tt := NewTester(func() {
		Row().Style(style.Align(style.Start), style.Gap(8)).AlignFirstLines().Children(func() {
			textEl = Text("Hello\nWorld").Style(style.FontSize(20))
			iconEl = Box().Style(style.Width(10), style.Height(10)).CursorImage(pin)
		})
	}, 400, 200)

	tr := textEl.Bounds()
	ir := iconEl.Bounds()
	if ir.Y <= tr.Y {
		t.Fatalf("AlignFirstLines did not shift short icon down onto first line: text=%+v icon=%+v", tr, ir)
	}

	tt.MoveTo(Point{X: ir.X + ir.W/2, Y: ir.Y + ir.H/2})
	if tt.CursorImage() != pin {
		t.Fatalf("CursorImage = %v, want pin", tt.CursorImage())
	}
	tt.MoveTo(Point{X: tr.X + 2, Y: tr.Y + 2})
	if tt.CursorImage() != nil {
		t.Fatalf("CursorImage outside icon = %v, want nil", tt.CursorImage())
	}
}
