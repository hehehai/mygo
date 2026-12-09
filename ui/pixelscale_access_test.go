package ui

import (
	"fmt"
	"testing"
)

func TestPixelScaleAndAccessibilityActive(t *testing.T) {
	tt := NewTester(func() {
		c := Current()
		Text(func() string {
			return fmt.Sprintf("scale=%.2f a11y=%v", c.PixelScale(), c.AccessibilityActive())
		})
	}, 400, 200)
	if !tt.HasText("scale=1.00 a11y=false") {
		t.Fatalf("initial: got %q", tt.Texts())
	}
	tt.SetScale(2)
	if !tt.HasText("scale=2.00 a11y=false") {
		t.Fatalf("after 2x scale: got %q", tt.Texts())
	}
	tt.e.setZoom(1.5)
	tt.Frame()
	if !tt.HasText("scale=3.00 a11y=false") {
		t.Fatalf("after 1.5x zoom: got %q", tt.Texts())
	}
	tt.AccessibilityOn()
	if !tt.HasText("scale=3.00 a11y=true") {
		t.Fatalf("after AccessibilityOn: got %q", tt.Texts())
	}
}
