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
	case "file":
		u.Scheme = scheme
	case "about":
		u.Scheme = scheme
		u.Opaque = strings.ToLower(u.Opaque)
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

const maxPendingNavs = 32

type pendingNav struct {
	uri     string // canonicalWebViewURI of the target (or "about:blank" for NavigateToString)
	hasHTML bool   // started by LoadHTML with a served baseURL
	seq     uint64
}

type navRollbackToken struct {
	seq         uint64
	prevHTML    map[string]string
	prevHTMLURI string
	valid       bool
}

type navStartMatch struct {
	uri          string
	programmatic bool
	matchedHTML  bool
}

// webViewNavState tracks in-flight programmatic navigations (LoadURL /
// LoadHTML) and the current LoadHTML document map without single-boolean
// races when a second navigation supersedes an earlier one before WebView2
// delivers NavigationStarting for the first.
type webViewNavState struct {
	seq       uint64
	pending   []pendingNav
	htmlFor   map[string]string
	htmlURI   string
	activeURI string
	activeSeq uint64
}

func (s *webViewNavState) enqueue(uri string, hasHTML bool) uint64 {
	s.seq++
	if len(s.pending) >= maxPendingNavs {
		copy(s.pending, s.pending[len(s.pending)-maxPendingNavs+1:])
		s.pending = s.pending[:maxPendingNavs-1]
	}
	s.pending = append(s.pending, pendingNav{uri: uri, hasHTML: hasHTML, seq: s.seq})
	return s.seq
}

// expectURL records a programmatic LoadURL navigation to rawWebURI (in the
// webview's URL space) and clears any previous LoadHTML document so the
// real target is not shadowed by stale inline HTML.
func (s *webViewNavState) expectURL(rawWebURI string) navRollbackToken {
	tok := navRollbackToken{prevHTML: s.htmlFor, prevHTMLURI: s.htmlURI}
	key := canonicalWebViewURI(rawWebURI)
	if key == "" {
		return tok
	}
	s.htmlFor = nil
	s.htmlURI = ""
	tok.seq = s.enqueue(key, false)
	tok.valid = true
	return tok
}

// expectHTML registers html to be served at rawWebURI (in the webview's URL
// space) for the programmatic LoadHTML navigation and returns the canonical
// key along with a rollback token if Navigate fails.
func (s *webViewNavState) expectHTML(html, rawWebURI string) (string, navRollbackToken) {
	tok := navRollbackToken{prevHTML: s.htmlFor, prevHTMLURI: s.htmlURI}
	key := canonicalWebViewURI(rawWebURI)
	next := map[string]string{key: html}
	if key != rawWebURI {
		next[rawWebURI] = html
	}
	s.htmlFor = next
	s.htmlURI = key
	if key != "" {
		tok.seq = s.enqueue(key, true)
		tok.valid = true
	}
	return key, tok
}

// expectHTMLString records a programmatic NavigateToString load, which
// WebView2 reports in NavigationStarting as about:blank.
func (s *webViewNavState) expectHTMLString() navRollbackToken {
	tok := navRollbackToken{prevHTML: s.htmlFor, prevHTMLURI: s.htmlURI}
	s.htmlFor = nil
	s.htmlURI = ""
	tok.seq = s.enqueue("about:blank", false)
	tok.valid = true
	return tok
}

// rollback undoes the most recent expect* call when WebView2 rejects
// Navigate / NavigateToString with a failed HRESULT.
func (s *webViewNavState) rollback(tok navRollbackToken) {
	if !tok.valid {
		return
	}
	if n := len(s.pending); n > 0 && s.pending[n-1].seq == tok.seq {
		s.pending[n-1] = pendingNav{}
		s.pending = s.pending[:n-1]
		s.htmlFor = tok.prevHTML
		s.htmlURI = tok.prevHTMLURI
	}
}

// matchStarting checks whether NavigationStarting for rawWebURI corresponds
// to a pending programmatic navigation. Matching at index i consumes entries
// 0..i so any earlier navigation coalesced/dropped by WebView2 cannot linger
// and later match an unrelated user click.
func (s *webViewNavState) matchStarting(rawWebURI string) navStartMatch {
	key := canonicalWebViewURI(rawWebURI)
	m := navStartMatch{uri: key}
	if key == "" {
		return m
	}
	for i, p := range s.pending {
		if p.uri == key {
			m.programmatic = true
			m.matchedHTML = p.hasHTML && p.uri == s.htmlURI && len(s.htmlFor) > 0
			remaining := copy(s.pending, s.pending[i+1:])
			clear(s.pending[remaining:])
			s.pending = s.pending[:remaining]
			return m
		}
	}
	return m
}

// cancelStarting runs when WillNavigate cancels a navigation. It drops the
// registered LoadHTML document only if this cancelled navigation was its
// sole pending target.
func (s *webViewNavState) cancelStarting(m navStartMatch) {
	if m.matchedHTML && s.htmlURI == m.uri && !s.hasPendingHTML() {
		s.htmlFor = nil
		s.htmlURI = ""
	}
}

// commitStarting runs when WillNavigate allows a navigation. It clears the
// LoadHTML document once the webview navigates away, without clearing a
// newly registered LoadHTML whose NavigationStarting has not yet arrived.
func (s *webViewNavState) commitStarting(m navStartMatch) {
	s.activeURI = m.uri
	s.activeSeq = s.seq
	if !m.matchedHTML && !s.hasPendingHTML() {
		s.htmlFor = nil
		s.htmlURI = ""
	}
}

// completedSuccess runs when NavigationCompleted reports success, sweeping
// any duplicate same-URI pending entries that WebView2 coalesced before the
// navigation started while preserving newer or different-URI navigations.
func (s *webViewNavState) completedSuccess() {
	if s.activeURI == "" {
		return
	}
	kept := s.pending[:0]
	for _, p := range s.pending {
		if p.uri == s.activeURI && p.seq <= s.activeSeq {
			continue
		}
		kept = append(kept, p)
	}
	clear(s.pending[len(kept):])
	s.pending = kept
	s.activeURI = ""
	s.activeSeq = 0
}

func (s *webViewNavState) hasPendingHTML() bool {
	if s.htmlURI == "" || len(s.htmlFor) == 0 {
		return false
	}
	for _, p := range s.pending {
		if p.hasHTML && p.uri == s.htmlURI {
			return true
		}
	}
	return false
}

// lookupHTML returns the registered LoadHTML document for uri, if any.
func (s *webViewNavState) lookupHTML(uri string) (string, bool) {
	return lookupHTMLFor(s.htmlFor, uri)
}
