package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestThemeScopeNoBackgroundAndTransparentLayout(t *testing.T) {
	parentBG := style.RGB(235, 238, 242)
	scopeAccent := style.RGB(20, 140, 90)
	scoped := *LightTheme()
	scoped.Background = style.RGB(255, 255, 255) // must NOT be painted by ThemeScope
	scoped.Accent = scopeAccent

	var swatch, a, b Element
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(parentBG), style.Padding(10), style.Gap(10)).Children(func() {
			a = Box().Style(style.Width(40), style.Height(40))
			ThemeScope(&scoped, func() {
				// Direct flex child of Row (not wrapped in a vertical Column!).
				b = Box().Style(style.Width(40), style.Height(40))
				swatch = Box().Style(style.Width(40), style.Height(40), style.Background(style.Palette.Accent))
			})
		})
	}, 220, 80)
	defer tt.Close()

	// Layout transparency: b sits horizontally beside a in the parent Row.
	ra, rb, rs := a.Bounds(), b.Bounds(), swatch.Bounds()
	if rb.X <= ra.X || rb.Y != ra.Y {
		t.Fatalf("ThemeScope wrapped children in a layout box: a=%v b=%v", ra, rb)
	}
	if rs.X <= rb.X || rs.Y != rb.Y {
		t.Fatalf("ThemeScope did not keep siblings in Row: b=%v swatch=%v", rb, rs)
	}

	// No background painted: pixel inside b (transparent box) shows parentBG, NOT scoped.Background (white).
	img := tt.Image()
	gotBG := img.RGBAAt(int(rb.X+rb.W/2), int(rb.Y+rb.H/2))
	if gotBG.R != parentBG.R || gotBG.G != parentBG.G || gotBG.B != parentBG.B {
		t.Fatalf("ThemeScope painted background %v, want parent %v", gotBG, parentBG)
	}

	// Palette.Accent resolves in the scoped theme.
	gotAcc := img.RGBAAt(int(rs.X+rs.W/2), int(rs.Y+rs.H/2))
	if gotAcc.R != scopeAccent.R || gotAcc.G != scopeAccent.G || gotAcc.B != scopeAccent.B {
		t.Fatalf("ThemeScope Palette.Accent = %v, want %v", gotAcc, scopeAccent)
	}
}

func TestSidebarItemIconColorAndAccentFill(t *testing.T) {
	icon := MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><rect width="16" height="16" fill="currentColor"/></svg>`))
	customIcon := style.RGB(200, 40, 40)
	accentFill := style.RGB(10, 117, 105)
	th := *LightTheme()
	th.Accent = style.RGB(13, 147, 132)
	th.SetAccentFill(accentFill)

	sel := NewSignal("a")
	var sb, itemA, itemB Element
	tt := NewTester(func() {
		Current().SetTheme(&th)
		sb = Sidebar(sel, func() {
			itemA = SidebarItem("a", icon, "Inbox")
			itemB = SidebarItem("b", icon, "Sent").IconColor(customIcon)
		}).Style(style.Width(200), style.Height(120))
	}, 220, 140)
	defer tt.Close()

	// Focus the sidebar so chosen itemA paints with Accent + AccentText -> AccentFill.
	sb.Focus()
	tt.Frame()
	ra := itemA.Bounds()
	img := tt.Image()
	// Right edge of chosen itemA shows AccentFill background.
	gotFill := img.RGBAAt(int(ra.X+ra.W-4), int(ra.Y+ra.H/2))
	if gotFill.R != accentFill.R || gotFill.G != accentFill.G || gotFill.B != accentFill.B {
		t.Fatalf("focused SidebarItem background = %v, want AccentFill %v", gotFill, accentFill)
	}

	// itemB's icon uses customIcon (not Accent).
	rb := itemB.Bounds()
	// Icon sits at padding-left (8) + 8 = 16px from itemB's left edge.
	gotIcon := img.RGBAAt(int(rb.X+14), int(rb.Y+rb.H/2))
	if gotIcon.R != customIcon.R || gotIcon.G != customIcon.G || gotIcon.B != customIcon.B {
		t.Fatalf("SidebarItem.IconColor pixel = %v, want %v", gotIcon, customIcon)
	}
}
