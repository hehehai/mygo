package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// P0-2: Right-click (Button == 1) must notify OnPointer(PointerPress) before
// opening ContextMenu so canvases/tables/players can pre-select or record
// coordinates, and must not leave pressed capture stuck once the menu opens.
func TestRightClickOnPointerBeforeContextMenu(t *testing.T) {
	t.Run("same element preselects before menu builds", func(t *testing.T) {
		var order []string
		selected := false
		menuSawSelected := false
		clicked := 0
		var pressedEv PointerEvent

		tt := NewTester(func() {
			Box().Style(style.Width(120), style.Height(80)).
				OnClick(func() { clicked++ }).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerPress {
						order = append(order, "pointer")
						pressedEv = ev
						if ev.Button == 1 {
							selected = true
						}
					}
				}).
				ContextMenu(func(m *Menu) {
					order = append(order, "menu")
					menuSawSelected = selected
					m.Item("Inspect")
				})
		}, 200, 200)

		tt.PressButton(Point{40, 40}, 1, 1)
		if len(order) != 2 || order[0] != "pointer" || order[1] != "menu" {
			t.Fatalf("dispatch order = %v, want [pointer menu]", order)
		}
		if pressedEv.Button != 1 || pressedEv.Clicks != 1 {
			t.Fatalf("PointerPress = %+v, want Button=1 Clicks=1", pressedEv)
		}
		if !menuSawSelected {
			t.Fatal("ContextMenu did not see state updated by OnPointer(PointerPress)")
		}
		if tt.e.pressed != 0 {
			t.Fatalf("engine.pressed = %d after ContextMenu opened, want 0", tt.e.pressed)
		}
		tt.ReleaseButton(Point{40, 40}, 1)
		if clicked != 0 {
			t.Fatalf("OnClick fired %d times on right-click release, want 0", clicked)
		}
	})

	t.Run("child click notifies parent OnPointer before ContextMenu", func(t *testing.T) {
		var order []string
		tt := NewTester(func() {
			Box().Style(style.Width(160), style.Height(100), style.Padding(10)).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerPress && ev.Button == 1 {
						order = append(order, "parent-pointer")
					}
				}).
				ContextMenu(func(m *Menu) {
					order = append(order, "parent-menu")
					m.Item("Open")
				}).
				Children(func() {
					Button("Child").Style(style.Width(80), style.Height(30))
				})
		}, 200, 200)

		r, ok := tt.Find("Child")
		if !ok {
			t.Fatal("missing Child")
		}
		tt.PressButton(r.Center(), 1, 1)
		if len(order) != 2 || order[0] != "parent-pointer" || order[1] != "parent-menu" {
			t.Fatalf("order = %v, want [parent-pointer parent-menu]", order)
		}
		if tt.e.pressed != 0 {
			t.Fatalf("engine.pressed = %d, want 0", tt.e.pressed)
		}
	})

	t.Run("disabled element fires neither OnPointer nor ContextMenu", func(t *testing.T) {
		hits := 0
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(100)).Disabled(true).
				OnPointer(func(PointerEvent) { hits++ }).
				ContextMenu(func(m *Menu) { hits++; m.Item("Nope") })
		}, 200, 200)
		tt.PressButton(Point{50, 50}, 1, 1)
		if hits != 0 {
			t.Fatalf("disabled element fired %d handlers, want 0", hits)
		}
	})

	t.Run("Dynamic rebuild in OnPointer still opens ContextMenu", func(t *testing.T) {
		for _, drawn := range []bool{false, true} {
			name := "SystemMenus"
			if drawn {
				name = "PopoverMenus"
			}
			t.Run(name, func(t *testing.T) {
				selected := NewSignal(false)
				var order []string
				menuSawSelected := false
				chosen := ""

				tt := NewTester(func() {
					if drawn {
						Current().SetMenuPresentation(PopoverMenus)
					}
					Box().Style(fill).Children(func() {
						Dynamic(func() {
							isSel := selected.Get()
							label := "Card"
							if isSel {
								label = "Card Selected"
							}
							Box().Style(
								style.Position(style.Absolute), style.Left(20), style.Top(20),
								style.Width(120), style.Height(80),
							).OnPointer(func(ev PointerEvent) {
								if ev.Kind == PointerPress && ev.Button == 1 {
									order = append(order, "pointer")
									selected.Set(true)
								}
							}).ContextMenu(func(m *Menu) {
								order = append(order, "menu")
								menuSawSelected = selected.Peek()
								m.Item("Open Card").OnClick(func() { chosen = "Open Card" })
							}).Children(func() {
								Text(label)
							})
						})
					})
				}, 300, 240)

				// Right-click press + release (Windows WM_RBUTTONDOWN -> WM_RBUTTONUP).
				at := Point{60, 50}
				tt.PressButton(at, 1, 1)
				if len(order) != 2 || order[0] != "pointer" || order[1] != "menu" {
					t.Fatalf("order = %v, want [pointer menu]", order)
				}
				if !menuSawSelected {
					t.Fatal("ContextMenu did not see signal updated by OnPointer before Dynamic rebuild")
				}
				if tt.e.pressed != 0 {
					t.Fatalf("engine.pressed = %d after ContextMenu opened, want 0", tt.e.pressed)
				}

				tt.ReleaseButton(at, 1)
				tt.Frame()

				if drawn {
					if tt.SystemMenu() != nil {
						t.Fatal("PopoverMenus unexpectedly opened system menu")
					}
					if !tt.HasText("Open Card") {
						t.Fatalf("PopoverMenus context menu missing or closed after WM_RBUTTONUP; texts=%q", tt.Texts())
					}
					tt.Click("Open Card")
					if chosen != "Open Card" {
						t.Fatalf("chosen = %q, want %q", chosen, "Open Card")
					}
					if tt.HasText("Open Card") {
						t.Fatal("PopoverMenus context menu did not close after choosing item")
					}
				} else {
					if tt.SystemMenu() == nil {
						t.Fatal("SystemMenus context menu was lost after Dynamic rebuild")
					}
				}
			})
		}
	})
}

