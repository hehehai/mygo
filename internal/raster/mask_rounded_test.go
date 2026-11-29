package raster

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestMaskRoundedRectCircularAndContinuous(t *testing.T) {
	for _, continuous := range []bool{false, true} {
		name := "circular"
		if continuous {
			name = "continuous"
		}
		t.Run(name, func(t *testing.T) {
			const w, h = 120, 90
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			card := color.RGBA{26, 46, 84, 255}
			// Simulate an opaque white page background with a dark rounded card already blended on top.
			rc := scene.Rect{W: w, H: h}
			radii := [4]float32{14, 14, 14, 14}
			sh := newShape(rc, scene.Corners(rc, radii, continuous))
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					cov := coverage(&sh, float32(x)+0.5, float32(y)+0.5)
					r := uint8(float32(card.R)*cov + 255*(1-cov))
					g := uint8(float32(card.G)*cov + 255*(1-cov))
					b := uint8(float32(card.B)*cov + 255*(1-cov))
					img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
				}
			}

			MaskRoundedRect(img, rc, radii, continuous)

			for _, pt := range [4][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}} {
				if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
					t.Fatalf("corner (%d,%d) not transparent: %+v", pt[0], pt[1], c)
				}
			}
			if c := img.RGBAAt(w/2, h/2); c != card {
				t.Fatalf("center = %+v, want %+v", c, card)
			}
			aa := 0
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					c := img.RGBAAt(x, y)
					if c.R > c.A || c.G > c.A || c.B > c.A {
						t.Fatalf("premultiplied violation at (%d,%d): %+v", x, y, c)
					}
					if c.A > 20 && c.A < 235 {
						aa++
						sr := int(c.R) * 255 / int(c.A)
						if sr > 70 {
							t.Fatalf("white page-bg fringe at (%d,%d): premul=%+v straightR=%d", x, y, c, sr)
						}
					}
				}
			}
			if aa == 0 {
				t.Fatal("expected anti-aliased corner pixels")
			}
		})
	}
}
