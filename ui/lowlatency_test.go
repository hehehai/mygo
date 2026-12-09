package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/pacing"
)

// TestSetLowLatency checks that SetLowLatency sets and clears
// pacing.LowLatency, which the Metal renderer follows (TestLowLatency in
// internal/gpu/metal checks the layer), and that it changes nothing of
// how the window host paces frames.
func TestSetLowLatency(t *testing.T) {
	t.Cleanup(func() { SetLowLatency(false) })
	if pacing.LowLatency.Load() {
		t.Fatal("low latency by default")
	}
	for _, on := range []bool{true, false, true, true, false} {
		SetLowLatency(on)
		if got := pacing.LowLatency.Load(); got != on {
			t.Fatalf("SetLowLatency(%v): pacing.LowLatency %v", on, got)
		}
	}
}
