package windows

import (
	"math"
	"testing"
)

func nearZoom(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestScriptZoomCrossOriginResetDoesNotOvershoot(t *testing.T) {
	var z scriptZoomState

	// Page A: user Ctrl+Wheel zooms to 2.0.
	if !z.controllerZoomChanged(2.0) {
		t.Fatal("user zoom 1.0 -> 2.0 should report changed")
	}
	if !nearZoom(z.current(), 2.0) || !nearZoom(z.controller(), 2.0) {
		t.Fatalf("after user zoom: zoom=%v userZoom=%v, want 2.0, 2.0", z.current(), z.controller())
	}

	// Switching items: app calls SetZoom(1.0) before navigating to origin B.
	if css := z.setZoom(1.0); !nearZoom(css, 0.5) {
		t.Fatalf("SetZoom(1.0) on old page CSS = %v, want 0.5", css)
	}
	z.beginNavigation()

	// WebView2 navigates to origin B and resets controller ZoomFactor 2.0 -> 1.0.
	// Must NOT multiply 1.0 * (1.0/2.0) = 0.5 into z.zoom.
	if z.controllerZoomChanged(1.0) {
		t.Fatalf("cross-origin controller reset during navigation should not emit spurious ZoomChanged; zoom=%v", z.current())
	}
	if !nearZoom(z.current(), 1.0) || !nearZoom(z.controller(), 1.0) {
		t.Fatalf("after cross-origin reset: zoom=%v userZoom=%v, want 1.0, 1.0", z.current(), z.controller())
	}

	// Navigation completes on page B: target zoom == controller zoom == 1.0, CSS == 1.0.
	css, need := z.navigationCompleted(true)
	if need || !nearZoom(css, 1.0) || !nearZoom(z.current(), 1.0) {
		t.Fatalf("navigationCompleted: css=%v need=%v zoom=%v, want 1.0, false, 1.0", css, need, z.current())
	}
}

func TestScriptZoomSameOriginPreservesCSSCompensation(t *testing.T) {
	var z scriptZoomState

	// Page A1: user Ctrl+Wheel zooms to 2.0.
	if !z.controllerZoomChanged(2.0) {
		t.Fatal("user zoom 1.0 -> 2.0 should report changed")
	}

	// Switching to page A2 on the same origin: SetZoom(1.0), controller stays 2.0.
	if css := z.setZoom(1.0); !nearZoom(css, 0.5) {
		t.Fatalf("SetZoom(1.0) CSS = %v, want 0.5", css)
	}
	z.beginNavigation()

	// Navigation completes on A2 with no ZoomFactorChanged: new document starts
	// at CSS 1.0, so navigationCompleted must re-apply CSS 0.5 to offset 2.0.
	css, need := z.navigationCompleted(true)
	if !need || !nearZoom(css, 0.5) || !nearZoom(z.current(), 1.0) || !nearZoom(z.controller(), 2.0) {
		t.Fatalf("same-origin navigationCompleted: css=%v need=%v zoom=%v userZoom=%v, want 0.5, true, 1.0, 2.0",
			css, need, z.current(), z.controller())
	}

	// Subsequent cross-origin navigation to page B WITHOUT another SetZoom(1.0)
	// (because Zoom() is already 1.0): controller resets 2.0 -> 1.0, must stay 1.0.
	z.beginNavigation()
	if z.controllerZoomChanged(1.0) {
		t.Fatalf("follow-up cross-origin reset emitted unexpected ZoomChanged; zoom=%v", z.current())
	}
	css, need = z.navigationCompleted(true)
	if need || !nearZoom(css, 1.0) || !nearZoom(z.current(), 1.0) {
		t.Fatalf("follow-up cross-origin completed: css=%v need=%v zoom=%v, want 1.0, false, 1.0", css, need, z.current())
	}
}

func TestScriptZoomInPageCtrlWheelAndUserCrossOriginNavigation(t *testing.T) {
	var z scriptZoomState

	// Continuous in-page Ctrl+Wheel steps update zoom and report OnZoom each time.
	for _, step := range []float64{1.25, 1.5, 2.0, 1.75} {
		if !z.controllerZoomChanged(step) {
			t.Fatalf("in-page Ctrl+Wheel to %v did not report changed", step)
		}
		if !nearZoom(z.current(), step) {
			t.Fatalf("in-page Ctrl+Wheel to %v: zoom=%v", step, z.current())
		}
	}
	// Duplicate ZoomFactorChanged with same value is a no-op.
	if z.controllerZoomChanged(1.75) {
		t.Fatal("duplicate ZoomFactorChanged should return false")
	}

	// After SetZoom(1.0) without navigating (CSS compensation = 1/1.75),
	// in-page Ctrl+Wheel scales visual zoom by f / old.
	z.setZoom(1.0)
	if !z.controllerZoomChanged(3.5) {
		t.Fatal("in-page Ctrl+Wheel after SetZoom should report changed")
	}
	if !nearZoom(z.current(), 2.0) {
		t.Fatalf("in-page Ctrl+Wheel after SetZoom: zoom=%v, want 2.0", z.current())
	}

	// User clicks a link to another origin WITHOUT calling SetZoom: WebView2
	// resets controller 3.5 -> 1.0 during navigation, adopting 1.0 and reporting OnZoom.
	z.beginNavigation()
	if !z.controllerZoomChanged(1.0) {
		t.Fatal("user cross-origin navigation reset should report ZoomChanged")
	}
	if !nearZoom(z.current(), 1.0) || !nearZoom(z.controller(), 1.0) {
		t.Fatalf("user cross-origin navigation: zoom=%v userZoom=%v, want 1.0, 1.0", z.current(), z.controller())
	}
	css, need := z.navigationCompleted(true)
	if need || !nearZoom(css, 1.0) {
		t.Fatalf("after user cross-origin navigation: css=%v need=%v, want 1.0, false", css, need)
	}
}

func TestScriptZoomAppTargetAcrossOriginAndCancelledNav(t *testing.T) {
	var z scriptZoomState

	// App sets explicit non-1 zoom 1.5, navigates to origin whose stored zoom is 2.0.
	z.setZoom(1.5)
	z.beginNavigation()
	if z.controllerZoomChanged(2.0) {
		t.Fatal("explicit SetZoom(1.5) should not emit ZoomChanged during navigation")
	}
	css, need := z.navigationCompleted(true)
	if !need || !nearZoom(css, 0.75) || !nearZoom(z.current(), 1.5) {
		t.Fatalf("SetZoom(1.5) on 2.0 origin: css=%v need=%v zoom=%v, want 0.75, true, 1.5", css, need, z.current())
	}

	// Cancelled navigation clears navigating flag so subsequent Ctrl+Wheel works.
	z.beginNavigation()
	z.cancelNavigation(false)
	if !z.controllerZoomChanged(2.5) {
		t.Fatal("Ctrl+Wheel after cancelled navigation should report changed")
	}
	if !nearZoom(z.current(), 1.5*(2.5/2.0)) {
		t.Fatalf("zoom after cancelled nav + Ctrl+Wheel = %v, want %v", z.current(), 1.5*(2.5/2.0))
	}
}
