package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestTooltipRest(t *testing.T) {
	th := LightTheme()
	th.TooltipDelay = 300 * time.Millisecond
	th.TooltipRest = true
	th.TooltipFadeIn = 100 * time.Millisecond
	th.TooltipFadeOut = 80 * time.Millisecond

	tt := NewTester(func() {
		Current().SetTheme(th)
		Button("Save").Style(style.Width(100), style.Height(30)).Tooltip("Save file")
	}, 300, 200)
	tt.MoveTo(Point{X: 20, Y: 15})
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("Save file") {
		t.Fatal("tooltip showed before rest delay")
	}
	// Moving the pointer resets the rest timer.
	tt.MoveTo(Point{X: 40, Y: 15})
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("Save file") {
		t.Fatal("tooltip showed while pointer had not rested for full delay")
	}
	// Resting for the remaining time shows it.
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("Save file") {
		t.Fatal("tooltip did not show after resting for TooltipDelay")
	}
}
