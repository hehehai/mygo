package richtext

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestPasteHook(t *testing.T) {
	doc := NewDocument(NewText("hi"))
	var called int
	var gotFormats []transfer.Format
	tt := ui.NewTester(func() {
		Editor(doc, EditorOptions{
			OnPaste: func(clip transfer.Data, offered []transfer.Format) bool {
				called++
				gotFormats = offered
				return true
			},
		}).Style(style.Width(300), style.Height(150))
	}, 320, 180)
	tt.ClickAt(ui.Point{X: 20, Y: 20})

	// Plain text does not invoke OnPaste.
	tt.SetClipboard(" plain")
	tt.Key(ui.Cmd, ui.KeyV)
	if called != 0 {
		t.Fatalf("plain text triggered OnPaste (%d)", called)
	}

	// PNG invokes OnPaste and suppresses default paste when returning true.
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte{0x89, 0x50, 0x4e, 0x47}))))
	tt.Key(ui.Cmd, ui.KeyV)
	if called != 1 || len(gotFormats) == 0 {
		t.Fatalf("PNG paste: called=%d formats=%v", called, gotFormats)
	}
}

func TestImageResizeAndAttachmentRect(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	bm := ui.NewBitmap(img)
	doc := NewDocument(NewText(""))
	doc.InsertAttachment(&Attachment{Image: bm, Width: 100, Height: 50})

	tt := ui.NewTester(func() {
		Editor(doc, EditorOptions{}).Style(style.Width(300), style.Height(200))
	}, 320, 220)

	r, ok := doc.AttachmentRect(0)
	if !ok || r.W < 95 || r.W > 105 || r.H < 45 || r.H > 55 {
		t.Fatalf("AttachmentRect = %+v (ok=%v)", r, ok)
	}

	// Click picture to select it alone.
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	a, z := doc.Selection()
	if a != 0 || z != 1 {
		t.Fatalf("selection after picture click = (%d, %d), want (0, 1)", a, z)
	}

	// Drag bottom-right corner right by 50 DIPs -> width 150, height 75.
	br := ui.Point{X: r.X + r.W, Y: r.Y + r.H}
	tt.Drag(br, ui.Point{X: br.X + 50, Y: br.Y + 25})
	r2, ok := doc.AttachmentRect(0)
	if !ok || r2.W < 145 || r2.W > 155 || r2.H < 70 || r2.H > 80 {
		t.Fatalf("AttachmentRect after resize = %+v (ok=%v)", r2, ok)
	}
}
