package windows

// This file has no build constraint: the decisions about the keys Alt
// and AltGr type, and about Alt let go of after the mouse, are plain
// state that the tests run on every platform. surface.go feeds them
// the messages.

import "github.com/egoist/mygo/internal/platform"

// altKeys follows what went on while Alt was held.
type altKeys struct {
	// chord tells that the mouse clicked, or its wheel turned, while Alt
	// was held since it went down: Alt let go of then ends a chord, as
	// Alt+drag or Alt+wheel, and opens no menu. DefWindowProc counts keys
	// only, and would send SC_KEYMENU, which opens a barless window's
	// menus at its corner (window.go).
	chord bool
	// code tells that keypad digits typed with Alt went to the system,
	// which makes a character of their code as Alt goes up (altCodeKey):
	// their releases are not the content's either.
	code bool
}

// altDown takes Alt's key down; repeat tells it was held already.
func (a *altKeys) altDown(repeat bool) {
	if !repeat {
		a.chord, a.code = false, false
	}
}

// mouse takes a mouse button's press or a wheel's turn, with Alt held or not.
func (a *altKeys) mouse(altHeld bool) {
	if altHeld {
		a.chord = true
	}
}

// altUp takes Alt's release, and reports whether it ends a chord with the
// mouse, which DefWindowProc must not see.
func (a *altKeys) altUp() bool {
	chord := a.chord
	a.chord = false
	return chord
}

// altCodeKey reports whether the key down vk with mods is a keypad digit
// typed with Alt alone (NumLock on), the system's way to type a character
// by its code (Alt, 0169 is ©), which comes as WM_CHAR once Alt goes up.
// The keys with the arrows' meaning (NumLock off) keep it: Alt and the
// keypad's left goes back.
func altCodeKey(vk uintptr, mods platform.Modifiers) bool {
	return mods == platform.ModAlt && vk >= 0x60 && vk <= 0x69 // VK_NUMPAD0–VK_NUMPAD9
}

// altGrTypes reports whether a key down with mods types with AltGr: Ctrl
// and Alt are held (AltGr is Ctrl+Alt on Windows, and so is Ctrl+Alt on a
// layout with AltGr), no Windows key, and the layout makes a character of
// it, n characters the first of which is c, or a dead key (n < 0), as
// ToUnicodeEx tells. A German layout's AltGr+0 is }, AltGr+ß \, AltGr+Q @;
// a French one's AltGr+à @; Polish's AltGr+C ć. On a layout without AltGr,
// Ctrl+Alt+Q makes nothing and stays a chord.
func altGrTypes(mods platform.Modifiers, n int32, c uint16) bool {
	if mods&(platform.ModCtrl|platform.ModAlt) != platform.ModCtrl|platform.ModAlt || mods&platform.ModSuper != 0 {
		return false
	}
	return n < 0 || n > 0 && c >= 0x20 && c != 0x7F
}
