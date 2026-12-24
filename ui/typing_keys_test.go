package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestTypingKeysStayInTextInput (Refto #119): a key that types, pressed in
// an editable text input, is the input's — an overlay's single key C (a
// grid's "copy the card") or a window's Shift+C does not take it, so the
// platform hands it on to the input method, which types it (the key is
// not reported handled). Keys with Cmd or Ctrl, keys that do not type,
// and a read-only input or a button with the focus leave the shortcuts
// theirs, as before.
func TestTypingKeysStayInTextInput(t *testing.T) {
	name, fixed := NewSignal(""), NewSignal("fixed")
	var overlayC, overlaySpace, overlayEsc, shiftC, cmdShiftC int
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(name).Label("name")
			TextInput(fixed).ReadOnly(true).Label("fixed")
			Button("go")
		}).
			OverlayShortcut(0, KeyC, func() { overlayC++ }).
			OverlayShortcut(0, KeySpace, func() { overlaySpace++ }).
			OverlayShortcut(0, KeyEscape, func() { overlayEsc++ })
		Shortcut(Shift, KeyC, func() { shiftC++ })
		Shortcut(Cmd|Shift, KeyC, func() { cmdShiftC++ })
	}, 300, 200)
	press := func(mods Modifiers, k Key) bool {
		handled := false
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k), Mods: platform.Modifiers(mods), Handled: &handled})
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(k), Mods: platform.Modifiers(mods)})
		tt.Frame()
		return handled
	}

	if err := tt.Focus("name"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		mods Modifiers
		key  Key
	}{{0, KeyC}, {Shift, KeyC}, {0, KeySpace}} {
		if press(k.mods, k.key) {
			t.Errorf("%v+%v reported handled in the text input: the input method would not type it", k.mods, k.key)
		}
	}
	tt.Type("c")
	if name.Peek() != "c" || overlayC != 0 || shiftC != 0 || overlaySpace != 0 {
		t.Errorf("typing in the input: text %q, overlay C %d, Shift+C %d, Space %d", name.Peek(), overlayC, shiftC, overlaySpace)
	}
	// Keys that do not type still reach the shortcuts.
	if !press(Cmd|Shift, KeyC) || cmdShiftC != 1 {
		t.Errorf("Cmd+Shift+C in the input: %d", cmdShiftC)
	}
	press(0, KeyEscape)
	if overlayEsc != 1 {
		t.Errorf("Escape in the input: %d", overlayEsc)
	}

	// A button or a read-only input: the single keys are the shortcuts'.
	for _, at := range []string{"go", "fixed"} {
		if err := tt.Focus(at); err != nil {
			t.Fatal(err)
		}
		c, s := overlayC, shiftC
		if !press(0, KeyC) || overlayC != c+1 {
			t.Errorf("C on %s: overlay %d", at, overlayC)
		}
		if !press(Shift, KeyC) || shiftC != s+1 {
			t.Errorf("Shift+C on %s: %d", at, shiftC)
		}
	}
}
