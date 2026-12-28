package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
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

// TestTypingKeysSkipAncestors (Refto #196): a key that types — a letter,
// a digit, punctuation, a space — in an editable text input inside a
// sidebar (an item renamed in place) is the input's: the sidebar does not
// choose an item by it ("a" chose the item "AI …" and typed nothing),
// an OnKey around the input does not see it, and it is not reported
// handled, so the input method types it (TypeKey). The arrows, Home and
// End stay the field's too. Escape, Return and Cmd chords still reach the
// OnKey around it, and the window's shortcuts; the sidebar itself
// focused, its letters choose as before.
func TestTypingKeysSkipAncestors(t *testing.T) {
	place, name := NewSignal("b"), NewSignal("")
	var seen []Key
	cmdK := 0
	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { cmdK++ })
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Sidebar(place, func() {
				SidebarItem("a", nil, "Alpha")
				SidebarItem("b", nil, "").Children(func() {
					TextInput(name).Label("name")
				})
				SidebarItem("one", nil, "1 One")
				SidebarItem("h", nil, "Hotel")
			}).Style(style.Width(200)).OnKey(func(k KeyEvent) bool {
				seen = append(seen, k.Key)
				return k.Key == KeyEscape || k.Key == KeyEnter || k.Key == KeyB && k.Mods == Cmd
			})
		})
	}, 500, 300)
	if err := tt.Focus("name"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		mods Modifiers
		key  Key
		text string
	}{{0, KeyA, "a"}, {0, KeyH, "h"}, {Shift, KeyO, "O"}, {0, Key1, "1"}, {0, KeySpace, " "}, {0, KeyMinus, "-"}, {0, KeyPeriod, "."}, {0, KeySlash, "/"}} {
		if tt.TypeKey(k.mods, k.key, k.text) {
			t.Errorf("%v+%v reported handled in the field: the input method would not type it", k.mods, k.key)
		}
	}
	if name.Peek() != "ahO1 -./" || place.Peek() != "b" || len(seen) != 0 {
		t.Fatalf("typed in the field: text %q, chose %q, the OnKey around it saw %v", name.Peek(), place.Peek(), seen)
	}
	for _, k := range []Key{KeyDown, KeyUp, KeyHome, KeyEnd} {
		tt.Key(0, k)
		if place.Peek() != "b" {
			t.Fatalf("%v in the field chose %q", k, place.Peek())
		}
	}
	// Keys that do not type: the OnKey around it, the window's shortcuts.
	seen = nil
	if !tt.TypeKey(0, KeyEscape, "") || !tt.TypeKey(0, KeyEnter, "") || !tt.TypeKey(Cmd, KeyB, "") {
		t.Errorf("Escape, Return or Cmd+B not taken: the OnKey around the field saw %v", seen)
	}
	if want := []Key{KeyEscape, KeyEnter, KeyB}; len(seen) < 3 || seen[0] != want[0] || seen[len(seen)-2] != want[1] || seen[len(seen)-1] != want[2] {
		t.Errorf("the OnKey around the field saw %v, want %v", seen, want)
	}
	tt.Key(Cmd, KeyK)
	if cmdK != 1 {
		t.Errorf("Cmd+K in the field: the window's shortcut ran %d times", cmdK)
	}
	// The sidebar focused itself: letters and digits choose.
	tt.Click("Alpha")
	tt.Key(0, KeyH)
	if place.Peek() != "h" {
		t.Errorf("h in the sidebar chose %q", place.Peek())
	}
	tt.Advance(2 * time.Second) // a new word, not "h1"
	tt.Key(0, Key1)
	if place.Peek() != "one" {
		t.Errorf("1 in the sidebar chose %q", place.Peek())
	}
}