// P0-3a: Covers of a posed/scaled WebView must use each cover's own shownBox
// in window coordinates rather than multiplying top-level layers and sibling
// overlays by the WebView's Pose.
func TestWebViewPosedCoversNotDistortedByWebViewPose(t *testing.T) {
	page := newTestWebView()
	popOpen := NewSignal(true)
	tt := NewTester(func() {
		Box().Style(fill).Children(func() {
			anchor := Button("Anchor").Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(80), style.Height(20))
			PopoverBase(anchor, popOpen, func(panel Element) {
				panel.Style(style.Width(120), style.Height(80), style.Background(style.RGB(240, 240, 240)))
				Text("Pop")
			}, Placement{Side: SideBottom, Align: style.Start, Offset: 0})

			// WebView inside a container scaled 0.5x about top-left (0, 0).
			// Layout box (0, 0, 400, 300) -> shownBox (0, 0, 200, 150).
			Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(400), style.Height(300),
				style.Pose(style.Transform{Scale: 0.5, OriginX: style.Frac(0), OriginY: style.Frac(0)}),
			).Children(func() {
				WebView(page).Style(fill)
			})

			// Sibling overlay with its OWN pose: layout at (100, 50, 40, 40),
			// translated +40 on X -> shown at (140, 50, 40, 40).
			Box().Style(
				style.Position(style.Absolute), style.Left(100), style.Top(50), style.Width(40), style.Height(40),
				style.Background(style.RGB(20, 20, 20)),
				style.Pose(style.Transform{X: 40}),
			)
		})
	}, 400, 300)

	// Popover sits at (10, 30, 120, 80) in window space (not scaled by 0.5x!).
	// Point (90, 90) is inside (10..130, 30..110), whereas if distorted by 0.5x
	// the popover cover would shrink to (5..65, 15..55) and leak (90, 90)!
	if got := webViewAt(tt, Point{90, 90}); got != nil {
		p, _ := webPlaced(tt, page)
		t.Fatalf("popover cover was distorted by WebView pose: webViewAt(90,90) = %v (covers=%+v)", got, p.Covers)
	}
	// Sibling posed box is at (140..180, 50..90), NOT at its unposed (100..140, 50..90).
	if got := webViewAt(tt, Point{160, 70}); got != nil {
		p, _ := webPlaced(tt, page)
		t.Fatalf("posed sibling cover missed its shownBox: webViewAt(160,70) = %v (covers=%+v)", got, p.Covers)
	}
	// Uncovered region of the scaled WebView (e.g. (185, 130)) still hits the page.
	if got := webViewAt(tt, Point{185, 130}); got != page.n {
		p, _ := webPlaced(tt, page)
		t.Fatalf("webViewAt(185,130) = %v, want web view (frame=%+v covers=%+v)", got, p.Frame, p.Covers)
	}
}

