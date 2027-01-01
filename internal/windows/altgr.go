//go:build windows && (amd64 || arm64)

package windows

import "unsafe"

var (
	procToUnicodeEx       = user32.NewProc("ToUnicodeEx")
	procGetKeyboardLayout = user32.NewProc("GetKeyboardLayout")
	procGetKeyboardStateW = user32.NewProc("GetKeyboardState")
)

// toUnicodeNoState is ToUnicodeEx's flag that leaves the keyboard's state,
// a dead key pressed before, as it was (Windows 10 1607 and later).
const toUnicodeNoState = 0x4

// layoutChars returns what the current layout makes of the key down vk
// (lp its WM_KEYDOWN's) with the keys held now: n characters, the first
// c, or -1 for a dead key, as TranslateMessage will.
func layoutChars(vk, lp uintptr) (n int32, c uint16) {
	var state [256]byte
	if r, _, _ := procGetKeyboardStateW.Call(uintptr(unsafe.Pointer(&state[0]))); r == 0 {
		return 0, 0
	}
	var buf [8]uint16
	hkl, _, _ := procGetKeyboardLayout.Call(0)
	r, _, _ := procToUnicodeEx.Call(vk, lp>>16&0xFF, uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), toUnicodeNoState, hkl)
	return int32(r), buf[0]
}
