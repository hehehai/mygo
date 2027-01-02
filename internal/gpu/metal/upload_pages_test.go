//go:build darwin && !ios

package metal

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestPagePixelsDrawAsCopied checks pixels on pages of their own, shown
// where they are (a texture of their memory, or blitted from it, as their
// rows are), draw as pixels copied do, and again as they change.
func TestPagePixelsDrawAsCopied(t *testing.T) {
	for _, w := range []int{64, 61} {
		const h = 40
		fill := func(pix []byte, seed int) {
			for k := range pix {
				if k%4 == 3 {
					pix[k] = 255
				} else {
					pix[k] = byte(k*seed + k/7)
				}
			}
		}
		draw := func(r *Renderer, img *scene.Image) []byte {
			s := gputest.OpaqueScene(200, 120)
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: 10, Y: 10, W: float32(w * 2), H: h * 2}, Image: img, Src: scene.Rect{W: float32(w), H: h}})
			out, err := r.renderOffscreen(s)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		want := func(seed int) []byte {
			r, err := newRenderer()
			if err != nil {
				unavailable(t, err)
			}
			defer r.Release()
			pix := make([]byte, w*h*4+4)[:w*h*4] // never on a page's start with a whole page's room
			fill(pix, seed)
			return draw(r, scene.NewImageRGBA(w, h, pix))
		}
		r, err := newRenderer()
		if err != nil {
			unavailable(t, err)
		}
		pix := scene.PagePixels(w * h * 4)
		fill(pix, 3)
		img := scene.NewImageRGBA(w, h, pix)
		if got := draw(r, img); !bytes.Equal(got, want(3)) {
			t.Errorf("%d wide: drawn otherwise than copied", w)
		}
		if tx := r.images[img.ID()]; tx == nil || (w*4)%r.linearAlign() == 0 && tx.pin == nil {
			t.Errorf("%d wide: not shown where its pixels are (linear alignment %d)", w, r.linearAlign())
		}
		fill(pix, 5)
		img.Changed()
		if got := draw(r, img); !bytes.Equal(got, want(5)) {
			t.Errorf("%d wide: changed, drawn otherwise than copied", w)
		}
		r.Release()
	}
}

// TestDroppedPixelsUnpinnedOnceDrawn checks an image's texture of its
// pixels' memory, dropped when no frame in flight reads it, lets go of
// them at once (the garbage collector may free them), and, drawn by the
// frame being encoded, only once that frame is done.
func TestDroppedPixelsUnpinnedOnceDrawn(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()
	const w, h = 64, 32
	held := func() int {
		n := 0
		for _, s := range r.up.held {
			n += len(s)
		}
		return n
	}
	for _, drawing := range []bool{false, true} {
		pix := scene.PagePixels(w * h * 4)
		img := scene.NewImageRGBA(w, h, pix)
		s := gputest.OpaqueScene(100, 60)
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{W: w, H: h}, Image: img, Src: scene.Rect{W: w, H: h}})
		if _, err := r.renderOffscreen(s); err != nil {
			t.Fatal(err)
		}
		tx := r.images[img.ID()]
		if tx == nil || tx.pin == nil {
			t.Skipf("not shown where its pixels are (linear alignment %d)", r.linearAlign())
		}
		r.waitLast()
		before := held()
		if !drawing {
			r.frame++ // a frame that does not draw it
		}
		r.dropTexture(tx)
		delete(r.images, img.ID())
		switch got := held() - before; {
		case !drawing && got != 0:
			t.Errorf("dropped, drawn by no frame in flight: %d pixels still held", got)
		case drawing && got != 1:
			t.Errorf("dropped, drawn by the frame being encoded: %d pixels held, want 1", got)
		}
		r.waitLast()
		r.releasePins(r.inUse)
	}
}