// P0-3b: ScrollView (even without OnScroll), non-PassThrough visible overlay
// panels (background/border/OnPressOutside/ContextMenu), and layerSwallow
// layers must cover an underlying WebView while transparent wrappers and
// PassThrough/IgnoreInput elements still let pointers reach the WebView.
func TestWebViewCoversScrollViewAndOverlayPanels(t *testing.T) {
	page := newTestWebView()
	swallowOpen := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(fill).Children(func() {
			WebView(page).Style(fill)
		})
		// Non-modal Overlay with:
		// 1) ScrollView drawer at left (0..100, 0..300) with no OnScroll
		// 2) Visible-background panel at (120..200, 20..80)
		// 3) OnPressOutside transparent panel at (120..200, 100..160)
		// 4) ContextMenu transparent panel at (120..200, 180..240)
		// 5) Transparent non-interactive wrapper at (220..380, 0..300)
		Overlay(func() {
			ScrollView().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(100), style.Height(300)).Children(func() {
				Box().Style(style.Width(100), style.Height(600), style.NoShrink(true))
			})
			Column().Style(style.Position(style.Absolute), style.Left(120), style.Top(20), style.Width(80), style.Height(60),
				style.Background(style.Palette.Surface))
			Box().Style(style.Position(style.Absolute), style.Left(120), style.Top(100), style.Width(80), style.Height(60)).
				OnPressOutside(func() {})
			Box().Style(style.Position(style.Absolute), style.Left(120), style.Top(180), style.Width(80), style.Height(60)).
				ContextMenu(func(m *Menu) { m.Item("A") })
			// Transparent wrapper with no background/border/handlers must NOT cover WebView.
			Box().Style(style.Position(style.Absolute), style.Left(220), style.Top(0), style.Width(160), style.Height(300))
			// Visible panel with PassThrough(true) must NOT cover WebView.
			Box().Style(style.Position(style.Absolute), style.Left(240), style.Top(20), style.Width(100), style.Height(60),
				style.Background(style.RGB(10, 20, 30))).PassThrough(true)
		})
		Show(swallowOpen, func() {
			c := cur()
			l := &layer{flags: layerFill | layerOutside | layerSwallow, dismiss: func() { swallowOpen.Set(false) }}
			c.showLayer(func() bool { return true }, l, func(Element) {
				Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(50), style.Height(50))
			})
		})
	}, 400, 300)

	if got := webViewAt(tt, Point{50, 150}); got != nil {
		t.Fatalf("ScrollView drawer leaked pointer to WebView: %v", got)
	}
	if got := webViewAt(tt, Point{160, 50}); got != nil {
		t.Fatalf("visible-background overlay panel leaked pointer to WebView: %v", got)
	}
	if got := webViewAt(tt, Point{160, 130}); got != nil {
		t.Fatalf("OnPressOutside panel leaked pointer to WebView: %v", got)
	}
	if got := webViewAt(tt, Point{160, 210}); got != nil {
		t.Fatalf("ContextMenu panel leaked pointer to WebView: %v", got)
	}
	if got := webViewAt(tt, Point{300, 150}); got != page.n {
		t.Fatalf("transparent overlay wrapper blocked WebView at (300,150): %v", got)
	}
	if got := webViewAt(tt, Point{290, 50}); got != page.n {
		t.Fatalf("PassThrough(true) panel blocked WebView at (290,50): %v", got)
	}

	// Opening a layerSwallow layer covers the entire WebView clip.
	swallowOpen.Set(true)
	tt.Frame()
	if got := webViewAt(tt, Point{300, 150}); got != nil {
		t.Fatalf("layerSwallow did not cover WebView at (300,150): %v", got)
	}
}

