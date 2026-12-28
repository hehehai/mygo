package ui

import (
	"image"
	"image/color"
	"slices"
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

func TestTesterDraggedDataLocalAndPreviews(t *testing.T) {
	type payload struct{ ID string }
	var droppedLocal any
	var doneResult transfer.Result

	tt := NewTester(func() {
		Row().Style(style.Width(200), style.Height(100), style.Align(style.Start)).Children(func() {
			Box().
				Style(style.Width(60), style.Height(60), style.Radius(10), style.Background(style.RGB(200, 50, 50))).
				Drag(payload{ID: "card-1"}).
				DragData(transfer.TextData("card-1"), transfer.DragOptions{
					Operations:      transfer.Copy,
					LocalOperations: transfer.Move | transfer.Copy,
					Done:            func(r transfer.Result) { doneResult = r },
				})
			Box().Style(style.Width(80), style.Height(60)).OnDrop(func(p payload, _ Point) {
				droppedLocal = p
			})
		})
	}, 200, 100)

	// Start drag on the rounded source card (drag > 4 DIPs).
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 30, Y: 30})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 40, Y: 30})
	if tt.DataDrag() == nil {
		t.Fatal("DataDrag did not start")
	}

	// Default rounded preview should be masked at corners.
	img, hot := tt.DraggedPreview()
	if img == nil {
		t.Fatal("DraggedPreview returned nil")
	}
	if img.Bounds().Dx() != 60 || img.Bounds().Dy() != 60 || hot != (image.Point{X: 30, Y: 30}) {
		t.Fatalf("DraggedPreview bounds=%v hot=%v", img.Bounds(), hot)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("rounded preview corner alpha = %d, want 0", a)
	}

	// ScaleDataDrag updates DraggedPreview via scalePreviewImage.
	tt.e.ctx.ScaleDataDrag(0.5)
	scaledImg, scaledHot := tt.DraggedPreview()
	if scaledImg == nil || scaledImg.Bounds().Dx() != 30 || scaledImg.Bounds().Dy() != 30 || scaledHot != (image.Point{X: 15, Y: 15}) {
		t.Fatalf("scaled DraggedPreview bounds=%v hot=%v", scaledImg.Bounds(), scaledHot)
	}

	// DragDraggedDataOver & DropDraggedDataAt carry Local payload.
	target := Point{X: 100, Y: 30}
	if !tt.DragDraggedDataOver(target, transfer.Copy) {
		t.Fatal("DragDraggedDataOver over drop target returned false")
	}
	op := tt.DropDraggedDataAt(target, transfer.Copy)
	if op != transfer.Copy {
		t.Fatalf("DropDraggedDataAt op = %v, want Copy", op)
	}
	if got, ok := droppedLocal.(payload); !ok || got.ID != "card-1" {
		t.Fatalf("dropped Local = %#v, want payload{ID:card-1}", droppedLocal)
	}
	if doneResult.Operation != transfer.Copy || doneResult.Canceled {
		t.Fatalf("Done result = %+v, want Copy", doneResult)
	}
	if tt.DataDrag() != nil {
		t.Fatal("DataDrag not cleared after drop")
	}
	if p, _ := tt.DraggedPreview(); p != nil {
		t.Fatal("DraggedPreview not cleared after drop")
	}
}

func TestTesterDraggedPreviewsMultiSelect(t *testing.T) {
	mk := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 40, 20))
		for y := 0; y < 20; y++ {
			for x := 0; x < 40; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	p1 := mk(color.RGBA{R: 255, A: 255})
	p2 := mk(color.RGBA{B: 255, A: 255})

	tt := NewTester(func() {
		Box().
			Style(style.Width(60), style.Height(60)).
			DragData(transfer.TextData("multi"), transfer.DragOptions{
				PreviewFrom: func() ([]image.Image, image.Point) {
					return []image.Image{p1, p2}, image.Point{X: 20, Y: 10}
				},
			})
	}, 120, 120)

	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 20})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 20})

	imgs, hot := tt.DraggedPreviews()
	if len(imgs) != 2 || hot != (image.Point{X: 20, Y: 10}) {
		t.Fatalf("DraggedPreviews len=%d hot=%v", len(imgs), hot)
	}
	tt.e.ctx.ScaleDataDrag(0.5)
	imgs2, hot2 := tt.DraggedPreviews()
	if len(imgs2) != 2 || imgs2[0].Bounds().Dx() != 20 || imgs2[1].Bounds().Dx() != 20 || hot2 != (image.Point{X: 10, Y: 5}) {
		t.Fatalf("scaled DraggedPreviews len=%d b0=%v b1=%v hot=%v", len(imgs2), imgs2[0].Bounds(), imgs2[1].Bounds(), hot2)
	}
	tt.FinishDataDrag(transfer.Result{Canceled: true})
}

