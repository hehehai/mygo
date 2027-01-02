//go:build darwin && !ios

package metal

import (
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// The uploads of a grid's thumbnails after the idle trim let their
// textures go: 50 of 300×300 RGBA, 17.2 MB (Refto #230). ns/op is the
// CPU's time for all 50; GPU-ms what the GPU spent, when it did the copy.
const (
	upN, upW, upH = 50, 300, 300
)

func upPixels() [][]byte {
	pix := make([][]byte, upN)
	for i := range pix {
		p := make([]byte, upW*upH*4)
		for j := range p {
			p[j] = byte(i*7 + j)
		}
		pix[i] = p
	}
	return pix
}

// BenchmarkUploadReplace is how images upload: a new texture each, its
// pixels by replaceRegion.
func BenchmarkUploadReplace(b *testing.B) {
	o, err := NewOffscreen(64, 64)
	if err != nil {
		b.Skip("no Metal:", err)
	}
	defer o.Release()
	pix := upPixels()
	b.SetBytes(upN * upW * upH * 4)
	for b.Loop() {
		pool(func() {
			var texs [upN]id
			for i := range texs {
				texs[i] = o.r.newTexture(upW, upH, pixelFormatRGBA8Unorm, usageShaderRead, pix[i], upW*4)
			}
			for i := range texs {
				release(&texs[i])
			}
		})
	}
}

// BenchmarkUploadAlloc is the textures alone, no pixels.
func BenchmarkUploadAlloc(b *testing.B) {
	o, err := NewOffscreen(64, 64)
	if err != nil {
		b.Skip("no Metal:", err)
	}
	defer o.Release()
	for b.Loop() {
		pool(func() {
			var texs [upN]id
			for i := range texs {
				texs[i] = o.r.newTexture(upW, upH, pixelFormatRGBA8Unorm, usageShaderRead, nil, 0)
			}
			for i := range texs {
				release(&texs[i])
			}
		})
	}
}

// BenchmarkUploadBlit copies the pixels into a shared buffer and has the
// GPU copy them into private textures, one command buffer for all 50.
func BenchmarkUploadBlit(b *testing.B) { benchBlit(b, false) }

// BenchmarkUploadBlitRing is BenchmarkUploadBlit into a buffer kept.
func BenchmarkUploadBlitRing(b *testing.B) { benchBlit(b, true) }

func benchBlit(b *testing.B, ring bool) {
	o, err := NewOffscreen(64, 64)
	if err != nil {
		b.Skip("no Metal:", err)
	}
	defer o.Release()
	pix := upPixels()
	b.SetBytes(upN * upW * upH * 4)
	r := o.r
	var kept id
	if ring {
		pool(func() { kept = send(r.device, "newBufferWithLength:options:", uintptr(upN*upW*upH*4), 0) })
		defer release(&kept)
	}
	sCopy := sel("copyFromBuffer:sourceOffset:sourceBytesPerRow:sourceBytesPerImage:sourceSize:toTexture:destinationSlice:destinationLevel:destinationOrigin:")
	var gpu, wait time.Duration
	for b.Loop() {
		pool(func() {
			var texs [upN]id
			cb := newCommandBuffer(r.queue)
			enc := send(cb, "blitCommandEncoder")
			buf := kept
			if !ring {
				buf = send(r.device, "newBufferWithLength:options:", uintptr(upN*upW*upH*4), 0)
			}
			dst := unsafe.Slice((*byte)(ptr(send(buf, "contents"))), upN*upW*upH*4)
			for i := range texs {
				copy(dst[i*upW*upH*4:], pix[i])
				desc := send(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", pixelFormatRGBA8Unorm, upW, upH, 0)
				send(desc, "setUsage:", usageShaderRead)
				send(desc, "setStorageMode:", 2) // private
				texs[i] = send(r.device, "newTextureWithDescriptor:", desc)
				size, origin := mtlSize{upW, upH, 1}, mtlSize{}
				msgCopyFromBuffer(enc, sCopy, buf, uint(i*upW*upH*4), upW*4, upW*upH*4, &size, texs[i], 0, 0, &origin)
			}
			send(enc, "endEncoding")
			send(cb, "commit")
			if !ring {
				release(&buf)
			}
			b.StopTimer()
			t0 := time.Now()
			send(cb, "waitUntilCompleted")
			wait += time.Since(t0)
			secs := msgDouble(cb, uintptr(sel("GPUEndTime"))) - msgDouble(cb, uintptr(sel("GPUStartTime")))
			gpu += time.Duration(secs * float64(time.Second))
			for i := range texs {
				release(&texs[i])
			}
			b.StartTimer()
		})
	}
	b.ReportMetric(gpu.Seconds()*1000/float64(b.N), "GPU-ms")
	b.ReportMetric(wait.Seconds()*1000/float64(b.N), "wait-ms")
}

// BenchmarkUploadFrame draws a frame of the 50 images, new each time, by
// the renderer: encode-ms is the CPU's time of the frame, its uploads
// included, GPU-ms the GPU's, the blits included; replace is as before.
func BenchmarkUploadFrame(b *testing.B) {
	for _, blit := range []bool{true, false} {
		name := "blit"
		if !blit {
			name = "replace"
		}
		b.Run(name, func(b *testing.B) {
			defer func(was bool) { blitUploads = was }(blitUploads)
			blitUploads = blit
			o, err := NewOffscreen(1500, 1000)
			if err != nil {
				b.Skip("no Metal:", err)
			}
			defer o.Release()
			o.r.SetImageBudget(0, 0)
			pix := upPixels()
			s := &scene.Scene{Width: 1500, Height: 1000, Clear: scene.Color{A: 255}}
			b.SetBytes(upN * upW * upH * 4)
			var gpu, encoded time.Duration
			for b.Loop() {
				b.StopTimer()
				s.Ops = s.Ops[:0]
				for i := range upN {
					img := scene.NewImageRGBA(upW, upH, pix[i])
					s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: float32(i%10) * 150, Y: float32(i/10) * 150, W: 150, H: 150}, Image: img, Src: scene.Rect{W: upW, H: upH}})
				}
				pool(func() {
					for k, t := range o.r.images {
						o.r.dropTexture(t)
						delete(o.r.images, k)
					}
				})
				b.StartTimer()
				d, err := o.Render(s)
				if err != nil {
					b.Fatal(err)
				}
				gpu += d
				encoded += o.Encoded()
			}
			b.ReportMetric(gpu.Seconds()*1000/float64(b.N), "GPU-ms")
			b.ReportMetric(encoded.Seconds()*1000/float64(b.N), "encode-ms")
		})
	}
}

