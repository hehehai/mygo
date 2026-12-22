package ui

import (
	"fmt"
	"image/color"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A parent paints its children in z order (flattening its groups) while one
// of them has a ZIndex. What comes into one of its groups meanwhile still
// paints after the ZIndex child goes and the parent paints in tree order
// again, whatever the order the two come and go in: the groups painted
// nothing while flattened, so what they knew of their ink and paint from
// before holds nothing.

var (
	zgBack  = sty.RGB(40, 40, 40)
	zgStrip = sty.RGB(210, 40, 200)
	zgRing  = sty.RGB(40, 200, 160)
)

// zgWrap is how the strip and the ring are put in their parent: inside
// what groups.
type zgWrap struct {
	name string
	// put mounts what show and fn when show tells it to.
	put func(show *Signal[bool], fn func())
}

var zgWraps = []zgWrap{
	{"Dynamic", func(show *Signal[bool], fn func()) {
		Dynamic(func() {
			if show.Get() {
				fn()
			}
		})
	}},
	{"DynamicOn", func(show *Signal[bool], fn func()) {
		DynamicOn(func() bool { return show.Get() }, func(on bool) {
			if on {
				fn()
			}
		})
	}},
	{"Show", func(show *Signal[bool], fn func()) { Show(show, fn) }},
	{"nested", func(show *Signal[bool], fn func()) {
		Dynamic(func() {
			Show(func() bool { return true }, func() {
				DynamicOn(func() bool { return show.Get() }, func(on bool) {
					if on {
						Dynamic(fn)
					}
				})
			})
		})
	}},
	{"For", func(show *Signal[bool], fn func()) {
		items := func() []int {
			if show.Get() {
				return []int{1}
			}
			return nil
		}
		For(items, func(i int) int { return i }, func(int) { fn() })
	}},
}

func zgFill(more ...sty.Attr) sty.Attr {
	return sty.Of(append([]sty.Attr{sty.Position(sty.Absolute), sty.Insets(0)}, more...)...)
}

// zgScene mounts the parent box at (10, 10), 200×100, with a strip of the
// ZIndex z over it and a ring around its edge, each in their wrap.
func zgScene(t *testing.T, stripWrap, ringWrap zgWrap, z int, clip bool) (strip, ring *Signal[bool], tt *Tester) {
	strip, ring = NewSignal(false), NewSignal(false)
	tt = NewTester(func() {
		parent := []sty.Attr{sty.Position(sty.Absolute), sty.Left(10), sty.Top(10), sty.Width(200), sty.Height(100), sty.Background(zgBack)}
		if clip {
			parent = append(parent, sty.Overflow(sty.Clip))
		}
		Box().Style(parent...).Children(func() {
			stripWrap.put(strip, func() {
				Box().Style(zgFill(sty.ZIndex(z), sty.Background(zgStrip))).PassThrough(true)
			})
			ringWrap.put(ring, func() {
				Box().Style(zgFill(sty.BorderWidth(3), sty.BorderColor(zgRing))).PassThrough(true)
			})
		})
	}, 300, 200)
	return strip, ring, tt
}

func zgWant(strip, ring bool, z int) sty.Color {
	switch {
	case strip && z > 0:
		return zgStrip
	case ring:
		return zgRing
	case strip:
		return zgStrip
	}
	return zgBack
}

func zgSame(c color.RGBA, want sty.Color) bool { return isColor(c, want) }

// The case #99 of Refto found: the strip, then the ring, then the strip
// goes; the ring is not drawn.
func TestZIndexGroupJoinedWhileOrdered(t *testing.T) {
	strip, ring, tt := zgScene(t, zgWraps[0], zgWraps[1], 5, true)
	defer tt.Close()
	strip.Set(true)
	tt.Frame()
	ring.Set(true)
	tt.Frame()
	strip.Set(false)
	tt.Frame()
	tt.Frame()
	if got := tt.Image().RGBAAt(11, 60); !zgSame(got, zgRing) {
		t.Fatalf("ring's edge paints %v, want %v", got, zgRing)
	}
	if got := tt.Image().RGBAAt(100, 60); !zgSame(got, zgBack) {
		t.Fatalf("inside the ring paints %v, want %v", got, zgBack)
	}
}

// Every order the strip and the ring come and go in, five steps deep, in
// every wrap, with the strip above and below, clipped or not.
func TestZIndexGroupsEveryOrder(t *testing.T) {
	for _, sw := range zgWraps {
		for _, rw := range zgWraps {
			for _, z := range []int{5, -1} {
				for _, clip := range []bool{true, false} {
					name := fmt.Sprintf("strip=%s/ring=%s/z=%d/clip=%v", sw.name, rw.name, z, clip)
					t.Run(name, func(t *testing.T) {
						zgEveryOrder(t, sw, rw, z, clip)
					})
				}
			}
		}
	}
}

func zgEveryOrder(t *testing.T, sw, rw zgWrap, z int, clip bool) {
	const depth = 5
	for seq := 0; seq < 1<<depth; seq++ {
		strip, ring, tt := zgScene(t, sw, rw, z, clip)
		tt.Frame()
		s, r := false, false
		steps := ""
		for i := 0; i < depth; i++ {
			if seq&(1<<i) == 0 {
				s = !s
				strip.Set(s)
				steps += fmt.Sprintf(" strip=%v", s)
			} else {
				r = !r
				ring.Set(r)
				steps += fmt.Sprintf(" ring=%v", r)
			}
			tt.Frame()
			want := zgWant(s, r, z)
			if got := tt.Image().RGBAAt(11, 60); !zgSame(got, want) {
				t.Errorf("after%s: the edge paints %v, want %v", steps, got, want)
				break
			}
			// A frame with nothing changed paints the same (reuse).
			tt.Frame()
			if got := tt.Image().RGBAAt(11, 60); !zgSame(got, want) {
				t.Errorf("after%s, a frame later: the edge paints %v, want %v", steps, got, want)
				break
			}
		}
		tt.Close()
	}
}

// Rows of a long list (indexed, flowIndexMin or more) that come while a
// sibling has a ZIndex paint after it goes, and those that went stay gone.
func TestZIndexGroupFlowRows(t *testing.T) {
	const rowH = 4
	strip := NewSignal(false)
	n := NewSignal(40)
	rowColor := func(i int) sty.Color { return sty.RGB(uint8(20+i*3), 120, uint8(250-i*3)) }
	tt := NewTester(func() {
		Column().Style(sty.Position(sty.Absolute), sty.Left(0), sty.Top(0), sty.Width(100), sty.Height(300), sty.Background(zgBack)).Children(func() {
			Dynamic(func() {
				if strip.Get() {
					Box().Style(zgFill(sty.ZIndex(5), sty.Width(10), sty.Background(zgStrip))).PassThrough(true)
				}
			})
			rows := func() []int {
				r := make([]int, n.Get())
				for i := range r {
					r[i] = i
				}
				return r
			}
			For(rows, func(i int) int { return i }, func(i int) {
				Box().Style(sty.Height(rowH), sty.Width(100), sty.Background(rowColor(i)))
			})
		})
	}, 120, 320)
	defer tt.Close()
	check := func(label string, rows int) {
		t.Helper()
		img := tt.Image()
		for i := 0; i < 70; i++ {
			got := img.RGBAAt(50, i*rowH+rowH/2)
			want := zgBack
			if i < rows {
				want = rowColor(i)
			}
			if !zgSame(got, want) {
				t.Fatalf("%s: row %d paints %v, want %v", label, i, got, want)
			}
		}
	}
	tt.Frame()
	check("at first", 40)
	strip.Set(true)
	tt.Frame()
	n.Set(60)
	tt.Frame()
	check("grown while ordered", 60)
	strip.Set(false)
	tt.Frame()
	check("grown, back in tree order", 60)
	tt.Frame()
	check("grown, a frame later", 60)
	strip.Set(true)
	tt.Frame()
	n.Set(45)
	tt.Frame()
	strip.Set(false)
	tt.Frame()
	check("shrunk, back in tree order", 45)
	n.Set(65)
	tt.Frame()
	check("grown again", 65)
}

// A long list's rows that painted in z order, then left the view as the
// parent went back to tree order in the same frame, paint anew when they
// come back: their paint of then is in no scene to copy from.
func TestZIndexGroupFlowScrolled(t *testing.T) {
	const rowH = 10
	strip := NewSignal(false)
	s := NewScrollState()
	rowColor := func(i int) sty.Color { return sty.RGB(uint8(i*2), uint8(250-i*2), 120) }
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(sty.Width(100), sty.Height(100)).Children(func() {
			Column().Style(sty.Width(100), sty.NoShrink(true), sty.Background(zgBack)).Children(func() {
				Dynamic(func() {
					if strip.Get() {
						Box().Style(zgFill(sty.ZIndex(5), sty.Width(10), sty.Background(zgStrip))).PassThrough(true)
					}
				})
				rows := make([]int, 100)
				for i := range rows {
					rows[i] = i
				}
				For(rows, func(i int) int { return i }, func(i int) {
					Box().Style(sty.Height(rowH), sty.Width(100), sty.NoShrink(true), sty.Background(rowColor(i)))
				})
			})
		})
	}, 100, 100)
	defer tt.Close()
	check := func(label string) {
		t.Helper()
		img := tt.Image()
		top := int(s.Y())
		for y := 5; y < 100; y += rowH {
			i := (top + y) / rowH
			if got, want := img.RGBAAt(50, y), rowColor(i); !zgSame(got, want) {
				t.Fatalf("%s (scrolled %d): row %d paints %v, want %v", label, top, i, got, want)
			}
		}
	}
	tt.Frame()
	check("at first")
	strip.Set(true)
	tt.Frame()
	s.ScrollTo(0, 500)
	tt.Frame()
	check("ordered, scrolled down")
	s.ScrollTo(0, 250)
	tt.Frame()
	check("ordered, scrolled back")
	strip.Set(false)
	s.ScrollTo(0, 600)
	tt.Frame()
	check("in tree order, scrolled away")
	s.ScrollTo(0, 250)
	tt.Frame()
	check("in tree order, scrolled back")
	tt.Frame()
	check("a frame later")
}
