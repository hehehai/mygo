package ui

import (
	"image"
	"image/draw"
	"slices"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// What a Tester's window does of the platform features (platform.go):
// its host records what the view asks of the window, and the Tester sends
// what the window would.

// testPlatform is what a Tester's host records of the platform features.
type testPlatform struct {
	// placed is where the last frame placed web views.
	placed []platform.WebViewPlacement
	// embed stands for the window hosting a view of the platform
	// (NativeView), nil for none.
	embed func(h uintptr, gone func()) platform.WebView
	// drags and doubles count the moves of the window a DragWindow
	// handle started, and the double clicks on one the window had.
	drags, doubles int
	bar            TitleBar
	barChanged     func()
	maxButton      Rect
	dataDrag       *DraggedData
	dragPreview    image.Image
	dragPreviews   []image.Image
	dragHot        image.Point
	basePreviews   []*image.RGBA
	baseHot        image.Point
	formats        []transfer.Format
	glass          bool
	material       bool
	glassPlaced    []platform.GlassPlacement
	// hidden and region are what SetWindowHidden and SetRegion set.
	hidden bool
	region i18n.Region
	// capturing says the content takes every key first (CaptureKeys);
	// menuKeys are the shortcuts of the window's menus, by item
	// (SetMenuShortcut).
	capturing bool
	menuKeys  map[KeyShortcut]string
	// pointer is where SetSystemPointer put the system's pointer.
	pointer                 Point
	pointerIn, pointerKnown bool
}

// DraggedData is a drag of data an element started (Element.DragData),
// as the system would drag it.
type DraggedData struct {
	Data    transfer.Data
	Local   any
	Options transfer.DragOptions
	At      Point
}

func (h *testHost) webViewOf(v NativeWebView) platform.WebView { return v.SurfaceWebView(nil) }

func (h *testHost) embedView(view uintptr, gone func()) platform.WebView {
	if h.plat.embed == nil {
		return nil
	}
	return h.plat.embed(view, gone)
}

func (h *testHost) placeWebViews(list []platform.WebViewPlacement) {
	h.plat.placed = slices.Clone(list)
}

func (h *testHost) startDrag()             { h.plat.drags++ }
func (h *testHost) titleBarDoubleClicked() { h.plat.doubles++ }
func (h *testHost) titleBar() TitleBar     { return h.plat.bar }
func (h *testHost) watchTitleBar(fn func()) {
	h.plat.barChanged = fn
}
func (h *testHost) setMaximizeButton(r Rect) { h.plat.maxButton = r }

func toRGBAImage(src image.Image) *image.RGBA {
	if src == nil {
		return nil
	}
	if rgba, ok := src.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, src, b.Min, draw.Src)
	return dst
}

func (h *testHost) clearDragPreviews() {
	h.plat.dragPreview = nil
	h.plat.dragPreviews = nil
	h.plat.dragHot = image.Point{}
	h.plat.basePreviews = nil
	h.plat.baseHot = image.Point{}
}

func (h *testHost) startDataDrag(data transfer.Data, local any, options transfer.DragOptions, x, y float32) error {
	h.plat.dataDrag = &DraggedData{Data: data, Local: local, Options: options, At: Point{x, y}}
	h.clearDragPreviews()
	var srcs []image.Image
	switch {
	case len(options.Previews) > 0:
		srcs = slices.Clone(options.Previews)
	case options.Preview != nil:
		srcs = []image.Image{options.Preview}
	}
	if len(srcs) > 0 {
		h.plat.dragPreviews = srcs
		h.plat.dragPreview = srcs[0]
		h.plat.dragHot = options.Hotspot
		h.plat.baseHot = options.Hotspot
		h.plat.basePreviews = make([]*image.RGBA, len(srcs))
		for i, img := range srcs {
			h.plat.basePreviews[i] = toRGBAImage(img)
		}
	}
	return nil
}

func (h *testHost) systemPointer() (Point, bool, bool) {
	return h.plat.pointer, h.plat.pointerIn, h.plat.pointerKnown
}

// SetSystemPointer puts the system's pointer at p, in the window or out
// of it, where the window asks as a drag of data the system ran ends (it
// heard none of its moves). Until it is set, the window does not ask.
func (t *Tester) SetSystemPointer(p Point, in bool) {
	t.h.plat.pointer, t.h.plat.pointerIn, t.h.plat.pointerKnown = p, in, true
}

