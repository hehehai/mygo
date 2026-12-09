package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestAccentFill(t *testing.T) {
	th := LightTheme()
	if got := th.AccentFill(); got != th.Accent {
		t.Fatalf("default AccentFill = %v, want Accent %v", got, th.Accent)
	}
	fill := style.Hex("#0a7569")
	th.Accent = style.Hex("#0d9384")
	th.SetAccentFill(fill)
	if got := th.AccentFill(); got != fill {
		t.Fatalf("AccentFill = %v, want %v", got, fill)
	}
	if got := th.Resolve(style.Palette.AccentFill); got != fill {
		t.Fatalf("Resolve(Palette.AccentFill) = %v, want %v", got, fill)
	}
	// Changing Accent invalidates the accentFill set for the previous Accent.
	other := style.Hex("#2563eb")
	th2 := th.WithAccent(other)
	if got := th2.AccentFill(); got != other {
		t.Fatalf("WithAccent AccentFill = %v, want %v", got, other)
	}
	// Dimmed (inactive) theme falls back to InactiveAccent.
	dim := dimmed(th)
	if got, want := dim.AccentFill(), th.Resolve(th.InactiveAccent); got != want {
		t.Fatalf("dimmed AccentFill = %v, want %v", got, want)
	}
}
