package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestPointerFocusRespectsFullKeyboardAccess(t *testing.T) {
	tab := NewSignal(0)
	seg := NewSignal(0)
	text := NewSignal("")
	checked := NewSignal(false)
	var btnClicks, spaceHits, rightHits int
	var btn Element
	var field *TextInputElement

	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Gap(8)).Children(func() {
			Shortcut(0, KeySpace, func() { spaceHits++ })
			Shortcut(0, KeyRight, func() { rightHits++ })
			btn = Button("Play").OnClick(func() { btnClicks++ })
			Tabs(tab, "Transcript", "Summary")
			Segmented(seg, "All", "Notes")
			Checkbox(checked, "Auto")
			field = TextInput(text)
			field.Label("Search")
		})
	}, 400, 300)
	defer tt.Close()

	// Explicitly test macOS default (FullKeyboardAccess == false, AppleKeyboardUIMode unset/0):
	tt.SetPreferences(Preferences{FullKeyboardAccess: false})

	// 1. Clicking a button runs OnClick without stealing keyboard focus, so Space
	//    still reaches the page-level shortcut instead of re-triggering the button.
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play: %v", err)
	}
	if btnClicks != 1 {
		t.Fatalf("btnClicks = %d, want 1", btnClicks)
	}
	if btn.Focused() {
		t.Fatal("Button took keyboard focus on click while FullKeyboardAccess is false")
	}
	tt.Key(0, KeySpace)
	if btnClicks != 1 || spaceHits != 1 {
		t.Fatalf("after Space: btnClicks=%d spaceHits=%d, want 1, 1", btnClicks, spaceHits)
	}

	// 2. Clicking Tabs or Segmented switches selection without stealing focus,
	//    so Right arrow still reaches the page-level shortcut.
	if err := tt.Click("Summary"); err != nil {
		t.Fatalf("click Summary: %v", err)
	}
	if tab.Peek() != 1 {
		t.Fatalf("tab = %d, want 1", tab.Peek())
	}
	if tt.Focused("Summary") {
		t.Fatal("Tab took keyboard focus on click while FullKeyboardAccess is false")
	}
	tt.Key(0, KeyRight)
	if tab.Peek() != 1 || rightHits != 1 {
		t.Fatalf("after Right on Tab: tab=%d rightHits=%d, want 1, 1", tab.Peek(), rightHits)
	}

	if err := tt.Click("Notes"); err != nil {
		t.Fatalf("click Notes: %v", err)
	}
	if seg.Peek() != 1 {
		t.Fatalf("seg = %d, want 1", seg.Peek())
	}
	if tt.Focused("Notes") {
		t.Fatal("Segmented took keyboard focus on click while FullKeyboardAccess is false")
	}
	tt.Key(0, KeyRight)
	if seg.Peek() != 1 || rightHits != 2 {
		t.Fatalf("after Right on Segmented: seg=%d rightHits=%d, want 1, 2", seg.Peek(), rightHits)
	}

	// 3. Clicking a Checkbox toggles it without taking focus.
	if err := tt.Click("Auto"); err != nil {
		t.Fatalf("click Auto: %v", err)
	}
	if !checked.Peek() || tt.Focused("Auto") {
		t.Fatalf("checkbox: checked=%v focused=%v, want true, false", checked.Peek(), tt.Focused("Auto"))
	}

	// 4. Clicking a TextInput DOES focus it; clicking a Button afterwards blurs the
	//    TextInput without focusing the Button.
	if err := tt.Click("Search"); err != nil {
		t.Fatalf("click Search: %v", err)
	}
	if !field.Focused() {
		t.Fatal("TextInput did not take focus on click")
	}
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play after field: %v", err)
	}
	if field.Focused() || btn.Focused() {
		t.Fatalf("after clicking Play: field.Focused=%v btn.Focused=%v, want false, false", field.Focused(), btn.Focused())
	}

	// 5. Tab navigation is unaffected: Tab still reaches the Button, and Space activates it.
	tt.Key(0, KeyTab)
	if !btn.Focused() {
		t.Fatal("Tab navigation did not focus Button")
	}
	before := btnClicks
	tt.Key(0, KeySpace)
	if btnClicks != before+1 {
		t.Fatalf("Space on Tab-focused Button: btnClicks=%d, want %d", btnClicks, before+1)
	}

	// 6. With FullKeyboardAccess enabled (macOS AppleKeyboardUIMode & 2 != 0),
	//    clicking Button and Tab moves keyboard focus to them.
	tt.SetPreferences(Preferences{FullKeyboardAccess: true})
	if err := tt.Click("Summary"); err != nil {
		t.Fatalf("click Summary with FKA: %v", err)
	}
	if !tt.Focused("Summary") {
		t.Fatal("Tab did not take focus on click with FullKeyboardAccess=true")
	}
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click Play with FKA: %v", err)
	}
	if !btn.Focused() {
		t.Fatal("Button did not take focus on click with FullKeyboardAccess=true")
	}
}
