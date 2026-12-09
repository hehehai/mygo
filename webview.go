package mygo

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"log"
	"reflect"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// WebView is a web page inside a window's native UI, which the window's
// view places with ui.WebView: a document the web engine renders beside
// native controls, a page per tab, a preview of HTML the app makes.
//
//	docs, err := win.NewWebView(mygo.WebViewOptions{URL: "/docs"})
//
//	// In the view:
//	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
//		sidebar()
//		ui.WebView(docs).Style(s.Grow(1))
//	})
//
// Its page works as a window's does: it loads the app's frontend, calls
// bound Go methods (CallerPage tells which page called, CallerWindow the
// window it is in), hears events (Event.EmitPage, Broadcast) and
// evaluates scripts. The web view shows where the view places it, under
// what the view paints after it, as popovers and menus, while the view
// builds it; it keeps its page while it does not show, until Destroy or
// until its window closes. Its methods are safe from any goroutine.
type WebView struct {
	w *Window
	// under is the underlay last set (SetUnderlay), underRect where.
	underMu   sync.Mutex
	under     WebViewUnderlay
	underRect platform.RectF
}

// WebViewOptions configure Window.NewWebView.
type WebViewOptions struct {
	// URL is loaded right away. "/" and other URLs without a scheme are
	// pages of the app's frontend (see Page.LoadURL). Page.SessionState,
	// when set, takes its place.
	URL string
	// Page configures the web view's page.
	Page PageOptions
	// BackgroundColor fills the web view until its page paints, as
	// WindowOptions.BackgroundColor does; by default the page's, or white.
	BackgroundColor string
	// Transparent shows what the window's view paints under the web view
	// through the transparent parts of its page.
	Transparent bool
	// ScrollToContainer scrolls the native container around the web view
	// instead of its page. It suits a document that fills its own height in
	// a native reader, rather than a page that scrolls itself. The wheel
	// and the touchpad over the web view scroll the native UI as over its
	// own elements, and on iOS and Android so does a finger's vertical
	// drag; a pinch, a tap, a long press and a horizontal drag still go to
	// the page. On Windows, a page taller than 8192 physical pixels lays
	// out that tall, scrolled to the part that shows: measure its height
	// with scrollY added.
	ScrollToContainer bool
}

// errNoContent is returned by NewWebView for windows showing a page.
var errNoContent = errors.New("mygo: web views go in windows showing native UI (WindowOptions.Content)")

// NewWebView creates a web view for the window's native UI, which shows it
// where its view places it with ui.WebView. The window must show Content;
// the web view closes with it. To tie it to an element instead, make
// the web view in the component that shows it and destroy it in
// ui.OnCleanup, which runs as the component goes.
func (w *Window) NewWebView(opts WebViewOptions) (*WebView, error) {
	bg, err := backgroundOption(opts.BackgroundColor)
	if err != nil {
		return nil, err
	}
	if !w.content {
		return nil, errNoContent
	}
	var v *WebView
	err = errDestroyed
	onMain(func() {
		if w.native != nil && w.conn != nil {
			v, err = w.newWebView(opts, bg)
		}
	})
	return v, err
}

// newWebView creates a web view of the window. Main thread only.
func (w *Window) newWebView(opts WebViewOptions, bg *background) (*WebView, error) {
	windows.Lock()
	windows.nextID++
	id := windows.nextID
	windows.Unlock()

	// The web view's page lives in a Window of its own, which no list
	// holds: everything a page does works through it as for a window.
	pw := &Window{id: id, host: w, trustedOrigins: opts.Page.TrustedOrigins, untrusted: opts.Page.Untrusted, secret: randomText(), background: bg}
	pw.pg = &Page{pw}
	pw.resetPage()
	popts := pw.platformOptions(&WindowOptions{Page: opts.Page, Transparent: opts.Transparent})
	popts.ScrollToContainer = opts.ScrollToContainer
	popts.BackgroundColor = pw.backgroundColor()
	if opts.Transparent {
		pw.background = nil
	}
	pw.devTools = popts.DevTools
	if s := opts.Page.Session; s != nil {
		store, err := s.attach()
		if err != nil {
			return nil, fmt.Errorf("mygo: cannot create a web view: %w", err)
		}
		pw.joinSession(s)
		popts.DataStore = store
	}
	nv, err := w.conn.Surface.NewWebView(popts, &windowHandler{pw})
	if err != nil {
		pw.detachSession()
		return nil, fmt.Errorf("mygo: cannot create a web view: %w", err)
	}
	pw.native = &webViewNative{Window: w.native, web: nv}
	startContentRules(nv, opts.Page.ContentRules)
	v := &WebView{w: pw}
	pw.webView = v

	windows.Lock()
	w.webViews = append(w.webViews, pw)
	windows.Unlock()

	if err := pw.loadPage(opts.Page.SessionState, opts.URL); err != nil {
		log.Printf("mygo: web view: %v", err)
	}
	return v, nil
}

