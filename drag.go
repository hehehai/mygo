package mygo

import (
	"errors"
	"image"
	"image/draw"
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// DragOptions configures a native data source. See package transfer for
// representations, lazy providers and copy/move operations.
type DragOptions = transfer.DragOptions
type DragResult = transfer.Result

var errDragBusy = errors.New("mygo: a native data drag is already active")

// dataSource is the core's one live native drag. Main thread only. Its
// random token can resolve a Go value only inside this process and only
// for this session; native data never contains a Go pointer.
type dataSource struct {
	w               *Window
	token           string
	data            transfer.Data
	local           any
	done            func(transfer.Result)
	finished        bool
	escaped         bool // canceled by the core: CancelDataDrag or destruction
	operations      transfer.Operation
	localOperations transfer.Operation
	localDroppedOp  transfer.Operation
	dropping        bool // one of this drag's drops is being delivered (content.go)
}

var activeDataDrag *dataSource

// StartDataDrag starts a native drag from this window's current pointer
// gesture. The window must show native UI. It returns after scheduling the
// drag; options.Done receives completion on the main thread. Use an
// element's DragData in package ui to start after the movement threshold.
// It is safe from any goroutine. An immediate validation error starts no
// session and does not call Done.
func (w *Window) StartDataDrag(data transfer.Data, options DragOptions) error {
	pix, width, height, previews := dragImages(options.Preview, options.Previews)
	return onMainValue(func() error {
		return w.startDataDragPrepared(data, nil, options, -1, -1, pix, width, height, previews)
	})
}

// CancelDataDrag cancels a native data drag sourced by this window. It is
// safe from any goroutine and does nothing when the window has no drag.
func (w *Window) CancelDataDrag() { onMain(func() { w.cancelDataDrag() }) }

func (w *Window) startDataDrag(data transfer.Data, local any, options DragOptions, x, y float64) error {
	pix, width, height, previews := dragImages(options.Preview, options.Previews)
	return w.startDataDragPrepared(data, local, options, x, y, pix, width, height, previews)
}

func (w *Window) checkDataDrag() error {
	if w.native == nil {
		return errDestroyed
	}
	if w.conn == nil {
		return errors.New("mygo: a data drag requires native UI")
	}
	if activeDataDrag != nil {
		return errDragBusy
	}
	return nil
}

func (w *Window) startDataDragPrepared(data transfer.Data, local any, options DragOptions, x, y float64, pix []byte, width, height int, previews []platform.DragPreview) error {
	if err := w.checkDataDrag(); err != nil {
		return err
	}
	formats := data.Formats()
	if len(formats) == 0 || slices.Contains(formats, platform.DragSessionFormat) {
		return errors.New("mygo: a data drag needs non-reserved representations")
	}
	operations := options.Operations.Allowed()
	if operations == transfer.None {
		return errors.New("mygo: no supported drag operation")
	}
	localOperations := operations
	if options.LocalOperations != transfer.None {
		localOperations = options.LocalOperations.Allowed()
		if localOperations == transfer.None {
			return errors.New("mygo: no supported local drag operation")
		}
	}
	src := &dataSource{
		w: w, token: randomText(), data: data.Snapshot(), local: local,
		done: options.Done, operations: operations, localOperations: localOperations,
	}
	activeDataDrag = src
	req := platform.DragRequest{
		Data: src.data, Session: src.token, Operations: operations, LocalOperations: localOperations,
		X: x, Y: y, Preview: pix, Width: width, Height: height,
		HotX: options.Hotspot.X, HotY: options.Hotspot.Y, Previews: previews, Origins: slices.Clone(options.Origins), Done: src.finish,
	}
	// OLE tracks in a nested event loop. Enter it after the input callback
	// returns, so UI input and frames are never suspended halfway through.
	postMain(func() {
		if src.ready() {
			src.w.conn.Surface.StartDataDrag(req)
		}
	})
	return nil
}

// ready reports whether a scheduled native drag can still start.
func (s *dataSource) ready() bool {
	if activeDataDrag != s {
		return false
	}
	if s.w.native == nil {
		s.w.cancelDataDrag()
		return false
	}
	return true
}

// setDataDragPreview shows img as the preview of the window's native
// drag, hot under the pointer, where the platform can change it.
func (w *Window) setDataDragPreview(img image.Image, hot image.Point) {
	s := activeDataDrag
	if s == nil || s.w != w || w.conn == nil || img == nil {
		return
	}
	ps, ok := w.conn.Surface.(platform.DragPreviewSurface)
	if !ok {
		return
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 4096 || b.Dy() > 4096 {
		return
	}
	pix, width, height := dragImage(img)
	ps.SetDataDragPreview(pix, width, height, hot.X, hot.Y)
}

// setDataDragPreviews shows imgs as the distinct previews of the window's
// multi-item native drag, hot under the pointer.
func (w *Window) setDataDragPreviews(imgs []image.Image, hot image.Point) {
	s := activeDataDrag
	if s == nil || s.w != w || w.conn == nil || len(imgs) == 0 {
		return
	}
	mps, ok := w.conn.Surface.(platform.MultiDragPreviewSurface)
	if !ok {
		w.setDataDragPreview(imgs[0], hot)
		return
	}
	previews := make([]platform.DragPreview, 0, len(imgs))
	for _, img := range imgs {
		if img == nil {
			continue
		}
		b := img.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 4096 || b.Dy() > 4096 {
			continue
		}
		pix, width, height := dragImage(img)
		previews = append(previews, platform.DragPreview{Pix: pix, Width: width, Height: height})
	}
	if len(previews) == 0 {
		return
	}
	mps.SetDataDragPreviews(previews, hot.X, hot.Y)
}

func dragImages(primary image.Image, list []image.Image) ([]byte, int, int, []platform.DragPreview) {
	if len(list) == 0 {
		pix, w, h := dragImage(primary)
		return pix, w, h, nil
	}
	previews := make([]platform.DragPreview, 0, len(list))
	for _, img := range list {
		if img == nil {
			continue
		}
		pix, w, h := dragImage(img)
		if len(pix) > 0 {
			previews = append(previews, platform.DragPreview{Pix: pix, Width: w, Height: h})
		}
	}
	if len(previews) == 0 {
		pix, w, h := dragImage(primary)
		return pix, w, h, nil
	}
	if primary != nil && primary != list[0] {
		pix, w, h := dragImage(primary)
		return pix, w, h, previews
	}
	return previews[0].Pix, previews[0].Width, previews[0].Height, previews
}

func dragImage(img image.Image) ([]byte, int, int) {
	if img == nil {
		return nil, 0, 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		panic("mygo: drag preview size must be 1..4096 pixels")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	for i := 0; i < len(rgba.Pix); i += 4 {
		rgba.Pix[i], rgba.Pix[i+2] = rgba.Pix[i+2], rgba.Pix[i]
	}
	return rgba.Pix, w, h
}

func (s *dataSource) finish(result transfer.Result) {
	if s.finished {
		return
	}
	s.finished = true
	allowed := s.operations
	if s.localDroppedOp != transfer.None {
		// Windows OLE and GTK only carry one source mask, so an in-process
		// drop may reply with the external mask while executing LocalOperations.
		if result.Err == nil && !result.Canceled && result.Operation != transfer.None {
			result.Operation = s.localDroppedOp
		}
		allowed = s.localOperations
	}
	if op := result.Operation; op != transfer.None && ((op != transfer.Copy && op != transfer.Move) || op&allowed == 0) {
		result = transfer.Result{Point: result.Point, Err: errors.New("mygo: destination returned a disallowed drag operation")}
	}
	if result.Err != nil || result.Canceled {
		result.Operation = transfer.None
	}
	if result.Operation == transfer.None && result.Err == nil {
		result.Canceled = true
	}
	result.Escaped = result.Canceled && (result.Escaped || s.escaped)
	if activeDataDrag == s {
		activeDataDrag = nil
	}
	s.data, s.local = transfer.Data{}, nil
	if done := s.done; done != nil {
		s.done = nil
		done(result)
	}
}

// contentCancelDataDrag is the content's cancel (the source of the
// system's drag gone, a press the drag should have taken): nothing once
// the drag is dropped in this process. The system's drag ends on its own
// as the drop returns, with the drop's operation; given up then, it would
// end canceled, and the way macOS's is given up — an Escape posted to its
// loop — would reach the window after it, as a key the user pressed. A
// drop that takes its source out at once (the window shows what the drop
// did: a search) did so (Refto #241).
func (w *Window) contentCancelDataDrag() {
	if s := activeDataDrag; s != nil && s.w == w && (s.dropping || s.localDroppedOp != transfer.None) {
		return
	}
	w.cancelDataDrag()
}

// deliveringDrop marks the active drag as being dropped while d, one of
// its drops, is delivered (to this window or another of the process); the
// func returned unmarks it.
func deliveringDrop(d *platform.DataDragEvent) func() {
	s := activeDataDrag
	if d == nil || !d.Resolved || s == nil || d.Session == "" || s.token != d.Session {
		return func() {}
	}
	s.dropping = true
	return func() { s.dropping = false }
}

func (w *Window) cancelDataDrag() {
	if s := activeDataDrag; s != nil && s.w == w {
		// Invalidate the registry before callbacks or a native cancel can
		// reenter. The backend may report completion later; finish is once.
		activeDataDrag = nil
		s.escaped = true
		if w.conn != nil {
			w.conn.Surface.CancelDataDrag()
		}
		s.finish(transfer.Result{Canceled: true, Escaped: true, Point: cursorPoint()})
	}
}

// pointerTeller is the content's Conn.Pointer: nil where the system does
// not tell where its pointer is (Wayland, the web, phones).
func (w *Window) pointerTeller() func() (x, y float64, in bool) {
	if k, ok := backend().Screen().(platform.CursorKnower); !ok || !k.CursorKnown() {
		return nil
	}
	return w.systemPointer
}

// systemPointer is where the system's pointer is in the window's content,
// in its DIPs, and whether it is over the content.
func (w *Window) systemPointer() (x, y float64, in bool) {
	if w.native == nil {
		return 0, 0, false
	}
	p := backend().Screen().CursorPoint()
	b := w.native.ContentBounds()
	x, y = float64(p.X-b.X), float64(p.Y-b.Y)
	return x, y, x >= 0 && y >= 0 && x < float64(b.Width) && y < float64(b.Height)
}

// cursorPoint is where a drag the core ends itself ended.
func cursorPoint() image.Point {
	p := backend().Screen().CursorPoint()
	return image.Point{X: p.X, Y: p.Y}
}

func resolveDataDrag(d *platform.DataDragEvent) {
	if d == nil {
		return
	}
	d.Local = nil
	if d.Resolved {
		d.Data, d.Resolved = transfer.Data{}, false
	}
	if s := activeDataDrag; s != nil && d.Session != "" && s.token == d.Session {
		d.Local, d.Data = s.local, s.data
		d.Resolved = true
		d.Offer.Formats = s.data.Formats()
		if s.localOperations != s.operations && !d.NativeLocalOperations {
			d.Offer.Operations = s.localOperations
		}
	}
}

func recordLocalDrop(d *platform.DataDragEvent) {
	if d == nil || !d.Resolved || d.Operation == transfer.None {
		return
	}
	if s := activeDataDrag; s != nil && d.Session != "" && s.token == d.Session {
		s.localDroppedOp = d.Operation
	}
}
