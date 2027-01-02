package metal

import (
	"runtime"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// Images' pixels go to their textures by the GPU (Refto #230): each into a
// shared buffer, by a memcpy, and from it into the texture, private to the
// GPU, by a blit of the frame's uploads, committed before the frame. With
// replaceRegion, as before, the CPU laid the pixels out the GPU's way
// itself, 1.5–2 GB/s on an M4: the 50 thumbnails of a grid a gesture drew
// again after the idle trim let their textures go, 17 MB, took 10 ms of
// the frame's main thread. A frame's blits wait for nothing the CPU does,
// and the frames after it read the textures once the GPU wrote them, by
// Metal's tracking of the textures, as a later frame of the same queue.

// blitUploads is whether images upload by the GPU; tests and benchmarks
// compare it with replaceRegion.
var blitUploads = true

// storagePrivate is MTLStorageModePrivate.
const storagePrivate = 2

// mtlSize is an MTLSize or an MTLOrigin.
type mtlSize struct{ W, H, D uint }

// msgCopyFromBuffer sends the blit's copy. Its MTLSize and MTLOrigin, of
// 24 bytes, go by pointer to a copy, as arm64 passes structs larger than
// 16 bytes: the origin, past the registers, is on the stack, where purego
// does not place structs.
var msgCopyFromBuffer func(obj id, sel objc.SEL, buf id, off, bytesPerRow, bytesPerImage uint, size *mtlSize, tex id, slice, level uint, origin *mtlSize)

// uploads are the blits of a frame's images, encoded as they upload, and
// the buffer their pixels go through.
type uploads struct {
	cb, enc id // retained, both, until committed
	ring    stagingRing
}

// stagingRing is the buffer the frames' pixels are copied into, one after
// another around it, for their blits. It stays, its pages written once,
// as a memcpy into fresh memory faults every 16 KB page of it: a buffer
// made for each frame, or for each image, copied 17–24 MB at 2–3 GB/s,
// 6–12 ms of the main thread (the frame a gesture draws its thumbnails
// again in), against 0.5 ms for pages the process holds. Grown, the new
// buffer's pages are written off the main thread, and the frames use the
// old one till then; idle, it is volatile: the system takes its memory
// back rather than page it out, if it needs it.
type stagingRing struct {
	buf  id
	size int
	// head is where the next pixels go, in bytes from the ring's start,
	// counting every lap; slot is where each frame slot's frame's pixels
	// began and ended, the same way; the frame in flight's are kept.
	head uint64
	slot [ringSize]struct{ from, to uint64 }
	// want is the bytes the largest frame of uploads needed; grown the
	// buffer made for it, ready once its pages are written.
	want  int
	grown *grownBuffer
	idle  bool // volatile
}

// grownBuffer is a larger ring's buffer, its pages being written.
type grownBuffer struct {
	buf   id
	size  int
	ready atomic.Bool
}

// stagingAlign is where each image's pixels start in the buffer.
const stagingAlign = 256

// maxStaging bounds the ring: a frame's uploads past it go through
// buffers of their own.
const maxStaging = 64 << 20

// purgeable states of MTLPurgeableState.
const (
	purgeNonVolatile = 2
	purgeVolatile    = 3
	purgeEmpty       = 4
)

// statusCompleted is MTLCommandBufferStatusCompleted.
const statusCompleted = 4

// stage copies pix, w×h RGBA8, rows of stride bytes, into tex, private,
// by the GPU: in the frame's uploads, which commitUploads commits.
func (r *Renderer) stage(tex id, w, h int, pix []byte, stride int) bool {
	n := stride * h
	g := &r.up.ring
	if r.up.enc == 0 {
		cb := newCommandBuffer(r.queue)
		if cb == 0 {
			return false
		}
		r.up.cb = send(cb, "retain")
		r.up.enc = send(send(cb, "blitCommandEncoder"), "retain")
		r.beginStaging()
	}
	buf, off := id(0), 0
	t0 := clock()
	if at, ok := g.take(r.inUse, r.otherInFlight(), n); ok {
		buf, off = g.buf, at
		dst := unsafe.Slice((*byte)(ptr(send(buf, "contents"))), g.size)
		copy(dst[off:off+n], pix[:n])
		since(&r.tm.copy, t0)
	} else { // past the ring: a buffer of its own
		buf = send(r.device, "newBufferWithBytes:length:options:", uintptr(unsafe.Pointer(&pix[0])), uintptr(n), 0)
		since(&r.tm.copy, t0)
		if buf == 0 {
			return false
		}
		defer release(&buf) // the command buffer holds it until the GPU is done
		r.tm.once += int64(n)
	}
	size, origin := mtlSize{uint(w), uint(h), 1}, mtlSize{}
	msgCopyFromBuffer(r.up.enc, sel("copyFromBuffer:sourceOffset:sourceBytesPerRow:sourceBytesPerImage:sourceSize:toTexture:destinationSlice:destinationLevel:destinationOrigin:"),
		buf, uint(off), uint(stride), uint(n), &size, tex, 0, 0, &origin)
	return true
}

// beginStaging starts a frame's uploads in the ring: its pages kept again
// if idle let it go volatile, the larger buffer it grew into if ready.
func (r *Renderer) beginStaging() {
	g := &r.up.ring
	if gb := g.grown; gb != nil && gb.ready.Load() {
		release(&g.buf) // the command buffers in flight hold it
		g.buf, g.size, g.grown = gb.buf, gb.size, nil
		g.head = 0
		g.slot = [ringSize]struct{ from, to uint64 }{}
	}
	if g.idle && g.buf != 0 {
		g.idle = false
		if send(g.buf, "setPurgeableState:", purgeNonVolatile) == purgeEmpty {
			// The system took its pages: written again, they fault
			// again, off the main thread.
			buf, size := g.buf, g.size
			g.buf, g.size = 0, 0
			g.grow(r.device, size)
			release(&buf)
		}
	}
	at := g.head
	g.slot[r.inUse] = struct{ from, to uint64 }{at, at}
}

// otherInFlight reports whether the other slot's frame may still read the
// ring: committed, and not completed.
func (r *Renderer) otherInFlight() int {
	o := (r.inUse + 1) % ringSize
	cb := r.inflight[o]
	if cb == 0 || int(send(cb, "status")) >= statusCompleted {
		return -1
	}
	return o
}

// take returns where n bytes of the frame of slot go in the ring, past
// the pixels the frames that may still read it (other, -1 for none)
// staged; false when they do not fit, which grows the ring for the next.
func (g *stagingRing) take(slot, other, n int) (int, bool) {
	cur := &g.slot[slot]
	floor := cur.from
	if other >= 0 && g.slot[other].to > g.slot[other].from {
		floor = g.slot[other].from
	}
	if g.size > 0 {
		at := (g.head + stagingAlign - 1) &^ (stagingAlign - 1)
		if int(at%uint64(g.size))+n > g.size { // not across the end
			at += uint64(g.size) - at%uint64(g.size)
		}
		if at+uint64(n) <= floor+uint64(g.size) {
			g.head = at + uint64(n)
			cur.to = g.head
			g.want = max(g.want, int(cur.to-cur.from))
			return int(at % uint64(g.size)), true
		}
	}
	// The frame's uploads, had the ring room for them, and the frame
	// before's, in flight.
	need := int(cur.to-cur.from) + n
	if other >= 0 {
		need += int(g.slot[other].to - g.slot[other].from)
	}
	g.want = max(g.want, need)
	return 0, false
}

// grow makes the ring's next buffer, of at least want bytes, its pages
// written off the main thread.
func (g *stagingRing) grow(device id, want int) {
	if g.grown != nil || want <= g.size || g.size >= maxStaging {
		return
	}
	size := min(max((want+want/4+1<<20-1)&^(1<<20-1), 4<<20), maxStaging)
	buf := send(device, "newBufferWithLength:options:", uintptr(size), 0)
	if buf == 0 {
		return
	}
	gb := &grownBuffer{buf: buf, size: size}
	g.grown = gb
	if g.buf == 0 { // nothing to use till then
		g.buf, g.size, g.grown = buf, size, nil
		g.head = 0
		g.slot = [ringSize]struct{ from, to uint64 }{}
		return
	}
	mem := unsafe.Slice((*byte)(ptr(send(buf, "contents"))), size)
	go func() {
		for i := 0; i < len(mem); i += 16 << 10 {
			mem[i] = 0
		}
		gb.ready.Store(true)
	}()
}

// endStaging, after the frame's uploads, grows the ring if they, or the
// frame before's, did not fit in it.
func (r *Renderer) endStaging() {
	g := &r.up.ring
	if g.want > g.size {
		g.grow(r.device, g.want)
	}
}

// idleStaging lets the ring's memory go volatile (the idle trim), or go
// (critical: no idle keep).
func (r *Renderer) idleStaging(keep bool) {
	g := &r.up.ring
	if gb := g.grown; gb != nil {
		for !gb.ready.Load() {
			runtime.Gosched()
		}
		release(&gb.buf)
		g.grown = nil
	}
	if !keep {
		release(&g.buf)
		*g = stagingRing{}
		return
	}
	if g.buf != 0 && !g.idle {
		send(g.buf, "setPurgeableState:", purgeVolatile)
		g.idle = true
	}
	g.head = 0
	g.slot = [ringSize]struct{ from, to uint64 }{}
}

// commitUploads commits the frame's uploads, before the frame.
func (r *Renderer) commitUploads() {
	if r.up.enc == 0 {
		return
	}
	r.endStaging()
	send(r.up.enc, "endEncoding")
	send(r.up.cb, "commit")
	release(&r.up.enc)
	release(&r.up.cb)
}

// newImageTexture returns an owned w×h texture of RGBA8 holding pix, rows
// of w*4 bytes.
func (r *Renderer) newImageTexture(w, h int, pix []byte) id {
	if !blitUploads {
		return r.newTexture(w, h, pixelFormatRGBA8Unorm, usageShaderRead, pix, w*4)
	}
	desc := send(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", pixelFormatRGBA8Unorm, uintptr(w), uintptr(h), 0)
	if desc == 0 {
		return 0
	}
	send(desc, "setUsage:", usageShaderRead)
	send(desc, "setStorageMode:", storagePrivate)
	t0 := clock()
	tex := send(r.device, "newTextureWithDescriptor:", desc)
	since(&r.tm.alloc, t0)
	if tex != 0 && !r.stage(tex, w, h, pix, w*4) {
		release(&tex)
	}
	return tex
}

// replaceImage puts pix, the image's new version, into its texture t.
func (r *Renderer) replaceImage(t *texture, pix []byte) {
	if t.private {
		r.stage(t.tex, t.w, t.h, pix, t.w*4) // after the frames before read it, by the GPU
		return
	}
	r.waitLast() // frames in flight read this texture
	msgReplaceRegion(t.tex, sel("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"), mtlRegion{W: uint(t.w), H: uint(t.h), D: 1}, 0, unsafe.Pointer(&pix[0]), uint(t.w*4))
}
