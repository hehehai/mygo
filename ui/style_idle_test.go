package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Layered reactive bindings (zero-churn via ping-pong slots), single-layer
// fresh bindings, and rebuilt elements run while the host holds frames.
// Do not draw, even to sample the state of the tree.
func TestStylesBetweenFrames(t *testing.T) {
	cases := []struct {
		name         string
		rebuild      bool
		singleLayer  bool
		expectSweeps bool
	}{
		{name: "layered", rebuild: false, singleLayer: false, expectSweeps: false},
		{name: "single-layer", rebuild: false, singleLayer: true, expectSweeps: true},
		{name: "rebuild", rebuild: true, singleLayer: false, expectSweeps: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var box Element
			o := newHeldHost(t, false, func(o *heldHost) {
				build := func() {
					if tc.singleLayer {
						box = Box().Style(style.Width(func() float32 {
							return 20 + float32(o.count.Get()%50)
						}))
						return
					}
					box = Box().Style(style.Height(10), style.Width(func() float32 {
						return 20 + float32(o.count.Get()%50)
					})).Style(style.Radius(3))
				}
				if tc.rebuild {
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
			pin := s.pin(s.styleID(style.Width(123)))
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
				wantH := style.Length(10)
				if tc.singleLayer {
					wantH = 0
				}
				if !box.Valid() || e.style(box.id).Width != 20+style.Length(i%50) || e.style(box.id).Height != wantH || !s.valid(pin) || s.get(pin).Width != 123 {
					t.Fatalf("lost a live or pinned style at %d", i)
				}
			}
			if o.frames() != frames || o.s.presented != presents || o.s.requested > asked+1 {
				t.Fatal("maintenance requested extra frames or drew a frame")
			}
			if tc.expectSweeps {
				if sweeps < 2 || len(s.list) > 3*styleSweepAt || len(e.nodes) > 3*styleSweepAt {
					t.Error("unbounded allocations without frames")
				}
			} else {
				if sweeps != 0 || len(s.list) > 64 {
					t.Fatalf("layered reactive binding churned styleTable: sweeps=%d list=%d", sweeps, len(s.list))
				}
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

func TestIdleStyleDispatch(t *testing.T) {
	width := NewSignal(float32(1))
	var box Element
	a := NewTester(func() {}, 100, 100)
	defer a.Close()
	b := NewTester(func() {
		box = Box().Style(style.Height(10), style.Width(width))
	}, 100, 100)
	defer b.Close()
	s := &b.e.styles
	// Small threshold, including before the first frame. A write in A
	// queues the merge and the independent maintenance turn on B.
	s.next = s.grown
	one := func() func() {
		t.Helper()
		q := b.h.takePosted()
		if len(q) != 1 || len(a.h.takePosted()) != 0 {
			t.Fatalf("wanted one coalesced task on B, got %d", len(q))
		}
		return q[0]
	}
	a.e.handle(func() {
		width.Set(2)
		Flush()
		width.Set(3)
		Flush()
		one()() // nested event pump
		if !s.due() {
			t.Fatal("collected inside another window's handler")
		}
		width.Set(4)
	})
	reactive.Batch(func() { one()() })
	if !s.due() {
		t.Fatal("collected inside a batch")
	}
	width.Set(5)
	one()()
	if s.grown != 0 || b.e.style(box.id).Width != 5 || a.e.styles.grown == 0 {
		t.Fatal("wrong window collected or lost pending merge")
	}
	s.next = 0
	width.Set(6)
	run := one()
	b.Frame() // the normal path got there first
	before := s.grown
	run()
	if s.grown != before || b.e.idle.fresh != nil {
		t.Fatal("stale task did work after the frame")
	}
	s.next = s.grown
	width.Set(7)
	run = one()
	b.Close()
	run()
	if !s.due() {
		t.Fatal("collected a closed window")
	}
}

func TestIdleStyleSynchronousPost(t *testing.T) {
	o := newHeldHost(t, false, nil) // Post calls back inline
	defer o.detach()
	o.frame()
	s := &o.e.styles
	s.next = s.grown
	id := s.styleID(style.Width(123))
	if !s.due() || !s.valid(id) || s.get(id).Width != 123 {
		t.Fatal("collected during commit")
	}
}

func TestIdleStyleExit(t *testing.T) {
	open := NewSignal(true)
	var box Element
	tt := NewTester(func() {
		Show(open, func() {
			box = Box().Style(style.Width(20), style.Height(20), Animate(linear), style.Exit(style.Opacity(0)))
		})
	}, 100, 100)
	defer tt.Close()
	tt.Frame()
	e := tt.e
	e.styles.next = e.styles.grown
	open.Set(false)
	to := e.n(box.id).rstyle
	for _, fn := range tt.h.takePosted() {
		fn()
	}
	if e.styles.grown != 0 || e.n(box.id).flags&flagExiting == 0 || !e.styles.valid(to) || e.style(box.id).Width != 20 {
		t.Fatal("lost exit target before its last frame")
	}
	tt.Advance(time.Second)
	if box.Valid() {
		t.Fatal("exit never completed")
	}
}

func TestIdleStyleRetirement(t *testing.T) {
	var root Element
	tt := NewTester(func() { root = Box() }, 100, 100)
	defer tt.Close()
	e := tt.e
	// Exercise retirement pressure independently of style pressure.
	churn := func() {
		o := reactive.NewRoot()
		o.Run(func() {
			root.Children(func() {
				for range styleSweepAt {
					Box().Remove()
				}
			})
		})
		o.Dispose()
		for _, fn := range tt.h.takePosted() {
			fn()
		}
	}
	churn()
	label := NewSignal("A")
	var change, key, focus, input, text, tip, other Element
	e.owner.Run(func() {
		root.Children(func() {
			change = Box().OnChange(func() {})
			key = Box().OnKeyUp(func(KeyEvent) bool { return true })
			focus = Box()
			e.followFocusOwned(focus.id, func(bool) {})
			input = Box()
			e.textInput = input.id // the platform still knows this client
			text = Text(label)
		})
	})
	o := reactive.NewRoot()
	o.Run(func() { root.Children(func() { other, tip = Box(), Box() }) })
	e.owner.Run(func() { tip.Tooltip(label) })
	o.Dispose()
	for _, el := range []Element{change, key, focus, input, text, tip, other} {
		el.Remove()
	}
	churn()
	var next Element
	root.Children(func() {
		for len(e.free) > 0 {
			next = Text("B")
		}
	})
	label.Set("A2")
	if !next.Valid() || e.texts[next.id] != "B" || e.n(text.id).gen != text.gen {
		t.Fatal("old text binding can write to a new element")
	}
	for _, el := range []Element{change, key, focus, input, text, tip} {
		if !slices.Contains(e.retired, el.id) || slices.Contains(e.free, el.id) {
			t.Fatalf("recycled id %d before its owner or input client went away", el.id)
		}
	}
	if other.Valid() || e.n(other.id).gen == other.gen || len(e.nodes) > 2*styleSweepAt+16 {
		t.Fatal("stale handle revived or retirement grew without bound")
	}
}

// Layered reactive ping-pong slots (#3700) and idle maintenance (sweepStyles
// plus recycleUnseen) must cooperate without stale slot reuse, double-free,
// or leaks when a live element and rebuilt elements coexist under held frames.
func TestIdleStyleWithLayeredPingPong(t *testing.T) {
	liveW := NewSignal(float32(10))
	churnTick := NewSignal(0)
	var liveBox, rebuiltBox Element
	tt := NewTester(func() {
		liveBox = Box().
			Style(style.Height(12), style.Width(liveW)).
			Style(style.Radius(4))
		Dynamic(func() {
			n := churnTick.Get()
			rebuiltBox = Box().
				Style(style.Height(8), style.Width(func() float32 { return float32(20 + n%70) })).
				Style(style.Radius(2))
		})
	}, 120, 120)
	defer tt.Close()
	tt.Frame()
	e := tt.e
	s := &e.styles
	for i := 1; i <= 2*styleSweepAt; i++ {
		liveW.Set(float32(10 + i%100))
		churnTick.Set(i)
		for _, fn := range tt.h.takePosted() {
			fn()
		}
		if !liveBox.Valid() || e.style(liveBox.id).Width != style.Length(10+i%100) || e.style(liveBox.id).Height != 12 {
			t.Fatalf("live layered box lost style at %d", i)
		}
		if !rebuiltBox.Valid() || e.style(rebuiltBox.id).Width != style.Length(20+i%70) || e.style(rebuiltBox.id).Height != 8 {
			t.Fatalf("rebuilt layered box lost style at %d", i)
		}
	}
	if len(s.list) > 3*styleSweepAt || len(e.nodes) > 3*styleSweepAt {
		t.Fatalf("unbounded growth: styles=%d nodes=%d", len(s.list), len(e.nodes))
	}
	// Verify no duplicate slot indices exist in the style free list (no double-free).
	seen := make(map[uint32]bool, len(s.free))
	for _, slot := range s.free {
		if seen[slot] {
			t.Fatalf("duplicate free style slot %d", slot)
		}
		seen[slot] = true
	}
	// Trigger a frame and verify both elements still render cleanly afterward.
	tt.Frame()
	if len(e.retired) != 0 {
		t.Fatalf("retired nodes remained after frame: %d", len(e.retired))
	}
	liveW.Set(77)
	tt.Frame()
	if e.style(liveBox.id).Width != 77 {
		t.Fatalf("live box width after frame = %v, want 77", e.style(liveBox.id).Width)
	}
}
