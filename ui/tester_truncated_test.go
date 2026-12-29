package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// TruncatedTexts lists the texts the frame drew cut, and not those that
// fit or are hidden.
func TestTesterTruncatedTexts(t *testing.T) {
	const long = "A label far too long for the room it has"
	const short = "Ok"
	const hidden = "Another label far too long for its room"
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Row().Style(style.Width(s(60))).Children(func() {
				Text(long).Style(style.SingleLine(true))
			})
			Row().Style(style.Width(s(60))).Children(func() {
				Text(short).Style(style.SingleLine(true))
			})
			Row().Style(style.Width(s(60))).Children(func() {
				Text(hidden).Style(style.SingleLine(true)).Hidden(func() bool { return true })
			})
		})
	}, 400, 300)
	tt.Frame()
	got := tt.TruncatedTexts()
	if !slices.Contains(got, long) {
		t.Errorf("TruncatedTexts %q has not the long text", got)
	}
	if slices.Contains(got, short) || slices.Contains(got, hidden) {
		t.Errorf("TruncatedTexts %q has a text that fits or is hidden", got)
	}
}
