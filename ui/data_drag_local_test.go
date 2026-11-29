package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/transfer"
)

type localValue struct{ name string }

// TestDraggedDataBack: a drag an element of the window started (DragData
// with Drag) and dropped back on the window comes with its value: an
// element taking the value gets it, not the data, and an element taking
// only the data gets the data; DataDrag follows it wherever it is.
func TestDraggedDataBack(t *testing.T) {
	var value *localValue
	var data []transfer.Drop
	var info DataDragInfo
	var dragging bool
	var results []transfer.Result
	v := &localValue{"a"}
	tt := coreNewTester(func(c *context) {
		coreBox(c).Size(80, 40).Drag(v).DragData(transfer.TextData("out"), transfer.DragOptions{Done: func(r transfer.Result) { results = append(results, r) }})
		opts := transfer.DropOptions{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy | transfer.Move}
		typed := coreBox(c).Size(100, 50)
		if d, ok := coreDrop[*localValue](typed); ok {
			value = d
		}
		files := coreBox(c).Size(100, 50)
		if d, ok := coreDropData(files, opts); ok {
			data = append(data, d)
		}
		info, dragging = c.DataDrag()
	}, 200, 200)
	tt.Press(10, 10)
	tt.Move(20, 20)
	if _, ok := tt.DraggedData(); !ok {
		t.Fatal("no drag")
	}
	if tt.DragDraggedDataOver(150, 150, transfer.None) { // over nothing that takes it, but followed
		t.Fatal("taken over nothing")
	}
	if !dragging || info.X != 150 || info.Y != 150 || info.Local != v {
		t.Fatalf("DataDrag %+v %v", info, dragging)
	}
	if !tt.DropDraggedDataAt(20, 60, transfer.Copy) {
		t.Fatal("the value's target refused it")
	}
	tt.Frame()
	if value != v || len(data) != 0 {
		t.Fatalf("value %v data %v", value, data)
	}
	if len(results) != 1 || results[0].Operation != transfer.Copy {
		t.Fatalf("results %+v", results)
	}
	tt.Frame()
	if dragging {
		t.Fatal("DataDrag after the drop")
	}
	tt.Press(10, 10)
	tt.Move(20, 20)
	value = nil
	if !tt.DropDraggedDataAt(20, 110, transfer.None) {
		t.Fatal("the data's target refused it")
	}
	tt.Frame()
	if value != nil || len(data) != 1 {
		t.Fatalf("value %v data %v", value, data)
	}
	if b, _ := data[0].Data.Read(transfer.Text); string(b) != "out" {
		t.Fatalf("dropped %q", b)
	}
}

// TestScaleDataDrag: the preview of a drag the window started is shown
// smaller and back, the point pressed kept under the pointer.
func TestScaleDataDrag(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	scale := float32(1)
	tt := coreNewTester(func(c *context) {
		coreBox(c).Size(100, 60).DragData(transfer.TextData("out"), transfer.DragOptions{Preview: src, Hotspot: image.Pt(50, 30)})
		c.ScaleDataDrag(scale)
	}, 200, 200)
	tt.Press(50, 30)
	tt.Move(60, 40)
	img, hot := tt.DraggedPreview()
	if img != image.Image(src) || hot != image.Pt(50, 30) {
		t.Fatalf("preview %v %v", img.Bounds(), hot)
	}
	scale = 0.5
	tt.Frame()
	img, hot = tt.DraggedPreview()
	if img.Bounds() != image.Rect(0, 0, 50, 30) || hot != image.Pt(25, 15) {
		t.Fatalf("half: %v %v", img.Bounds(), hot)
	}
	if c := color.RGBAModel.Convert(img.At(10, 10)).(color.RGBA); c.R != 255 || c.A != 255 {
		t.Fatalf("pixel %v", c)
	}
	scale = 1
	tt.Frame()
	if img, hot = tt.DraggedPreview(); img.Bounds() != src.Bounds() || hot != image.Pt(50, 30) {
		t.Fatalf("back: %v %v", img.Bounds(), hot)
	}
	tt.FinishDataDrag(transfer.Result{Canceled: true})
	if img, _ = tt.DraggedPreview(); img != nil {
		t.Fatal("a preview after the drag")
	}
	scale = 0.5
	tt.Frame() // no drag: nothing
}

