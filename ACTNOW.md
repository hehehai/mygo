# ActNow's changes to MyGo (1.0 port branch `feat/mygo-v1`)

Base: upstream `v1.0.0-beta.9` (`a2ee2441a`). This branch ports ActNow's fork patches from `v0.10.0-actnow.14` (`0f872e6f`) onto MyGo 1.0's retained-mode UI + Signals architecture.

> Status: Phase 1 (all non-UI platform, updater, CLI, render, scene, GPU/Metal patches) and Phase 2 (P0 shared UI patches: `PanelKeyboard`, `SetVibrancyStyle`, `SidebarEntry`, `Theme` radii & `TitleWeight`, `Content.FontSmoothing` & `Tester.SetFontSmoothing`, `AccessInfo.Parent/Depth/Pressable`) are ported and verified. P1/P2 app-specific UI patches (Refto 20+ items, Inboxly 4 items) are intentionally deferred until upstream `v1.0.0` GA stabilizes.

## Sync with upstream

    git fetch upstream --tags
    git rebase --onto <new upstream tag> v1.0.0-beta.9 feat/mygo-v1

## Upstream 1.0 Absorbed / Replaced Patches (Skipped)

| Origin (`v0.10.0-actnow.14`) | Summary | Disposition in 1.0 |
|---|---|---|
| `e0e4069f` | `ui/richtext: an editor paints only in its box` | Absorbed upstream (0.11.1 + 1.0) |
| `75be7b58` (HTTPS redirect part) | `updater`: HTTPS-only redirect check | Absorbed upstream (`checkRedirect` in `updater.go`); release signature binding kept |
| `9b5be9af` | `ui: DroppedFilesAt, FileDragAt` | Replaced by upstream `Element.OnFileDragMove` (#2956) |
| `5ee8297d` (drag tracking part) | `ui`: track native drag position over window | Replaced by upstream `Element.OnDragMove` (#2961); custom preview scaling/rounded corners deferred to P1 |
| `afc3cde8` | `ui`: 64-byte cache-line padding on `node` | Obsolete (`ui/node.go` rewritten in 1.0) |
| `640d3e5a` (`GestureNone` zoom bubble) | `ui`: bubble `GestureNone` `InputZoom` | Absorbed upstream; Windows sticky precise touchpad scroll & synthetic pinch phases deferred to P1 |
| `2da0867c` | `text, ui`: `Recorder` text engine reuse | Replaced by upstream #2923 (`runtime.AddCleanup` font cleanup) |
| `3d4bdb2a` | `ui`: single-line input text/placeholder clip | Absorbed upstream (`ClipInset` / 0.11.1 + 1.0) |
| `4d5250a4` (`ScrollWith`/`WheelWith` part) | `ui`: `Tester.ScrollWith` / `WheelWith` | Replaced by upstream 1.0 `Tester.Wheel(p, dx, dy, precise, mods)` & `HoldModifiers` |

## Ported Changes on `feat/mygo-v1`

### Phase 1: Non-UI Platform, Packaging, Updater, Render, Scene & GPU

- **Watch & Shell**: `31a7dd6e` (`watch` directory handle release), `71bd6038` (`Shell.TrashItem` off-main on macOS)
- **Display, Window, Panel, Pointer & Lifecycle**: `80ff3e36` (`Display.Notch`), `2d97c9ef` (`OverMenuBar`), `230ba770` + `edd0ccf8` (`Screen.WatchPointer` macOS), `cf3533d0` + `3fa3ff72` (`Screen.WatchPointer` & DPI preservation Windows), `1de1874f` (Windows plain transparent shadowless DWM policy), `6aeff9c9` (`GiveUpKey`), `7f9017a5` (`SpaceInfo` & panel Space rejoin), `c37b0584` (`OnContinueActivity`), `494788de` (`WasLaunchedToOpen` & background launch)
- **WebView**: `9f32b6cb` (off-main page snapshot encoding macOS), `8b4ca319` (`Page.SetNavigationFilter`), `c15d15a8` (`WebView.SetUnderlay` macOS), `d1424519` (`WebView.SetUnderlay` DirectComposition Windows)
- **Tray, Notifications & Darwin Fixes**: `d82e6074` (tray overlay/dot/NativeButton), `616cf10b` (declared tray image size), `1d4e52de` (AppKit Shift menu key equivalents), `2740d0f1` (UTI pasteboard types), `3fa62165` (`RegisterNotificationCategory`), `e895988b` (`Passive` & `App.NotificationStatus`), `1bd9bc13` (`Quit` stops run loop cleanly), `f1d0a07f` (darwin main-thread test helper, consolidating `c7e10b35`)
- **CLI & Packaging (`cmd/mygo`)**: `bd29b960` (`CFBundleVersion`), `82e2f583` (immutable S3 cache headers), `267a26da` (notarization network retry), `8a499481` (`macos.contents`)
- **Updater & `actnow/upchain`**: `4b4a1c9c` (release signature binds version & channel), `495e1e79` (`ErrNotPublished` on empty feed), `5959c7c8` (`updates.prereleases`), `1ad8bc27` (`SetTransport` & resumable downloads), `e8e6f36c` (`Updater.Configured`), `9f4049a8` (`plugins/updater` `Options.Found`), `51a22a6b` + `b4c07dbe` + `16c6ac8b` (`actnow/upchain`)
- **Render, Scene & GPU/Metal**: `a46274a1` (`render` `Options.Silent`), `cd6503ba` (`render` `Options.RateLimits` & `Options.Colorimetry`), `0def4861` (ffmpeg BT.709 matrix & tags), `711429fc` (`internal/scene` deterministic `Atlas.Repack`), `5d2ff797` (`plugins/render` 1.0 test adaptation), `2a06232b` (GPU posed clips cut in shader), `ac17945a` (`MYGO_METAL_TIMING`)

### Phase 2: P0 Shared UI Layer (Rewritten for 1.0 Retained Mode)

- `045b8cbf`: `window, ui: PanelKeyboard` (`PanelKeyboardAlways` / `PanelKeyboardForText` / `PanelKeyboardNever`, `platform.KeyboardTaker`, 1.0 `ui/input.go` hook & tests, including `63131b64`)
- `50ce1564`: `window: SetVibrancyStyle` (macOS shaped vibrancy + `WindowSyncedSurface` Metal frame sync)
- `5e898f7e`: `ui: SidebarEntry` (1.0 `kindGroup` virtual sidebar entry for keyboard navigation & type-ahead)
- `1b8431e5`: `ui: Theme.DialogRadius, PopupRadius, ToastRadius, TooltipRadius and TitleWeight` (1.0 `Theme` + `style` integration across Dialog, AlertDialog, Popover, PreviewCard, Menu, Select, Combobox, Toast, Tooltip, SidebarSection, Table, Tabs, Fieldset, Calendar)
- `3cb6aca5`: `ui: Content.FontSmoothing` and `Tester.SetFontSmoothing` (per-window Flat glyph shade for floating HUDs in VoxtMini & Auralink)
- `c9052e8a`: `ui: AccessInfo.Parent, Depth and Pressable` (accessibility tree structure & pressable state for Pik/Act/Inboxly/HereNow a11y tests)

### Phase 3: P1/P2 Inboxly & Refto (Act) Full UI & Platform Extensions (`feat/mygo-v1-full`)

- **Security & Infra**:
  - `markdown/parser`: bound empty cells padded in wide tables (`TestTablePaddingBounded`)
  - `mygo.SetSystemGuard` + `internal/sysguard` + `ui/window.go` guarded clipboard (`TestSystemGuard`, `TestSystemGuardClipboard`)
  - `ui.SetTextureBudget` / `CurrentTextureBudget` + `internal/gpu/budget.go` + `internal/gpu/metal/budget.go` (`TestImageBudget*`, `TestTextureBudget`)
  - `ui.SetLowLatency` + `internal/gpu/metal/latency.go` (`TestSetLowLatency`, `TestLowLatency`)
  - `ui.RegisterFontVariation` + `internal/text` Core Text variable font axis registration (`TestRegisterFontVariation*`)
- **Theme, Layout, Cursor, Accessibility & Sidebar**:
  - `Theme.SetAccentFill` / `AccentFill()` + `style.Palette.AccentFill` across `AccentText`-paired controls (`TestAccentFill`)
  - `Theme.TooltipRest`, `TooltipFadeIn`, `TooltipFadeOut` (`TestTooltipRest`)
  - Non-exclusive passive tooltip Escape dismissal (`actnow.16` port: `ui/tooltip.go`, `ui/input.go`, `TestTooltipEscapeDoesNotSwallowOverlayAndWindowShortcuts`) — passive hover tips hide on Escape without blocking lower `OverlayShortcut`, interactive layers, or window `Shortcut`s
  - Reactive `Context.PixelScale()`, `Context.AccessibilityActive()`, `Tester.AccessibilityOn()` (`TestPixelScaleAndAccessibilityActive`)
  - `Element.AlignFirstLines()` (generalized `formRow`) & `Element.CursorImage(*ImageCursor)` + `NewImageCursor` + `platform.ImageCursorSurface` + macOS `NSCursor` (`TestAlignFirstLinesAndCursorImage`)
  - `Element.Expandable` / `Element.OnExpand` & `SidebarItem.ExtendsChoice` (`TestSidebarExtendsChoiceAndExpandable`)
- **Menus & Context Menus**:
  - `mygo.NewMenuIconSymbol` (SF Symbols), `mygo.NewMenuIconScaled` (Retina scaled PNG), tidy stray separators/empty submenus, `ui.SetMenuLabels`, `Element.OpenContextMenu`, `MenuItem.Command`, `ui.MenuEntry` + `Tester.MenuTree` (`TestMenuIconSymbolAndScaled`, `TestMenuExtensions`, `TestMenuItemCommand`)
- **Touchpad Gestures, WebView Sharing & Windows Precision Touchpad**:
  - `ui.GesturePhase`, `Pinch.Phase`, `Pinch.SmartZoom`, `ScrollEvent.Phase`, `SwipeEvent`, `Element.OnSwipe`, `Tester.PinchGesture`/`SmartZoom`/`ScrollGesture`/`Swipe` (`TestGesturePhasesAndSwipe`)
  - `WebView.SetGestures`, `WebView.SetPDFControls`, `internal/wheelroute`, `internal/pdffit`, macOS `webview_gestures.go`/`webview_pdfhud.go`, whole-point WebView page sizing
  - Windows sticky precise touchpad scroll & synthetic pinch phases (`internal/windows/wheel_state.go`)
- **Promised Files & Custom Drag Previews**:
  - `transfer.PromisedFiles`, `internal/promised`, macOS `surface_promise.go`, Finder ⌘-drag generic operation
  - `transfer.DragOptions.LocalOperations`/`Previews`/`PreviewFrom`, `internal/raster.MaskRoundedRect`, `Context.DataDrag()`, `Context.ScaleDataDrag(scale)` (`TestDataDragInfoAndScale`)
- **Rich Text & Markdown Reader**:
  - `ui/richtext`: `EditorOptions.OnPaste`, `Document.AttachmentRect`, click-to-select & corner-drag picture resizing (`TestPasteHook`, `TestImageResizeAndAttachmentRect`)
  - `ui/markdown`: reactive `Options.Highlights` (marked passages), `Options.ContextMenu`, `(*ViewElement).SelectionRange`, `ScrollToSource`, `TextSelecting` (`TestHighlightsAndSelectionRange`)

### `v1.0.0-beta.9-actnow.4` (MyGo 1.0 vs 0.10 1:1 UI Parity Fixes)

- **Icon parent alignment (`ui/image.go`, `ui/grid.go`)**: removed hardcoded `style.AlignSelf(style.Center)` from `newIcon()` so standalone `ui.Icon` respects parent cross-axis alignment (e.g. `Row().Style(style.Align(style.Start))` top-aligning icons with multi-line text, matching 0.10 `coreIcon`), while built-in controls (`Button`, `Toggle`, `Checkbox`, `SidebarItem`, `Menu`, `Toolbar`, `Tabs`) keep their own `style.Align(style.Center)` and `ui/grid.go` guards `!e.isIcon(c)` against stretching (`TestIconTakesTheTextColorAndSize`, `TestIconRespectsParentAlignment`, `TestIconRotates`).
- **Popover / anchored layer horizontal flip-before-clamp (`ui/layer.go`)**: restored 0.10 `alongTarget`'s `Start`↔`End` flip when an anchored overlay overflows the window edge (`over(q) < over(v)`) before clamping within `[margin, room-margin-length]`, and clamped `SideLeft`/`SideRight` horizontal/vertical placement inside window margins when neither side has room (`TestPopoverHorizontalFlipAndClamp`, `TestAttachTo`, `TestMenuPresentationToolbarOverflow`).
- **Audited & intentionally kept upstream 1.0 semantics (documented for app-side handling)**:
  - `style.Blur` / `internal/raster/blur.go`: byte-for-byte identical to 0.10 (`main`) across `internal/raster/{blur,effect,raster}.go` and GPU shaders (`metal/shader.metal`, `d3d11/shader.hlsl`); implements CSS `filter: blur()` transparent outer feathering enforced by `TestImageBlur` / `TestBlur` / `TestStyleBlurWithoutTransitions`. Edge-free blurred backgrounds inside clipped cards should over-bleed by `-2*sigma..-3*sigma` inside `Overflow(Clip)` at the app layer.
  - `ui.Table` / `ui.TextInput` / `ui.TextArea` default heights: upstream 1.0 contracts (`Table` fixed 32 DIP default row height vs 0.10 dynamic `MinHeight(32)+PaddingY(6)`, opt-in via `.RowHeight(0)`; `TextInput` `inputStyle` `MinHeight(28)` vs 0.10 no `MinHeight`, opt-out via `style.MinHeight(0)` on compact inputs; `TextArea` `MinHeight(80)` same as 0.10 `t.Space(20)`).


### Unreleased (based on `v1.0.0-beta.9-actnow.4`)

- **SQLite read snapshots** (`plugins/sqlite`): Go-only `DB.ReadOnly` and `DB.ReadSnapshot` for bounded queries on one read-only WAL snapshot. The caller returns the next statement from a synchronous callback under the connection gate; no transaction handle, IPC binding or native ABI change. Refto uses this to hydrate ordered item keys in batches (`TestReadSnapshot`, `TestReadSnapshotExit`).
- **SQLite typed reads** (`plugins/sqlite`): Go-only `DB.Scan` and `DB.ScanSnapshot` for Refto listings. Decode bounded Conn_Run replies one row at a time, avoiding the full Go value matrix and per-cell boxing. No generated, native ABI or IPC changes. See `TestScanValues`, `TestScanSnapshot` and `TestScanClose`.
- **Style pressure between frames** (`ui/style_idle.go`): When a window still dispatches updates while frames are held, coalesce pressure into one posted main-loop task. At an idle turn recycle only unseen, retired nodes whose owners have disposed their bindings (and private Dynamic scaffolding), then use the existing style sweep if due. No new render requests or changes to slot limits. This requires the host to drain posted work; it does not bound a single synchronous update or a growing live set. See `TestStylesBetweenFrames` and `TestIdleStyle*`.

### `v1.0.0-beta.9-actnow.4.5` (Windows Backend + WebView Covers Fixes)

- **Exclude `PassThrough` / `IgnoreInput` / `Invisible` / inert elements from `WebViewPlacement.Covers`** (`ui/platform.go`, `ui/webview.go`, `ui/engine.go`, `ui/accessprops.go`, `ui/inputmore.go`, `ui/node.go`, `ui/router.go`, `ui/router_swipe.go`): Check `x.ignore` and `in.pass` (`PassThrough`) in `takesPointer`, skip `flagExiting`/`inertRoots`/`x.ignore`/`style.Invisible` subtrees and `layerNoInput` layers in `over`, and refresh WebView placements on the next frame whenever `IgnoreInput`, `PassThrough`, `Invisible`, or `inertRoots` changes (even if no layout or paint change occurs). Fixes full-window `PassThrough(true)` overlays with `OnHover` (such as `ToastViewportBase`) covering embedded `WKWebView` / `WebView2` instances and blocking scroll/hover/click/pinch (`TestWebViewCoversIgnorePassThroughAndIgnoreInput`).
- **WebView2 `LoadHTML` URI canonicalization** (`internal/windows/webview_uri.go`, `webview.go`): Normalize `LoadHTML` target URIs via `canonicalWebViewURI` (strip `#fragment`, lowercase `http`/`https` scheme and host, strip default `:80`/`:443` ports, add trailing `/` for bare hosts, canonicalize path escaping while preserving `RawQuery` and non-HTTP schemes) when storing `w.htmlFor`, registering `addFilter`, and looking up requests in `resourceRequested` (`lookupHTMLFor` with raw-key fallback). Prevents `WebResourceRequested` cache misses when Chromium normalizes navigation URIs (`TestCanonicalWebViewURI`, `TestLookupHTMLFor`).
- **Embedded WebView2 context menu HiDPI coordinates** (`internal/windows/context_menu.go`): Resolve the parent `HWND` (`w.host.surface.hwnd`, falling back to `w.host.hwnd` or `w.hwnd`) before calling `dpiOf(parent)` in `showContextMenu`, fixing misplaced context menus on HiDPI / mixed-DPI displays when embedded WebView2 instances have `w.hwnd == 0`.
- **Ignore Win32 window move/size loops in `WatchPointer`** (`internal/windows/pointerwatch.go`, `pointerwatch_state.go`): Query `GetGUIThreadInfo(0, &info)` (72-byte 64-bit `GUITHREADINFO`) while the primary mouse button is held and suppress drag reporting (latched until button release) when `GUI_INMOVESIZE` (`0x0002`) is set, preventing dragging another window's title bar to the top edge (Windows 11 Snap Layout) from falsely triggering top-shelf drop mode while preserving real OLE file drags (`TestPointerWatchWindowMoveSizeDoesNotTriggerDrag`, `TestPointerWatchLateMoveSizeCancelsActiveDrag`, `TestPointerWatchRefreshDuringMoveSize`, `TestGUIThreadInfoSize`).
- **Wheel pinch modifier guard & touchpad `IMDT_TOUCHPAD` precise scrolling** (`internal/windows/wheel_state.go`, `surface.go`, `pointer.go`): Prevent `isPinch` from classifying high-resolution smooth mouse wheels (`delta%120 != 0`) as `PointerZoom` when physical `Ctrl` or `Shift` is held (`Ctrl+Wheel` / `Ctrl+Shift+Wheel`), and pass `GetCurrentInputMessageSource().device == IMDT_TOUCHPAD` (`wheelFromTouchpad()`) into `handleWheel` so touchpad drivers emitting whole `±120` frames stay `Precise=true` and arm the sticky precise window (`TestWheelStatePhysicalCtrlAndShiftNotPinch`, `TestWheelStateTouchpadDetentIsPrecise`, `TestWheelStateIsPinchPredicate`).
- **Merge `LocalOperations` in OLE `DoDragDrop`** (`internal/windows/surface_drag.go`): Pass `r.Operations | r.LocalOperations` (`dragDropAllowedOperations`) to `DoDragDrop` so in-app move targets (folders/stacks) can negotiate `Move` and show the move cursor instead of the `+` copy cursor. When external `Operations` is `Copy`-only while `LocalOperations` allows `Move`, inject `CFSTR_PREFERREDDROPEFFECT = DROPEFFECT_COPY` (`Preferred DropEffect`, filtered out of `oleOffer`) so Windows Explorer still defaults to copy on same-volume drops (`TestDragDropAllowedOperations`, `TestNewDragDataPreferredDropEffect`).

### `v1.0.0-beta.9-actnow.4.6` (Interaction / Event / Gesture Parity Fixes — #1017)

- **Disable two-finger scroll `KeyBack`/`KeyForward` synthesis by default** (`internal/darwin/swipe.go`, `swipe_test.go`): Keep `swipeFromScrolls` returning `false` by default to match `v0.10.0-actnow.15` parity so horizontal or diagonal two-finger scrolls over vertical `ScrollView`s and vertical-paging `OnScroll` views never synthesize `KeyBack`/`KeyForward`, while preserving 3-finger `swipeWithEvent:` (`PointerSwipe`), mouse side buttons, and existing `TestSwipeTrack`/`TestTwoFingerSwipe`/`TestPointerScrollSwipe` contracts (`TestTwoFingerSwipeDisabledByDefault`).
- **Dispatch `OnPointer(PointerPress)` before opening `ContextMenu`** (`ui/input.go`, `ui/parity46_test.go`): On secondary press (`Button == 1`, or macOS `Ctrl+Left-click`), notify the innermost non-disabled `OnPointer` handler with `PointerPress` (`Button == 1`) before `contextMenu` runs so canvases, tables, and video players can pre-select or record coordinates prior to menu construction, then clear press capture if a context menu opens (`TestRightClickOnPointerBeforeContextMenu`).
- **Fix posed `WebViewPlacement.Covers` coordinates & non-modal overlay/panel blocking** (`ui/platform.go`, `ui/webview.go`, `ui/parity46_test.go`):
  - Compute `WebView` `b, clip = px(posed(...))` before `e.covers`, use each cover node's own `e.shownBox(c)` (and posed clips in `over`/`shownClipOf`), and stop multiplying top-level `e.layers` and sibling covers by the WebView's own `Pose` (`TestWebViewPosedCoversNotDistortedByWebViewPose`).
  - Include `ScrollView` (`style.scrolls()`), `ContextMenu`, `OnPressOutside`/`OnPressInside`, `Material`/`Effect`, and non-`PassThrough` elements with visible backgrounds/gradients/borders in `takesPointer`, and treat `layerSwallow` like `layerModal` in `covers()` while preserving `PassThrough`/`IgnoreInput` exclusions (`TestWebViewCoversScrollViewAndOverlayPanels`, `TestWebViewCoversIgnorePassThroughAndIgnoreInput`).
- **Lock `OnPinch` target across gesture phases & sync `ev.Mods`** (`ui/engine.go`, `ui/pinch.go`, `ui/parity46_test.go`): Call `e.setMods(Modifiers(ev.Mods))` in `e.pinch` and lock `e.zoomer`/`e.zoomerGen` on `GestureBegan` (or first `GestureChanged`) until `GestureEnded`/`GestureCancelled` so elements shrinking or moving out from under the pointer still receive `GestureChanged`/`GestureEnded` (`TestOnPinchLocksTargetAndSyncsModifiers`).
- **Route `platform.WebViewPress` to `OnPressOutside` and `ObserveInput`** (`ui/inputmore.go`, `ui/webview.go`, `ui/parity46_test.go`): Handle `platform.WebViewPress` alongside `platform.PointerDown` in `watchPresses` and `observeEvent` (with pointer coordinates, `Button`, `Clicks`, and `Mods`) and sync `e.setMods` in `webViews.press` (`TestWebViewPressTriggersPressOutsideAndObserveInput`).
- **Pass `PhysicalKey` and run `byPosition` on `WebViewKey`** (`ui/input.go`, `ui/webview.go`, `ui/parity46_test.go`): Run `e.byPosition(&ev)` for `platform.WebViewKey` and forward `Physical: Key(ev.PhysicalKey)` in `webViews.key` so non-Latin command shortcuts and physical-key `OnKey` handlers match `KeyPressed` (`TestWebViewKeyPhysicalAndByPosition`).
- **Protect `inertRoots` WebViews & filter `overlayFor`** (`ui/webview.go`, `ui/inputmore.go`, `ui/parity46_test.go`): Cover the full visible `clip` of WebViews in `inertRoots` (`e.goingAway`) and deduplicate placements for the same `platform.WebView` (live node wins over inert); filter `e.goingAway(id)`, `e.inert(id)`, and `e.disabledIn(id, 0)` in `overlayFor` and restrict `layerEscape` floor raising to bare `KeyEscape` (`k.Mods == 0`) (`TestWebViewInertRootsCoverAndDedup`, `TestOverlayShortcutFiltersInertDisabledAndEscapeFloor`).
- **Restore `OnSwipe` keyboard-focus fallback** (`ui/pinch.go`, `ui/parity46_test.go`): When no element under the pointer consumes `PointerSwipe`, walk `e.focused` and its ancestors (skipping ancestors already visited via the pointer hit chain and respecting disabled/inert/goingAway/modal isolation) (`TestOnSwipeFocusFallback`).
- **Wheel final-frame `rehover`, precise-scroll glide cancel, and scroll tooltip dismissal** (`ui/wheel.go`, `ui/input.go`, `ui/tooltip.go`, `ui/parity46_test.go`): Call `e.rehover()` in `glideWheels` whenever any scroll container moved (including the final landing frame `f >= 1` when `len(kept) == 0`), cancel active mouse-wheel glides (`stopWheel`) when precise scrolling takes over a container, and dismiss passive hover tooltips (clearing warm-reopen timestamp) when active scrolling begins (`TestWheelFinalFrameRehovers`, `TestPreciseScrollCancelsWheelGlide`, `TestScrollDismissesPassiveHoverTooltip`).

### `v1.0.0-beta.9-actnow.4.7` (Phased `OnPinch` Dynamic Rebuild Continuity)

- **Preserve phased `OnPinch` continuity across `ui.Dynamic` node replacement** (`ui/pinch.go`, `ui/parity46_test.go`): When an in-flight locked pinch target (`e.zoomer != 0`) is replaced by a `ui.Dynamic` rebuild mid-gesture, fall back to `e.deepHit(p)` without rewriting `GestureChanged` to `GestureBegan` or dropping `GestureEnded`, and re-lock `e.zoomer` on the rebuilt `OnPinch` element while keeping the gesture active (`TestOnPinchSurvivesDynamicRebuild`).

### `v1.0.0-beta.9-actnow.4.8` (Windows WebView2 Navigation, OLE Drag Safety, WebView `PhysicalKey`, and Pinch `ModCtrl` Fixes)

- **Eliminate `w.programmatic` and `w.htmlNext` single-boolean races in WebView2** (`internal/windows/webview_uri.go`, `webview.go`, `window.go`, `webview_embed.go`, `webview_uri_test.go`): Replace `w.programmatic`, `w.htmlNext`, and bare `w.htmlFor` with `webViewNavState`, tracking pending programmatic navigations by canonical target URI (including `about:blank` for `NavigateToString`) and replacing `htmlFor` on each new `LoadHTML`. Superseded earlier navigations no longer consume a newer navigation's programmatic flag or clear a newly registered `LoadHTML` document; coalesced earlier entries are discarded when a later target starts (and duplicate same-URI entries are swept on `NavigationCompleted` success) while keeping user-initiated link/form navigations strictly non-programmatic (`TestWebViewNavStateRapidProgrammaticNavigations`, `TestWebViewNavStateCoalescedNavigationDropsStaleEarlier`, `TestWebViewNavStateLoadHTMLRapidReplaceAndSuperseded`, `TestWebViewNavStateLoadHTMLSameBaseURL`, `TestWebViewNavStateLoadHTMLAboutBlankAndNavigateToString`, `TestWebViewNavStateUserClickSecurityBoundary`, `TestWebViewNavStateLoadURLOverridesLoadHTMLAndRollback`).
- **Block external OLE `Move` while keeping in-process `LocalOperations` and `Move` cursor** (`internal/windows/drag_state.go`, `drag_state_test.go`, `surface_drag.go`, `surface_drop.go`, `surface_drag_test.go`):
  - Pass strictly `r.Operations` (never `r.LocalOperations`) as `DoDragDrop`'s `dwOKEffects`, preventing Shift-drag, right-click "Move here", or third-party file managers from ever physically moving source files out of a library.
  - Detect the process's live `oleDragSource` (matching `d.Session` across windows of the process) in `surface_drop.go`, expand `Offer.Operations` to `r.Operations | r.LocalOperations`, record the true in-process `localOp` / `dropOp` on `oleDragSource`, clamp `*pdwEffect` into `dwOKEffects` for OLE, and report the real `dropOp` to `DragRequest.Done`.
  - In `IDropSource::GiveFeedback`, display `IDC_ARROW` (returning `S_OK`, without the `+` badge) while hovering an in-process `Move` target, and clear hover state / return `DRAGDROP_S_USEDEFAULTCURSORS` on leave, non-`Move`, or `DROPEFFECT_NONE`.
  - Satisfy `TYMED_HGLOBAL` before `TYMED_ISTREAM` in `IDataObject::GetData` when callers request `TYMED_HGLOBAL | TYMED_ISTREAM` (such as Windows Shell reading 4-byte `Preferred DropEffect`), while preserving `TYMED_ISTREAM` for stream-only requests (`TestDragDropAllowedOperationsNeverLeaksLocalMove`, `TestClampOLEEffect`, `TestLocalDragStateHoverCursorAndDropResult`, `TestDragDropAllowedOperations`, `TestNewDragDataPreferredDropEffect`, `TestDragSourceGiveFeedback`).
- **Populate `PhysicalKey` and `KeyByPosition` for unhandled WebView2 keys** (`packages/bridge/src/keys-world.ts`, `internal/windows/keys.js`, `webview_keys_code.go`, `webview_keys_code_test.go`, `webview_keys.go`, `webview_test.go`): Include `c: e.code` in `keys.js`'s binding payload, map DOM `KeyboardEvent.code` to `platform.Key` (`domCodeKey`) for `SurfaceEvent.PhysicalKey`, guard `VK_PROCESSKEY`/`VK_PACKET`, and allow `k == platform.KeyUnknown` when `platform.KeyByPosition(k, physical, mods)` matches (`TestDOMCodeKey`, `TestResolveWebViewKey`, `TestKeysJSPayloadIncludesCode`, `TestUnhandledKey`).
- **Strip synthetic `ModCtrl` from touchpad `PointerZoom` events** (`internal/windows/wheel_state.go`, `wheel_state_test.go`): Clear `platform.ModCtrl` from synthesized `PointerZoom` (`GestureBegan`/`GestureChanged`/`GestureEnded`) events in `handleWheel` so touchpad drivers leaving a synthesized `VK_CONTROL` in thread key state never leak `ModCtrl` into `OnPinch` handlers, while preserving `ModCtrl` on physical `Ctrl+Wheel` `PointerScroll` (`TestWheelStatePinchStripsSyntheticModCtrl`).
