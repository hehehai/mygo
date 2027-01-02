package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// A drag of data the system ran ends with the pointer where the system
// says it is: the window heard none of its moves, and the element pressed
// where the drag began neither hovers on nor shows its tooltip there
// (Refto #241).
func TestNativeDragEndRepoints(t *testing.T) {
	th := LightTheme()
	th.TooltipDelay = 300 * time.Millisecond
	cardHover := false
	tt := NewTester(func() {
		Current().SetTheme(th)
		Column().Children(func() {
			Box().Style(style.Width(100), style.Height(50)).Tooltip("the card").OnHover(func(in bool) { cardHover = in }).
				DragData(transfer.TextData("card"), transfer.DragOptions{})
			Box().Style(style.Width(100), style.Height(50)).Tooltip("the field")
		})
	}, 200, 200)
	drag := func(r transfer.Result) {
		t.Helper()
		tt.Press(Point{10, 10}, 0)
		tt.MoveTo(Point{20, 20})
		if tt.DataDrag() == nil {
			t.Fatal("the native drag did not start")
		}
		tt.FinishDataDrag(r)
		tt.Advance(time.Second)
	}
	// Dropped on the field, where the pointer rests.
	tt.SetSystemPointer(Point{20, 70}, true)
	drag(transfer.Result{Operation: transfer.Copy})
	if cardHover || tt.HasText("the card") {
		t.Fatalf("the card hovers (%v) or shows its tooltip where the drag began", cardHover)
	}
	if !tt.HasText("the field") {
		t.Fatal("the field the pointer rests on shows no tooltip")
	}
	// Let go out of the window: nothing hovers.
	tt.MoveTo(Point{150, 150})
	tt.Advance(time.Second)
	tt.SetSystemPointer(Point{-40, 300}, false)
	drag(transfer.Result{Canceled: true})
	if cardHover || tt.HasText("the card") || tt.HasText("the field") {
		t.Fatalf("out of the window, the card hovers (%v) or a tooltip shows", cardHover)
	}
}