// TestDropEffect: an element taking this process's value tells the effect
// of a drop there (DropEffect: a move, a copy with Option), which the
// platform shows and the source is told; None does not take it there,
// the element around taking the data does; without DropEffect it is a
// copy. Other apps are offered the source's Operations only, its own
// windows Local too.
func TestDropEffect(t *testing.T) {
	v := &localValue{"a"}
	var results []transfer.Result
	var dropped *localValue
	var outer []transfer.Drop
	tt := coreNewTester(func(c *context) {
		coreBox(c).Size(80, 40).Drag(v).DragData(transfer.TextData("out"), transfer.DragOptions{Local: transfer.Copy | transfer.Move, Done: func(r transfer.Result) { results = append(results, r) }})
		around := coreColumn(c).Size(200, 150).Children(func() {
			moves := coreBox(c).Size(100, 50)
			moves.DropEffect(func(_ any, o transfer.Offer) transfer.Operation {
				if o.Suggested == transfer.Copy {
					return transfer.Copy
				}
				return transfer.Move
			})
			if d, ok := coreDrop[*localValue](moves); ok {
				dropped = d
			}
			refuses := coreBox(c).Size(100, 50)
			refuses.DropEffect(func(any, transfer.Offer) transfer.Operation { return transfer.None })
			coreDrop[*localValue](refuses)
		})
		if d, ok := coreDropData(around, transfer.DropOptions{Formats: []transfer.Format{transfer.Text}}); ok {
			outer = append(outer, d)
		}
		plain := coreBox(c).Size(100, 50)
		coreDrop[*localValue](plain)
	}, 300, 300)
	tt.Press(10, 10)
	tt.Move(20, 20)
	if other, local := tt.DraggedOperations(); other != transfer.Copy || local != transfer.Copy|transfer.Move {
		t.Fatalf("offered other apps %v, this process %v", other, local)
	}
	// Inside around (y 40..190, taking the data): moves 40..90, refuses
	// 90..140; plain 190..240.
	if !tt.DragDraggedDataOver(20, 60, transfer.None) || tt.DragOperation() != transfer.Move {
		t.Fatalf("over the mover: %v", tt.DragOperation())
	}
	if !tt.DragDraggedDataOver(20, 60, transfer.Copy) || tt.DragOperation() != transfer.Copy {
		t.Fatalf("over the mover with Option: %v", tt.DragOperation())
	}
	if !tt.DragDraggedDataOver(20, 110, transfer.None) || tt.DragOperation() != transfer.Copy { // around's data
		t.Fatalf("over the refuser: %v", tt.DragOperation())
	}
	if !tt.DragDraggedDataOver(20, 160, transfer.None) || tt.DragOperation() != transfer.Copy { // around: its data, a copy
		t.Fatalf("over the data's target: %v", tt.DragOperation())
	}
	if !tt.DragDraggedDataOver(20, 210, transfer.None) || tt.DragOperation() != transfer.Copy {
		t.Fatalf("over the plain target: %v", tt.DragOperation())
	}
	if !tt.DropDraggedDataAt(20, 60, transfer.None) {
		t.Fatal("the mover refused it")
	}
	tt.Frame()
	if dropped != v || len(outer) != 0 || len(results) != 1 || results[0].Operation != transfer.Move {
		t.Fatalf("dropped %v outer %v results %+v", dropped, outer, results)
	}
	// Not taken by the refuser: the data's target around has it.
	tt.Press(10, 10)
	tt.Move(20, 20)
	if !tt.DropDraggedDataAt(20, 110, transfer.None) {
		t.Fatal("nothing took it")
	}
	tt.Frame()
	if len(outer) != 1 || len(results) != 2 || results[1].Operation != transfer.Copy {
		t.Fatalf("outer %v results %+v", outer, results)
	}
	// Over nothing that takes it: refused, the drag goes back.
	tt.Press(10, 10)
	tt.Move(20, 20)
	if tt.DropDraggedDataAt(250, 280, transfer.None) || tt.DragOperation() != transfer.None {
		t.Fatalf("taken over nothing: %v", tt.DragOperation())
	}
	if len(results) != 3 || !results[2].Canceled {
		t.Fatalf("results %+v", results)
	}
	// A source offering its windows only a copy: a wanted move is a copy.
	tt2 := coreNewTester(func(c *context) {
		coreBox(c).Size(80, 40).Drag(v).DragData(transfer.TextData("out"))
		moves := coreBox(c).Size(100, 50)
		moves.DropEffect(func(any, transfer.Offer) transfer.Operation { return transfer.Move })
		coreDrop[*localValue](moves)
	}, 300, 300)
	tt2.Press(10, 10)
	tt2.Move(20, 20)
	if other, local := tt2.DraggedOperations(); other != transfer.Copy || local != transfer.Copy {
		t.Fatalf("default offers %v %v", other, local)
	}
	if !tt2.DragDraggedDataOver(20, 60, transfer.None) || tt2.DragOperation() != transfer.Copy {
		t.Fatalf("copy-only source: %v", tt2.DragOperation())
	}
}

