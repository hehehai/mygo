package metal

import (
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
// the buffers their pixels go through.
type uploads struct {
	cb, enc id // retained, both, until committed
	// staging is each frame slot's buffer, which the frame's pixels are
	// copied into one after another (used bytes of it), reused once the
	// slot's frame completed — the queue ran the uploads committed before
	// it by then; want is the bytes the frame needed, which the slot's
	// next frame makes room for. A buffer of its own for each image, made
	// and freed, took twice the memcpy's time.
	staging [ringSize]stagingBuffer
}

type stagingBuffer struct {
	buf              id
	size, used, want int
}

// stagingAlign is where each image's pixels start in the buffer.
const stagingAlign = 256

// stage copies pix, w×h RGBA8, rows of stride bytes, into tex, private,
// by the GPU: in the frame's uploads, which commitUploads commits.
func (r *Renderer) stage(tex id, w, h int, pix []byte, stride int) bool {
	n := stride * h
	sb := &r.up.staging[r.inUse]
	if r.up.enc == 0 {
		cb := newCommandBuffer(r.queue)
		if cb == 0 {
			return false
		}
		r.up.cb = send(cb, "retain")
		r.up.enc = send(send(cb, "blitCommandEncoder"), "retain")
		// The slot's buffer free again (prepare waited for its frame),
		// as large as the slot's last frame of uploads needed.
		if sb.want > sb.size {
			release(&sb.buf)
			sb.size = (sb.want + 1<<20 - 1) &^ (1<<20 - 1)
			sb.buf = send(r.device, "newBufferWithLength:options:", uintptr(sb.size), 0)
			if sb.buf == 0 {
				sb.size = 0
			}
		}
		sb.used, sb.want = 0, 0
	}
	at := (sb.used + stagingAlign - 1) &^ (stagingAlign - 1)
	sb.want = at + n
	buf, off := sb.buf, at
	t0 := clock()
	r.touchPages(pix[:n])
	if at+n <= sb.size {
		dst := unsafe.Slice((*byte)(ptr(send(buf, "contents"))), sb.size)
		copy(dst[at:at+n], pix[:n])
		sb.used = at + n
		since(&r.tm.copy, t0)
	} else { // past it, till the slot's next frame makes room: a buffer of its own
		buf = send(r.device, "newBufferWithBytes:length:options:", uintptr(unsafe.Pointer(&pix[0])), uintptr(n), 0)
		since(&r.tm.copy, t0)
		if buf == 0 {
			return false
		}
		defer release(&buf) // the command buffer holds it until the GPU is done
		off = 0
	}
	size, origin := mtlSize{uint(w), uint(h), 1}, mtlSize{}
	msgCopyFromBuffer(r.up.enc, sel("copyFromBuffer:sourceOffset:sourceBytesPerRow:sourceBytesPerImage:sourceSize:toTexture:destinationSlice:destinationLevel:destinationOrigin:"),
		buf, uint(off), uint(stride), uint(n), &size, tex, 0, 0, &origin)
	return true
}

// releaseStaging frees the buffers the pixels went through (the idle
// trim: the frames in flight done).
func (r *Renderer) releaseStaging() {
	for i := range r.up.staging {
		release(&r.up.staging[i].buf)
		r.up.staging[i] = stagingBuffer{}
	}
}

// commitUploads commits the frame's uploads, before the frame.
func (r *Renderer) commitUploads() {
	if r.up.enc == 0 {
		return
	}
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