// Page returns the web view's page.
func (v *WebView) Page() *Page { return v.w.pg }

// Window returns the window the web view is in.
func (v *WebView) Window() *Window { return v.w.host }

// Focus gives the web view the keyboard, once it shows: one the window's
// view does not show yet takes it as it does, unless another web view of
// the window was focused since.
func (v *WebView) Focus() {
	onMain(func() {
		n, ok := v.w.native.(*webViewNative)
		if !ok {
			return
		}
		if !n.shown {
			// Out of the window, where the platform gives it no keyboard.
			v.w.host.focusShown = func() {
				if n.shown {
					v.Focus()
				}
			}
			return
		}
		v.w.host.focusShown = nil
		n.web.Focus()
	})
}

// WebViewUnderlay is a picture under a web view's page
// (WebView.SetUnderlay).
type WebViewUnderlay struct {
	// Image is the picture (nil: none).
	Image image.Image
	// X, Y, Width, Height is where it is stretched across: a rectangle of
	// the window's content in DIPs, as package ui lays it out (the whole
	// window, say); it shows only where the web view does.
	X, Y, Width, Height float64
	// Fade is how long a new picture fades in over the one before (0: at
	// once).
	Fade time.Duration
}

// SetUnderlay shows u's picture under the web view's page, where the page
// paints nothing: with its background transparent (SetBackgroundColor
// "transparent", a page whose own is transparent), what the window's view
// paints around the web view (a picture across the window) goes on under
// the page, past its ends as it is pulled (the rubber band) too. A
// picture the same as the last (its Image the same value) only moves.
// macOS and Windows; elsewhere it does nothing. On Windows, an active
// underlay also makes the embedded web view's default background
// transparent so the underlay shows through transparent parts of the page,
// restoring the configured background color when cleared.
func (v *WebView) SetUnderlay(u WebViewUnderlay) {
	r := platform.RectF{X: u.X, Y: u.Y, W: u.Width, H: u.Height}
	v.underMu.Lock()
	kept := sameImage(u.Image, v.under.Image)
	same := kept && (u.Image == nil || r == v.underRect)
	moved := kept && u.Image != nil && r != v.underRect
	v.under, v.underRect = u, r
	v.underMu.Unlock()
	if same {
		return
	}
	var pix []byte
	var stride, w, h int
	if u.Image != nil && !moved {
		b := u.Image.Bounds()
		m, ok := u.Image.(*image.RGBA)
		if !ok || m.Rect.Min != (image.Point{}) {
			m = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
			draw.Draw(m, m.Rect, u.Image, b.Min, draw.Src)
		}
		pix, stride, w, h = m.Pix, m.Stride, b.Dx(), b.Dy()
	}
	onMain(func() {
		n, ok := v.w.native.(*webViewNative)
		if !ok {
			return
		}
		s, ok := n.web.(interface {
			SetUnderlay(pix []byte, stride, width, height int, r platform.RectF, fade float64)
			SetUnderlayRect(r platform.RectF)
		})
		if !ok {
			return
		}
		if moved {
			s.SetUnderlayRect(r)
			return
		}
		s.SetUnderlay(pix, stride, w, h, r, u.Fade.Seconds())
	})
}

// sameImage reports whether a and b are the same picture: both none, or
// the same value of a comparable type (a pointer).
func sameImage(a, b image.Image) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	return ta == tb && ta.Comparable() && a == b
}

