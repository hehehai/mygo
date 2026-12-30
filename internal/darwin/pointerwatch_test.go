//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestDragStuck: a drag believed in ends once the primary button is up,
// whatever the other buttons; none believed in is never stuck.
func TestDragStuck(t *testing.T) {
	for _, tc := range []struct {
		dragging bool
		buttons  int
		want     bool
	}{
		{true, 0, true},
		{true, 1, false},
		{true, 2, true}, // the secondary button alone
		{true, 3, false},
		{false, 0, false},
		{false, 1, false},
	} {
		if got := dragStuck(tc.dragging, tc.buttons); got != tc.want {
			t.Errorf("dragStuck(%v, %d) = %v, want %v", tc.dragging, tc.buttons, got, tc.want)
		}
	}
}

// TestRefreshPointerUnstuck: RefreshPointer ends a drag believed in when
// no button is down (as on a test Mac nobody touches), stops the drag's
// timer, and reports the state it leaves.
func TestRefreshPointerUnstuck(t *testing.T) {
	load()
	var first, second platform.PointerNow
	var after bool
	withPool(func() {
		saved := dragging
		defer func() { dragging = saved }()
		dragging = true
		first = screen{}.RefreshPointer()
		after = dragging
		second = screen{}.RefreshPointer()
	})
	if first.Buttons&1 != 0 {
		t.Skip("the primary button is down")
	}
	if !first.Unstuck || first.Dragging || after {
		t.Errorf("RefreshPointer = %+v, dragging %v: want the drag ended", first, after)
	}
	if second.Unstuck {
		t.Errorf("second RefreshPointer = %+v: nothing to end", second)
	}
}

// TestPollPace: the pointer is read often near a region, less so farther
// and at rest, and slowly with no region; a pointer at 4,000 points a
// second is not past the near band between two reads.
func TestPollPace(t *testing.T) {
	for _, tc := range []struct {
		dist   float64
		rested bool
		want   float64
	}{
		{0, false, pollNear},
		{299, false, pollNear},
		{299, true, pollMid},
		{300, false, pollMid},
		{999, true, pollFar},
		{5000, false, pollFar},
		{5000, true, pollFar},
		{-1, false, pollFar},
	} {
		if got := pollPaceFor(tc.dist, tc.rested); got != tc.want {
			t.Errorf("pollPaceFor(%v, %v) = %v, want %v", tc.dist, tc.rested, got, tc.want)
		}
	}
	if farDistance-nearDistance < 4000*pollMid || farDistance < 4000*pollFar {
		t.Errorf("a fast pointer gets near unread: bands %d, %d", nearDistance, farDistance)
	}
}

// TestRegionDistance: 0 inside a region, the nearest edge's distance
// outside, -1 with none.
func TestRegionDistance(t *testing.T) {
	rs := []platform.Rect{{X: 100, Y: 0, Width: 200, Height: 30}, {X: 1000, Y: 0, Width: 10, Height: 10}}
	for _, tc := range []struct {
		p    platform.Point
		want float64
	}{
		{platform.Point{X: 150, Y: 10}, 0},
		{platform.Point{X: 150, Y: 129}, 100},
		{platform.Point{X: 0, Y: 0}, 100},
		{platform.Point{X: 302, Y: 33}, 5},
		{platform.Point{X: 1012, Y: 5}, 3},
	} {
		if got := regionDistance(tc.p, rs); got != tc.want {
			t.Errorf("regionDistance(%v) = %v, want %v", tc.p, got, tc.want)
		}
	}
	if got := regionDistance(platform.Point{}, nil); got != -1 {
		t.Errorf("no region: %v", got)
	}
}