func assertCornersTransparentAndClean(t *testing.T, img image.Image, label string, maxStraightR uint8) {
	t.Helper()
	rgba, ok := img.(*image.RGBA)
	if !ok {
		t.Fatalf("%s: expected *image.RGBA, got %T", label, img)
	}
	b := rgba.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		t.Fatalf("%s: unexpectedly small preview %dx%d", label, w, h)
	}
	corners := [4][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}}
	for _, pt := range corners {
		c := rgba.RGBAAt(b.Min.X+pt[0], b.Min.Y+pt[1])
		if c.A != 0 {
			t.Fatalf("%s: corner (%d,%d) not transparent: %+v", label, pt[0], pt[1], c)
		}
	}
	center := rgba.RGBAAt(b.Min.X+w/2, b.Min.Y+h/2)
	if center.A != 255 {
		t.Fatalf("%s: center not opaque: %+v", label, center)
	}
	aaCount := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := rgba.RGBAAt(x, y)
			if c.R > c.A || c.G > c.A || c.B > c.A {
				t.Fatalf("%s: premultiplied invariant violated at (%d,%d): %+v", label, x, y, c)
			}
			if c.A > 20 && c.A < 235 {
				aaCount++
				if maxStraightR > 0 {
					sr := uint8(int(c.R) * 255 / int(c.A))
					if sr > maxStraightR {
						t.Fatalf("%s: white halo detected at (%d,%d): premul=%+v straightR=%d > %d", label, x, y, c, sr, maxStraightR)
					}
				}
			}
		}
	}
	if aaCount == 0 {
		t.Fatalf("%s: expected anti-aliased corner pixels (0 < A < 255), got 0", label)
	}
}

// TestDataPreviewRoundedCorners verifies that dataPreview masks rounded
// elements with anti-aliased transparent corners (no opaque page-background
// triangles and no white halo) at both 1.0x and ScaleDataDrag(0.76), while
// leaving square elements (Radius 0) untouched.
func TestDataPreviewRoundedCorners(t *testing.T) {
	scale := float32(1)
	tt := coreNewTester(func(c *context) {
		coreBox(c).Size(240, 240).Background(RGB(255, 255, 255)).Padding(20).Gap(16).Children(func() {
			coreBox(c).Size(120, 90).Radius(14).Background(RGB(28, 48, 86)).
				DragData(transfer.TextData("rounded"))
			coreBox(c).Size(80, 50).Background(RGB(40, 120, 60)).
				DragData(transfer.TextData("square"))
		})
		c.ScaleDataDrag(scale)
	}, 240, 240)

	// Rounded element at 1.0x and 0.76x
	tt.Press(60, 55)
	tt.Move(72, 65)
	img, _ := tt.DraggedPreview()
	if img == nil {
		t.Fatal("missing rounded drag preview")
	}
	assertCornersTransparentAndClean(t, img, "rounded-1.0", 80)

	scale = 0.76
	tt.Frame()
	scaled, _ := tt.DraggedPreview()
	if scaled == nil {
		t.Fatal("missing scaled rounded drag preview")
	}
	if scaled.Bounds().Dx() >= img.Bounds().Dx() {
		t.Fatalf("expected scaled preview smaller than %v, got %v", img.Bounds(), scaled.Bounds())
	}
	assertCornersTransparentAndClean(t, scaled, "rounded-0.76", 80)
	tt.FinishDataDrag(transfer.Result{Canceled: true})

	// Square element (Radius 0): corners remain opaque (zero side effect).
	scale = 1
	tt.Frame()
	tt.Press(50, 145)
	tt.Move(62, 155)
	sq, _ := tt.DraggedPreview()
	if sq == nil {
		t.Fatal("missing square drag preview")
	}
	sqRGBA := sq.(*image.RGBA)
	if c := sqRGBA.RGBAAt(0, 0); c.A != 255 {
		t.Fatalf("square element corner should stay opaque, got %+v", c)
	}
	tt.FinishDataDrag(transfer.Result{Canceled: true})
}

