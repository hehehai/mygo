package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestThemeRadii checks that DialogRadius, PopupRadius, ToastRadius and
// TooltipRadius override the corner radii of dialogs, popovers, drawn
// menus, toasts and tooltips, and that leaving them zero keeps the 1.0
// defaults.
func TestThemeRadii(t *testing.T) {
	th := LightTheme()
	th.DialogRadius = 20
	th.PopupRadius = 14
	th.ToastRadius = 16
	th.TooltipRadius = 9
	th.TooltipDelay = -1

	openDialog := NewSignal(true)
	openPop := NewSignal(true)
	var dialogPanel, popPanel Element
	var ctx *Context

	tt := NewTester(func() {
		ctx = Current()
		ctx.SetTheme(th)
		anchor := Button("Anchor").Tooltip("Tip")
		Popover(anchor, openPop, func(panel Element) {
			popPanel = panel
			Text("Pop")
		})
		Dialog(openDialog, func(panel Element) {
			dialogPanel = panel
			Text("Dlg")
		})
	}, 400, 300)

	if got := tt.e.style(dialogPanel.id).Radius; got != 20 {
		t.Errorf("Dialog radius = %v, want 20", got)
	}
	if got := tt.e.style(popPanel.id).Radius; got != 14 {
		t.Errorf("Popover radius = %v, want 14", got)
	}
	if got := th.popupItemRadius(4, 5); got != 10 {
		t.Errorf("popupItemRadius(4, 5) = %v, want 10 (concentric with PopupRadius=14)", got)
	}

	// Default toast picks up ToastRadius.
	openDialog.Set(false)
	openPop.Set(false)
	ctx.Toast("Saved")
	tt.Advance(16 * time.Millisecond)
	toastID := tt.find("Saved")
	if toastID == 0 {
		t.Fatal("toast not found")
	}
	if got := tt.e.style(toastID).Radius; got != 16 {
		t.Errorf("Toast radius = %v, want 16", got)
	}

	// Tooltip picks up TooltipRadius.
	anchorID := tt.find("Anchor")
	r := tt.e.absRect(anchorID)
	tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
	tt.Advance(16 * time.Millisecond)
	tipID := tt.find("Tip")
	if tipID == 0 {
		t.Fatal("tooltip not found")
	}
	if tt.e.n(tipID).kind == kindText {
		tipID = tt.e.n(tipID).parent
	}
	if got := tt.e.style(tipID).Radius; got != 9 {
		t.Errorf("Tooltip radius = %v, want 9", got)
	}

	// Zero fields preserve 1.0 defaults.
	def := LightTheme()
	if def.dialogRadius() != 12 || def.popupRadius() != 8 || def.popupItemRadius(4, 5) != 5 || def.toastRadius() != 8 || def.tooltipRadius() != 5 {
		t.Errorf("default radii = (%v, %v, %v, %v, %v), want (12, 8, 5, 8, 5)",
			def.dialogRadius(), def.popupRadius(), def.popupItemRadius(4, 5), def.toastRadius(), def.tooltipRadius())
	}
}

// TestThemeTitleWeight checks that Theme.TitleWeight overrides widget
// title weights (SidebarSection, Fieldset, AlertDialog, chosen Tab) and
// that zero keeps each widget's default weight.
func TestThemeTitleWeight(t *testing.T) {
	th := LightTheme()
	th.TitleWeight = style.Regular

	openAlert := NewSignal(true)
	tabSel := NewSignal(0)

	tt := NewTester(func() {
		Current().SetTheme(th)
		Column().Children(func() {
			Sidebar(NewSignal("a"), func() {
				SidebarSection("Section", nil, func() {
					SidebarItem("a", nil, "Item")
				})
			})
			Fieldset("Legend", func() {
				Text("body")
			})
			Tabs(tabSel, "First", "Second")
			AlertDialog(openAlert, "Confirm", "Proceed?", AlertButton{Label: "OK"})
		})
	}, 400, 400)

	findText := func(want string) nodeID {
		var found nodeID
		var walk func(nodeID)
		walk = func(id nodeID) {
			if found != 0 {
				return
			}
			n := tt.e.n(id)
			if n.kind == kindText && tt.e.texts[id] == want {
				found = id
				return
			}
			for c := n.first; c != 0; c = tt.e.n(c).next {
				walk(c)
			}
		}
		walk(tt.e.root)
		for _, l := range tt.e.layers {
			walk(l.root)
		}
		return found
	}

	for name, id := range map[string]nodeID{
		"SidebarSection": findText("Section"),
		"Fieldset":       findText("Legend"),
		"AlertDialog":    findText("Confirm"),
		"ChosenTab":      tt.find("First"),
	} {
		if id == 0 {
			t.Fatalf("%s node not found", name)
		}
		if got := tt.e.style(id).FontWeight; got != style.Regular {
			t.Errorf("%s FontWeight = %v, want %v", name, got, style.Regular)
		}
	}

	// Zero TitleWeight preserves widget defaults.
	def := LightTheme()
	if def.titleWeight(style.Semibold) != style.Semibold || def.titleWeight(style.Bold) != style.Bold {
		t.Errorf("zero TitleWeight did not preserve defaults")
	}
}
