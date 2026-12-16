package windows

import "testing"

func TestCanonicalWebViewURI(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "empty",
			raw:  "",
			want: "",
		},
		{
			name: "bare http host adds trailing slash",
			raw:  "http://example.com",
			want: "http://example.com/",
		},
		{
			name: "bare https host with fragment",
			raw:  "https://example.com#section",
			want: "https://example.com/",
		},
		{
			name: "uppercase scheme and host",
			raw:  "HTTPS://Example.COM/Path/Page.html#top",
			want: "https://example.com/Path/Page.html",
		},
		{
			name: "default ports stripped",
			raw:  "https://Example.COM:443/index.html#a",
			want: "https://example.com/index.html",
		},
		{
			name: "http default port stripped and bare path filled",
			raw:  "HTTP://Example.COM:80?x=1&y=2#frag",
			want: "http://example.com/?x=1&y=2",
		},
		{
			name: "non-default port preserved",
			raw:  "https://Example.COM:8443/app?tab=1#hash",
			want: "https://example.com:8443/app?tab=1",
		},
		{
			name: "ipv6 default port stripped",
			raw:  "https://[::1]:443/page#sec",
			want: "https://[::1]/page",
		},
		{
			name: "query preserved with bare domain",
			raw:  "https://example.com?b=2&a=1#frag",
			want: "https://example.com/?b=2&a=1",
		},
		{
			name: "non-ascii and spaces percent-encoded",
			raw:  "https://example.com/笔记/a b.html?k=v#p",
			want: "https://example.com/%E7%AC%94%E8%AE%B0/a%20b.html?k=v",
		},
		{
			name: "already percent-encoded path matches unescaped",
			raw:  "https://example.com/%E7%AC%94%E8%AE%B0/a%20b.html?k=v",
			want: "https://example.com/%E7%AC%94%E8%AE%B0/a%20b.html?k=v",
		},
		{
			name: "schemehost localhost bare url gets slash",
			raw:  "http://app.localhost#view",
			want: "http://app.localhost/",
		},
		{
			name: "about blank preserved",
			raw:  "about:blank",
			want: "about:blank",
		},
		{
			name: "about blank strips fragment",
			raw:  "about:blank#top",
			want: "about:blank",
		},
		{
			name: "custom scheme keeps host case and omits forced slash",
			raw:  "refmedia://Item/123?w=200#p1",
			want: "refmedia://Item/123?w=200",
		},
		{
			name: "custom scheme bare host preserved",
			raw:  "refmedia://item",
			want: "refmedia://item",
		},
	}
	for _, tc := range cases {
		if got := canonicalWebViewURI(tc.raw); got != tc.want {
			t.Errorf("%s: canonicalWebViewURI(%q) = %q, want %q", tc.name, tc.raw, got, tc.want)
		}
	}
}

func TestLookupHTMLFor(t *testing.T) {
	const doc = "<html>ok</html>"

	if got, ok := lookupHTMLFor(nil, "https://example.com/"); ok || got != "" {
		t.Fatalf("nil map: got (%q, %v), want (\"\", false)", got, ok)
	}

	// Stored under canonical key from an un-normalized baseURL; Chromium
	// requests the normalized URI.
	base := "HTTPS://Example.COM/笔记/a b.html?id=1#section"
	key := canonicalWebViewURI(base)
	htmlFor := map[string]string{key: doc}
	if key != base {
		htmlFor[base] = doc
	}

	chromiumURI := "https://example.com/%E7%AC%94%E8%AE%B0/a%20b.html?id=1"
	if got, ok := lookupHTMLFor(htmlFor, chromiumURI); !ok || got != doc {
		t.Fatalf("lookupHTMLFor(%q) = (%q, %v), want (%q, true)", chromiumURI, got, ok, doc)
	}

	// Bare domain baseURL with fragment matches Chromium's trailing-slash request.
	bareKey := canonicalWebViewURI("https://Example.COM#home")
	bareMap := map[string]string{bareKey: doc}
	if got, ok := lookupHTMLFor(bareMap, "https://example.com/"); !ok || got != doc {
		t.Fatalf("bare lookup = (%q, %v), want (%q, true)", got, ok, doc)
	}

	// Fallback to raw key when stored without canonicalization.
	rawMap := map[string]string{"https://Example.COM": doc}
	if got, ok := lookupHTMLFor(rawMap, "https://Example.COM"); !ok || got != doc {
		t.Fatalf("raw fallback lookup = (%q, %v), want (%q, true)", got, ok, doc)
	}

	// Unregistered URI misses.
	if got, ok := lookupHTMLFor(htmlFor, "https://example.com/other"); ok || got != "" {
		t.Fatalf("miss lookup = (%q, %v), want (\"\", false)", got, ok)
	}
}

