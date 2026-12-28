package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Where the window sees the keys before the menus (Windows, Linux), the
// Edit menu's commands that the content left go to what observes input
// around the focus, as a canvas chooses all and pastes with Ctrl+A and
// Ctrl+V: its item is enabled, the command reaches the observer as
// InputCommand, and Ctrl+Z's shortcut still runs as a key. With nothing
// observing, or the focus elsewhere, the items stay grayed (Refto #197).
func TestEditCommandsReachObserversWhereKeysComeFirst(t *testing.T) {
	was := menuKeysFirst
	menuKeysFirst = false
	defer func() { menuKeysFirst = was }()
	var got []string
	off := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(100), style.Height(40)).Focusable().Label("other")
			Column().Disabled(off).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).Focusable().Label("canvas").ObserveInput(func(in InputEvent) {
					if in.Kind == InputCommand {
						got = append(got, in.Text)
					}
				})
			})
		})
	}, 300, 300)
	if err := tt.Focus("other"); err != nil {
		t.Fatal(err)
	}
	if commandEnabled(tt, "selectAll") {
		t.Error("Select All enabled with the focus where nothing observes input")
	}
	if err := tt.Focus("canvas"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"selectAll", "copy", "paste", "cut"} {
		if !commandEnabled(tt, name) {
			t.Errorf("%s grayed though the focused canvas observes input", name)
		}
	}
	if commandEnabled(tt, "zoomIn") {
		t.Error("Zoom In enabled: not an edit command, its key came first")
	}
	if !tt.Command("selectAll") || !tt.Command("paste") {
		t.Error("the canvas's observer did not take Select All and Paste")
	}
	if len(got) != 2 || got[0] != "selectAll" || got[1] != "paste" {
		t.Errorf("the observer saw %q, want [selectAll paste]", got)
	}
	off.Set(true)
	tt.Frame()
	if commandEnabled(tt, "selectAll") {
		t.Error("Select All enabled though the canvas is in a disabled element")
	}
}

// On macOS the menus take the keys first and an edit command that no
// editor takes goes to the shortcuts of its key, as before: an observer
// alone does not enable it.
func TestEditCommandsGoToShortcutsWhereMenusComeFirst(t *testing.T) {
	was := menuKeysFirst
	menuKeysFirst = true
	defer func() { menuKeysFirst = was }()
	all := 0
	tt := NewTester(func() {
		Shortcut(Cmd, KeyA, func() { all++ })
		Box().Style(style.Width(100), style.Height(100)).Focusable().Label("canvas").ObserveInput(func(InputEvent) {})
	}, 300, 300)
	if err := tt.Focus("canvas"); err != nil {
		t.Fatal(err)
	}
	if !commandEnabled(tt, "selectAll") || !tt.Command("selectAll") || all != 1 {
		t.Errorf("Select All ran Cmd+A's shortcut %d times, want 1", all)
	}
	if commandEnabled(tt, "copy") {
		t.Error("Copy enabled with no Cmd+C shortcut and no editor")
	}
}
