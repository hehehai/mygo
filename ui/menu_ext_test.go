package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestMenuExtensions(t *testing.T) {
	t.Cleanup(func() { SetMenuLabels(nil) })
	SetMenuLabels(func(s string) string { return "[" + s + "]" })

	var box Element
	var clicked string
	tt := NewTester(func() {
		box = Box().Style(style.Width(100), style.Height(100)).ContextMenu(func(m *Menu) {
			m.Separator() // leading separator removed
			m.Item("Open").OnClick(func() { clicked = "open" })
			m.Separator()
			m.Separator() // consecutive separator collapsed
			m.Submenu("Empty", func(sub *Menu) {
				sub.Separator()
			}) // empty submenu removed
			m.Submenu("More", func(sub *Menu) {
				sub.Item("Info").Disabled(true)
			})
			m.Separator() // trailing separator removed
		})
	}, 200, 200)

	box.OpenContextMenu(Point{X: 20, Y: 20})
	tree := tt.MenuTree()
	if len(tree) != 3 {
		t.Fatalf("MenuTree len = %d, want 3: %+v", len(tree), tree)
	}
	if tree[0].Label != "[Open]" || !tree[1].Separator || tree[2].Label != "[More]" {
		t.Fatalf("unexpected MenuTree: %+v", tree)
	}
	if len(tree[2].Submenu) != 1 || tree[2].Submenu[0].Label != "[Info]" || !tree[2].Submenu[0].Disabled {
		t.Fatalf("unexpected submenu: %+v", tree[2].Submenu)
	}
	_ = clicked
}

func TestMenuItemCommand(t *testing.T) {
	val := NewSignal("hello")
	var inp Element
	tt := NewTester(func() {
		inp = TextInput(val).Style(style.Width(160)).ContextMenu(func(m *Menu) {
			m.Item("Select All").Command("selectAll")
			m.Item("Copy").Command("copy")
		})
	}, 300, 100)
	inp.OpenContextMenu(Point{X: 10, Y: 10})
	tree := tt.MenuTree()
	if len(tree) != 2 {
		t.Fatalf("MenuTree = %+v", tree)
	}
	if tree[0].Disabled {
		t.Error("Select All should be enabled on non-empty TextInput")
	}
	if !tree[1].Disabled {
		t.Error("Copy should be disabled with empty selection")
	}
}