func TestWebViewNavStateRapidProgrammaticNavigations(t *testing.T) {
	var nav webViewNavState

	// Back-to-back LoadURL calls: superseded nav 1 must not consume nav 2's
	// programmatic expectation.
	nav.expectURL("HTTPS://Example.COM:443/first#top")
	nav.expectURL("https://example.com/second")

	m1 := nav.matchStarting("https://example.com/first")
	if !m1.programmatic {
		t.Fatalf("first (superseded) navigation: programmatic=%v, want true", m1.programmatic)
	}
	nav.commitStarting(m1)

	m2 := nav.matchStarting("https://example.com/second")
	if !m2.programmatic {
		t.Fatalf("second navigation: programmatic=%v, want true", m2.programmatic)
	}
	nav.commitStarting(m2)
	nav.completedSuccess()

	// Subsequent user clicks to either URL must NOT be marked programmatic.
	for _, clicked := range []string{"https://example.com/first", "https://example.com/second", "https://evil.example/"} {
		m := nav.matchStarting(clicked)
		if m.programmatic {
			t.Fatalf("user click to %q wrongly treated as programmatic", clicked)
		}
	}
}

func TestWebViewNavStateCoalescedNavigationDropsStaleEarlier(t *testing.T) {
	var nav webViewNavState

	nav.expectURL("https://a.example/")
	nav.expectURL("https://b.example/")

	// WebView2 drops nav 1 and fires NavigationStarting only for nav 2.
	m2 := nav.matchStarting("https://b.example/")
	if !m2.programmatic {
		t.Fatalf("coalesced nav 2: programmatic=%v, want true", m2.programmatic)
	}
	nav.commitStarting(m2)

	// Stale nav 1 must have been discarded so a later user click to a.example
	// cannot bypass WillNavigate as programmatic.
	if m := nav.matchStarting("https://a.example/"); m.programmatic {
		t.Fatalf("stale nav 1 lingered and matched user click to a.example")
	}
}