func (h *testHost) cancelDataDrag() {
	if d := h.plat.dataDrag; d != nil {
		h.plat.dataDrag = nil
		h.clearDragPreviews()
		if d.Options.Done != nil {
			d.Options.Done(transfer.Result{Canceled: true, Escaped: true})
		}
	}
}

func (h *testHost) setDropFormats(f []transfer.Format) { h.plat.formats = slices.Clone(f) }
func (h *testHost) nativeGlass() bool                  { return h.plat.glass }
func (h *testHost) placeGlass(places []platform.GlassPlacement) {
	h.plat.glassPlaced = slices.Clone(places)
}

// send sends the window an event, as the surface would, makes a frame,
// and returns what the content answered.
func (t *Tester) send(ev platform.SurfaceEvent) bool {
	took := t.e.event(ev)
	t.Frame()
	return took
}

// SetTitleBar sets the room the window controls take, as in a window with
// a hidden title bar (Context.TitleBar).
func (t *Tester) SetTitleBar(bar TitleBar) {
	t.h.plat.bar = bar
	if fn := t.h.plat.barChanged; fn != nil {
		fn()
	}
	t.Frame()
}

// WindowDrags returns how many times a DragWindow handle started moving
// the window, and TitleBarDoubleClicks how many double clicks on one went
// to the window, as on its title bar.
func (t *Tester) WindowDrags() int { return t.h.plat.drags }

// TitleBarDoubleClicks returns how many double clicks on a DragWindow
// handle went to the window.
func (t *Tester) TitleBarDoubleClicks() int { return t.h.plat.doubles }

// MaximizeButton returns where the view shows the window's maximize
// button (Element.MaximizeButton), as the window was last told.
func (t *Tester) MaximizeButton() Rect { return t.h.plat.maxButton }

// DragRegionAt reports whether a finger landing at p would move the
// window, as a backend asks.
func (t *Tester) DragRegionAt(p Point) bool {
	return t.e.event(platform.SurfaceEvent{Kind: platform.DragRegionAt, X: float64(p.X), Y: float64(p.Y)})
}

// SurfaceScrollsAt reports whether a vertical finger drag at p with motion
// dy (> 0 down, < 0 up) is taken by scrollable or vertically draggable
// content rather than an enclosing native sheet.
func (t *Tester) SurfaceScrollsAt(p Point, dy float32) bool {
	t.e.enableTouch()
	return t.e.event(platform.SurfaceEvent{Kind: platform.SurfaceScrollsAt, X: float64(p.X), Y: float64(p.Y), DY: float64(dy)})
}

// DragFiles drags files from another app over p without dropping them,
// as from Finder, and reports whether an element there takes them.
func (t *Tester) DragFiles(p Point) bool {
	return t.send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: float64(p.X), Y: float64(p.Y)})
}

// DragFilesOut drags the files DragFiles dragged over the window out of
// it, without dropping them.
func (t *Tester) DragFilesOut() { t.send(platform.SurfaceEvent{Kind: platform.FileDragLeave}) }

// DropFiles drops files dragged from another app at p, and reports
// whether an element took them (OnFileDrop).
func (t *Tester) DropFiles(p Point, paths ...string) bool {
	t.DragFiles(p)
	return t.send(platform.SurfaceEvent{Kind: platform.FileDrop, X: float64(p.X), Y: float64(p.Y), Files: paths})
}

// DragData drags data of another app over p without dropping it, and
// reports whether an element there takes it (OnDataDrop).
func (t *Tester) DragData(p Point, data transfer.Data, ops transfer.Operation) bool {
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: ops, Suggested: suggestedOperation(t.e.mods)}, Data: data}
	return t.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d})
}

// DragDataOut drags the data DragData dragged over the window out of it.
func (t *Tester) DragDataOut() { t.send(platform.SurfaceEvent{Kind: platform.DataDragLeave}) }

// DropData drops data of another app at p, offering ops, and returns
// the operation the element taking it chose, None when none took it.
func (t *Tester) DropData(p Point, data transfer.Data, ops transfer.Operation) transfer.Operation {
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: ops, Suggested: suggestedOperation(t.e.mods)}, Data: data}
	t.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d})
	if !t.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d}) {
		return transfer.None
	}
	return d.Operation
}

// DataDrag returns the drag of data an element started (DragData), as
// the system drags it, nil for none. FinishDataDrag ends it.
func (t *Tester) DataDrag() *DraggedData { return t.h.plat.dataDrag }

// DraggedPreview returns the active drag's primary preview image and its
// hotspot under the pointer, or nil when no drag preview is active.
func (t *Tester) DraggedPreview() (image.Image, image.Point) {
	return t.h.plat.dragPreview, t.h.plat.dragHot
}