// WebViewGestures says which of a touchpad's gestures over a web view go
// to the window's view, as if the pointer were on it (to elements of the
// view around the page that page through items or close it), and whether
// the page zooms (WebView.SetGestures). The zero value leaves them all to
// the page, which does not zoom.
type WebViewGestures struct {
	// Sideways: a gesture that goes sideways first (its first points),
	// with its glide, while the page is not zoomed in: for a page that
	// does not scroll sideways, a video, a PDF at its fit. A three-finger
	// swipe goes to the view too.
	Sideways bool
	// PinchIn: a pinch whose fingers close first while the page is at its
	// own size (not zoomed in), with the rest of the gesture: a view that
	// closes on a pinch in, as a photo viewer does. A pinch out, and any
	// once the page is zoomed in, stays the page's. Without Zoom, a smart
	// zoom (two fingers tapped twice) goes to the view too.
	PinchIn bool
	// Zoom: the page zooms on a pinch and a smart zoom, as a browser's;
	// without it they do nothing to it.
	Zoom bool
	// Edges: a gesture that goes first toward an edge nothing under the
	// pointer can scroll toward (the page, a box in it, a PDF), with its
	// glide. A gesture that reaches the edge stays the page's to its end:
	// the next one, toward it, is the view's. The page does not bounce at
	// those edges. When the page may still scroll that way, its start
	// waits for WebKit's answer (40 ms at most).
	Edges WebViewEdges
	// EdgesSideways makes Edges the left and right edges; else they are
	// the top and the bottom.
	EdgesSideways bool
}

// WebViewEdges is what a gesture toward an edge the page is scrolled to
// does (WebViewGestures.Edges).
type WebViewEdges int

const (
	// EdgesPage leaves it to the page.
	EdgesPage WebViewEdges = iota
	// EdgesScrolled is EdgesAll (it once trusted the main frame's
	// scrolling alone, which a PDF's plugin does not move).
	EdgesScrolled
	// EdgesAll gives it to the view: nothing under the pointer scrolls
	// that way (a page that fits is at all its edges).
	EdgesAll
)

// SetGestures shares a touchpad's gestures over the web view between its
// page and the window's view as g says (a mouse wheel's are always the
// page's). Each call starts afresh, the page at its own size (call it for
// each page loaded); a page set not to zoom is set back to its own size,
// whatever PageOptions.PinchZoom said. While g routes some scrolling, the
// glide of a gesture under way as it is called (the view's that turned to
// the page loaded, or the page before's) is dropped: it does not scroll
// the new page (ui's Context.DropGlide does the same for the view's own
// elements). A web view made with ScrollToContainer scrolls the
// container: its scrolling is not shared. macOS; elsewhere it does
// nothing. Setting MYGO_WEBVIEW_GESTURES writes where the gestures went
// to the log.
func (v *WebView) SetGestures(g WebViewGestures) {
	onMain(func() {
		if n, ok := v.w.native.(*webViewNative); ok {
			if s, ok := n.web.(interface {
				SetGestures(sideways, pinchIn, zoom bool, edges int, edgesSideways bool)
			}); ok {
				s.SetGestures(g.Sideways, g.PinchIn, g.Zoom, int(g.Edges), g.EdgesSideways)
			}
		}
	})
}

// SetPDFControls shows (on, the default) or hides the controls the
// platform's web view shows over a PDF (WebKit's HUD on macOS: zoom out,
// zoom in, open in Preview, save), for an app that draws its own (zoom
// with Page.SetZoomFactor: a PDF's page zoom is its scale). The setting
// holds for the pages the web view loads after it too. macOS; elsewhere
// it does nothing.
func (v *WebView) SetPDFControls(on bool) {
	onMain(func() {
		if n, ok := v.w.native.(*webViewNative); ok {
			if s, ok := n.web.(interface{ SetPDFHUD(bool) }); ok {
				s.SetPDFHUD(on)
			}
		}
	})
}

// SetBackgroundColor sets the color filling the web view until its page
// paints, in the syntax of WebViewOptions.BackgroundColor, as when the
// app's own theme changes; one given with light-dark follows the
// appearance by itself.
func (v *WebView) SetBackgroundColor(color string) error { return v.w.SetBackgroundColor(color) }

// CapturePage returns a PNG screenshot of the web view's page.
func (v *WebView) CapturePage() ([]byte, error) { return v.w.CapturePage() }

// Destroy closes the web view and its page. Its window no longer shows it
// where the view still places it.
func (v *WebView) Destroy() { onMain(v.w.destroyWebView) }