// P0-4: OnPinch locks its target on GestureBegan so shrinking or moving out
// from under the pointer still delivers GestureChanged and GestureEnded, and
// syncs ev.Mods so Context.Modifiers() reads current modifiers (Shift+Pinch).
func TestOnPinchLocksTargetAndSyncsModifiers(t *testing.T) {
	boxSize := NewSignal[float32](120)
	var firstPhases []GesturePhase
	var firstMods []Modifiers
	secondHits := 0

	tt := NewTester(func() {
		c := Current()
		Box().Style(fill).OnPinch(func(Pinch) {
			secondHits++
		}).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				sz := boxSize.Get()
				return style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(sz), style.Height(sz))
			})).OnPinch(func(p Pinch) {
				firstPhases = append(firstPhases, p.Phase)
				firstMods = append(firstMods, c.Modifiers())
				if p.Phase == GestureBegan {
					// Shrink out from under the pointer at (100, 100).
					boxSize.Set(40)
				}
			})
		})
	}, 200, 200)

	// Begin at (100, 100) inside the 120x120 box with Shift held.
	tt.send(platform.SurfaceEvent{
		Kind: platform.PointerZoom, X: 100, Y: 100, Scale: 1,
		Gesture: platform.GestureBegan, Mods: platform.ModShift,
	})
	tt.Frame()
	// Now the box is 40x40; (100, 100) is outside it, over the parent.
	tt.send(platform.SurfaceEvent{
		Kind: platform.PointerZoom, X: 100, Y: 100, Scale: 0.8,
		Gesture: platform.GestureChanged, Mods: platform.ModShift,
	})
	tt.send(platform.SurfaceEvent{
		Kind: platform.PointerZoom, X: 100, Y: 100, Scale: 1,
		Gesture: platform.GestureEnded, Mods: 0,
	})

	if len(firstPhases) != 3 || firstPhases[0] != GestureBegan || firstPhases[1] != GestureChanged || firstPhases[2] != GestureEnded {
		t.Fatalf("locked pinch phases = %v, want [Began Changed Ended]", firstPhases)
	}
	if firstMods[0] != Shift || firstMods[1] != Shift || firstMods[2] != 0 {
		t.Fatalf("pinch modifiers = %v, want [Shift Shift 0]", firstMods)
	}
	if secondHits != 0 {
		t.Fatalf("parent received %d pinches while child was locked, want 0", secondHits)
	}

	// After GestureEnded cleared the lock, a new gesture at (100, 100) hits the parent.
	tt.PinchGesture(Point{100, 100}, 1.1, GestureBegan)
	if secondHits != 1 {
		t.Fatalf("after lock cleared, parent hits = %d, want 1", secondHits)
	}
}

