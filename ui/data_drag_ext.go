package ui

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/transfer"
)

// DataDragInfo describes a native data drag currently over the window
// (Context.DataDrag).
type DataDragInfo struct {
	At         Point
	Local      any
	Formats    []transfer.Format
	Operations transfer.Operation
}

// DataDrag reports the native data drag currently over the window, if any.
// A binding, memo or effect reading it runs again as the drag moves or leaves.
func (c *Context) DataDrag() (DataDragInfo, bool) {
	d := c.e.drops()
	readWindowValue(&d.dragSig)
	if d.dragInfo == nil {
		return DataDragInfo{}, false
	}
	return *d.dragInfo, true
}

type dragPreviewHost interface {
	scaleDataDrag(scale float32)
}

// ScaleDataDrag scales the preview of a native data drag started by this
// window (1 for its starting size, e.g. 0.5 as it moves over a sidebar).
func (c *Context) ScaleDataDrag(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	if h, ok := c.e.host.(dragPreviewHost); ok {
		h.scaleDataDrag(scale)
	}
}

func (h *windowHost) scaleDataDrag(scale float32) {
	if h.conn == nil || h.conn.SetDataDragPreview == nil {
		return
	}
	if h.dragPreview == nil {
		return
	}
	img, hot := scalePreviewImage(h.dragPreview, h.dragHot, h.dragRadius, float64(scale))
	h.conn.SetDataDragPreview(img, hot)
}

func (h *testHost) scaleDataDrag(scale float32) {
	h.dragScale = scale
	if len(h.plat.basePreviews) == 0 {
		return
	}
	scaled := make([]image.Image, len(h.plat.basePreviews))
	var hot image.Point
	for i, base := range h.plat.basePreviews {
		img, nh := scalePreviewImage(base, h.plat.baseHot, 0, float64(scale))
		scaled[i] = img
		if i == 0 {
			hot = nh
		}
	}
	h.plat.dragPreviews = scaled
	h.plat.dragPreview = scaled[0]
	h.plat.dragHot = hot
}

// DragScale returns the last scale passed to Context.ScaleDataDrag.
func (t *Tester) DragScale() float32 { return t.h.dragScale }

// scalePreviewImage area-averages src to scale times its size and applies an
// anti-aliased rounded corner mask when radius > 0.
func scalePreviewImage(src *image.RGBA, hot image.Point, radius, scale float64) (*image.RGBA, image.Point) {
	if src == nil || src.Rect.Empty() {
		return src, hot
	}
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dw := max(int(math.Round(float64(sw)*scale)), 1)
	dh := max(int(math.Round(float64(sh)*scale)), 1)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	invX, invY := float64(sw)/float64(dw), float64(sh)/float64(dh)
	for y := 0; y < dh; y++ {
		fy0, fy1 := float64(y)*invY, float64(y+1)*invY
		iy0, iy1 := max(int(math.Floor(fy0)), 0), min(int(math.Ceil(fy1)), sh)
		for x := 0; x < dw; x++ {
			fx0, fx1 := float64(x)*invX, float64(x+1)*invX
			ix0, ix1 := max(int(math.Floor(fx0)), 0), min(int(math.Ceil(fx1)), sw)
			var r, g, b, a, wsum float64
			for sy := iy0; sy < iy1; sy++ {
				wy := min(float64(sy+1), fy1) - max(float64(sy), fy0)
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := min(float64(sx+1), fx1) - max(float64(sx), fx0)
					if wx <= 0 {
						continue
					}
					wt := wx * wy
					i := src.PixOffset(src.Rect.Min.X+sx, src.Rect.Min.Y+sy)
					r += float64(src.Pix[i]) * wt
					g += float64(src.Pix[i+1]) * wt
					b += float64(src.Pix[i+2]) * wt
					a += float64(src.Pix[i+3]) * wt
					wsum += wt
				}
			}
			if wsum > 0 {
				j := dst.PixOffset(x, y)
				dst.Pix[j] = uint8(math.Round(r / wsum))
				dst.Pix[j+1] = uint8(math.Round(g / wsum))
				dst.Pix[j+2] = uint8(math.Round(b / wsum))
				dst.Pix[j+3] = uint8(math.Round(a / wsum))
			}
		}
	}
	if radius > 0 {
		r := float32(radius * scale)
		raster.MaskRoundedRect(dst, scene.Rect{W: float32(dw), H: float32(dh)}, [4]float32{r, r, r, r}, true)
	}
	nh := image.Point{
		X: int(math.Round(float64(hot.X) * scale)),
		Y: int(math.Round(float64(hot.Y) * scale)),
	}
	return dst, nh
}