// Close destroys the web view and its page as Destroy does and returns
// nil. Closing a destroyed web view has no effect. Close makes a WebView
// an io.Closer.
func (v *WebView) Close() error {
	v.Destroy()
	return nil
}

// IsDestroyed reports whether the web view was destroyed, or its window
// closed.
func (v *WebView) IsDestroyed() bool { return v.w.destroyed.Load() }

// SurfaceWebView returns the native web view for package ui to place, nil
// once destroyed or for the content of another window, which is logged
// once. Main thread only.
func (v *WebView) SurfaceWebView(conn *surface.Conn) platform.WebView {
	if v == nil {
		return nil
	}
	n, ok := v.w.native.(*webViewNative)
	if !ok {
		return nil // destroyed
	}
	if conn.Window != v.w.host {
		if !n.misplaced {
			n.misplaced = true
			log.Printf("mygo: the content of window %d shows a web view of window %d", conn.Window.(*Window).ID(), v.w.host.ID())
		}
		return nil
	}
	return n.web
}

// placeWebViews shows the window's web views where its content's last
// frame shows them, and notes where each is. Main thread only.
func (w *Window) placeWebViews(views []platform.WebViewPlacement) {
	windows.Lock()
	for _, pw := range w.webViews {
		if n, ok := pw.native.(*webViewNative); ok {
			n.shown = false
			for _, p := range views {
				if p.WebView == n.web {
					n.frame, n.shown = p.Frame, true
					n.scaleX, n.scaleY = p.Scale()
				}
			}
		}
	}
	windows.Unlock()
	if w.conn != nil {
		w.conn.Surface.PlaceWebViews(views)
	}
	if w.focusShown != nil {
		postMain(func() { // once the frame placing it is done
			if f := w.focusShown; f != nil {
				f()
			}
		})
	}
}

// destroyWebView closes the native web view of a web view's page and
// forgets it. Main thread only.
func (w *Window) destroyWebView() {
	n, ok := w.native.(*webViewNative)
	if !ok {
		return
	}
	n.web.Close()
	w.native = nil
	w.destroyed.Store(true)
	w.detachSession()
	windows.Lock()
	if h := w.host; h != nil {
		for i, x := range h.webViews {
			if x == w {
				h.webViews = append(h.webViews[:i:i], h.webViews[i+1:]...)
				break
			}
		}
	}
	windows.Unlock()
	w.mu.Lock()
	cancel := w.pageCancel
	w.mu.Unlock()
	cancel()
	fire(&w.onClosed)
}

// destroyWebViews closes the web views of a window that closed. Main
// thread only.
func (w *Window) destroyWebViews() {
	windows.Lock()
	views := append([]*Window(nil), w.webViews...)
	windows.Unlock()
	for _, v := range views {
		v.destroyWebView()
	}
}

// top returns the window showing the page: the window of a web view,
// else the window itself.
func (w *Window) top() *Window {
	if w.host != nil {
		return w.host
	}
	return w
}

// pageWindows returns the windows with pages: every window, and the pages
// of the web views of those showing native UI.
func pageWindows() []*Window {
	windows.Lock()
	defer windows.Unlock()
	list := append([]*Window(nil), windows.list...)
	for _, w := range windows.list {
		list = append(list, w.webViews...)
	}
	return list
}

// webViewNative is the native side of a web view's page: its page
// methods are the web view's, and its window methods those of the window
// it is in, which the core calls for drag regions (StartDrag,
// TitleBarDoubleClicked).
type webViewNative struct {
	platform.Window
	web platform.WebView
	// frame is where the window's view last showed the web view, while
	// shown, scaled by scaleX and scaleY; misplaced is set once a view of
	// another window placed it, which is logged once.
	frame          platform.RectF
	scaleX, scaleY float64
	shown          bool
	misplaced      bool
}

func (n *webViewNative) Surface() platform.Surface   { return nil }
func (n *webViewNative) TitleBar() platform.TitleBar { return platform.TitleBar{} }
func (n *webViewNative) SetTitle(string)             {}
func (n *webViewNative) Close()                      { n.web.Close() }
func (n *webViewNative) Focus()                      { n.web.Focus() }
func (n *webViewNative) SetBackgroundColor(c platform.Color) {
	n.web.SetBackgroundColor(c)
}

