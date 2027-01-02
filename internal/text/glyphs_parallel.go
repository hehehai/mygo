package text

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/internal/scene"
)

// The glyphs a text's layout needs that no atlas has yet rasterize on the
// cores together, not one after another on the main thread (Refto #230):
// text at a size not drawn before, as cards' words laid out again for a
// zoom, missed every glyph, 10–20 µs each through Core Graphics — a
// frame's cards, some hundred glyphs, took 5–10 ms of paint. An engine
// whose glyph is safe to call from any goroutine says so (parallelGlyphs).

// parallelGlyphs is an engine whose glyph may run on several goroutines
// at once, each in work run by parallelGlyphs.
type parallelGlyphs interface {
	parallelGlyphs(work func())
}

// deferredGlyph is a glyph AppendGlyphs put in dst at at, to place once
// its bitmap is rasterized: at position q of n within a pixel.
type deferredGlyph struct {
	key  glyphKey
	q, n int
	at   int
}

// deferGlyphs is whether AppendGlyphs rasterizes a layout's new glyphs
// together; tests compare it with one at a time.
var deferGlyphs = true

// minParallelGlyphs is the fewest new glyphs a layout rasterizes on
// other goroutines: fewer cost less than waking them.
const minParallelGlyphs = 4

// deferGlyph reports whether AppendGlyphs leaves the glyph of key, which
// the fast table missed, to rasterize with the layout's other new ones:
// the engine rasterizes on any goroutine, and no atlas has it.
func (s *System) deferGlyph(key glyphKey) bool {
	if _, ok := s.engine().(parallelGlyphs); !ok || s.rooms != 0 || !deferGlyphs {
		return false
	}
	if _, ok := s.glyphs[key]; ok {
		return false
	}
	_, out := s.outGlyphs[key]
	return !out
}

// placeDeferred rasterizes the deferred glyphs, together, puts them in
// the atlases, and places them in dst, whose glyphs from start on are the
// layout's, dropping those that have no image.
func (s *System) placeDeferred(dst []scene.Glyph, start int, scale float32, hint bool) []scene.Glyph {
	s.rasterizeDeferred(scale)
	keep := true
	for _, d := range s.deferred {
		fe := &s.glyphFast[fastGlyphSlot(d.key.font, d.key.id, d.key.subX)]
		gi := s.glyphMiss(fe, d.key, scale, d.q, d.n, hint, nil)
		g := &dst[d.at]
		if !gi.OK {
			g.W, keep = -1, false // dropped below
			continue
		}
		g.X += gi.Left
		g.Y += gi.Top
		g.W, g.H = float32(gi.W), float32(gi.H)
		g.U, g.V, g.UW, g.VH = gi.X, gi.Y, gi.W, gi.H
		g.Colored, g.Subpixel, g.Thin = gi.Colored, gi.Subpixel, gi.Thin
	}
	s.deferred = s.deferred[:0]
	clear(s.ready)
	if keep {
		return dst
	}
	out := dst[:start]
	for _, g := range dst[start:] {
		if g.W >= 0 {
			out = append(out, g)
		}
	}
	return out
}

// rasterizeDeferred rasterizes the deferred glyphs' bitmaps into ready,
// each once, on as many goroutines as the cores, up to 8, let it.
func (s *System) rasterizeDeferred(scale float32) {
	type job struct {
		key glyphKey
		dx  float32
		b   bitmap
	}
	var jobs []job
	seen := make(map[glyphKey]struct{}, len(s.deferred))
	for _, d := range s.deferred {
		if _, ok := seen[d.key]; ok {
			continue
		}
		seen[d.key] = struct{}{}
		jobs = append(jobs, job{key: d.key, dx: float32(d.q) / float32(d.n)})
	}
	eng := s.engine()
	par := eng.(parallelGlyphs) // deferGlyph's
	var next atomic.Int32
	work := func() {
		for i := int(next.Add(1) - 1); i < len(jobs); i = int(next.Add(1) - 1) {
			j := &jobs[i]
			j.b = eng.glyph(j.key.font, j.key.id, scale, j.dx, j.key.shade, j.key.subpixel)
		}
	}
	workers := min(runtime.GOMAXPROCS(0), 8, len(jobs))
	if len(jobs) < minParallelGlyphs {
		workers = 1
	}
	var wg sync.WaitGroup
	for range workers - 1 {
		wg.Go(func() { par.parallelGlyphs(work) })
	}
	par.parallelGlyphs(work)
	wg.Wait()
	if s.ready == nil {
		s.ready = make(map[glyphKey]bitmap, len(jobs))
	}
	for _, j := range jobs {
		s.ready[j.key] = j.b
	}
}
