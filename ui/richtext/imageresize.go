package richtext

import (
	"slices"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	handleSize   = 8
	handleReach  = 7
	minImageSide = 24
)

const (
	topLeft = iota
	topRight
	bottomLeft
	bottomRight
)

// imageResize tracks an in-progress corner drag resizing a picture.
type imageResize struct {
	i      int
	corner int
	x0, y0 float32
	box    ui.Rect
	w, h   float32
}

// pasteHook asks EditorOptions.OnPaste about a clipboard offering files or a
// picture; returns true if handled.
func (ed *editor) pasteHook(cb ui.Clipboard) bool {
	offered := cb.Formats()
	if !slices.ContainsFunc(offered, func(f transfer.Format) bool {
		return f == transfer.FileList || f == transfer.URIList || f == transfer.PNG
	}) {
		return false
	}
	clip := cb.Data(transfer.FileList, transfer.URIList, transfer.PNG, transfer.HTML, transfer.Text)
	if files, err := clip.Files(); (err != nil || len(files) == 0) && !slices.Contains(clip.Formats(), transfer.PNG) {
		return false
	}
	return ed.opts.OnPaste(clip, offered)
}

// AttachmentRect returns the box of the picture at rune i in the editor
// showing the document, in DIPs relative to the editor's element.
func (d *Document) AttachmentRect(i int) (ui.Rect, bool) {
	ed := d.shown
	if ed == nil {
		return ui.Rect{}, false
	}
	ed.sync()
	wr, ok := ed.imageWindowRect(i)
	if !ok {
		return ui.Rect{}, false
	}
	if ed.resize != nil && ed.resize.i == i {
		wr.W, wr.H = ed.resize.w, ed.resize.h
	}
	eb := ed.el.Bounds()
	r := ui.Rect{X: wr.X - eb.X, Y: wr.Y - eb.Y, W: wr.W, H: wr.H}
	return r, r.Y+r.H > 0 && r.Y < eb.H
}

func (ed *editor) paraIndexOf(pv *paraView) int {
	if i, ok := ed.index(pv.id); ok {
		return i
	}
	return 0
}

func (ed *editor) isSingleSelectedImage(i int) bool {
	a, z := ed.selection()
	return a == i && z == i+1
}

// imageWindowRect returns the window-space rectangle of the picture at rune i.
func (ed *editor) imageWindowRect(i int) (ui.Rect, bool) {
	if i < 0 || i >= ed.text.Len() {
		return ui.Rect{}, false
	}
	at := ed.text.AttributesAt(i).Attachment
	if at == nil || at.Image == nil {
		return ui.Rect{}, false
	}
	pi := ed.text.paraAt(i)
	if pi < 0 || pi >= ed.text.ParagraphCount() {
		return ui.Rect{}, false
	}
	pv := ed.rows[seqAt(ed.text.seq(), pi).id]
	if pv == nil || !pv.el.Valid() || pv.t == nil {
		return ui.Rect{}, false
	}
	b := pv.el.Bounds()
	local := i - ed.text.paraStart(pi)
	var out ui.Rect
	var found bool
	pv.t.each(func(l *text.Layout, ox, oy float32, r0 int) {
		if found {
			return
		}
		for li := range l.Lines {
			line := &l.Lines[li]
			for _, g := range line.Glyphs {
				if !g.Object || r0+g.Cluster != local {
					continue
				}
				rl := pv.runAt(r0 + g.Cluster)
				if rl == nil || rl.attachment == nil {
					continue
				}
				out = ui.Rect{
					X: b.X + pv.left + ox + g.X,
					Y: b.Y + pv.above + oy + line.Baseline - rl.oh,
					W: rl.ow,
					H: rl.oh,
				}
				found = true
				return
			}
		}
	})
	return out, found
}

