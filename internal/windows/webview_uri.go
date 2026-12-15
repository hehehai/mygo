package windows

// This file has no build constraint: WebView2 URI normalization for
// LoadHTML document matching is plain Go, tested on every platform.

import (
	"net/url"
	"strings"
)

// canonicalWebViewURI normalizes a URL to match the request URI Chromium
// delivers to WebView2's WebResourceRequested callback and matches against
// AddWebResourceRequestedFilter:
//   - fragments (#...) are stripped,
//   - for http and https URLs, scheme and host are lowercased, default ports
//     (:80 for http, :443 for https) are stripped, an empty path becomes "/",
//     and the path uses canonical escaping (EscapedPath),
//   - RawQuery and non-http(s) schemes (such as about:blank or custom schemes
//     that were not rewritten by schemehost) keep their existing form.
func canonicalWebViewURI(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.RawFragment = ""
	switch scheme := strings.ToLower(u.Scheme); scheme {
	case "http", "https":
		u.Scheme = scheme
		u.Host = strings.ToLower(u.Host)
		if port := u.Port(); (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
			u.Host = strings.TrimSuffix(u.Host, ":"+port)
		}
		if u.Path == "" {
			u.Path = "/"
			u.RawPath = ""
		}
	}
	return u.String()
}

// lookupHTMLFor returns the LoadHTML document registered for uri, checking
// its canonical form first and falling back to the raw URI string.
func lookupHTMLFor(htmlFor map[string]string, uri string) (string, bool) {
	if len(htmlFor) == 0 {
		return "", false
	}
	if html, ok := htmlFor[canonicalWebViewURI(uri)]; ok {
		return html, true
	}
	html, ok := htmlFor[uri]
	return html, ok
}
