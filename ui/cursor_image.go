package ui

import (
	"image"
	"image/draw"

	"github.com/egoist/mygo/internal/platform"
)

// ImageCursor is a pointer of a picture (Element.CursorImage).
type ImageCursor struct{ c platform.CursorImage }

// NewImageCursor makes a pointer of img, scale of its pixels a DIP (2 for
// a picture drawn at twice its size, sharp on Retina screens), its hot
// spot — the point that points — at (hotX, hotY) DIPs from its top left.
// Make it once and keep it: the platform makes its pointer once for each.
func NewImageCursor(img image.Image, scale, hotX, hotY float32) *ImageCursor {
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba.Rect.Min != (image.Point{}) {
		b := img.Bounds()
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	}
	if scale <= 0 {
		scale = 1
	}
	return &ImageCursor{c: platform.CursorImage{Image: rgba, Scale: float64(scale), HotX: float64(hotX), HotY: float64(hotY)}}
}

// CursorImage shows c as the pointer over the element, picked as Cursor is
// (the innermost element under the pointer that sets one). Where the
// platform has no pictures for pointers (all but macOS), the default
// pointer shows. nil clears it.
func (el Element) CursorImage(c *ImageCursor) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	if c == nil {
		if x := e.ext[id]; x != nil && x.more.cursorImg != nil {
			x.more.cursorImg = nil
		}
	} else {
		e.n(id).flags |= flagHovers
		e.x(id).moreOf().cursorImg = c
	}
	if e.hovered != 0 {
		e.updateCursor()
	}
	return el
}

type imageCursorHost interface {
	setCursorImage(c *ImageCursor)
}
