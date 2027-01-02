//go:build darwin

package metal

import (
	"fmt"
	"os"
	"time"
)

// Frame timing (MYGO_METAL_TIMING): MyGo's frame statistics
// (MYGO_FRAME_STATS) give a frame's present as one number; with
// MYGO_METAL_TIMING set, the renderer writes a line a frame to stderr:
//
//	metal-timing: frame N drawable D encode E wait W upload K B KB U sync S
//
// D the milliseconds the frame waited for its drawable (nextDrawable, or
// the drawable fetched ahead), E encoding it, W of that waiting for a frame
// in flight to complete, K images uploaded (B kilobytes) in U milliseconds,
// S whether it presented with the Core Animation transaction, and then
// "atlas A build B pipes P draw D", the parts of E: uploading what the
// glyph and color atlases gained, building the instances (the images'
// uploads included), finding the batches' pipelines, encoding the passes;
// "alloc L copy C touch T", the parts of U: making the textures, copying
// the pixels where the GPU reads them, and of C reading a byte of each page
// of them first (what the system compressed or paged out). A frame
// built while its drawable is being fetched writes "drawable pending", and
// once drawn a "metal-pending: frame N drawable D" line (another prefix,
// so that scripts reading metal-timing's fields by place are not misled).
// Each
// frame's command buffer, once its slot comes round again, writes
//
//	metal-gpu: frame N gpu MS end S
//
// the GPU's time on it (GPUEndTime less GPUStartTime) and when it ended
// (seconds, the host's clock), whose gaps tell the frames the GPU finished
// late. Unset, nothing is written (a few clock reads a frame).
var metalTiming = os.Getenv("MYGO_METAL_TIMING") != ""

// timingState is what a frame measures for MYGO_METAL_TIMING.
type timingState struct {
	drawable, wait, upload time.Duration
	// atlas, build, pipes and draw are the parts of encoding: the glyph
	// and color atlases' uploads, the frame's instances (gpu.Builder, the
	// images' uploads included), finding each batch's pipeline, and
	// encoding the passes.
	atlas, build, pipes, draw time.Duration
	// alloc and copy are the parts of upload: making the images'
	// textures, and copying their pixels where the GPU reads them.
	alloc, copy time.Duration
	// touch, of copy, is reading a byte of each page of the pixels first:
	// what memory the system compressed or paged out costs to read again.
	touch       time.Duration
	uploads     int
	uploadBytes int64
	// slotFrame is the frame each slot's command buffer drew.
	slotFrame [ringSize]uint64
}

// imageBytes is the bytes of a w×h texture of RGBA8.
func imageBytes(w, h int) int64 { return int64(w) * int64(h) * 4 }

// upload makes the texture of an image's pixels, counting it.
func (r *Renderer) upload(w, h int, pix []byte) (tex id) {
	r.timeUpload(len(pix), func() { tex = r.newImageTexture(w, h, pix) })
	return tex
}

// timeUpload runs fn, an upload of n bytes, counting it.
func (r *Renderer) timeUpload(n int, fn func()) {
	r.tm.uploads++
	r.img.uploads++
	if !metalTiming {
		fn()
		return
	}
	t0 := time.Now()
	fn()
	r.tm.upload += time.Since(t0)
	r.tm.uploadBytes += int64(n)
}

// beginTiming starts a frame's timing.
func (r *Renderer) beginTiming() {
	r.tm.drawable, r.tm.wait, r.tm.upload, r.tm.uploads, r.tm.uploadBytes = 0, 0, 0, 0, 0
	r.tm.atlas, r.tm.build, r.tm.pipes, r.tm.draw = 0, 0, 0, 0
	r.tm.alloc, r.tm.copy, r.tm.touch = 0, 0, 0
}

// clock returns the time now when timing, else the zero time.
func clock() time.Time {
	if !metalTiming {
		return time.Time{}
	}
	return time.Now()
}

// touchPages reads a byte of each page of pix, timing it (touch): what
// the copy after it spends on memory the system compressed or paged out.
func (r *Renderer) touchPages(pix []byte) {
	if !metalTiming || len(pix) == 0 {
		return
	}
	t0 := time.Now()
	var sum byte
	for i := 0; i < len(pix); i += 16 << 10 {
		sum += pix[i]
	}
	sum += pix[len(pix)-1]
	r.tm.touch += time.Since(t0)
	touchSink = sum
}

// touchSink keeps touchPages' reads.
var touchSink byte

// since adds the time since t0 (clock) to d.
func since(d *time.Duration, t0 time.Time) {
	if metalTiming {
		*d += time.Since(t0)
	}
}

// timeDrawable runs fn, which waits for a drawable, timing it.
func (r *Renderer) timeDrawable(fn func() id) id {
	if !metalTiming {
		return fn()
	}
	t0 := time.Now()
	d := fn()
	r.tm.drawable += time.Since(t0)
	return d
}

// logFrame writes the timing of the frame encoded since start.
func (r *Renderer) logFrame(start time.Time, pending, sync bool) {
	if !metalTiming {
		return
	}
	drawable := fmt.Sprintf("%.2f", ms(r.tm.drawable))
	if pending {
		drawable = "pending"
	}
	fmt.Fprintf(os.Stderr, "metal-timing: frame %d drawable %s encode %.2f wait %.2f upload %d %dKB %.2f sync %v atlas %.2f build %.2f pipes %.2f draw %.2f alloc %.2f copy %.2f touch %.2f\n", r.frame,
		drawable, ms(time.Since(start)-r.tm.drawable), ms(r.tm.wait), r.tm.uploads, r.tm.uploadBytes>>10, ms(r.tm.upload), sync,
		ms(r.tm.atlas), ms(r.tm.build), ms(r.tm.pipes), ms(r.tm.draw), ms(r.tm.alloc), ms(r.tm.copy), ms(r.tm.touch))
}

// logPending writes the wait for the drawable of a frame drawn pending.
func (r *Renderer) logPending(drawable time.Duration) {
	if metalTiming {
		fmt.Fprintf(os.Stderr, "metal-pending: frame %d drawable %.2f\n", r.frame, ms(drawable))
	}
}

// waitTimed waits for cb, a frame in flight in slot, to complete, timing
// the wait, and writes the GPU's time on it.
func (r *Renderer) waitTimed(cb id, slot int) {
	if !metalTiming {
		send(cb, "waitUntilCompleted")
		return
	}
	t0 := time.Now()
	send(cb, "waitUntilCompleted")
	r.tm.wait += time.Since(t0)
	start, end := msgFloat(cb, sel("GPUStartTime")), msgFloat(cb, sel("GPUEndTime"))
	fmt.Fprintf(os.Stderr, "metal-gpu: frame %d gpu %.2f end %.4f\n", r.tm.slotFrame[slot], (end-start)*1000, end)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
