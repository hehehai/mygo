package raster

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// MaskRoundedRect applies an anti-aliased rounded-rectangle alpha mask to img
// (premultiplied RGBA) matching MyGo's renderer (continuous corners on macOS,
// circular elsewhere). Pixels outside the shape become transparent (A=0);
// pixels along a curved boundary that came from an opaque scene (A=255) sample
// their color slightly inward toward the corner interior so no page-background
// fringe leaks into the anti-aliased edge.
func MaskRoundedRect(img *image.RGBA, rc scene.Rect, radii [4]float32, continuous bool) {
	if img == nil || rc.W <= 0 || rc.H <= 0 {
		return
	}
	if radii[0] <= 0 && radii[1] <= 0 && radii[2] <= 0 && radii[3] <= 0 {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	sh := newShape(rc, scene.Corners(rc, radii, continuous))
	src := make([]byte, len(img.Pix))
	copy(src, img.Pix)

	// Corner centers used to step inward along the local normal for opaque
	// boundary pixels rendered over a window background.
	inwardSample := func(px, py float32) (int, int, bool) {
		cx := rc.X + rc.W*0.5
		cy := rc.Y + rc.H*0.5
		dx, dy := cx-px, cy-py
		// Use the actual corner's inner center when within that corner's radius
		// so the inward vector stays perpendicular to the arc.
		switch {
		case px < cx && py < cy && sh.radii[0] > 0:
			dx, dy = (rc.X+sh.radii[0])-px, (rc.Y+sh.radii[0])-py
		case px >= cx && py < cy && sh.radii[1] > 0:
			dx, dy = (rc.X+rc.W-sh.radii[1])-px, (rc.Y+sh.radii[1])-py
		case px >= cx && py >= cy && sh.radii[2] > 0:
			dx, dy = (rc.X+rc.W-sh.radii[2])-px, (rc.Y+rc.H-sh.radii[2])-py
		case px < cx && py >= cy && sh.radii[3] > 0:
			dx, dy = (rc.X+sh.radii[3])-px, (rc.Y+rc.H-sh.radii[3])-py
		}
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l < 1e-4 {
			return 0, 0, false
		}
		nx, ny := dx/l, dy/l
		for _, step := range [3]float32{1.5, 2.5, 1.0} {
			ix := int(math.Floor(float64(px + nx*step)))
			iy := int(math.Floor(float64(py + ny*step)))
			if ix < 0 || iy < 0 || ix >= w || iy >= h {
				continue
			}
			if coverage(&sh, float32(ix)+0.5, float32(iy)+0.5) >= 0.95 {
				return ix, iy, true
			}
		}
		return 0, 0, false
	}

	for y := 0; y < h; y++ {
		py := float32(y) + 0.5
		row := y * img.Stride
		for x := 0; x < w; x++ {
			px := float32(x) + 0.5
			cov := coverage(&sh, px, py)
			if cov >= 1 {
				continue
			}
			off := row + x*4
			if cov <= 0 {
				img.Pix[off], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = 0, 0, 0, 0
				continue
			}
			r, g, bl, a := src[off], src[off+1], src[off+2], src[off+3]
			if a == 255 {
				if ix, iy, ok := inwardSample(px, py); ok {
					ioff := iy*img.Stride + ix*4
					if src[ioff+3] > 0 {
						r, g, bl, a = src[ioff], src[ioff+1], src[ioff+2], src[ioff+3]
					}
				}
			}
			c := float64(cov)
			na := uint8(min(max(int(math.Round(float64(a)*c)), 0), 255))
			nr := min(uint8(min(max(int(math.Round(float64(r)*c)), 0), 255)), na)
			ng := min(uint8(min(max(int(math.Round(float64(g)*c)), 0), 255)), na)
			nb := min(uint8(min(max(int(math.Round(float64(bl)*c)), 0), 255)), na)
			img.Pix[off], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = nr, ng, nb, na
		}
	}
}
