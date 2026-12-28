package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestSidebarExtendsChoiceAndExpandable(t *testing.T) {
	sel := NewSignal("a")
	open := NewSignal(false)
	var cmdClicks int

	tt := NewTester(func() {
		Sidebar(sel, func() {
			SidebarItem("a", nil, "Folder A").Expandable(open).OnExpand(func(o bool) {
				open.Set(o)
			})
			SidebarItem("b", nil, "Folder B").ExtendsChoice().OnClick(func() {
				if Current().Modifiers()&Cmd != 0 {
					cmdClicks++
				}
			})
		}).Style(style.Width(200), style.Height(200))
	}, 300, 250)

	// Cmd-click on ExtendsChoice item does not change sidebar selection.
	bRect, ok := tt.Find("Folder B")
	if !ok {
		t.Fatal("Folder B not found")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(bRect.X + 10), Y: float64(bRect.Y + bRect.H/2), Mods: platform.Modifiers(Cmd)})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(bRect.X + 10), Y: float64(bRect.Y + bRect.H/2), Mods: platform.Modifiers(Cmd)})
	if sel.Peek() != "a" || cmdClicks != 1 {
		t.Fatalf("Cmd-click ExtendsChoice: sel=%q cmdClicks=%d, want a / 1", sel.Peek(), cmdClicks)
	}

	// Clear Cmd modifier before plain click.
	tt.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: 0})
	// Plain click selects Folder B.
	if err := tt.Click("Folder B"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != "b" {
		t.Fatalf("plain click: sel=%q, want b", sel.Peek())
	}

	// Expandable + OnExpand via assistive technology.
	tt.AccessibilityOn()
	info, ok := tt.AccessByRole(RoleTreeItem, "Folder A")
	if !ok || !info.Expandable || info.Expanded {
		t.Fatalf("Folder A access info = %+v (ok=%v)", info, ok)
	}
	tree := tt.accessTree()
	var id uint64
	for _, n := range tree.Nodes {
		if n.Label == "Folder A" {
			id = n.ID
			break
		}
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: id, Action: platform.AccessExpand})
	if !open.Peek() {
		t.Fatal("OnExpand(true) did not open Folder A")
	}
	info, _ = tt.AccessByRole(RoleTreeItem, "Folder A")
	if !info.Expanded {
		t.Fatal("Folder A not reported expanded after OnExpand")
	}
}
