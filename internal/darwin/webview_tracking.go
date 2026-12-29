//go:build darwin

package darwin

// WebKit tracks the mouse over a web view with tracking areas whose owner is
// a WKMouseTrackingObserver, not the WKWebView: AppKit sends their
// mouseMoved:, mouseEntered: and cursorUpdate: to the observer, which hands
// them to the page without passing MyGoWebView's overrides (webview.go). So
// where the content paints over a page (a control, an overlay that takes the
// pointer) the page still heard the mouse move and set its own cursor there —
// the arrow of a video's page over the content's pointer — each move: the
// cursor flickered between the two, or stayed the page's (Refto #208:
// annotating a video, the annotation pointer turned into the arrow at the
// first move). The observer's methods are replaced once by ones that drop
// those events where the content covers the page under the pointer, as the
// overrides do, the page told once that the pointer left it; elsewhere they
// go on to WebKit's own.

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var trackingObserver struct {
	once      sync.Once
	getMethod func(cls, sel uintptr) uintptr
	getImp    func(m uintptr) uintptr
	setImp    func(m, imp uintptr) uintptr
	super     func(cls uintptr) uintptr
	patched   []string // the methods replaced (tests)
}

// patchTrackingObserver replaces WKMouseTrackingObserver's mouse methods,
// those it defines itself (once; none where WebKit has no such class; on
// macOS 26.5 it has mouseMoved: and mouseEntered:, not cursorUpdate:).
func patchTrackingObserver() {
	trackingObserver.once.Do(func() {
		// WebKit is loaded (openWebKit registers MyGoWebView, then this):
		// class() would open it again, inside its once.
		cls := objc.GetClass("WKMouseTrackingObserver")
		if cls == 0 {
			return
		}
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return
		}
		o := &trackingObserver
		purego.RegisterLibFunc(&o.getMethod, lib, "class_getInstanceMethod")
		purego.RegisterLibFunc(&o.getImp, lib, "method_getImplementation")
		purego.RegisterLibFunc(&o.setImp, lib, "method_setImplementation")
		purego.RegisterLibFunc(&o.super, lib, "class_getSuperclass")
		for _, name := range []string{"mouseMoved:", "mouseEntered:", "cursorUpdate:"} {
			m := o.getMethod(uintptr(cls), uintptr(sel(name)))
			if m == 0 {
				continue
			}
			if sup := o.super(uintptr(cls)); sup != 0 && o.getMethod(sup, uintptr(sel(name))) == m {
				continue // inherited: replacing it would change the superclass's
			}
			orig := o.getImp(m)
			if orig == 0 {
				continue
			}
			o.setImp(m, purego.NewCallback(func(self, cmd, ev uintptr) {
				if !coveredTracking(id(ev)) {
					purego.SyscallN(orig, self, cmd, ev)
				}
			}))
			o.patched = append(o.patched, name)
		}
	})
}

// coveredTracking reports whether the mouse event ev happened over a web
// view where the content paints over it (and tells that page the pointer
// left it, once); false where a page shows or no web view is.
func coveredTracking(ev id) bool {
	if theBackend == nil || ev == 0 {
		return false
	}
	win := send(ev, "window")
	if win == 0 {
		return false
	}
	var s *surface
	for _, v := range theBackend.byWebView {
		if v.host != nil && v.host.win == win && v.host.surface != nil {
			s = v.host.surface
			break
		}
	}
	if s == nil || len(s.placed) == 0 {
		return false
	}
	x, y := s.location(ev)
	shown := s.webViewAt(x, y)
	covered := false
	for i := range s.placed {
		p := &s.placed[i]
		v, ok := p.WebView.(*window)
		if !ok || v.closed || v == shown || !p.Clip.Contains(x, y) {
			continue
		}
		// v is under the pointer, covered there: its page hears once
		// that the pointer left it.
		if v.pointerIn {
			v.pointerIn = false
			v.leave(ev)
		}
		covered = covered || shown == nil
	}
	if shown != nil {
		shown.pointerIn = true
	}
	return covered
}