// TestDataPreviewMultiDistinct verifies lazy PreviewFrom and independent
// scaling of distinct multi-item drag previews.
func TestDataPreviewMultiDistinct(t *testing.T) {
	makeRounded := func(col color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 100, 80))
		for y := 0; y < 80; y++ {
			for x := 0; x < 100; x++ {
				img.SetRGBA(x, y, col)
			}
		}
		raster.MaskRoundedRect(img, scene.Rect{W: 100, H: 80}, [4]float32{12, 12, 12, 12}, false)
		return img
	}

	calls := 0
	scale := float32(1)
	cols := []color.RGBA{
		{220, 60, 50, 255},
		{40, 110, 220, 255},
		{45, 175, 95, 255},
	}
	tt := coreNewTester(func(c *context) {
		coreBox(c).Size(100, 80).Radius(12).Background(RGB(220, 60, 50)).
			DragData(transfer.TextData("multi"), transfer.DragOptions{
				PreviewFrom: func() ([]image.Image, image.Point) {
					calls++
					out := make([]image.Image, len(cols))
					for i, col := range cols {
						out[i] = makeRounded(col)
					}
					return out, image.Pt(-1, -1)
				},
			})
		c.ScaleDataDrag(scale)
	}, 200, 200)

	// Normal frames and hover never invoke PreviewFrom.
	tt.Move(40, 30)
	tt.Frame()
	if calls != 0 {
		t.Fatalf("PreviewFrom called before drag start: %d", calls)
	}

	// Start drag: invoked once, auto-computed press hotspot, 3 distinct previews.
	tt.Press(40, 30)
	tt.Move(52, 40)
	if calls != 1 {
		t.Fatalf("expected 1 lazy PreviewFrom call, got %d", calls)
	}
	previews, hot := tt.DraggedPreviews()
	if len(previews) != 3 {
		t.Fatalf("expected 3 previews, got %d", len(previews))
	}
	if hot != image.Pt(40, 30) {
		t.Fatalf("expected auto hotspot (40,30), got %v", hot)
	}
	for i, img := range previews {
		assertCornersTransparentAndClean(t, img, "multi-1.0", 0)
		got := img.(*image.RGBA).RGBAAt(50, 40)
		if got != cols[i] {
			t.Fatalf("preview[%d] center = %+v, want %+v", i, got, cols[i])
		}
	}

	// ScaleDataDrag(0.76) scales every preview independently while keeping distinct colors and transparent corners.
	scale = 0.76
	tt.Frame()
	scaled, shot := tt.DraggedPreviews()
	if len(scaled) != 3 {
		t.Fatalf("expected 3 scaled previews, got %d", len(scaled))
	}
	if shot.X <= 0 || shot.X >= scaled[0].Bounds().Dx() {
		t.Fatalf("scaled hotspot out of bounds: %v in %v", shot, scaled[0].Bounds())
	}
	for i, img := range scaled {
		assertCornersTransparentAndClean(t, img, "multi-0.76", 0)
		b := img.Bounds()
		if b.Dx() != 76 || b.Dy() != 61 {
			t.Fatalf("scaled[%d] bounds = %v, want 76x61", i, b)
		}
		got := img.(*image.RGBA).RGBAAt(b.Dx()/2, b.Dy()/2)
		if got != cols[i] {
			t.Fatalf("scaled[%d] center = %+v, want %+v", i, got, cols[i])
		}
	}
	tt.FinishDataDrag(transfer.Result{Canceled: true})
	if after, _ := tt.DraggedPreviews(); after != nil {
		t.Fatalf("expected nil previews after finish, got %d", len(after))
	}
}