// hitImage returns the rune index of the picture containing window point p.
func (ed *editor) hitImage(p ui.Point) (int, bool) {
	pv, pi, b, ok := ed.rowAt(p)
	if !ok || pv.t == nil {
		return 0, false
	}
	base := ed.text.paraStart(pi)
	var hit int
	var found bool
	pv.t.each(func(l *text.Layout, ox, oy float32, r0 int) {
		if found {
			return
		}
		for li := range l.Lines {
			line := &l.Lines[li]
			for _, g := range line.Glyphs {
				if !g.Object {
					continue
				}
				rl := pv.runAt(r0 + g.Cluster)
				if rl == nil || rl.attachment == nil || rl.attachment.Image == nil {
					continue
				}
				r := ui.Rect{
					X: b.X + pv.left + ox + g.X,
					Y: b.Y + pv.above + oy + line.Baseline - rl.oh,
					W: rl.ow,
					H: rl.oh,
				}
				if r.Contains(p) {
					hit = base + r0 + g.Cluster
					found = true
					return
				}
			}
		}
	})
	return hit, found
}

func imageCorners(r ui.Rect) [4]ui.Point {
	return [4]ui.Point{
		topLeft:     {X: r.X, Y: r.Y},
		topRight:    {X: r.X + r.W, Y: r.Y},
		bottomLeft:  {X: r.X, Y: r.Y + r.H},
		bottomRight: {X: r.X + r.W, Y: r.Y + r.H},
	}
}

func (ed *editor) beginImageResize(p ui.Point) bool {
	a, z := ed.selection()
	if z-a != 1 {
		return false
	}
	r, ok := ed.imageWindowRect(a)
	if !ok {
		return false
	}
	for corner, c := range imageCorners(r) {
		dx, dy := p.X-c.X, p.Y-c.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= handleReach && dy <= handleReach {
			ed.resize = &imageResize{
				i:      a,
				corner: corner,
				x0:     p.X,
				y0:     p.Y,
				box:    r,
				w:      r.W,
				h:      r.H,
			}
			ed.refresh()
			return true
		}
	}
	return false
}

func (ed *editor) updateImageResize(p ui.Point) {
	rz := ed.resize
	if rz == nil {
		return
	}
	dx := p.X - rz.x0
	if rz.corner == topLeft || rz.corner == bottomLeft {
		dx = -dx
	}
	maxW := max(ed.width, minImageSide)
	w := rz.box.W + dx
	if w < minImageSide {
		w = minImageSide
	}
	if w > maxW {
		w = maxW
	}
	aspect := float32(1)
	if rz.box.W > 0 {
		aspect = rz.box.H / rz.box.W
	}
	h := w * aspect
	if h < minImageSide && aspect > 0 {
		h = minImageSide
		w = h / aspect
	}
	rz.w, rz.h = w, h
	ed.refresh()
}

func (ed *editor) finishImageResize(cancel bool) {
	rz := ed.resize
	ed.resize = nil
	if rz == nil || cancel || (rz.w == rz.box.W && rz.h == rz.box.H) {
		ed.refresh()
		return
	}
	if rz.i >= 0 && rz.i < ed.text.Len() {
		attrs := ed.text.AttributesAt(rz.i)
		if attrs.Attachment != nil {
			cp := *attrs.Attachment
			cp.Width = rz.w
			cp.Height = rz.h
			attrs.Attachment = &cp
			ed.doc.Edit(func(e *Edit) {
				e.ReplaceString(rz.i, rz.i+1, string(ObjectReplacement), attrs)
				e.Select(rz.i, rz.i+1)
			})
			ed.sync()
			ed.changed()
		}
	}
	ed.refresh()
}

func (ed *editor) paintImageHandles(p *ui.Painter, r ui.Rect) {
	p.Border(r, style.Palette.Accent, 1.5, 0)
	half := float32(handleSize) / 2
	for _, c := range imageCorners(r) {
		hr := ui.Rect{X: c.X - half, Y: c.Y - half, W: handleSize, H: handleSize}
		p.Fill(hr, style.Palette.Background, 2)
		p.Border(hr, style.Palette.Accent, 1.5, 2)
	}
}
