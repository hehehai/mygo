package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// Both a binding and the same binding on a rebuilt element run while the
// host holds frames. Do not draw, even to sample the state of the tree.
func TestStylesBetweenFrames(t *testing.T) {
	for _, rebuild := range []bool{false, true} {
		t.Run(fmt.Sprintf("rebuild=%v", rebuild), func(t *testing.T) {
			var box Element
			o := newHeldHost(t, false, func(o *heldHost) {
				build := func() {
					box = Box().Style(style.Height(10), style.Width(func() float32 {
						return 20 + float32(o.count.Get()%50)
					})).Style(style.Radius(3))
				}
				if rebuild {
					Dynamic(func() { o.count.Get(); build() })
				} else {
					build()
				}
				Text(func() string { return fmt.Sprint(o.count.Get()) })
			})
			defer o.detach()
			var posted []func()
			o.conn.Post = func(f func()) { posted = append(posted, f) }
			o.frame()
			o.hide()
			e := o.e
			s := &e.styles
			frames, presents := o.frames(), o.s.presented
			asked := o.s.requested
			sweeps := 0
			for i := 1; i <= 3*styleSweepAt; i++ {
				before := s.grown
				e.handle(func() { o.count.Set(i) })
				for _, f := range posted {
					f()
				}
				posted = posted[:0]
				if s.grown < before {
					sweeps++
				}
				if i%styleSweepAt == 0 {
					t.Logf("events=%d frames=%d sweeps=%d list=%d free=%d used=%d grown=%d next=%d nodes=%d retired=%d freeNodes=%d", i, o.frames()-frames, sweeps, len(s.list), len(s.free), len(s.list)-len(s.free), s.grown, s.next, len(e.nodes), len(e.retired), len(e.free))
				}
				if !box.Valid() || e.style(box.id).Width != 20+style.Length(i%50) || e.style(box.id).Height != 10 {
					t.Fatalf("lost a live or pinned style at %d", i)
				}
			}
			if o.frames() != frames || o.s.presented != presents || o.s.requested > asked+1 {
				t.Fatal("maintenance requested extra frames or drew a frame")
			}
			if len(s.list) > 3*styleSweepAt || len(e.nodes) > 3*styleSweepAt {
				t.Error("unbounded allocations without frames")
			}
			o.frame()
			if !o.held || o.frames() != frames {
				t.Fatal("surface did not hold the frame")
			}
			o.show()
			o.frame()
			if o.shows() != fmt.Sprint(3*styleSweepAt) || o.s.presented != presents+1 || len(e.retired) != 0 {
				t.Fatal("first frame back did not show the last update and finish retirement")
			}
		})
	}
}
