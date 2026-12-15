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
- **Toasts one at a time** (ActNow apps, as with MyGo 0.10): `ui.DefaultToastLimit` = 1, a new toast closing the one showing; `Context.SetToastLimit(n)` to stack up to n, past which the oldest closes (`TestToastOneAtATime`)

### `v1.0.0-beta.9-actnow.4` (MyGo 1.0 vs 0.10 1:1 UI Parity Fixes)

- **Icon parent alignment (`ui/image.go`, `ui/grid.go`)**: removed hardcoded `style.AlignSelf(style.Center)` from `newIcon()` so standalone `ui.Icon` respects parent cross-axis alignment (e.g. `Row().Style(style.Align(style.Start))` top-aligning icons with multi-line text, matching 0.10 `coreIcon`), while built-in controls (`Button`, `Toggle`, `Checkbox`, `SidebarItem`, `Menu`, `Toolbar`, `Tabs`) keep their own `style.Align(style.Center)` and `ui/grid.go` guards `!e.isIcon(c)` against stretching (`TestIconTakesTheTextColorAndSize`, `TestIconRespectsParentAlignment`, `TestIconRotates`).
- **Popover / anchored layer horizontal flip-before-clamp (`ui/layer.go`)**: restored 0.10 `alongTarget`'s `Start`↔`End` flip when an anchored overlay overflows the window edge (`over(q) < over(v)`) before clamping within `[margin, room-margin-length]`, and clamped `SideLeft`/`SideRight` horizontal/vertical placement inside window margins when neither side has room (`TestPopoverHorizontalFlipAndClamp`, `TestAttachTo`, `TestMenuPresentationToolbarOverflow`).
- **Audited & intentionally kept upstream 1.0 semantics (documented for app-side handling)**:
  - `style.Blur` / `internal/raster/blur.go`: byte-for-byte identical to 0.10 (`main`) across `internal/raster/{blur,effect,raster}.go` and GPU shaders (`metal/shader.metal`, `d3d11/shader.hlsl`); implements CSS `filter: blur()` transparent outer feathering enforced by `TestImageBlur` / `TestBlur` / `TestStyleBlurWithoutTransitions`. Edge-free blurred backgrounds inside clipped cards should over-bleed by `-2*sigma..-3*sigma` inside `Overflow(Clip)` at the app layer.
  - `ui.Table` / `ui.TextInput` / `ui.TextArea` default heights: upstream 1.0 contracts (`Table` fixed 32 DIP default row height vs 0.10 dynamic `MinHeight(32)+PaddingY(6)`, opt-in via `.RowHeight(0)`; `TextInput` `inputStyle` `MinHeight(28)` vs 0.10 no `MinHeight`, opt-out via `style.MinHeight(0)` on compact inputs; `TextArea` `MinHeight(80)` same as 0.10 `t.Space(20)`).

## Tags on this line (`feat/mygo-v1-full`)

- `v1.0.0-beta.9-actnow.1-full.1` (on `69043b840`): the `feat/mygo-v1-full` line after `v1.0.0-beta.9-actnow.1` (`b589c856e`), before joining `actnow.2–4`: `16c4d8677` (`ui.Render` thread-safe), `59cb08174` (AppleKeyboardUIMode click focus), `d874d35d8` (`ThemeScope`, `SidebarItem.IconColor`), `cb7f17704` (uivet warnings), `8754b7b59` (one toast at a time), `2721a3e4a` (Full Keyboard Access test). Inboxly `0.1.0-beta.12` was built on it.
- `v1.0.0-beta.9-actnow.5`: unifies both lines after `v1.0.0-beta.9-actnow.1` (`b589c856e`) — merges `v1.0.0-beta.9-actnow.1-full.1` (`69043b840`: `ui.Render` thread-safety, macOS `AppleKeyboardUIMode` click focus, `ThemeScope` + `SidebarItem.IconColor`, `uivet` migration warnings, one-toast-at-a-time default) with `v1.0.0-beta.9-actnow.2`–`.4` (`c19981c6e`: non-exclusive Escape dismissing passive hover tooltips, removal of 62.8MB stray `.test` binaries, standalone `ui.Icon` parent alignment & `Popover` Start/End flip-before-clamp), plus macOS Full Keyboard Access test alignment (`TestPopoverFollowsItsAnchor`).

### Backports for `v1.0.0-beta.9-actnow.6`

- **SQLite read snapshots** (`plugins/sqlite`): Go-only `DB.ReadOnly` and `DB.ReadSnapshot` for bounded queries on one read-only WAL snapshot. The caller returns the next statement from a synchronous callback under the connection gate; no transaction handle, IPC binding or native ABI change. Refto uses this to hydrate ordered item keys in batches (`TestReadSnapshot`, `TestReadSnapshotExit`).
- **Held frames** (`ui`): while a frame is pending, post at most one main-loop task when either style growth or the retired-node backlog reaches the maintenance threshold. Recheck occlusion and quiescence, recycle retired nodes before sweeping styles, and leave frame scheduling alone. No timer, background painting or change to the 22-bit limit. `TestHeldMaintenance` reproduces the accumulation with a held surface; `TestHeldMaintenanceDefers` checks coalescing and unsafe turns.
- **Layered styles**: backport upstream `egoist/mygo#3700` (`7f3547bc2`), using this branch's `styleID` for constant scalar attributes. Avoids redundant work on stable bindings, but does not itself address repeated replacement of elements between frames.