// pagePixels is upPixels, each image's pixels starting a page of their
// own and the page-rounded length theirs.
func pagePixels() [][]byte {
	pix := upPixels()
	for i, p := range pix {
		q := scene.PagePixels(len(p))
		copy(q, p)
		pix[i] = q
	}
	return pix
}

// BenchmarkUploadNoCopy has the GPU copy the pixels, where they are,
// into private textures: no copy by the CPU.
func BenchmarkUploadNoCopy(b *testing.B) { benchNoCopy(b, false) }

// BenchmarkUploadLinear makes textures of the pixels where they are: no
// copy at all.
func BenchmarkUploadLinear(b *testing.B) { benchNoCopy(b, true) }

func benchNoCopy(b *testing.B, linear bool) {
	o, err := NewOffscreen(64, 64)
	if err != nil {
		b.Skip("no Metal:", err)
	}
	defer o.Release()
	pix := pagePixels()
	b.SetBytes(upN * upW * upH * 4)
	r := o.r
	b.Logf("linear alignment %d", r.linearAlign())
	sCopy := sel("copyFromBuffer:sourceOffset:sourceBytesPerRow:sourceBytesPerImage:sourceSize:toTexture:destinationSlice:destinationLevel:destinationOrigin:")
	var gpu time.Duration
	for b.Loop() {
		pool(func() {
			var texs, bufs [upN]id
			cb := newCommandBuffer(r.queue)
			enc := send(cb, "blitCommandEncoder")
			for i := range texs {
				n := scene.PageRound(len(pix[i]))
				bufs[i] = send(r.device, "newBufferWithBytesNoCopy:length:options:deallocator:", uintptr(unsafe.Pointer(&pix[i][:n][0])), uintptr(n), 0, 0)
				desc := send(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", pixelFormatRGBA8Unorm, upW, upH, 0)
				send(desc, "setUsage:", usageShaderRead)
				if linear {
					texs[i] = send(bufs[i], "newTextureWithDescriptor:offset:bytesPerRow:", desc, 0, upW*4)
					continue
				}
				send(desc, "setStorageMode:", 2) // private
				texs[i] = send(r.device, "newTextureWithDescriptor:", desc)
				size, origin := mtlSize{upW, upH, 1}, mtlSize{}
				msgCopyFromBuffer(enc, sCopy, bufs[i], 0, upW*4, upW*upH*4, &size, texs[i], 0, 0, &origin)
			}
			send(enc, "endEncoding")
			send(cb, "commit")
			b.StopTimer()
			send(cb, "waitUntilCompleted")
			secs := msgDouble(cb, uintptr(sel("GPUEndTime"))) - msgDouble(cb, uintptr(sel("GPUStartTime")))
			gpu += time.Duration(secs * float64(time.Second))
			for i := range texs {
				if texs[i] == 0 {
					b.Fatal("no texture")
				}
				release(&texs[i])
				release(&bufs[i])
			}
			b.StartTimer()
		})
	}
	b.ReportMetric(gpu.Seconds()*1000/float64(b.N), "GPU-ms")
}

// BenchmarkFirstDraw is the GPU's time on a frame of the 50 images drawn
// the first time (new: their textures made that frame) against the same
// frame drawn again (again: the textures made already), of pixels copied
// through the ring (copied) and of pixels on pages shown where they are
// (pages, linear textures): what a frame pays the GPU for its uploads,
// with its clock kept up by the frames before (Refto #230, a pinch's
// first frame).
func BenchmarkFirstDraw(b *testing.B) {
	for _, kind := range []string{"copied", "pages"} {
		for _, again := range []bool{false, true} {
			name := kind + "/new"
			if again {
				name = kind + "/again"
			}
			b.Run(name, func(b *testing.B) {
				o, err := NewOffscreen(1500, 1000)
				if err != nil {
					b.Skip("no Metal:", err)
				}
				defer o.Release()
				o.r.SetImageBudget(0, 0)
				pix := upPixels()
				if kind == "pages" {
					pix = pagePixels()
				}
				s := &scene.Scene{Width: 1500, Height: 1000, Clear: scene.Color{A: 255}}
				b.SetBytes(upN * upW * upH * 4)
				var gpu time.Duration
				for b.Loop() {
					b.StopTimer()
					s.Ops = s.Ops[:0]
					for i := range upN {
						img := scene.NewImageRGBA(upW, upH, pix[i])
						s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: float32(i%10) * 150, Y: float32(i/10) * 150, W: 150, H: 150}, Image: img, Src: scene.Rect{W: upW, H: upH}})
					}
					pool(func() {
						for k, t := range o.r.images {
							o.r.dropTexture(t)
							delete(o.r.images, k)
						}
					})
					if again {
						if _, err := o.Render(s); err != nil {
							b.Fatal(err)
						}
					}
					b.StartTimer()
					d, err := o.Render(s)
					if err != nil {
						b.Fatal(err)
					}
					gpu += d
				}
				b.ReportMetric(gpu.Seconds()*1000/float64(b.N), "GPU-ms")
			})
		}
	}
}
