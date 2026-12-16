package windows

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestDOMCodeKey(t *testing.T) {
	for ch := byte('A'); ch <= 'Z'; ch++ {
		code := "Key" + string(ch)
		want := platform.KeyA + platform.Key(ch-'A')
		if got := domCodeKey(code); got != want {
			t.Errorf("domCodeKey(%q) = %v, want %v", code, got, want)
		}
	}
	for ch := byte('0'); ch <= '9'; ch++ {
		code := "Digit" + string(ch)
		want := platform.Key0 + platform.Key(ch-'0')
		if got := domCodeKey(code); got != want {
			t.Errorf("domCodeKey(%q) = %v, want %v", code, got, want)
		}
	}

	cases := []struct {
		code string
		want platform.Key
	}{
		{"Minus", platform.KeyMinus},
		{"Equal", platform.KeyEqual},
		{"Comma", platform.KeyComma},
		{"Period", platform.KeyPeriod},
		{"Slash", platform.KeySlash},
		{"Semicolon", platform.KeySemicolon},
		{"Quote", platform.KeyQuote},
		{"BracketLeft", platform.KeyBracketLeft},
		{"BracketRight", platform.KeyBracketRight},
		{"Backslash", platform.KeyBackslash},
		{"Backquote", platform.KeyBackquote},
		{"Space", platform.KeySpace},
		{"Enter", platform.KeyEnter},
		{"Escape", platform.KeyEscape},
		{"Backspace", platform.KeyBackspace},
		{"Tab", platform.KeyTab},
		{"Delete", platform.KeyDelete},
		{"Insert", platform.KeyInsert},
		{"Home", platform.KeyHome},
		{"End", platform.KeyEnd},
		{"PageUp", platform.KeyPageUp},
		{"PageDown", platform.KeyPageDown},
		{"ArrowLeft", platform.KeyLeft},
		{"ArrowRight", platform.KeyRight},
		{"ArrowUp", platform.KeyUp},
		{"ArrowDown", platform.KeyDown},
		{"ContextMenu", platform.KeyContextMenu},
		{"BrowserBack", platform.KeyBack},
		{"BrowserForward", platform.KeyForward},
		{"F1", platform.KeyF1},
		{"F12", platform.KeyF12},
		// Numpad, modifiers, ISO extra key, and malformed codes stay KeyUnknown.
		{"", platform.KeyUnknown},
		{"NumpadDivide", platform.KeyUnknown},
		{"Numpad0", platform.KeyUnknown},
		{"ShiftLeft", platform.KeyUnknown},
		{"ControlLeft", platform.KeyUnknown},
		{"IntlBackslash", platform.KeyUnknown},
		{"Keya", platform.KeyUnknown},
		{"KeyAB", platform.KeyUnknown},
		{"DigitA", platform.KeyUnknown},
	}
	for _, tc := range cases {
		if got := domCodeKey(tc.code); got != tc.want {
			t.Errorf("domCodeKey(%q) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestResolveWebViewKey(t *testing.T) {
	cases := []struct {
		name         string
		k            platform.Key
		code         string
		isModifier   bool
		mods         platform.Modifiers
		wantK        platform.Key
		wantPhysical platform.Key
		wantMods     platform.Modifiers
		wantOK       bool
	}{
		{
			name:         "US key preserves layout and physical key",
			k:            platform.KeyJ,
			code:         "KeyJ",
			mods:         platform.ModCtrl | platform.ModShift,
			wantK:        platform.KeyJ,
			wantPhysical: platform.KeyJ,
			wantMods:     platform.ModCtrl | platform.ModShift,
			wantOK:       true,
		},
		{
			name:         "QWERTZ preserves layout Z and physical Y",
			k:            platform.KeyZ,
			code:         "KeyY",
			mods:         platform.ModCtrl,
			wantK:        platform.KeyZ,
			wantPhysical: platform.KeyY,
			wantMods:     platform.ModCtrl,
			wantOK:       true,
		},
		{
			name:         "non-Latin shortcut passes via KeyByPosition",
			k:            platform.KeyUnknown,
			code:         "Backquote",
			mods:         platform.ModCtrl,
			wantK:        platform.KeyUnknown,
			wantPhysical: platform.KeyBackquote,
			wantMods:     platform.ModCtrl,
			wantOK:       true,
		},
		{
			name:         "non-Latin plain typing without shortcut modifier is dropped",
			k:            platform.KeyUnknown,
			code:         "Backquote",
			mods:         0,
			wantOK:       false,
		},
		{
			name:         "non-Latin shift typing without shortcut modifier is dropped",
			k:            platform.KeyUnknown,
			code:         "Backquote",
			mods:         platform.ModShift,
			wantOK:       false,
		},
		{
			name:         "unknown layout and unmapped code dropped even with Ctrl",
			k:            platform.KeyUnknown,
			code:         "IntlBackslash",
			mods:         platform.ModCtrl,
			wantOK:       false,
		},
		{
			name:         "keypad slash keeps KeySlash with unknown physical key",
			k:            platform.KeySlash,
			code:         "NumpadDivide",
			mods:         0,
			wantK:        platform.KeySlash,
			wantPhysical: platform.KeyUnknown,
			wantMods:     0,
			wantOK:       true,
		},
		{
			name:   "Tab dropped",
			k:      platform.KeyTab,
			code:   "Tab",
			mods:   platform.ModCtrl,
			wantOK: false,
		},
		{
			name:       "modifier key dropped",
			k:          platform.KeyUnknown,
			code:       "ControlLeft",
			isModifier: true,
			mods:       platform.ModCtrl,
			wantOK:     false,
		},
		{
			name:         "extra modifier bits masked off",
			k:            platform.KeyK,
			code:         "KeyK",
			mods:         platform.ModCtrl | 0x80,
			wantK:        platform.KeyK,
			wantPhysical: platform.KeyK,
			wantMods:     platform.ModCtrl,
			wantOK:       true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotK, gotP, gotM, ok := resolveWebViewKey(tc.k, domCodeKey(tc.code), tc.isModifier, tc.mods)
			if ok != tc.wantOK || gotK != tc.wantK || gotP != tc.wantPhysical || gotM != tc.wantMods {
				t.Fatalf("got (%v, %v, %v, %v), want (%v, %v, %v, %v)",
					gotK, gotP, gotM, ok, tc.wantK, tc.wantPhysical, tc.wantMods, tc.wantOK)
			}
		})
	}
}

func TestKeysJSPayloadIncludesCode(t *testing.T) {
	b, err := os.ReadFile("keys.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !strings.Contains(src, `"mygoUnhandledKey"`) {
		t.Fatal("keys.js does not call mygoUnhandledKey")
	}
	if !strings.Contains(src, "c:e.code") {
		t.Fatal("keys.js payload does not include c:e.code")
	}
}
