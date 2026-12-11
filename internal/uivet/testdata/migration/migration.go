package migration

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func badWindow() {
	rev := ui.NewSignal(0)
	_ = mygo.NewWindow(mygo.WindowOptions{
		Content: ui.View(func() {
			c := ui.Current()
			th := *ui.LightTheme()
			c.SetTheme(&th) // want `sets the whole window's theme`
			c.SetTheme(nil) // ok: follows the system
			_ = c.TitleBar().Peek() // want `reads a window metric with Peek`
			_ = c.Size().Peek()     // want `reads a window metric with Peek`
			b := ui.Box()
			_ = b.Bounds() // want `reads Bounds\(\) in a view's body`
			ui.Button("OK").OnClick(func() {
				_ = b.Bounds()          // ok in handler
				_ = c.TitleBar().Peek() // ok in handler
			})
			ui.Dynamic(func() { // want `ui\.Dynamic spans \d+ lines and reads revision counter`
				_ = rev.Get()
				ui.Text("1")
				ui.Text("2")
				ui.Text("3")
				ui.Text("4")
				ui.Text("5")
				ui.Text("6")
				ui.Text("7")
				ui.Text("8")
				ui.Text("9")
				ui.Text("10")
				ui.Text("11")
				ui.Text("12")
				ui.Text("13")
				ui.Text("14")
				ui.Text("15")
				ui.Text("16")
				ui.Text("17")
				ui.Text("18")
				ui.Text("19")
				ui.Text("20")
				ui.Text("21")
				ui.Text("22")
				ui.Text("23")
				ui.Text("24")
				ui.Text("25")
				ui.Text("26")
				ui.Text("27")
				ui.Text("28")
				ui.Text("29")
				ui.Text("30")
				ui.Text("31")
				ui.Text("32")
				ui.Text("33")
				ui.Text("34")
				ui.Text("35")
				ui.Text("36")
				ui.Text("37")
				ui.Text("38")
				ui.Text("39")
				ui.Text("40")
			})
			// Small Dynamic reading rev is fine.
			ui.Dynamic(func() {
				_ = rev.Get()
				ui.Text("small").Style(style.SingleLine(true))
			})
		}),
	})
}