// P0-5: platform.WebViewPress must trigger OnPressOutside on overlays/drawers
// and deliver InputPointerDown to ObserveInput with coordinates, button, mods.
func TestWebViewPressTriggersPressOutsideAndObserveInput(t *testing.T) {
	page := newTestWebView()
	drawerOpen := NewSignal(true)
	outsideCount := 0
	var observed []InputEvent

	tt := NewTester(func() {
		Box().Style(fill).ObserveInput(func(ev InputEvent) {
			observed = append(observed, ev)
		}).Children(func() {
			WebView(page).Style(fill)
			Show(drawerOpen, func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(80), style.Height(300),
					style.Background(style.RGB(230, 230, 230))).
					OnPressOutside(func() {
						outsideCount++
						drawerOpen.Set(false)
					})
			})
		})
	}, 400, 300)

	tt.send(platform.SurfaceEvent{
		Kind:   platform.WebViewPress,
		X:      220,
		Y:      140,
		Button: 1,
		Clicks: 1,
		Mods:   platform.ModAlt,
	})
	tt.Frame()

	if outsideCount != 1 || drawerOpen.Peek() {
		t.Fatalf("OnPressOutside on WebViewPress: count=%d open=%v, want 1 false", outsideCount, drawerOpen.Peek())
	}
	if len(observed) != 1 {
		t.Fatalf("ObserveInput saw %d events, want 1 (%+v)", len(observed), observed)
	}
	ev := observed[0]
	if ev.Kind != InputPointerDown || ev.X != 220 || ev.Y != 140 || ev.Button != 1 || ev.Mods != Alt {
		t.Fatalf("ObserveInput event = %+v, want InputPointerDown (220,140) button=1 mods=Alt", ev)
	}
}

// P1-2: WebViewKey must populate KeyEvent.Physical and run through byPosition
// so non-Latin command shortcuts match their physical keys.
func TestWebViewKeyPhysicalAndByPosition(t *testing.T) {
	page := newTestWebView()
	var gotKey KeyEvent
	shortcutHits := 0

	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { shortcutHits++ })
		Column().Style(fill).OnKey(func(k KeyEvent) bool {
			if k.Mods == 0 && k.Key == KeyA {
				gotKey = k
				return true
			}
			return false
		}).Children(func() {
			WebView(page).Style(style.Grow(1))
		})
	}, 300, 200)

	// Physical key passes through to OnKey.
	tt.send(platform.SurfaceEvent{
		Kind:        platform.WebViewKey,
		Key:         platform.KeyA,
		PhysicalKey: platform.KeyQ,
		WebView:     page.n,
	})
	if gotKey.Key != KeyA || gotKey.Physical != KeyQ {
		t.Fatalf("OnKey got %+v, want Key=KeyA Physical=KeyQ", gotKey)
	}

	// Non-Latin Cmd+K (KeyUnknown + PhysicalKey KeyK + Cmd) resolves via byPosition.
	tt.send(platform.SurfaceEvent{
		Kind:        platform.WebViewKey,
		Key:         platform.KeyUnknown,
		PhysicalKey: platform.KeyK,
		Mods:        platform.Modifiers(Cmd),
		WebView:     page.n,
	})
	if shortcutHits != 1 {
		t.Fatalf("WebViewKey byPosition Cmd+K shortcut hits = %d, want 1", shortcutHits)
	}
}

// P1-3a: WebView inside inertRoots must have its entire visible clip in Covers
// (blocking clicks during transitions), and duplicate placements for the same
// platform.WebView must deduplicate in favor of the live (non-inert) node.
func TestWebViewInertRootsCoverAndDedup(t *testing.T) {
	page := newTestWebView()
	var oldWrap Element
	showNew := NewSignal(false)

	tt := NewTester(func() {
		Box().Style(fill).Children(func() {
			oldWrap = Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(200), style.Height(200)).Children(func() {
				WebView(page).Style(fill)
			})
			Show(showNew, func() {
				Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(0), style.Width(200), style.Height(200)).Children(func() {
					WebView(page).Style(fill)
				})
			})
		})
	}, 400, 200)

	// Mark oldWrap as an inert root (like an outgoing Router page).
	tt.e.inertRoots = append(tt.e.inertRoots, oldWrap.id)
	tt.e.dirtyWebViews()
	tt.Frame()
	if got := webViewAt(tt, Point{50, 50}); got != nil {
		p, _ := webPlaced(tt, page)
		t.Fatalf("inertRoots WebView accepted pointer at (50,50): %v (covers=%+v)", got, p.Covers)
	}

	// Mount a live WebView sharing the same native page while oldWrap is still inert:
	// placements must deduplicate to 1 entry belonging to the live node at X=100..300.
	showNew.Set(true)
	tt.Frame()
	count := 0
	for _, pl := range tt.h.plat.placed {
		if pl.WebView == page.n {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("duplicate placements for same WebView = %d, want 1", count)
	}
	if got := webViewAt(tt, Point{250, 100}); got != page.n {
		t.Fatalf("live WebView not reachable at (250,100): %v", got)
	}
	if got := webViewAt(tt, Point{50, 50}); got != nil {
		t.Fatalf("inert WebView still reachable at (50,50): %v", got)
	}
}

