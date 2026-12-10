package ui

import (
	"image"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/surface"
)

// renderMu serializes off-loop concurrent calls to Render (e.g. in tests or
// before App.Run) because package ui and internal/reactive keep package-level
// context/observer stacks.
var renderMu sync.Mutex

// Render draws a frame of view in a window of width×height DIPs at scale
// device pixels per DIP, without a window, on the CPU: for snapshots, and
// for what an app rasterizes once, as letters it blurs.
//
// While App.Run is active, off-thread calls are automatically marshaled onto
// the main thread so they never race with window frames on the global context
// and reactive runtime stacks; calls already on the main thread run directly.
// Outside App.Run (e.g. unit tests), concurrent calls are serialized.
func Render(view func(), width, height int, scale float32) *image.RGBA {
	run := func() *image.RGBA {
		var out *image.RGBA
		reactive.Untrack(func() struct{} {
			h := &testHost{native: true, clock: time.Now()}
			e := newEngine(h)
			defer e.close()
			e.width, e.height, e.scale = float32(width), float32(height), scale
			e.mount(view)
			e.frame(h.clock)
			s := h.last
			if s == nil {
				out = image.NewRGBA(image.Rect(0, 0, 0, 0))
				return struct{}{}
			}
			var img raster.Image
			img.Resize(s.Width, s.Height)
			raster.Render(&img, s)
			out = &image.RGBA{Pix: img.RGBA(), Stride: 4 * img.W, Rect: image.Rect(0, 0, img.W, img.H)}
			return struct{}{}
		})
		return out
	}

	if fn := surface.RunOnMain; fn != nil {
		var out *image.RGBA
		if fn(func() { out = run() }) {
			return out
		}
	}

	renderMu.Lock()
	defer renderMu.Unlock()
	return run()
}
