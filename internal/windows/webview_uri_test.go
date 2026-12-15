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
