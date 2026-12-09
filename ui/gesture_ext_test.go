package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestGesturePhasesAndSwipe(t *testing.T) {
	var pinches []Pinch
	var scrolls []ScrollEvent
	var swipes []SwipeEvent

	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).
			OnPinch(func(p Pinch) { pinches = append(pinches, p) }).
			OnScroll(func(s ScrollEvent) bool { scrolls = append(scrolls, s); return true }).
			OnSwipe(func(s SwipeEvent) bool { swipes = append(swipes, s); return true })
	}, 200, 200)

	at := Point{X: 100, Y: 100}
	tt.PinchGesture(at, 1, GestureBegan)
	tt.PinchGesture(at, 1.25, GestureChanged)
	tt.PinchGesture(at, 1, GestureEnded)
	tt.SmartZoom(at)
	if len(pinches) != 4 {
		t.Fatalf("pinches = %+v, want 4", pinches)
	}
	if pinches[0].Phase != GestureBegan || pinches[1].Phase != GestureChanged || pinches[2].Phase != GestureEnded || !pinches[3].SmartZoom {
		t.Fatalf("unexpected pinch phases: %+v", pinches)
	}

	tt.ScrollGesture(at, 0, -10, GestureBegan, false)
	tt.ScrollGesture(at, 0, -5, GestureEnded, true)
	if len(scrolls) != 2 || scrolls[0].Gesture != GestureBegan || scrolls[1].Gesture != GestureEnded || !scrolls[1].Momentum {
		t.Fatalf("unexpected scrolls: %+v", scrolls)
	}

	if !tt.Swipe(at, 1, 0) {
		t.Fatal("Swipe returned false, want true")
	}
	if len(swipes) != 1 || swipes[0].DX != 1 {
		t.Fatalf("unexpected swipes: %+v", swipes)
	}
}