// DraggedPreviews returns the active drag's distinct preview images
// (falling back to a 1-element slice containing DraggedPreview when only
// one preview was set), with the primary hotspot under the pointer.
func (t *Tester) DraggedPreviews() ([]image.Image, image.Point) {
	if len(t.h.plat.dragPreviews) > 0 {
		return slices.Clone(t.h.plat.dragPreviews), t.h.plat.dragHot
	}
	if t.h.plat.dragPreview != nil {
		return []image.Image{t.h.plat.dragPreview}, t.h.plat.dragHot
	}
	return nil, image.Point{}
}

func (t *Tester) draggedEvent(suggested transfer.Operation) (*platform.DataDragEvent, bool) {
	d := t.h.plat.dataDrag
	if d == nil {
		return nil, false
	}
	ops := d.Options.LocalOperations
	if ops == transfer.None {
		ops = d.Options.Operations
	}
	offer := transfer.Offer{
		Formats:    d.Data.Formats(),
		Operations: ops.Allowed(),
		Suggested:  suggested,
	}
	return &platform.DataDragEvent{
		Offer:    offer,
		Session:  "tester",
		Local:    d.Local,
		Data:     d.Data,
		Resolved: true,
	}, true
}

// DragDraggedDataOver drags the active in-process data drag started by
// this window over p (carrying its Local payload and LocalOperations),
// with ops as the suggested operation. Reports whether an element there
// takes it.
func (t *Tester) DragDraggedDataOver(p Point, ops transfer.Operation) bool {
	ev, ok := t.draggedEvent(ops)
	if !ok {
		return false
	}
	return t.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: float64(p.X), Y: float64(p.Y), Drag: ev})
}

// DropDraggedDataAt drops the active in-process data drag started by this
// window at p (carrying its Local payload), finishes the drag with the
// resulting operation (or Canceled when refused), and returns the chosen
// operation (transfer.None when refused).
func (t *Tester) DropDraggedDataAt(p Point, ops transfer.Operation) transfer.Operation {
	if !t.DragDraggedDataOver(p, ops) {
		t.FinishDataDrag(transfer.Result{Canceled: true})
		return transfer.None
	}
	ev, ok := t.draggedEvent(ops)
	if !ok {
		return transfer.None
	}
	if !t.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: float64(p.X), Y: float64(p.Y), Drag: ev}) {
		t.FinishDataDrag(transfer.Result{Canceled: true})
		return transfer.None
	}
	t.FinishDataDrag(transfer.Result{Operation: ev.Operation})
	return ev.Operation
}

// FinishDataDrag ends the drag of data DataDrag returns, as the system
// does once it is dropped or given up, with r.
func (t *Tester) FinishDataDrag(r transfer.Result) {
	d := t.h.plat.dataDrag
	if d == nil {
		return
	}
	t.h.plat.dataDrag = nil
	t.h.clearDragPreviews()
	if d.Options.Done != nil {
		d.Options.Done(r)
	}
	t.Frame()
}

// Touch puts the finger id on a touchscreen at p, moves it there, or
// lifts it (TouchEnded) or has the system take it (TouchCanceled) there,
// as phase says, for the elements hearing fingers (OnTouch).
func (t *Tester) Touch(id uint64, phase TouchPhase, p Point) {
	k := [...]platform.SurfaceEventKind{platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel}[phase]
	t.send(platform.SurfaceEvent{Kind: k, ID: id, X: float64(p.X), Y: float64(p.Y)})
}

// SetNativeGlass says whether the window draws the system's glass
// (Context.NativeGlassSupported).
func (t *Tester) SetNativeGlass(on bool) { t.h.plat.glass = on }

func (h *testHost) captureKeys(on bool) { h.plat.capturing = on }

func (h *testHost) menuItemOf(k KeyShortcut) (string, bool) {
	item, ok := h.plat.menuKeys[k]
	return item, ok
}

// CapturingKeys reports whether the window takes every key pressed before
// its menus do, as it does while a ShortcutRecorder records.
func (t *Tester) CapturingKeys() bool { return t.h.plat.capturing }

// SetMenuShortcut gives the window's menus an item named item with the
// shortcut k, which a ShortcutRecorder refuses.
func (t *Tester) SetMenuShortcut(k KeyShortcut, item string) {
	if t.h.plat.menuKeys == nil {
		t.h.plat.menuKeys = map[KeyShortcut]string{}
	}
	t.h.plat.menuKeys[k] = item
}
