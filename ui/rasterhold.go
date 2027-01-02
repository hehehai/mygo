package ui

// HoldScales (Refto #230): a gesture that scales cards a frame at a
// time, as Photos' grid does as a pinch sizes it, draws their text and
// kept layers at the scale they rasterized at, stretched, until it comes
// to rest — rather than rasterizing every glyph shown anew, and
// uploading it, at each bucket of the scale (rasterScale: some 9%
// apart, so that a pinch from one size to 1.6 times it rasterized the
// cards' words six times, in frames of 20–40 ms on a MacBook Air).

// heldScale is an element whose text or layer paints at a held scale:
// w the watch holding it, bits what it paints again once let go.
type heldScale struct {
	id   nodeID
	bits uint32
	w    *scaleWatch
}

// HoldScales holds the scales text and kept layers (Cache, an opacity's
// group) under a pose or a Painter.Transform rasterize at (on), or lets
// them go: while held, each keeps the scale it last rasterized at, drawn
// larger or smaller as the transform says — its glyphs, or its layer's
// bitmap, not rasterized again however the transform's scale changes —,
// and one painting for the first time rasterizes at its scale, which it
// then keeps. Let go, each that painted held paints again, at its scale
// (at rest, the scale itself). For a gesture scaling much at once, a
// frame at a time, where a few frames of stretched text are better than
// frames rasterizing it: turn it on as the gesture begins, off as it
// rests. It is the window's; call it on the main thread.
func (c *Context) HoldScales(on bool) {
	e := c.e
	if e.holdScales == on {
		return
	}
	e.holdScales = on
	if on {
		return
	}
	for _, h := range e.heldScales {
		h.w.held = false
		if int(h.id) < len(e.ext) && e.ext[h.id] != nil {
			if m := e.ext[h.id].more; m != nil && m.scales != nil && (&m.scales.text == h.w || &m.scales.layer == h.w) {
				e.mark(h.id, h.bits)
			}
		}
	}
	clear(e.heldScales)
	e.heldScales = e.heldScales[:0]
}

// heldRasterScale is the scale id's text or layer (w's) rasterizes at
// while the window holds scales (HoldScales), k the transform's now:
// the one it last rasterized at, or 1 for one that painted unscaled; ok
// false for one painting for the first time, which rasterizes at k.
func (p *Painter) heldRasterScale(id nodeID, bits uint32, w *scaleWatch, k float32, at [2]float32) (q float32, ok bool) {
	w.note(p.e.paints, k, at)
	q = w.q
	if q == 0 {
		if w.last == 0 {
			return 0, false // new: at its scale, held from the next
		}
		q = 1 // painted before, unscaled
	}
	if !w.held {
		w.held = true
		p.e.heldScales = append(p.e.heldScales, heldScale{id, bits, w})
	}
	return q, true
}