// TestDragOrigins: OriginsFrom is asked once the drag starts, after
// PreviewFrom, and the drag carries its rectangles to the platform.
func TestDragOrigins(t *testing.T) {
	var order []string
	tt := NewTester(func() {
		Box().
			Style(style.Width(60), style.Height(60)).
			DragData(transfer.TextData("lift"), transfer.DragOptions{
				PreviewFrom: func() ([]image.Image, image.Point) {
					order = append(order, "previews")
					return []image.Image{image.NewRGBA(image.Rect(0, 0, 8, 8))}, image.Point{X: 4, Y: 4}
				},
				OriginsFrom: func() []image.Rectangle {
					order = append(order, "origins")
					return []image.Rectangle{image.Rect(2, 3, 50, 40)}
				},
			})
	}, 120, 120)
	defer tt.Close()
	if len(order) != 0 {
		t.Fatalf("asked before a drag: %v", order)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 20})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 20})
	d := tt.DataDrag()
	if d == nil {
		t.Fatal("no drag")
	}
	if want := []image.Rectangle{image.Rect(2, 3, 50, 40)}; !slices.Equal(d.Options.Origins, want) {
		t.Fatalf("Origins = %v, want %v", d.Options.Origins, want)
	}
	if !slices.Equal(order, []string{"previews", "origins"}) {
		t.Fatalf("order = %v", order)
	}
	tt.FinishDataDrag(transfer.Result{Canceled: true})
}

func TestDropEffect(t *testing.T) {
	type item struct{ Name string }
	var dropped []string

	tt := NewTester(func() {
		Row().Style(style.Width(260), style.Height(100), style.Align(style.Start)).Children(func() {
			Box().
				Style(style.Width(60), style.Height(60)).
				Drag(item{Name: "doc"}).
				DragData(transfer.TextData("doc"), transfer.DragOptions{
					Operations:      transfer.Copy,
					LocalOperations: transfer.Move | transfer.Copy,
				})
			// Folder target: Move by default, Copy when Option suggests Copy.
			Box().
				Style(style.Width(80), style.Height(60)).
				OnDrop(func(it item, _ Point) { dropped = append(dropped, "folder:"+it.Name) }).
				DropEffect(func(v any, o transfer.Offer) transfer.Operation {
					if o.Suggested == transfer.Copy {
						return transfer.Copy
					}
					return transfer.Move
				})
			// Declining target: returns transfer.None.
			Box().
				Style(style.Width(80), style.Height(60)).
				OnDrop(func(it item, _ Point) { dropped = append(dropped, "declined:"+it.Name) }).
				DropEffect(func(v any, o transfer.Offer) transfer.Operation {
					return transfer.None
				})
		})
	}, 260, 100)

	startDrag := func() {
		tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 20})
		tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 20})
	}

	// Default drop on folder negotiates Move.
	startDrag()
	if op := tt.DropDraggedDataAt(Point{X: 100, Y: 20}, transfer.None); op != transfer.Move {
		t.Fatalf("DropEffect default op = %v, want Move", op)
	}
	// Option-suggested drop on folder negotiates Copy.
	startDrag()
	if op := tt.DropDraggedDataAt(Point{X: 100, Y: 20}, transfer.Copy); op != transfer.Copy {
		t.Fatalf("DropEffect Option op = %v, want Copy", op)
	}
	// Declining target returns false / None and does not run OnDrop.
	startDrag()
	if tt.DragDraggedDataOver(Point{X: 180, Y: 20}, transfer.None) {
		t.Fatal("declining DropEffect target accepted hover")
	}
	if op := tt.DropDraggedDataAt(Point{X: 180, Y: 20}, transfer.None); op != transfer.None {
		t.Fatalf("declining DropEffect drop op = %v, want None", op)
	}
	if len(dropped) != 2 || dropped[0] != "folder:doc" || dropped[1] != "folder:doc" {
		t.Fatalf("dropped = %v", dropped)
	}
}
