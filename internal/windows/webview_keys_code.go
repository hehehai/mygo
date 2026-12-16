package windows

// This file has no build constraint: mapping DOM KeyboardEvent.code values
// from keys.js to physical ANSI US platform.Key values and filtering
// unhandled WebView2 keys is plain Go, tested on every platform.

import "github.com/egoist/mygo/internal/platform"

var domCodeKeys = map[string]platform.Key{
	"Minus":          platform.KeyMinus,
	"Equal":          platform.KeyEqual,
	"Comma":          platform.KeyComma,
	"Period":         platform.KeyPeriod,
	"Slash":          platform.KeySlash,
	"Semicolon":      platform.KeySemicolon,
	"Quote":          platform.KeyQuote,
	"BracketLeft":    platform.KeyBracketLeft,
	"BracketRight":   platform.KeyBracketRight,
	"Backslash":      platform.KeyBackslash,
	"Backquote":      platform.KeyBackquote,
	"Space":          platform.KeySpace,
	"Enter":          platform.KeyEnter,
	"Escape":         platform.KeyEscape,
	"Backspace":      platform.KeyBackspace,
	"Tab":            platform.KeyTab,
	"Delete":         platform.KeyDelete,
	"Insert":         platform.KeyInsert,
	"Home":           platform.KeyHome,
	"End":            platform.KeyEnd,
	"PageUp":         platform.KeyPageUp,
	"PageDown":       platform.KeyPageDown,
	"ArrowLeft":      platform.KeyLeft,
	"ArrowRight":     platform.KeyRight,
	"ArrowUp":        platform.KeyUp,
	"ArrowDown":      platform.KeyDown,
	"ContextMenu":    platform.KeyContextMenu,
	"BrowserBack":    platform.KeyBack,
	"BrowserForward": platform.KeyForward,
	"F1":             platform.KeyF1,
	"F2":             platform.KeyF2,
	"F3":             platform.KeyF3,
	"F4":             platform.KeyF4,
	"F5":             platform.KeyF5,
	"F6":             platform.KeyF6,
	"F7":             platform.KeyF7,
	"F8":             platform.KeyF8,
	"F9":             platform.KeyF9,
	"F10":            platform.KeyF10,
	"F11":            platform.KeyF11,
	"F12":            platform.KeyF12,
}

// domCodeKey maps a DOM KeyboardEvent.code string to the key at that
// physical position on an ANSI US keyboard (SurfaceEvent.PhysicalKey), or
// KeyUnknown for numpad, modifier, or unmapped codes.
func domCodeKey(code string) platform.Key {
	switch {
	case len(code) == 4 && code[:3] == "Key" && code[3] >= 'A' && code[3] <= 'Z':
		return platform.KeyA + platform.Key(code[3]-'A')
	case len(code) == 6 && code[:5] == "Digit" && code[5] >= '0' && code[5] <= '9':
		return platform.Key0 + platform.Key(code[5]-'0')
	}
	return domCodeKeys[code]
}

// resolveWebViewKey filters and normalizes a key a WebView2 page left
// unhandled. Tab and bare modifier keys are dropped; an unknown layout key
// passes when platform.KeyByPosition allows matching by its physical US
// key position (e.g. non-Latin shortcut chords).
func resolveWebViewKey(k, physical platform.Key, isModifier bool, mods platform.Modifiers) (platform.Key, platform.Key, platform.Modifiers, bool) {
	mods &= platform.ModShift | platform.ModCtrl | platform.ModAlt | platform.ModSuper
	if k == platform.KeyTab || physical == platform.KeyTab || isModifier {
		return platform.KeyUnknown, platform.KeyUnknown, 0, false
	}
	if k == platform.KeyUnknown && !platform.KeyByPosition(k, physical, mods) {
		return platform.KeyUnknown, platform.KeyUnknown, 0, false
	}
	return k, physical, mods, true
}
