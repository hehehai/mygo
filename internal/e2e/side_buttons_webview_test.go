//go:build !js

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestSideButtonsOverWebView goes back and forward in a router with a
// mouse's side buttons pressed over a web view filling the page, as over
// the content's own elements: the web view does not keep them (Refto
// #236: an article shown in a web view, the mouse alone could not go back
// to the list).
func TestSideButtonsOverWebView(t *testing.T) {
	var frames atomic.Int32
	r := onMain(func() *ui.Router { return ui.NewRouter("/a") })
	mygo.RunOnMain(func() { r.Push("/b") })
	view := ui.NewSignal[*mygo.WebView](nil)
	w := newWindow(t, mygo.WindowOptions{Title: "Side buttons over a web view", Width: 400, Height: 300, Content: ui.View(func() {
		r.View(func(rt *ui.Route) {
			ui.Dynamic(func() {
				if v := view.Get(); v != nil {
					ui.WebView(v).Style(fill)
				}
			})
		}).Style(fill).Draw(countFrames(&frames))
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { view.Set(v) })
	v.Page().LoadHTML(`<body style="margin:0;height:100vh;background:#00ff00"><script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`, "")
	waitForPage(t, v.Page(), "window.ready")
	path := func() string { return onMain(r.Path) }
	if !sideButtonAt(w, 200, 150, true) {
		t.Skip("pointer automation not available on this platform")
	}
	eventually(t, "back to /a over the web view", func() bool { return path() == "/a" })
	sideButtonAt(w, 200, 150, false)
	eventually(t, "forward to /b over the web view", func() bool { return path() == "/b" })
}