// P1-3b: overlayFor must filter goingAway (inertRoots), IgnoreInput, and
// Disabled elements, and non-modal Popover (layerEscape) must take bare Escape
// before an underlying OverlayShortcut(0, KeyEscape) while allowing modified
// Escape or non-Escape OverlayShortcuts.
func TestOverlayShortcutFiltersInertDisabledAndEscapeFloor(t *testing.T) {
	inertHits, ignoreHits, disabledHits := 0, 0, 0
	baseEsc, baseShiftEsc, baseK := 0, 0, 0
	popOpen := NewSignal(true)
	var inertWrap Element

	tt := NewTester(func() {
		Box().Style(fill).Children(func() {
			anchor := Button("Open")
			inertWrap = Box().OverlayShortcut(0, KeyA, func() { inertHits++ })
			Box().IgnoreInput(true).OverlayShortcut(0, KeyB, func() { ignoreHits++ })
			Box().Disabled(true).OverlayShortcut(0, KeyC, func() { disabledHits++ })
			Overlay(func() {
				Box().
					OverlayShortcut(0, KeyEscape, func() { baseEsc++ }).
					OverlayShortcut(Shift, KeyEscape, func() { baseShiftEsc++ }).
					OverlayShortcut(0, KeyK, func() { baseK++ })
			})
			Popover(anchor, popOpen, func(Element) {
				Text("Menu")
			})
		})
	}, 300, 200)

	tt.e.inertRoots = append(tt.e.inertRoots, inertWrap.id)

	tt.Key(0, KeyA)
	tt.Key(0, KeyB)
	tt.Key(0, KeyC)
	if inertHits != 0 || ignoreHits != 0 || disabledHits != 0 {
		t.Fatalf("filtered overlay shortcuts fired: inert=%d ignore=%d disabled=%d", inertHits, ignoreHits, disabledHits)
	}

	// With non-modal Popover open: non-Escape and Shift+Escape still reach underlying overlay.
	tt.Key(0, KeyK)
	tt.Key(Shift, KeyEscape)
	if baseK != 1 || baseShiftEsc != 1 || !popOpen.Peek() {
		t.Fatalf("non-Escape / Shift+Escape with popover open: baseK=%d baseShiftEsc=%d popOpen=%v", baseK, baseShiftEsc, popOpen.Peek())
	}

	// Bare Escape closes the non-modal Popover first, NOT the underlying OverlayShortcut(0, KeyEscape).
	tt.Key(0, KeyEscape)
	if popOpen.Peek() || baseEsc != 0 {
		t.Fatalf("first Escape: popOpen=%v baseEsc=%d, want false 0", popOpen.Peek(), baseEsc)
	}
	// Second Escape now reaches the underlying overlay.
	tt.Key(0, KeyEscape)
	if baseEsc != 1 {
		t.Fatalf("second Escape: baseEsc=%d, want 1", baseEsc)
	}
}

