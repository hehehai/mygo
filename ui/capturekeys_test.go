package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestCaptureKeysInDialog: an element capturing keys in a dialog takes
// Escape before the dialog closes on it, and the other keys before the
// window's shortcuts, wherever the focus is; a key it leaves (Tab) goes
// on; the host gives the keys before the menus only meanwhile; once it
// goes, Escape closes the dialog again (Refto #232: Escape while a
// shortcut was recorded closed Settings).
func TestCaptureKeysInDialog(t *testing.T) {
	open, recording := NewSignal(true), NewSignal(false)
	var got []KeyEvent
	ran := 0
	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { ran++ })
		Dialog(open, func(panel Element) {
			Column().Style(style.Gap(8), style.Padding(8)).Children(func() {
				Button("Record").OnClick(func() { recording.Set(true) })
				Button("Other")
				Show(recording.Get, func() {
					Text("Type shortcut").CaptureKeys(func(k KeyEvent) bool {
						switch {
						case k.Key == KeyTab:
							return false
						case k.Key == KeyEscape && k.Mods == 0:
							recording.Set(false)
						default:
							got = append(got, k)
						}
						return true
					})
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Record"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !recording.Peek() || !tt.CapturingKeys() {
		t.Fatalf("recording %v, capturing %v", recording.Peek(), tt.CapturingKeys())
	}
	// The focus elsewhere: the capture still has the keys.
	tt.Key(0, KeyTab)
	tt.Frame()
	if tt.Focused("Record") {
		t.Fatal("Tab, left by the capture, did not move the focus")
	}
	tt.Key(Cmd, KeyK)
	tt.Key(0, KeyDelete)
	if ran != 0 || len(got) != 2 || got[0].Key != KeyK || got[1].Key != KeyDelete {
		t.Fatalf("Cmd+K ran %d times, the capture got %v", ran, got)
	}
	tt.Key(0, KeyEscape)
	tt.Frame()
	if !open.Peek() || recording.Peek() || tt.CapturingKeys() {
		t.Fatalf("Escape while capturing: open %v, recording %v, capturing %v", open.Peek(), recording.Peek(), tt.CapturingKeys())
	}
	tt.Key(0, KeyEscape)
	tt.Frame()
	if open.Peek() {
		t.Fatal("Escape with no capture left the dialog open")
	}
}

// TestCaptureKeysLastShownWins: the last element capturing keys takes
// them; once it goes, the one before it does.
func TestCaptureKeysLastShownWins(t *testing.T) {
	second := NewSignal(true)
	var a, b int
	tt := NewTester(func() {
		Text("A").CaptureKeys(func(KeyEvent) bool { a++; return true })
		Show(second.Get, func() {
			Text("B").CaptureKeys(func(KeyEvent) bool { b++; return true })
		})
	}, 200, 100)
	defer tt.Close()
	tt.Frame()
	tt.Key(0, KeyX)
	if a != 0 || b != 1 {
		t.Fatalf("a %d b %d, want the last (B)", a, b)
	}
	second.Set(false)
	tt.Frame()
	tt.Key(0, KeyX)
	if a != 1 || b != 1 {
		t.Fatalf("a %d b %d, want A once B is gone", a, b)
	}
}
