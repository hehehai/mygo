package markdown

import (
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Highlight colors bytes [Start, End) of the Markdown source behind its
// text. A later highlight covers an earlier one where they overlap. Code
// blocks keep their own background.
type Highlight struct {
	Start, End int
	Color      style.Color
}

func (sb *spanBuilder) hlCut(src, end int) int {
	cut := end
	for _, h := range sb.hl {
		if h.Start > src && h.Start < cut {
			cut = h.Start
		}
		if h.End > src && h.End < cut {
			cut = h.End
		}
	}
	return cut
}

func (sb *spanBuilder) hlAt(src, end int) (style.Color, bool) {
	var c style.Color
	ok := false
	for _, h := range sb.hl {
		if h.Start <= src && src < h.End || src < h.Start && h.Start < end {
			c, ok = h.Color, true
		}
	}
	return c, ok && c.A > 0
}

func (sb *spanBuilder) addWithHL(text string, src, end int, exact bool, s spanStyle, alpha float32) {
	if len(sb.hl) == 0 || !exact {
		sb.addSpan(text, src, end, exact, s, alpha)
		return
	}
	for len(text) > 0 {
		cut := sb.hlCut(src, src+len(text))
		n := cut - src
		if n <= 0 || n > len(text) {
			n = len(text)
		}
		for n < len(text) && !utf8.RuneStart(text[n]) {
			n++
		}
		sb.addSpan(text[:n], src, src+n, exact, s, alpha)
		text, src = text[n:], src+n
	}
}

// SelectionRange returns the source byte range [start, end) of the view's
// current text selection, or ok=false when nothing is selected.
func (v *ViewElement) SelectionRange() (start, end int, ok bool) {
	if v == nil || v.st == nil || v.st.doc == nil {
		return 0, 0, false
	}
	parts := v.Element.SelectedTexts()
	if len(parts) == 0 {
		return 0, 0, false
	}
	first, last := parts[0], parts[len(parts)-1]
	fi, ok1 := v.st.elem(first.Element.ID())
	li, ok2 := v.st.elem(last.Element.ID())
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	a := v.st.srcAt(fi, first.Start, false)
	b := v.st.srcAt(li, last.End, true)
	if b < a {
		a, b = b, a
	}
	return a, b, b > a
}

// ClickedAt returns the source byte offset of a click (without selecting)
// inside the Markdown view, or ok=false when no click occurred.
func (v *ViewElement) ClickedAt() (int, bool) {
	if v == nil || v.st == nil || v.st.doc == nil {
		return 0, false
	}
	p, ok := v.Element.TextClicked()
	if !ok {
		return 0, false
	}
	inf, ok := v.st.elem(p.Element.ID())
	if !ok {
		return 0, false
	}
	return v.st.srcAt(inf, p.Start, false), true
}

// TextSelecting reports whether the pointer is currently dragging a text
// selection inside the view.
func (v *ViewElement) TextSelecting() bool {
	if v == nil {
		return false
	}
	return v.Element.Selecting()
}

// ScrollToSource scrolls the view to the block containing source byte at.
func (v *ViewElement) ScrollToSource(at int) {
	if v == nil || v.st == nil || v.st.doc == nil {
		return
	}
	d := v.st.doc
	for _, note := range v.st.elems {
		if note.row == nil || note.row.pass != v.st.pass {
			continue
		}
		b := d.Block(note.row.i)
		if at >= b.Start && at <= b.End && note.el.Valid() {
			note.el.ScrollIntoView(ui.ScrollIntoViewOptions{})
			return
		}
	}
}