// P1-5: OnSwipe falls back to the focused element (and its ancestors) when no
// element under the pointer consumes it, without double-calling shared
// ancestors and while respecting Disabled/IgnoreInput/modal isolation.
func TestOnSwipeFocusFallback(t *testing.T) {
	sharedCalls := 0
	focusedSwipes := 0
	modalOpen := NewSignal(false)

	tt := NewTester(func() {
		Column().Style(fill).OnSwipe(func(SwipeEvent) bool {
			sharedCalls++
			return false
		}).Children(func() {
			Box().Style(style.Width(100), style.Height(100)).Focusable().Label("Stage").OnSwipe(func(ev SwipeEvent) bool {
				focusedSwipes++
				return ev.DX > 0
			})
			Box().Style(style.Width(100), style.Height(100)).Label("Other")
		})
		Show(modalOpen, func() {
			Overlay(func() {
				Box().Style(fill).Modal().Children(func() {
					Button("ModalBtn")
				})
			})
		})
	}, 200, 200)

	if err := tt.Focus("Stage"); err != nil {
		t.Fatal(err)
	}
	// Swipe over "Other" (outside Stage): falls back to focused Stage, and
	// shared ancestor Column is only invoked once (during pointer hit chain).
	other, _ := tt.Find("Other")
	if !tt.Swipe(other.Center(), 1, 0) {
		t.Fatal("swipe did not fall back to focused Stage")
	}
	if focusedSwipes != 1 || sharedCalls != 1 {
		t.Fatalf("focusedSwipes=%d sharedCalls=%d, want 1 1", focusedSwipes, sharedCalls)
	}

	// If focused Stage rejects the swipe, shared ancestor is still not called twice.
	sharedCalls = 0
	if tt.Swipe(other.Center(), -1, 0) {
		t.Fatal("rejected swipe returned true")
	}
	if sharedCalls != 1 {
		t.Fatalf("shared ancestor called %d times on rejected swipe, want 1", sharedCalls)
	}

	// When a modal opens, focus moves into modal so Stage below cannot take swipe.
	modalOpen.Set(true)
	tt.Frame()
	focusedSwipes = 0
	if tt.Swipe(other.Center(), 1, 0) {
		t.Fatal("swipe reached element behind modal")
	}
	if focusedSwipes != 0 {
		t.Fatalf("focusedSwipes behind modal = %d, want 0", focusedSwipes)
	}
}

// P1-6a: The final landing frame of a mouse wheel glide (f >= 1, len(wheels)==0)
// must still call rehover() so hover updates to the item now under the pointer.
func TestWheelFinalFrameRehovers(t *testing.T) {
	hovered := ""
	tt := NewTester(func() {
		ScrollView().Style(style.Width(200), style.Height(100)).Children(func() {
			for _, name := range []string{"Row0", "Row1", "Row2", "Row3", "Row4"} {
				n := name
				Box().Style(style.Width(200), style.Height(50), style.NoShrink(true)).OnHover(func(on bool) {
					if on {
						hovered = n
					}
				})
			}
		})
	}, 200, 100)

	// Rest pointer at y=25 (Row0).
	tt.MoveTo(Point{50, 25})
	if hovered != "Row0" {
		t.Fatalf("initial hover = %q, want Row0", hovered)
	}
	// Send a non-precise mouse wheel notch of 100 DIPs (scrolls from Row0 to Row2),
	// then jump straight past wheelDuration in a single frame so f >= 1 and len(kept) == 0.
	tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 25, DY: 100, Precise: false})
	tt.Advance(wheelDuration + 10*time.Millisecond)
	if len(tt.e.wheels) != 0 {
		t.Fatalf("wheels remaining = %d, want 0", len(tt.e.wheels))
	}
	if hovered != "Row2" {
		t.Fatalf("hover after final glide landing frame = %q, want Row2", hovered)
	}
}

