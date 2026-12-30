package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// paragraph is a text that wraps at the widths these tests lay it out in.
func paragraph(i int) string {
	return fmt.Sprintf("paragraph %d: %s", i, strings.Repeat("words that wrap ", 12))
}

// remade lays out n paragraphs in a Dynamic that rev makes anew, with
// what each make reads from look, and returns the tester.
func remade(t *testing.T, rev *Signal[int], n int, look func(i int) (string, style.Attr)) *Tester {
	t.Helper()
	tt := NewTester(func() {
		Dynamic(func() {
			_ = rev.Get()
			Column().Style(style.Width(300)).Children(func() {
				for i := range n {
					s, a := look(i)
					Text(s).Style(a)
				}
			})
		})
	}, 800, 4000)
	tt.Frame()
	return tt
}

// remake makes the Dynamic anew and returns how many texts it shaped and
// how many took a retired one's shaping.
func remake(tt *Tester, rev *Signal[int]) (shaped, handed int) {
	before := tt.Stats()
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	after := tt.Stats()
	return after.Shaped - before.Shaped, after.Handed - before.Handed
}

// TestTextHandoffRemade: texts made anew, the same, take what the ones
// they replace shaped and lay out as those did.
func TestTextHandoffRemade(t *testing.T) {
	const n = 40
	rev := NewSignal(0)
	tt := remade(t, rev, n, func(i int) (string, style.Attr) { return paragraph(i), style.FontSize(14) })
	h0 := tt.e.n(tt.find(paragraph(7))).h
	shaped, handed := remake(tt, rev)
	if shaped != 0 || handed < n {
		t.Fatalf("made anew: %d shaped, %d handed of %d", shaped, handed, n)
	}
	id := tt.find(paragraph(7))
	if h := tt.e.n(id).h; h != h0 || h0 == 0 {
		t.Errorf("a paragraph handed on is %v tall, was %v", h, h0)
	}
	if got := tt.e.tcache[id].l.Params.Text; got != paragraph(7) {
		t.Errorf("a paragraph handed on lays out %q", got)
	}
	// Made anew again: the ones that took it hand it on in turn.
	if shaped, handed = remake(tt, rev); shaped != 0 || handed < n {
		t.Fatalf("made anew twice: %d shaped, %d handed", shaped, handed)
	}
}

// TestTextHandoffNotWhenDifferent: a text made anew that lays out
// otherwise — another text, size, weight, family, color, width, or
// wrapping — shapes anew.
func TestTextHandoffNotWhenDifferent(t *testing.T) {
	const n = 20
	cases := []struct {
		name string
		look func(rev, i int) (string, style.Attr)
	}{
		{"text", func(rev, i int) (string, style.Attr) {
			return paragraph(i) + strings.Repeat("!", rev), style.FontSize(14)
		}},
		{"size", func(rev, i int) (string, style.Attr) { return paragraph(i), style.FontSize(14 + float32(rev)) }},
		{"weight", func(rev, i int) (string, style.Attr) {
			return paragraph(i), style.Of(style.FontSize(14), style.FontWeight(400+100*(rev%2)))
		}},
		{"family", func(rev, i int) (string, style.Attr) {
			return paragraph(i), style.Of(style.FontSize(14), style.Font([]string{"system-ui", "monospace"}[rev%2]))
		}},
		{"color", func(rev, i int) (string, style.Attr) {
			return paragraph(i), style.Of(style.FontSize(14), style.TextColor([]style.Color{style.RGB(0, 0, 0), style.RGB(200, 0, 0)}[rev%2]))
		}},
		{"wrapping", func(rev, i int) (string, style.Attr) {
			return paragraph(i), style.Of(style.FontSize(14), style.NoWrap(rev%2 == 1))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rev := NewSignal(0)
			tt := remade(t, rev, n, func(i int) (string, style.Attr) { return c.look(rev.Peek(), i) })
			if shaped, handed := remake(tt, rev); handed != 0 || shaped < n {
				t.Fatalf("made otherwise: %d shaped, %d handed", shaped, handed)
			}
		})
	}
}

