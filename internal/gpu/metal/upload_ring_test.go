//go:build darwin && !ios

package metal

import "testing"

// TestStagingRingKeepsWhatFramesInFlightRead checks the ring places a
// frame's pixels past those the frame before, in flight, may still read,
// and never across its end.
func TestStagingRingKeepsWhatFramesInFlightRead(t *testing.T) {
	g := stagingRing{size: 1000 * stagingAlign}
	begin := func(slot int) { g.slot[slot] = struct{ from, to uint64 }{g.head, g.head} }
	begin(0)
	if at, ok := g.take(0, -1, 600*stagingAlign); !ok || at != 0 {
		t.Fatalf("first: %d %v", at, ok)
	}
	begin(1) // frame 0 in flight
	if at, ok := g.take(1, 0, 300*stagingAlign); !ok || at != 600*stagingAlign {
		t.Fatalf("second: %d %v", at, ok)
	}
	// Past the end it would wrap onto frame 0's pixels.
	if _, ok := g.take(1, 0, 200*stagingAlign); ok {
		t.Fatal("took the pixels frame 0 reads")
	}
	if g.want != 1100*stagingAlign {
		t.Fatalf("want %d", g.want)
	}
	// Frame 0 done: from the ring's start, not across its end.
	if at, ok := g.take(1, -1, 200*stagingAlign); !ok || at != 0 {
		t.Fatalf("wrapped: %d %v", at, ok)
	}
	begin(0) // frame 1 in flight, from 600 on, around to 200
	if at, ok := g.take(0, 1, 300*stagingAlign); !ok || at != 200*stagingAlign {
		t.Fatalf("after wrap: %d %v", at, ok)
	}
	if _, ok := g.take(0, 1, 200*stagingAlign); ok {
		t.Fatal("took the pixels frame 1 reads")
	}
	if at, ok := g.take(0, 1, 100*stagingAlign-1); !ok || at != 500*stagingAlign {
		t.Fatalf("fits exactly: %d %v", at, ok)
	}
}