func (n *webViewNative) WebViewHandle() uintptr              { return n.web.WebViewHandle() }
func (n *webViewNative) LoadURL(url string)                  { n.web.LoadURL(url) }
func (n *webViewNative) LoadHTML(html, baseURL string)       { n.web.LoadHTML(html, baseURL) }
func (n *webViewNative) LoadFile(path, readAccessDir string) { n.web.LoadFile(path, readAccessDir) }
func (n *webViewNative) Reload(ignoreCache bool)             { n.web.Reload(ignoreCache) }
func (n *webViewNative) StopLoading()                        { n.web.StopLoading() }
func (n *webViewNative) GoBack()                             { n.web.GoBack() }
func (n *webViewNative) GoForward()                          { n.web.GoForward() }
func (n *webViewNative) CanGoBack() bool                     { return n.web.CanGoBack() }
func (n *webViewNative) CanGoForward() bool                  { return n.web.CanGoForward() }
func (n *webViewNative) URL() string                         { return n.web.URL() }
func (n *webViewNative) IsLoading() bool                     { return n.web.IsLoading() }
func (n *webViewNative) Eval(js string)                      { n.web.Eval(js) }
func (n *webViewNative) SetUserScripts(scripts []platform.UserScript) {
	n.web.SetUserScripts(scripts)
}
func (n *webViewNative) SetContentRules(lists []any) { n.web.SetContentRules(lists) }
func (n *webViewNative) CallAsyncFunction(body string, cb func(string, error)) {
	n.web.CallAsyncFunction(body, cb)
}
func (n *webViewNative) SetZoom(factor float64) { n.web.SetZoom(factor) }
func (n *webViewNative) Zoom() float64          { return n.web.Zoom() }
func (n *webViewNative) SetUserAgent(ua string) { n.web.SetUserAgent(ua) }
func (n *webViewNative) UserAgent() string      { return n.web.UserAgent() }
func (n *webViewNative) ProcessID() int         { return n.web.ProcessID() }
func (n *webViewNative) GPUProcessID() int      { return n.web.GPUProcessID() }
func (n *webViewNative) IsAudible() bool        { return n.web.IsAudible() }
func (n *webViewNative) SetAudioMuted(v bool)   { n.web.SetAudioMuted(v) }
func (n *webViewNative) IsAudioMuted() bool     { return n.web.IsAudioMuted() }
func (n *webViewNative) SessionState() []byte   { return n.web.SessionState() }
func (n *webViewNative) RestoreSessionState(state []byte) bool {
	return n.web.RestoreSessionState(state)
}
func (n *webViewNative) OpenDevTools()          { n.web.OpenDevTools() }
func (n *webViewNative) CloseDevTools()         { n.web.CloseDevTools() }
func (n *webViewNative) IsDevToolsOpened() bool { return n.web.IsDevToolsOpened() }
func (n *webViewNative) DroppedFiles() []string { return n.web.DroppedFiles() }
func (n *webViewNative) Print()                 { n.web.Print() }
func (n *webViewNative) CapturePage(cb func([]byte, error)) {
	n.web.CapturePage(cb)
}
func (n *webViewNative) PrintToPDF(opts platform.PDFOptions, cb func([]byte, error)) {
	n.web.PrintToPDF(opts, cb)
}
func (n *webViewNative) CaptureState(kind platform.CaptureKind) platform.CaptureState {
	return n.web.CaptureState(kind)
}
func (n *webViewNative) SetCaptureState(kind platform.CaptureKind, state platform.CaptureState) {
	n.web.SetCaptureState(kind, state)
}
func (n *webViewNative) TogglePictureInPicture() {
	n.web.TogglePictureInPicture()
}
func (n *webViewNative) SetMemoryTarget(target platform.MemoryTarget) {
	n.web.SetMemoryTarget(target)
}
func (n *webViewNative) Suspend(cb func(error)) { n.web.Suspend(cb) }
func (n *webViewNative) Resume()                { n.web.Resume() }
func (n *webViewNative) IsSuspended() bool      { return n.web.IsSuspended() }
func (n *webViewNative) PictureInPictureActive(cb func(bool)) {
	n.web.PictureInPictureActive(cb)
}
