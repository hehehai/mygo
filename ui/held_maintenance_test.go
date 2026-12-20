package ui

import (
	"fmt"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// Run posted main-thread work but withhold frames, as the Mac host does
// for a window out of sight. The overlay can keep drawing independently.
func TestHeldMaintenance(t *testing.T) {
	for _, mode := range []string{"rebuild", "shared", "binding"} {
		t.Run(mode, func(t *testing.T) {
			var current Element
			o := newHeldHost(t, false, func(o *heldHost) {
				width := func() float32 { return float32(o.count.Get()+1) / 1000 }
				Text(func() string { return fmt.Sprint(o.count.Get()) })
				if mode == "binding" {
					current = Box().Style(sty.Dynamic(func() sty.Attr { return sty.Of(sty.Width(width()), sty.Height(7), sty.Hover(sty.Opacity(.4))) }))
					return
				}
				Dynamic(func() {
					w := width()
					if mode == "shared" {
						w = 10
					}
					current = Box().Style(sty.Width(w), sty.Height(7)).Style(sty.TextColor(sty.RGB(32, 64, 128)))
				})
			})
			defer o.e.close()
			var posts []func()
			o.conn.Post = func(fn func()) { posts = append(posts, fn) }
			o.frame()
			o.hide()
			o.count.Set(1)
			o.frame()
			e := o.e
			frames, requests := o.frames(), o.s.requested
			if !o.held {
				t.Fatal("frame was not held")
			}
			old := current
			for i := 2; i <= 4*styleSweepAt; i++ {
				o.count.Set(i)
				q := posts
				posts = nil
				for _, fn := range q {
					fn()
				}
				if i%styleSweepAt == 0 {
					st := &e.styles
					t.Logf("updates=%d frames=%d slots=%d free=%d nodes=%d retired=%d", i, o.frames()-frames, len(st.list), len(st.free), len(e.nodes), len(e.retired))
				}
			}
			if n := len(e.styles.list); n > 2*styleSweepAt+128 || len(e.nodes) > 2*styleSweepAt+128 {
				t.Fatalf("unbounded held window: %d styles, %d nodes", n, len(e.nodes))
			}
			if mode != "binding" && old.Valid() {
				t.Fatal("stale element survived")
			}
			if !current.Valid() || posts != nil || frames != o.frames() || requests != o.s.requested {
				t.Fatal("maintenance changed the view or requested more work")
			}
			o.show()
			o.frame()
			if got := o.shows(); got != fmt.Sprint(4*styleSweepAt) {
				t.Fatalf("first frame showed %q", got)
			}
		})
	}
}

// The main-loop post is coalesced. It can arrive during a nested input
// loop, after a window resumes, or after teardown; none is a safe point.
func TestHeldMaintenanceDefers(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	o.hide()
	o.count.Set(1)
	o.frame()
	var posts []func()
	o.conn.Post = func(f func()) { posts = append(posts, f) }
	e := o.e
	// Make the next few style additions cross the threshold.
	e.styles.next = 0
	id := e.alloc(kindBox)
	e.remove(id)
	e.styles.grown++
	run := func() {
		for range 20 {
			e.wake()
		}
		if len(posts) != 1 {
			t.Fatalf("got %d posts", len(posts))
		}
		fn := posts[0]
		posts = nil
		fn()
		if len(e.retired) == 0 || !e.styles.due() {
			t.Fatal("reclaimed in an unsafe turn")
		}
	}
	e.handling++
	run()
	e.handling--
	e.painting = true
	run()
	e.painting = false
	e.styles.evalTaken++
	run()
	e.styles.evalTaken--
	e.inFrame = true
	e.wake()
	e.inFrame = false
	if len(posts) != 0 {
		t.Fatal("posted during frame")
	}
	e.wake()
	if len(posts) != 1 {
		t.Fatal("missing cleanup")
	}
	o.e.close()
	posts[0]()
}