func TestWebViewNavStateLoadHTMLRapidReplaceAndSuperseded(t *testing.T) {
	var nav webViewNavState

	const doc1 = "<html>doc1</html>"
	const doc2 = "<html>doc2</html>"

	nav.expectHTML(doc1, "http://item1.refmedia.localhost/view")
	nav.expectHTML(doc2, "http://item2.refmedia.localhost/view")

	// Replacing LoadHTML must not let htmlFor grow unboundedly with stale docs.
	if got, ok := nav.lookupHTML("http://item1.refmedia.localhost/view"); ok || got != "" {
		t.Fatalf("stale doc1 remained in htmlFor: (%q, %v)", got, ok)
	}
	if got, ok := nav.lookupHTML("http://item2.refmedia.localhost/view"); !ok || got != doc2 {
		t.Fatalf("doc2 missing after registration: (%q, %v)", got, ok)
	}

	// Superseded nav 1 fires NavigationStarting before nav 2: it is
	// programmatic and must NOT clear doc2 from htmlFor.
	m1 := nav.matchStarting("http://item1.refmedia.localhost/view")
	if !m1.programmatic || m1.matchedHTML {
		t.Fatalf("superseded nav 1 match = %+v, want programmatic=true matchedHTML=false", m1)
	}
	nav.commitStarting(m1)
	if got, ok := nav.lookupHTML("http://item2.refmedia.localhost/view"); !ok || got != doc2 {
		t.Fatalf("superseded nav 1 cleared doc2: (%q, %v)", got, ok)
	}

	// Real nav 2 fires NavigationStarting: programmatic and preserves doc2 for
	// WebResourceRequested (which may fire more than once for the same load).
	m2 := nav.matchStarting("http://item2.refmedia.localhost/view")
	if !m2.programmatic || !m2.matchedHTML {
		t.Fatalf("real nav 2 match = %+v, want programmatic=true matchedHTML=true", m2)
	}
	nav.commitStarting(m2)
	if got, ok := nav.lookupHTML("http://item2.refmedia.localhost/view"); !ok || got != doc2 {
		t.Fatalf("doc2 missing during nav 2 load: (%q, %v)", got, ok)
	}
	nav.completedSuccess()

	// Once the user navigates away (or reloads the same URL), htmlFor clears
	// and the navigation is not marked programmatic.
	m3 := nav.matchStarting("https://outside.example/page")
	if m3.programmatic || m3.matchedHTML {
		t.Fatalf("user navigation away match = %+v, want non-programmatic", m3)
	}
	nav.commitStarting(m3)
	if got, ok := nav.lookupHTML("http://item2.refmedia.localhost/view"); ok || got != "" {
		t.Fatalf("htmlFor was not cleared after leaving LoadHTML page: (%q, %v)", got, ok)
	}
}

func TestWebViewNavStateLoadHTMLSameBaseURL(t *testing.T) {
	const base = "https://reader.example/item"
	const doc1 = "<html>v1</html>"
	const doc2 = "<html>v2</html>"

	t.Run("both NavigationStarting callbacks fire", func(t *testing.T) {
		var nav webViewNavState
		nav.expectHTML(doc1, base)
		nav.expectHTML(doc2, base)

		m1 := nav.matchStarting(base)
		if !m1.programmatic || !m1.matchedHTML {
			t.Fatalf("nav 1 match = %+v, want programmatic+matchedHTML", m1)
		}
		nav.commitStarting(m1)
		if got, ok := nav.lookupHTML(base); !ok || got != doc2 {
			t.Fatalf("after nav 1: lookup = (%q, %v), want %q", got, ok, doc2)
		}

		m2 := nav.matchStarting(base)
		if !m2.programmatic || !m2.matchedHTML {
			t.Fatalf("nav 2 match = %+v, want programmatic+matchedHTML", m2)
		}
		nav.commitStarting(m2)
		if got, ok := nav.lookupHTML(base); !ok || got != doc2 {
			t.Fatalf("after nav 2: lookup = (%q, %v), want %q", got, ok, doc2)
		}
		nav.completedSuccess()

		// Subsequent user click/reload to the same base URL clears htmlFor.
		m3 := nav.matchStarting(base)
		if m3.programmatic || m3.matchedHTML {
			t.Fatalf("subsequent click to same URL: match = %+v, want non-programmatic", m3)
		}
		nav.commitStarting(m3)
		if _, ok := nav.lookupHTML(base); ok {
			t.Fatalf("htmlFor should clear on subsequent navigation to same URL")
		}
	})

	t.Run("coalesced into single NavigationStarting", func(t *testing.T) {
		var nav webViewNavState
		nav.expectHTML(doc1, base)
		nav.expectHTML(doc2, base)

		m := nav.matchStarting(base)
		if !m.programmatic || !m.matchedHTML {
			t.Fatalf("coalesced match = %+v, want programmatic+matchedHTML", m)
		}
		nav.commitStarting(m)
		if got, ok := nav.lookupHTML(base); !ok || got != doc2 {
			t.Fatalf("lookup = (%q, %v), want %q", got, ok, doc2)
		}
		// NavigationCompleted sweeps the coalesced duplicate entry.
		nav.completedSuccess()

		// Later user click to same URL must NOT match a leftover ghost entry.
		mNext := nav.matchStarting(base)
		if mNext.programmatic || mNext.matchedHTML {
			t.Fatalf("post-completion click matched ghost entry: %+v", mNext)
		}
		nav.commitStarting(mNext)
		if _, ok := nav.lookupHTML(base); ok {
			t.Fatalf("htmlFor should clear after post-completion navigation")
		}
	})
}

