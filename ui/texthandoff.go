package ui

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A Dynamic made anew makes its texts anew: nodes with nothing shaped,
// which shape their text again though the nodes they replace shaped the
// same text a moment before — a long document's every paragraph each time
// what holds it is remade, the shared layout cache having let go of what
// no lookup asked for lately (an app's page of 1,200 Markdown blocks: 33
// ms a remake on mac-mini). The nodes retired keep what they shaped until
// the frame ends (recycle); a new text node with nothing shaped takes the
// layout of a retired one whose text lays out exactly as its own: the
// same parameters (text, font, size, weight, spans — a rich text's runs
// and the sizes of the elements in its lines among them —, alignment,
// wrapping, cuts, direction; any width it fits) and the same resolved
// color and decorations. Anything else shapes anew, as before.

// handoffNode is a retired text node, of generation gen while retired.
type handoffNode struct {
	id  nodeID
	gen uint32
}

// handOff notes text node id, being retired, as one whose shaping a new
// node may take.
func (e *engine) handOff(id nodeID) {
	n := e.n(id)
	if n.kind != kindText {
		return
	}
	_, hasWidest := e.widest[id]
	if !e.tcache[id].ok && !hasWidest {
		return
	}
	if e.handoff == nil {
		e.handoff = map[string][]handoffNode{}
	}
	t := e.texts[id]
	e.handoff[t] = append(e.handoff[t], handoffNode{id: id, gen: n.gen})
}

// retiredText returns the retired text nodes of text t still holding
// what they shaped (recycle frees them and forgets them all).
func (e *engine) retiredText(t string) []handoffNode {
	hs := e.handoff[t]
	j := 0
	for _, h := range hs {
		if int(h.id) < len(e.nodes) {
			if n := &e.nodes[h.id]; n.gen == h.gen && n.kind == kindText && n.flags&flagRemoved != 0 {
				hs[j] = h
				j++
			}
		}
	}
	if j == 0 {
		delete(e.handoff, t)
		return nil
	}
	e.handoff[t] = hs[:j]
	return hs[:j]
}

// takeShaped gives new text node id, with nothing at width shaped, the layout at
// width of a retired node whose text lays out as its own does with p, ts
// (tsGen, plain: what shape resolved), and reports whether one had it.
func (e *engine) takeShaped(id nodeID, p *text.Params, width float32, tsGen uint32, color style.Color, plain bool) bool {
	if len(e.handoff) == 0 {
		return false
	}
	for _, h := range e.retiredText(e.texts[id]) {
		oc := &e.tcache[h.id]
		// The parameters resolved now, the same: the style's generation
		// (moved on with every style made since) need not be.
		if !oc.ok || oc.l == nil || oc.color != color || oc.plain != plain || !sameLayoutParams(&oc.l.Params, p) || !oc.fits(width) {
			continue
		}
		e.tcache[id] = *oc
		e.tcache[id].tsGen = tsGen
		*oc = textCache{} // the retired one's no more: an owned layout has one owner
		e.stats.Handed++
		return true
	}
	return false
}

// takeWidest gives new text node id the width of the widest word of a
// retired node found for the same text, spans, style and breaking, and
// reports whether one had it.
func (e *engine) takeWidest(id nodeID, key widestWord) (float32, bool) {
	if len(e.handoff) == 0 || len(e.widest) == 0 {
		return 0, false
	}
	for _, h := range e.retiredText(e.texts[id]) {
		m, ok := e.widest[h.id]
		if ok && m.text == key.text && m.spans == key.spans && m.style == key.style && m.breakAll == key.breakAll {
			key.w = m.w
			e.widest[id] = key
			return m.w, true
		}
	}
	return 0, false
}

// sameLayoutParams says whether a layout laid out with a lays out as
// one with b: every parameter the same but the width (fits checks it).
func sameLayoutParams(a, b *text.Params) bool {
	x := *a
	x.Width = b.Width
	return x == *b
}
