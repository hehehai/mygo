package markdown

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestHighlightsAndSelectionRange(t *testing.T) {
	src := "Hello world, this is marked text.\n\nSecond paragraph here."
	idx := strings.Index(src, "marked")
	hls := ui.NewSignalFunc([]Highlight{{Start: idx, End: idx + len("marked"), Color: style.RGBA(255, 230, 0, 0.5)}}, slices.Equal)

	var view *ViewElement
	var extraMenuClicked bool
	tt := ui.NewTester(func() {
		view = View(src, &Options{
			Highlights: hls.Get,
			ContextMenu: func(m *ui.Menu) {
				m.Item("Highlight").OnClick(func() { extraMenuClicked = true })
			},
		})
	}, 600, 400)

	// Verify span split at highlight boundary.
	r := view.st.root.kids.Peek()[0]
	foundHL := false
	for _, sp := range r.para.spans {
		if sp.Text == "marked" && sp.Style != (style.Attr{}) {
			foundHL = true
		}
	}
	if !foundHL {
		t.Fatalf("highlight span not found in %+v", r.para.spans)
	}

	// Click inside paragraph reports ClickedAt source byte offset.
	rect, ok := tt.Find("Hello world, this is marked text.")
	if !ok {
		t.Fatal("paragraph text not found")
	}
	tt.ClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	if off, ok := view.ClickedAt(); !ok || off < 0 || off >= len("Hello world, this is marked text.") {
		t.Fatalf("ClickedAt after click = (%d, %v)", off, ok)
	}
	// Select all and check SelectionRange.
	tt.Key(ui.Cmd, ui.KeyA)
	a, b, ok := view.SelectionRange()
	if !ok || a != 0 || b < len("Hello world") {
		t.Fatalf("SelectionRange = (%d, %d, %v)", a, b, ok)
	}
	if view.TextSelecting() {
		t.Fatal("TextSelecting should be false when not dragging")
	}

	// ScrollToSource should not panic.
	view.ScrollToSource(strings.Index(src, "Second"))

	// ContextMenu appends app item after Copy as Markdown.
	tt.RightClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	menu := tt.Menu()
	if !slices.Contains(menu, "Copy as Markdown") || !slices.Contains(menu, "Highlight") {
		t.Fatalf("ContextMenu = %q", menu)
	}
	if err := tt.ChooseMenuItem("Highlight"); err != nil {
		t.Fatal(err)
	}
	if !extraMenuClicked {
		t.Fatal("Options.ContextMenu item did not fire")
	}

	// Clearing highlights reactively removes highlight spans.
	hls.Set(nil)
	tt.Frame()
	for _, sp := range r.para.spans {
		if sp.Text == "marked" {
			t.Fatalf("highlight span was not merged back after clearing: %+v", r.para.spans)
		}
	}
}
