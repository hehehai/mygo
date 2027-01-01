package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestAltGrTypes(t *testing.T) {
	const ctrlAlt = platform.ModCtrl | platform.ModAlt
	for _, c := range []struct {
		name string
		mods platform.Modifiers
		n    int32
		c    uint16
		want bool
	}{
		{"German AltGr+0 is }", ctrlAlt, 1, '}', true},
		{"AltGr+Shift", ctrlAlt | platform.ModShift, 1, 'Ć', true},
		{"Polish AltGr+C is ć", ctrlAlt, 1, 'ć', true},
		{"dead key", ctrlAlt, -1, '´', true},
		{"nothing on a layout without AltGr", ctrlAlt, 0, 0, false},
		{"control character", ctrlAlt, 1, 0x1B, false},
		{"delete", ctrlAlt, 1, 0x7F, false},
		{"Ctrl alone", platform.ModCtrl, 1, 'c', false},
		{"Alt alone", platform.ModAlt, 1, 'c', false},
		{"with the Windows key", ctrlAlt | platform.ModSuper, 1, '}', false},
		{"no modifiers", 0, 1, 'a', false},
	} {
		if got := altGrTypes(c.mods, c.n, c.c); got != c.want {
			t.Errorf("%s: altGrTypes = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAltCodeKey(t *testing.T) {
	for _, c := range []struct {
		vk   uintptr
		mods platform.Modifiers
		want bool
	}{
		{0x60, platform.ModAlt, true},  // VK_NUMPAD0
		{0x69, platform.ModAlt, true},  // VK_NUMPAD9
		{0x6A, platform.ModAlt, false}, // VK_MULTIPLY
		{'0', platform.ModAlt, false},  // the row's digits stay chords
		{0x25, platform.ModAlt, false}, // the keypad's left with NumLock off goes back
		{0x61, platform.ModAlt | platform.ModShift, false},
		{0x61, platform.ModAlt | platform.ModCtrl, false},
		{0x61, 0, false},
	} {
		if got := altCodeKey(c.vk, c.mods); got != c.want {
			t.Errorf("altCodeKey(%#x, %v) = %v, want %v", c.vk, c.mods, got, c.want)
		}
	}
}

func TestAltUpAfterMouse(t *testing.T) {
	var a altKeys
	a.altDown(false)
	if a.altUp() {
		t.Fatal("Alt alone let go of is the menu bar's")
	}
	a.altDown(false)
	a.mouse(true)
	a.altDown(true) // repeats keep the chord
	if !a.altUp() {
		t.Fatal("Alt let go of after Alt+wheel must open no menu")
	}
	// The next press starts over.
	a.altDown(false)
	if a.altUp() {
		t.Fatal("a chord outlived its Alt")
	}
	// The mouse without Alt is no chord.
	a.altDown(false)
	a.mouse(false)
	if a.altUp() {
		t.Fatal("a click without Alt held made a chord")
	}
}