func TestWebViewNavStateLoadHTMLAboutBlankAndNavigateToString(t *testing.T) {
	var nav webViewNavState

	nav.expectHTML("<html>old</html>", "https://example.com/old")
	nav.expectHTMLString()

	if _, ok := nav.lookupHTML("https://example.com/old"); ok {
		t.Fatalf("expectHTMLString should clear previous htmlFor")
	}

	// Superseded old nav fires first, then NavigateToString's about:blank.
	mOld := nav.matchStarting("https://example.com/old")
	if !mOld.programmatic {
		t.Fatalf("superseded old nav should remain programmatic")
	}
	nav.commitStarting(mOld)

	mBlank := nav.matchStarting("about:blank")
	if !mBlank.programmatic {
		t.Fatalf("NavigateToString about:blank should be programmatic")
	}
	nav.commitStarting(mBlank)
	nav.completedSuccess()

	if m := nav.matchStarting("about:blank"); m.programmatic {
		t.Fatalf("subsequent about:blank should not be programmatic")
	}
}

func TestWebViewNavStateUserClickSecurityBoundary(t *testing.T) {
	var nav webViewNavState

	nav.expectHTML("<html>reader</html>", "https://reader.example/article")

	// User clicks an external link while LoadHTML is pending: must NOT be
	// marked programmatic, and cancelling it must preserve the pending LoadHTML.
	mClick := nav.matchStarting("https://untrusted.example/phish")
	if mClick.programmatic {
		t.Fatalf("user click to unrelated URL wrongly treated as programmatic")
	}
	nav.cancelStarting(mClick)

	if got, ok := nav.lookupHTML("https://reader.example/article"); !ok || got != "<html>reader</html>" {
		t.Fatalf("cancelled user click cleared pending LoadHTML: (%q, %v)", got, ok)
	}

	// Re-entrant LoadHTML inside WillNavigate returning false must survive cancelStarting.
	mReader := nav.matchStarting("https://reader.example/article")
	if !mReader.programmatic || !mReader.matchedHTML {
		t.Fatalf("reader match = %+v, want programmatic+matchedHTML", mReader)
	}
	nav.expectHTML("<html>redirected</html>", "https://reader.example/other")
	nav.cancelStarting(mReader)
	if got, ok := nav.lookupHTML("https://reader.example/other"); !ok || got != "<html>redirected</html>" {
		t.Fatalf("cancelStarting cleared re-entrant LoadHTML: (%q, %v)", got, ok)
	}
}

func TestWebViewNavStateLoadURLOverridesLoadHTMLAndRollback(t *testing.T) {
	var nav webViewNavState

	nav.expectHTML("<html>inline</html>", "https://example.com/")
	tok := nav.expectURL("https://example.com/")
	if _, ok := nav.lookupHTML("https://example.com/"); ok {
		t.Fatalf("LoadURL to same URL should clear inline htmlFor")
	}

	// If WebView2 rejects Navigate with a failed HRESULT, rollback restores
	// the prior LoadHTML document and removes the failed pending entry.
	nav.rollback(tok)
	if got, ok := nav.lookupHTML("https://example.com/"); !ok || got != "<html>inline</html>" {
		t.Fatalf("rollback did not restore htmlFor: (%q, %v)", got, ok)
	}
	m := nav.matchStarting("https://example.com/")
	if !m.programmatic || !m.matchedHTML {
		t.Fatalf("after rollback, original LoadHTML should still match: %+v", m)
	}
}
