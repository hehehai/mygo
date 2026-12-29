//go:build darwin && !ios

package darwin

import (
	"slices"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// TestTrackingObserverPatched (Refto #208): once WebKit is loaded, the
// methods by which its tracking areas' owner hears the mouse are MyGo's,
// which drop the events where the content covers a page. (WebKit is
// loaded by hand: the package's other tests define a stand-in MyGoWebView,
// so openWebKit cannot register the real one here.)
func TestTrackingObserverPatched(t *testing.T) {
	if !webViewBuilt {
		t.Skip("built without web views")
	}
	load()
	if _, err := purego.Dlopen("/System/Library/Frameworks/WebKit.framework/WebKit", purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
		t.Skip("no WebKit:", err)
	}
	if objc.GetClass("WKMouseTrackingObserver") == 0 {
		t.Skip("this WebKit has no WKMouseTrackingObserver")
	}
	patchTrackingObserver()
	got := trackingObserver.patched
	t.Logf("replaced: %v", got)
	if !slices.Contains(got, "mouseMoved:") {
		t.Fatalf("WKMouseTrackingObserver's mouseMoved: not replaced (replaced: %v)", got)
	}
	if coveredTracking(0) {
		t.Error("no event: covered")
	}
}