// P1-6b: A precise touchpad scroll on a container must cancel its in-flight
// notched mouse wheel glide so later frames do not keep drifting.
func TestPreciseScrollCancelsWheelGlide(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(200), style.Height(100)).Children(func() {
			Box().Style(style.Width(200), style.Height(1000), style.NoShrink(true))
		})
	}, 200, 100)

	// Start a notched mouse wheel glide of +200 DIPs and step partway through.
	tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 200, Precise: false})
	tt.Advance(30 * time.Millisecond)
	mid := s.Y()
	if mid <= 0 || mid >= 200 {
		t.Fatalf("mid-glide scrollY = %v, want between 0 and 200", mid)
	}
	// Take over with a precise touchpad scroll of +5 DIPs.
	tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 5, Precise: true})
	afterPrecise := s.Y()
	if afterPrecise != mid+5 {
		t.Fatalf("after precise scroll Y = %v, want %v", afterPrecise, mid+5)
	}
	// Advancing past wheelDuration must NOT continue the canceled mouse glide.
	tt.Advance(wheelDuration + 50*time.Millisecond)
	if s.Y() != afterPrecise {
		t.Fatalf("canceled mouse glide kept drifting: Y=%v, want %v", s.Y(), afterPrecise)
	}
}

// P1-6c: Scrolling must dismiss an active passive hover tooltip (and cancel a
// pending hover tooltip timer) without breaking wheel scrolling.
func TestScrollDismissesPassiveHoverTooltip(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(200), style.Height(150)).Children(func() {
			Button("Top").Style(style.Height(40), style.NoShrink(true)).Tooltip("Top tip")
			Button("Mid").Style(style.Height(40), style.NoShrink(true)).Tooltip("Mid tip")
			Box().Style(style.Height(600), style.NoShrink(true))
		})
	}, 200, 150)

	top, _ := tt.Find("Top")
	tt.MoveTo(top.Center())
	tt.Advance(time.Second)
	if !tt.HasText("Top tip") {
		t.Fatalf("passive hover tooltip did not show: texts %q", tt.Texts())
	}

	// Scroll down: passive hover tooltip dismisses immediately, and Mid coming
	// under the pointer does not immediately pop up a warm tooltip.
	tt.Scroll(top.Center(), 0, 40)
	tt.Frame()
	if tt.HasText("Top tip") {
		t.Fatalf("Top tip remained visible after scroll: texts %q", tt.Texts())
	}
	if tt.HasText("Mid tip") {
		t.Fatalf("Mid tip popped up immediately during scroll (warm window not cleared): texts %q", tt.Texts())
	}
	if s.Y() == 0 {
		t.Fatal("ScrollView did not scroll")
	}
}

// P0-4 follow-up: When OnPinch triggers a ui.Dynamic rebuild that replaces the
// locked OnPinch node mid-gesture, subsequent GestureChanged and GestureEnded
// events must preserve their phase (never resetting to GestureBegan or dropping
// GestureEnded) and re-lock on the rebuilt element under the pointer.
func TestOnPinchSurvivesDynamicRebuild(t *testing.T) {
	rev := NewSignal(0)
	var phases []GesturePhase
	var scales []float32

	tt := NewTester(func() {
		Dynamic(func() {
			_ = rev.Get()
			Box().Style(fill).OnPinch(func(p Pinch) {
				phases = append(phases, p.Phase)
				scales = append(scales, p.Scale)
				rev.Set(rev.Peek() + 1)
			})
		})
	}, 200, 200)

	pt := Point{100, 100}
	tt.PinchGesture(pt, 1, GestureBegan)
	tt.Frame()
	tt.PinchGesture(pt, 0.94, GestureChanged)
	tt.Frame()
	tt.PinchGesture(pt, 0.92, GestureChanged)
	tt.Frame()
	tt.PinchGesture(pt, 1, GestureEnded)
	tt.Frame()

	want := []GesturePhase{GestureBegan, GestureChanged, GestureChanged, GestureEnded}
	if len(phases) != len(want) {
		t.Fatalf("phases = %v, want %v", phases, want)
	}
	for i := range want {
		if phases[i] != want[i] {
			t.Fatalf("phase[%d] = %v, want %v (all=%v)", i, phases[i], want[i], phases)
		}
	}
	if scales[1] != 0.94 || scales[2] != 0.92 {
		t.Fatalf("scales = %v, want [1 0.94 0.92 1]", scales)
	}
}
