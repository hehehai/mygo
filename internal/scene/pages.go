package scene

import "unsafe"

// PixelPage is the size of a page of memory (16 KB on Apple silicon, a
// multiple of others'): pixels that start one, with whole pages of
// capacity, a renderer on a GPU of the same memory draws from where they
// are, without copying them (Refto #230: a grid's thumbnails, 17–36 MB,
// took 6–13 ms of a frame to copy where the GPU reads them, the copy's
// pages new, under memory pressure).
const PixelPage = 16 << 10

// PagePixels returns n bytes of pixels starting a page, with whole pages
// of capacity.
func PagePixels(n int) []byte {
	size := PageRound(n)
	b := make([]byte, size+PixelPage)
	off := int(-uintptr(unsafe.Pointer(unsafe.SliceData(b))) & (PixelPage - 1))
	return b[off : off+n : off+size]
}

// PageRound is n rounded up to whole pages.
func PageRound(n int) int { return (n + PixelPage - 1) &^ (PixelPage - 1) }

// OnPages reports whether pix starts a page and has whole pages of
// capacity (PagePixels).
func OnPages(pix []byte) bool {
	return len(pix) > 0 && uintptr(unsafe.Pointer(unsafe.SliceData(pix)))&(PixelPage-1) == 0 && cap(pix) >= PageRound(len(pix))
}
