//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestServedAtBase checks which base URLs LoadHTML serves its document at:
// not about: URLs, which WebView2 never requests, so that their pages show
// the document as those without a base URL do (#1029).
func TestServedAtBase(t *testing.T) {
	for base, want := range map[string]bool{
		"":                                false,
		"about:blank":                     false,
		"about:blank#top":                 false,
		"About:Blank":                     false,
		"about:srcdoc":                    false,
		"app://localhost/":                true,
		"https://example.com/about:blank": true,
		"file:///C:/app/index.html":       true,
	} {
		if got := servedAtBase(base); got != want {
			t.Errorf("servedAtBase(%q) = %v, want %v", base, got, want)
		}
	}
}

// TestUnhandledKey turns the virtual keys and DOM codes keys.js tells of
// into the keys the content takes, populating PhysicalKey, allowing
// non-Latin shortcut chords via KeyByPosition, and leaving out Tab,
// modifier keys, IME keys and unknown non-shortcut keys.
func TestUnhandledKey(t *testing.T) {
	if !strings.Contains(keysScript, `"`+keysBinding+`"`) {
		t.Fatalf("keys.js does not call the binding %q: run bun run build", keysBinding)
	}
	if !strings.Contains(keysScript, "c:e.code") {
		t.Fatalf("keys.js does not include c:e.code in payload: run bun run build")
	}
	w := &window{}
	ev, ok := unhandledKey(w, 'J', "KeyJ", platform.ModCtrl|platform.ModShift, true)
	if !ok || ev.Kind != platform.WebViewKey || ev.Key != platform.KeyJ || ev.PhysicalKey != platform.KeyJ || ev.Mods != platform.ModCtrl|platform.ModShift || !ev.Repeat || ev.WebView != platform.WebView(w) {
		t.Errorf("J with Ctrl+Shift: %+v, %v", ev, ok)
	}
	// Non-US layout keeps layout Key while populating ANSI PhysicalKey.
	ev, ok = unhandledKey(w, 'Z', "KeyY", platform.ModCtrl, false)
	if !ok || ev.Key != platform.KeyZ || ev.PhysicalKey != platform.KeyY || ev.Mods != platform.ModCtrl {
		t.Errorf("QWERTZ Ctrl+Z at KeyY: %+v, %v", ev, ok)
	}
	// Unknown layout VK with shortcut modifier passes via KeyByPosition.
	ev, ok = unhandledKey(w, 0xDF, "Backquote", platform.ModCtrl, false)
	if !ok || ev.Key != platform.KeyUnknown || ev.PhysicalKey != platform.KeyBackquote || ev.Mods != platform.ModCtrl {
		t.Errorf("non-Latin Ctrl+Backquote: %+v, %v", ev, ok)
	}
	// Unknown layout VK without shortcut modifier is dropped.
	if _, ok := unhandledKey(w, 0xDF, "Backquote", 0, false); ok {
		t.Errorf("non-Latin plain Backquote should be dropped")
	}
	if _, ok := unhandledKey(w, 0xDF, "Backquote", platform.ModShift, false); ok {
		t.Errorf("non-Latin Shift+Backquote should be dropped")
	}
	// Keypad slash keeps KeySlash without spoofing main-block KeySlash position.
	ev, ok = unhandledKey(w, 0x6F, "NumpadDivide", 0, false)
	if !ok || ev.Key != platform.KeySlash || ev.PhysicalKey != platform.KeyUnknown {
		t.Errorf("keypad slash: %+v, %v", ev, ok)
	}
	// IME / injected keys never escape via e.code.
	for _, vk := range []uintptr{vkProcessKey, vkPacket} {
		if _, ok := unhandledKey(w, vk, "KeyS", platform.ModCtrl, false); ok {
			t.Errorf("IME/injected virtual key %#x escaped via e.code", vk)
		}
	}
	for _, vk := range []uintptr{0x09, vkShift, vkControl, vkMenu, vkLWin, 0xA0, 0xFF} {
		if _, ok := unhandledKey(w, vk, "", 0, false); ok {
			t.Errorf("virtual key %#x reached the content", vk)
		}
	}
}

// TestAsksAgain checks which web views of a surface its timer asks WebView2
// for again after a creation failed: those whose creation failed, not one
// WebView2 is creating, which would get a second controller, nor one that
// has its controller or gave up, nor content the app gives (EmbedView),
// which has no WebView2.
func TestAsksAgain(t *testing.T) {
	for name, c := range map[string]struct {
		w    window
		want bool
	}{
		"its creation failed":   {window{webViewFails: 1}, true},
		"being created":         {window{creating: true}, false},
		"created":               {window{controller: 1}, false},
		"gave up":               {window{webViewFails: webViewAttempts, webViewErr: errors.New("busy")}, false},
		"the app's (EmbedView)": {window{foreign: true, content: 1}, false},
	} {
		if got := c.w.asksAgain(); got != c.want {
			t.Errorf("a web view %s: asked again %v, want %v", name, got, c.want)
		}
	}
}
