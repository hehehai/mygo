package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestShortcutInDynamicRebuildSurvivesNodeRecycling verifies that a
// ui.Shortcut registered at the top level of ui.Dynamic records the
// stable replacing group rather than the temporary staging node g.
// Previously, after g was removed and its nodeID recycled into a hidden
// router page, routePageHolds(e, s.at) misidentified the shortcut as
// living on a hidden page and silently swallowed it.
func TestShortcutInDynamicRebuildSurvivesNodeRecycling(t *testing.T) {
	mode := NewSignal(0)
	var hits int
	r := NewRouter("/main")
	r.Transition = PageNone

	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/main"):
				Dynamic(func() {
					m := mode.Get()
					Shortcut(Cmd, KeyK, func() { hits += m + 1 })
					Text("main")
				})
			case rt.Match("/other"):
				// Allocate nodes so the recycled staging nodeID is claimed by this page.
				Column().Children(func() {
					for range 8 {
						Box().Style(style.Width(10), style.Height(10))
					}
				})
			}
		})
	}, 300, 200)

	// Trigger a Dynamic rebuild so (*dynamic).run allocates and frees staging node g.
	mode.Set(1)
	tt.Frame()

	// Visit /other and return to /main so /other stays mounted as a hidden route
	// page that recycles freed nodeIDs.
	r.Push("/other")
	tt.Frame()
	r.Back()
	tt.Frame()

	tt.Key(Cmd, KeyK)
	if hits != 2 {
		t.Fatalf("Shortcut after Dynamic rebuild + hidden route page = %d, want 2", hits)
	}

	// Rebuild Dynamic again after returning and ensure the shortcut still fires.
	mode.Set(2)
	tt.Frame()
	tt.Key(Cmd, KeyK)
	if hits != 5 {
		t.Fatalf("Shortcut after second Dynamic rebuild = %d, want 5", hits)
	}
}