// TestTextHandoffNotNarrower: a paragraph made anew in a narrower column
// wraps anew; one that fit on a line still fits.
func TestTextHandoffNotNarrower(t *testing.T) {
	rev := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			w := float32(300 - 100*rev.Get())
			Column().Style(style.Width(w)).Children(func() {
				Text(paragraph(1)).Style(style.FontSize(14))
				Text("short").Style(style.FontSize(14))
			})
		})
	}, 800, 2000)
	tt.Frame()
	h0 := tt.e.n(tt.find(paragraph(1))).h
	shaped, handed := remake(tt, rev)
	if shaped < 1 || handed > 1 {
		t.Fatalf("narrower: %d shaped, %d handed (the short one alone may be)", shaped, handed)
	}
	if h := tt.e.n(tt.find(paragraph(1))).h; h <= h0 {
		t.Errorf("the paragraph is %v tall in a narrower column, was %v", h, h0)
	}
}

// TestTextHandoffForgotten: what was retired is not handed on after the
// frame that freed it (a text made later shapes anew).
func TestTextHandoffForgotten(t *testing.T) {
	show := NewSignal(true)
	tt := NewTester(func() {
		Show(show.Get, func() { Text(paragraph(3)).Style(style.FontSize(14)) })
	}, 800, 600)
	tt.Frame()
	show.Set(false)
	tt.Frame()
	if len(tt.e.handoff) != 0 {
		t.Fatalf("%d texts kept to hand on after the frame", len(tt.e.handoff))
	}
	before := tt.Stats()
	show.Set(true)
	tt.Frame()
	if d := tt.Stats().Handed - before.Handed; d != 0 {
		t.Fatalf("a text shown again later took %d retired shapings", d)
	}
}

// richParagraph is a rich text of runs, one bold, and an element in its
// lines w wide.
func richParagraph(i int, bold int, w float32) {
	RichText(func() {
		Spans([]Span{
			{Text: fmt.Sprintf("rich %d: ", i)},
			{Text: "bold words ", Style: style.FontWeight(bold)},
			{Text: strings.Repeat("plain words wrapping on ", 8)},
		})
		Box().Style(style.Width(w), style.Height(12))
		Spans([]Span{{Text: " and after the box"}})
	}).Style(style.FontSize(14))
}

// TestTextHandoffRich: a rich text made anew, its runs and the elements
// in its lines the same, takes what the one it replaces shaped; a run's
// style or an element's size not the same, it shapes anew.
func TestTextHandoffRich(t *testing.T) {
	const n = 10
	for _, c := range []struct {
		name   string
		bold   func(rev int) int
		box    func(rev int) float32
		handed bool
	}{
		{"same", func(int) int { return 700 }, func(int) float32 { return 20 }, true},
		{"run's style", func(rev int) int { return 700 - 300*(rev%2) }, func(int) float32 { return 20 }, false},
		{"element's size", func(int) int { return 700 }, func(rev int) float32 { return 20 + 30*float32(rev%2) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rev := NewSignal(0)
			tt := NewTester(func() {
				Dynamic(func() {
					r := rev.Get()
					Column().Style(style.Width(300)).Children(func() {
						for i := range n {
							richParagraph(i, c.bold(r), c.box(r))
						}
					})
				})
			}, 800, 4000)
			tt.Frame()
			shaped, handed := remake(tt, rev)
			if c.handed && (handed < n || shaped != 0) {
				t.Fatalf("made anew the same: %d shaped, %d handed", shaped, handed)
			}
			if !c.handed && (handed != 0 || shaped < n) {
				t.Fatalf("made anew otherwise: %d shaped, %d handed", shaped, handed)
			}
		})
	}
}

// TestTextHandoffRichWidths: a rich text made anew in a row, where its
// widths are measured, unwrapped (shaped anew: what the one it replaces
// shaped last is wrapped), takes its wrapped shaping from that one.
func TestTextHandoffRichWidths(t *testing.T) {
	const n = 10
	rev := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			_ = rev.Get()
			Column().Style(style.Width(300)).Children(func() {
				for i := range n {
					Row().Children(func() { richParagraph(i, 700, 20) })
				}
			})
		})
	}, 800, 4000)
	tt.Frame()
	if shaped, handed := remake(tt, rev); shaped > n || handed < n {
		t.Fatalf("made anew in rows: %d shaped, %d handed", shaped, handed)
	}
}
