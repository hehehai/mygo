# ActNow's changes to MyGo (1.0 port branch `feat/mygo-v1`)

Base: upstream `v1.0.0-beta.17` since `v1.0.0-beta.17-actnow.1` (before it, `v1.0.0-beta.9`, `a2ee2441a`). This branch ports ActNow's fork patches from `v0.10.0-actnow.14` (`0f872e6f`) onto MyGo 1.0's retained-mode UI + Signals architecture.

> Status: Phase 1 (all non-UI platform, updater, CLI, render, scene, GPU/Metal patches) and Phase 2 (P0 shared UI patches: `PanelKeyboard`, `SetVibrancyStyle`, `SidebarEntry`, `Theme` radii & `TitleWeight`, `Content.FontSmoothing` & `Tester.SetFontSmoothing`, `AccessInfo.Parent/Depth/Pressable`) are ported and verified. P1/P2 app-specific UI patches (Refto 20+ items, Inboxly 4 items) are intentionally deferred until upstream `v1.0.0` GA stabilizes.

## Sync with upstream

    git fetch upstream --tags
    git rebase --onto <new upstream tag> v1.0.0-beta.17 <branch>

## `v1.0.0-beta.17-actnow.21`

Origin: Refto (Act) thread #241 (2027-01-02): after a card of the grid was dragged onto the search field and let go, the tooltip of the card — where the drag began — showed while the pointer rested on the field. The window hears none of the pointer's moves while the system runs a drag of data (AppKit's dragging session, OLE's `DoDragDrop`), so its pointer stayed where the press began: the frame after the drag found the card under it, hovering, and its tooltip's delay ran out. AppKit sends no move when the session ends; the next real move put it right.

- **The pointer where the system says it is as a drag of data ends** (`ui/drag_pointer.go` `repointAfterDrag`, from the drag's `Done` in `ui/dragdrop.go`): on the next turn (the drag may end in a frame, its source gone, or in a handler), unless a press or another drag began or the last pointer was a finger, the engine asks the window (`surface.Conn.Pointer`) and handles a move there, or the pointer leaving where it is out of the window: hover, tooltips and the cursor as after a real move.
- `surface.Conn.Pointer` (`drag.go` `Window.systemPointer`): the screen's `CursorPoint` (macOS `NSEvent.mouseLocation`, Windows `GetCursorPos`, X11) less the content's corner (`ContentBounds`), and whether it is in the content; nil where the system does not tell (`platform.CursorKnower`: Wayland, the web, phones).
- Tester: `SetSystemPointer(p, in)`; until it is set, the Tester's window does not ask.
- Tests: `TestNativeDragEndRepoints` (ui: dropped on a field, the card pressed neither hovers nor shows its tooltip, the field does; let go out of the window, nothing hovers), `TestContentSystemPointer` (root).

## `v1.0.0-beta.17-actnow.20`

Origin: Refto (Act) thread #230 round 6 (2027-01-02, a gesture's frames should allocate next to nothing): on mac-mini a frame of a grid's zoom made 1,900–4,200 allocations (84–435 KB, p50), half of them the renderer's Objective-C messages: `purego.SyscallN` is variadic and `go:uintptrescapes`, so every message's arguments went to the heap. With Refto's own share gone too (its thumbnails' names, its settings), a zoom's or a scroll's frame now makes 90–110 (15–50 KB, p50), the measuring probe's included.

- **Messages that allocate nothing** (`internal/gpu/metal/msgcall.go` `msgCall`, `msgArgs`): the call SyscallN makes — purego's trampoline `syscallXABI0` through `runtime.cgocall` (both linknamed) — with a block from a pool, filled from a slice that stays on the caller's stack. `send` goes through it; `sendp` is `send` with `go:uintptrescapes` for the 18 calls that convert a Go pointer in the call itself (errors out, bytes of a local, pinned pixels); `msg1`/`msg2`/`msg5` for the batches' messages; the autorelease pools' push/pop; the blit's copy (its two structs the renderer's, by pointer) instead of `msgCopyFromBuffer`'s reflection. The frame's globals are the renderer's (`globals`), which outlive the call. `build`'s closures for the builder are made once (`builds`). Test: `TestMsgCallMatchesSyscallN` (11 arguments, those on the stack included, against SyscallN; `send`/`msg1`/`msg2`/`msg5` 0 allocations).
- **What a frame uploads, told apart** (`MYGO_METAL_TIMING`): `replaced R small S` at the end of the `metal-timing` line (textures that took new pixels of their size, and images under 64 KB through the ring), and a copied image's `off=` (where its pixels start in their page) and `cap=`: pixels not made by `scene.PagePixels` show as `cap` equal to their length.
- **Pictures of SVGs counted** (`ui/engine.go` `Stats.Pictures`/`PictureBytes`, `MYGO_FRAME_STATS`): a frame's line says `N pictures (KB)` drawn on the CPU for an SVG at a size or color it had not shown in.
- Bench `BenchmarkFirstDraw`: a frame of 50 new 300×300 textures (17.2 MB) against the same frame drawn again, the GPU's clock up (M4): through the ring 0.48 against 0.15 GPU-ms, on pages (linear) 0.23 against 0.22 — an upload costs the GPU next to nothing; a grid's first frame of a pinch needs neither textures made ahead while idle nor its uploads spread over frames.

## `v1.0.0-beta.17-actnow.19`

Origin: Refto (Act) thread #241 (2027-01-02, drag to search): a card of the grid dragged onto the search field searched for the items like it, and at once the search was gone. The drop's handler changed the grid, which took the drag's source out while the drop was being delivered; `dragger.keep` gave the system's drag of a source gone up (`Window.cancelDataDrag`), and macOS gives a drag up by posting an Escape to its loop (`surface.CancelDataDrag`, `postEvent:atStart:`). The session ended on its own as the drop returned, and the Escape then reached the window as a key: the grid's Escape cleared the search. Any drop whose handler takes its source out at once does the same (a folder's move, which lands after the drag, does not: checked in Refto).

- **The content's cancel does nothing once the drag is dropped** (`drag.go` `contentCancelDataDrag`, `deliveringDrop`; `content.go`): while one of the active drag's drops is delivered (to any window of the process), and after it is in (`localDroppedOp`), the content's `CancelDataDrag` (a source gone, a press) leaves the system's drag to end on its own, with the drop's operation — not canceled, no Escape posted. A drag not dropped is given up as before; `Window.CancelDataDrag` and a window closing still give any drag up.
  - Test: `TestDataDragSourceGoneInItsDrop` (the target's drop takes the source out: the drag ends with Copy, not Canceled/Escaped; the source of a drag not dropped gone: Canceled and Escaped).

## `v1.0.0-beta.17-actnow.18`

Origin: Refto (Act) thread #230 round 4 (2027-01-02, zooming the grid as Photos does): on mac-mini (M4, 60 Hz budget 16.7 ms, the system at warning memory pressure) the first frame after a window rested and the frames that brought in many thumbnails took 25–57 ms: the images' pixels laid out by `replaceRegion` on the main thread (17 MB: 4.5–16 ms, fresh pages being what costs under pressure), the glyph atlases changed by `replaceRegion` after waiting for the frames in flight (the frame after a big upload waited 25–48 ms for the GPU), and the glyphs no atlas had rasterized one after another on the main thread. Measured with `MYGO_METAL_TIMING=1` (the lines below) and Refto's `scripts/zoomperf-check.sh`.

- **Pixels on pages of their own show where they are** (`internal/scene/pages.go` `PagePixels`/`PixelPage`/`OnPages`/`PageRound`; `internal/gpu/metal/upload.go` `newImageTexture`): pixels made by `scene.PagePixels` (16 KB-aligned start and length, the Apple Silicon page; Go's heap aligns large objects to 8 KB only, so it allocates a page more and slices) become, on a GPU of the CPU's memory (`hasUnifiedMemory`), a buffer of their memory (`newBufferWithBytesNoCopy`) and a linear texture of it when a row's bytes are a multiple of `minimumLinearTextureAlignmentForPixelFormat:` (16 on M4), else blitted from that buffer into a private texture. No copy on the main thread (17 MB: 0.15 ms against `replaceRegion`'s 4.5 ms). The pixels are pinned (`runtime.Pinner`) while the buffer holds them and kept until the last frame that reads them is done (`hold`/`releasePins` in `waitSlot`); a texture dropped when no frame in flight reads it unpins them at once (`dropPinned`, `gpuDone`), so that a garbage collection can free them without waiting for a next frame, which a resting window may never draw. An image changed in place (the same memory, `Changed`) shows its new pixels. Pixels not on pages, unaligned, or on a GPU with memory of its own go through the staging ring as before. `ui.Bitmap`'s halved levels are made on pages. Tests: `TestPagePixelsDrawAsCopied` (64 and 61 pixels wide, linear and blitted, then changed in place), `TestDroppedPixelsUnpinnedOnceDrawn`; benches `BenchmarkUpload{Replace,BlitRing,NoCopy,Linear}`.
- **Other pixels go through one staging ring and a blit** (`upload.go` `stagingRing`): uploads are encoded in a command buffer of their own, committed before the frame's, from a shared buffer kept with its pages written (grown off the main thread, purgeable-volatile when the window rests, at most 64 MB) rather than `replaceRegion` into shared textures (`TestStagingRingKeepsWhatFramesInFlightRead`).
- **The glyph atlases change by blits in the queue's order** (`stageRegion`, `encodeBlit`; `texture.private`): no wait for the frames in flight (`waitLast`) before a new glyph; an atlas is still made with its pixels by the CPU (`replaceRegion` into a new texture, which no frame reads yet: making it by a blit cost a first frame 165 ms).
- **Glyphs no atlas has rasterize together on the cores** (`internal/text/glyphs_parallel.go`): a layout's missing glyphs are placed with a stand-in, then rasterized by up to min(GOMAXPROCS, 8) workers (CoreText on threads of their own, each with its autorelease pool) and put in the atlas in order: the same boxes and pixels as one at a time (`TestDeferredGlyphsMatchOneAtATime`).
- **The first frame after the idle trim presents on its own** (`metal.go`): the window's size unchanged, it presents as soon as the GPU has it rather than with the transaction (`TestRegrowPresentsOnItsOwn`).
- **`MYGO_METAL_TIMING=1`** writes, for each frame, `metal-timing: frame N drawable … encode … wait … upload N KB ms sync … atlas … build … pipes … draw … alloc … copy … once KB ring KB linear N nocopy N copied N WxH why` and `metal-render: frame N render R fit F sweep S` (the latter only from 1 ms).

## `v1.0.0-beta.17-actnow.17`

Origin: Refto (Act) thread #239 batch C (2027-01-02, the Windows input audit's items 5 and 10): zooming a step a wheel's notch followed the system's "lines to scroll" (10 lines made a notch ×2.3 where 3 made it ×1.28), and a high-resolution wheel's fractions of a notch each zoomed a whole step.

- **`ScrollEvent.Notches`** (`ui/hooks.go`; `platform.SurfaceEvent.Notches`; Windows `wheel_state.go`): how many notches of a mouse's wheel the scroll turned, signed as `DX` or `DY` (whichever moved), fractions of one for a high-resolution wheel (`delta / WHEEL_DELTA`), for a scroll that is not `Precise`; 0 for a touchpad's and where the platform does not tell (macOS, Linux). What goes a step a notch (a zoom, a volume) counts it rather than the distance, which is `lines × 33` DIPs a notch. `Tester.SendScroll` passes it.
  - Test: `TestWheelNotches` (a notch whatever the lines, a quarter, Shift and the tilt wheel sideways with their sign, none for a touchpad or an unknown source's fractions).

## `v1.0.0-beta.17-actnow.16`

Origin: Refto (Act) thread #239 batch B (2027-01-01, the Windows input audit `downloads/windows-input-audit-0101`, items 1, 4 and 9): typing with AltGr, a high-resolution mouse wheel, Alt with the mouse, Shift with the wheel, Alt's character codes. macOS is untouched (all of it is `internal/windows`, plus a field the other backends leave zero).

- **AltGr types in a field** (`internal/windows/surface.go` `WM_KEYDOWN`, `altgr.go` `layoutChars`, `altkeys_state.go` `altGrTypes`): AltGr is Ctrl+Alt on Windows (the right Alt with a left Ctrl the system adds), so `} \ @ €` on a German layout, `@ #` on a French one, `ć ń ż` on Polish (Programmers) were chords — the menus' accelerators took them first (`menuShortcut`), and `focusTypes` never counts a key with Alt as typing off macOS. Now, while an editable text input has the keyboard (`input.Active`, not `CaptureKeys`), a key down with Ctrl and Alt (no Windows key) that the layout makes a printable character or a dead key of (`ToUnicodeEx` with flag 4, which leaves the dead-key state alone) skips the menus' shortcuts and goes to the content as a plain key (Ctrl and Alt taken off its `Mods`, Shift kept), so the field keeps it and `WM_CHAR` brings the text. Ctrl+Alt+key on a layout without AltGr (US) makes nothing and stays a chord; with no field focused AltGr+key is the chord it was.
- **Alt and keypad digits type a character by its code** (`altCodeKey`): with a field taking text, Alt (alone) with `VK_NUMPAD0`–`VK_NUMPAD9` no longer goes to the content as Alt+0…9 chords; the system brings the character (Alt, 0169 is ©) as `WM_CHAR` when Alt goes up. The keypad's keys with the arrows' meaning (NumLock off) keep it.
- **Alt let go of after the mouse opens no menu** (`altKeys`): a mouse button's press, the wheel or a pointer's down with Alt held (Alt+drag, Alt+wheel) makes Alt's release a chord's: `WM_SYSKEYUP` of Alt is kept from `DefWindowProc`, which counts keys only and would send `SC_KEYMENU`, opening a barless window's menus at its corner (`popupMenuBar`). Alt pressed and let go of alone still opens them.
- **The wheel says its device; a mouse is never a touchpad** (`platform.SurfaceEvent.Device`, `ui.ScrollEvent.Device` with `ScrollDeviceUnknown/Mouse/Touchpad`; Windows `wheelSource`, `wheelPrecise`, `scrollDevice` in `wheel_state.go`): `GetCurrentInputMessageSource`'s device decides — a touchpad's wheel messages are precise, a mouse's never are (a high-resolution or free-spinning wheel, MX Master-like, sends deltas under 120 and was taken for a touchpad: smooth pixel scrolling and pinch detection); only an unknown source (injected input, older systems) falls back to "not a multiple of 120", and only it keeps the sticky precise state. macOS and the others leave `Device` unknown.
- **Shift+wheel scrolls sideways** (`wheel_state.go`): a mouse's vertical wheel with Shift held comes as `DX` (what `DY` would have been), as on macOS, where AppKit turns it; handlers and scroll containers that swap Shift+`DY` themselves do so only when `DX` is zero, so nothing turns twice. A touchpad's (precise) scrolls are as they were.
  - Tests: `TestAltGrTypes`, `TestAltCodeKey`, `TestAltUpAfterMouse` (`altkeys_state_test.go`), `TestWheelPrecise`, `TestWheelDevice`, `TestWheelShiftSideways` (`wheel_state_test.go`; both files have no build constraint and run on every platform), `TestInputMessageSourceSize`. Refto's `ACT_AUTO_WININPUT` check in the Windows 11 ARM64 VM types with the German, French and Polish layouts, Alt codes, Alt+wheel/Alt+drag and Shift+wheel with the system's own keyboard and mouse.

## `v1.0.0-beta.17-actnow.15`

Origin: Refto (Act) thread #236 (2027-01-01, a Windows user's feedback): reading an article (a saved page or post, shown in an embedded web view), the mouse alone had no way back to the list — the side buttons did nothing there. MyGo turns a mouse's back and forward buttons into `KeyBack`/`KeyForward` over the content (macOS `otherMouseDown:` buttons 3/4 in `surface.go`, Windows `WM_XBUTTONUP`), but over an embedded web view they never reached the surface: on macOS AppKit sends them to the `WKWebView` (or a native module's view, as Refto's `PDFView`), which keeps them; on Windows the surface forwarded `WM_XBUTTON*` to the WebView2 composition controller.

- **Side buttons over a web view or a module's view are the content's** — macOS: the window's `sendEvent:` (`viewEvent`, `internal/darwin/view_events.go`) hands an other-mouse down/up with button number 3 or 4 whose point is over a placed web view (`surface.webViewAt`: a `WKWebView` or a native module's view) to `surface.sideButton`, as the surface's own `otherMouseDown:` does, before AppKit routes it; Windows: `surface.message` no longer hands `WM_XBUTTONDOWN/DBLCLK/UP` to `forwardMouse` (`internal/windows/surface.go`), so they reach the surface's own `KeyBack`/`KeyForward` on release (the X-button branches of `forwardMouse` are gone). A page inside a web view no longer sees buttons 4/5 (WebView2 went through its own history with them; WebKit did nothing).
  - Test hooks: `darwin.TestSideButtonAt` (through the window's `sendEvent:` at a point), `windows.TestSideButtonAt` (the messages at a point). Test: `internal/e2e` `TestSideButtonsOverWebView` (a router whose page is a web view goes back and forward with the side buttons pressed over it).

## `v1.0.0-beta.17-actnow.14`

Origin: Refto (Act) thread #232 (2027-01-01, a user's screenshot): Settings → Shortcuts, a shortcut's keys clicked to record new ones, then Escape — meant to cancel the recording — closed the whole Settings dialog. Refto's recorder took keys with `OnKey` on its button, which sees a key only while that button has the focus; Escape that reaches no focused element is the dialog's (`escapeLayer`), and the menus' key equivalents come before the window on a Mac.

- **`Element.CaptureKeys(fn func(KeyEvent) bool)`** (`ui/capturekeys.go`; `engine.key` and `engine.rawKey` ask it first, after a gesture's Escape): while the element shows, fn sees every key before the focus and its parents, the overlays' shortcuts, Escape closing the layer on top, the window's shortcuts — and, through the host's key capture (`keyCaptureHost.captureKeys`, the one `ShortcutRecorder` uses), before the menus' key equivalents on a Mac. A key fn leaves (Tab) goes on as without it. The last shown element made so takes the keys; it lasts as long as the element (as `OverlayShortcut`). `ShortcutRecorder`'s start and stop share the host's capture through `engine.syncKeyCapture` (on while either wants it).
  - Tests: `TestCaptureKeysInDialog` (Escape cancels the capture and keeps the dialog; a second Escape closes it; Cmd+K and Delete go to it, not the window's shortcut, with the focus elsewhere; Tab goes on), `TestCaptureKeysLastShownWins`; `TestShortcutRecorder*` unchanged.

## `v1.0.0-beta.17-actnow.13`

Origin: Refto (Act) thread #188 (2026-12-31, the notch shelf's watcher: one timer, not the app's own guard beside MyGo's).

- **The active app's pointer at rest is read twice a second, not left to the monitor at rest** (darwin `internal/darwin/pointerwatch.go`, `pollActiveRest`; `internal/darwin/app.go`): a global monitor hears only other apps' moves — the active app's go to its key window — so at rest in front of its own app the watcher missed the pointer coming (Refto kept a guard of its own reading it beside the timer). Now, after 15 reads at rest, an active app's timer goes on at 1/2 s (the monitor at rest waits only while another app is active), and the app becoming active reads on the timer again (`pointerAppActive`).
  - Numbers (Refto's `scripts/shelf-perf-check.sh` on mac-mini, 1920×1080, with Refto's guard gone): behind another app at rest CPU 0.88% → 0.22%, wakeups 122 → 68 a second; in front at rest 1.18% / 323 → 1.20% / 281; in front with the hand on the mouse 5.67% / 1,543 → 6.11% / 1,673 (noise); not watching about 10 a second as before.
  - Tests: `./internal/darwin` pointer tests and `.` on mac-mini; Refto's `shelf-check.sh`, `shelf-front-check.sh` (front, full screen, behind: hover opens, leaving closes) and `shelf-perf-check.sh` pass.

## `v1.0.0-beta.17-actnow.12`

Origin: Refto (Act) thread #188 (2026-12-30, the notch shelf's cost while it waits) and thread #210 (2026-12-30, long Markdown documents rebuilt).

- **The pointer watcher reads the pointer at a pace its distance from the watchers' regions says, and not at all at rest** (darwin `internal/darwin/pointerwatch.go`; `platform.PointerRegioner`, `PointerWatcher.SetRegions` hints the backend; `platform.PointerNow.PollEvery`, `mygo.PointerCheck.PollEvery`):
  - Cause: a global monitor of every mouse move (any app) woke the app on each one, about 2,300 times a second while the hand was on the mouse, and the monitors were never removed; at rest a 4 Hz timer still woke it about 265 times a second.
  - Now: an NSTimer reads the pointer 30 times a second within 300 points of a region, 10 within 1,000, 4 beyond or with no region (a pointer at 4,000 points a second is near before the next read); while the primary button is held, at least 10. After 15 reads find it where it was, the timer stops and a global monitor of moves and drags waits for the next one (it goes with the first). A global monitor of the primary button's presses and releases, and a local one (the app's own moves too), serve all watchers. All of it goes with the last watcher. `RefreshPointer` restarts the timer if neither it nor the monitor at rest is there, or the pointer moved unheard. The blocks of the timer and of the monitor at rest are made once.
  - Numbers (Refto's `scripts/shelf-perf-check.sh` on mac-mini, 1920×1080, wakeups a second): behind another app with the hand on the mouse 2,331 → 590 (CPU 3.05% → 0.6%); shelf's hover and drop off 2,174 → 9; at rest after use 27 → 30 (the 4 Hz timer had made it 267).
  - Tests: `TestPollPace`, `TestRegionDistance`; Refto's `shelf-check.sh` (pill, drops from Finder, Safari, Chrome), `shelf-front-check.sh`, `shelf-drag-check.sh`, `capture-notify-check.sh` on mac-mini pass.
- **text: up to 16,384 layouts are kept, not 2,048** (`internal/text/layout.go`, still within the 64 MB live budget): a long document's blocks laid out again in their order each pushed the next out just before its turn (LRU thrashing). Refto's Markdown preview, one rebuild: 600 blocks 117.6 → 6.8 ms, 1,000 blocks 188.7 → 13.0 ms; resident heap unchanged.
- **ui: a text made anew takes the shaping of the retired node it replaces** when its layout params (all but width), colour and plain/rich match and the old layout fits the width (`ui/texthandoff.go`; cleared at the frame's end; otherwise laid out as before). Refto's long Markdown rebuilds: 600 blocks 110 → 11 ms, 1,000 blocks 186 → 44 ms; mounting 600 blocks 186 → 37 ms. Test: `ui/texthandoff_test.go`; Refto's snapshots (1,893 images) pixel for pixel the same as on actnow.11.

Tests on mac-mini: `./internal/darwin` (pointer tests) and `.`, `./ui`, `./ui/markdown`, `./internal/text` pass, but for the known `TestWebViewPlacement` (0.31 px) and `TestRegisterFontVariation` (the mini, as on actnow.11).

## `v1.0.0-beta.17-actnow.11`

Origin: Pik (ActNow, on the Win11 ARM64 VM, 2026-12-30), relayed by Refto (Act) thread #210: a window that had built a frame before it first showed, while another window drew first, showed that frame with the other window's pictures in place of its icons and paths (Pik's menu bar popup: every icon drawn as the colour picker's magnified grid). Refto on Windows can be hit the same way.

- **A frame that waited to show paints again where another window drew in the shared atlases since** (`ui/window.go`, the surface's frame: `(h.unshown || again) && (e.atlasesMoved() || e.atlasesWritten())`):
  - Cause: windows share the atlases of glyphs and masks; the masks a frame draws for the first time sit in their transient room for that frame only. A frame built outside one the surface asked for (`unshown`: input as the window comes up, a capture, Settle) or not drawn by the GPU (`deferred`) is shown later as it was; it was painted again only where another window had repacked the atlases (`atlasesMoved`), not where it had merely drawn in them, over those masks. `capture` already checked both (#750).
  - Fix: either paints it again before it shows. Only such a frame does (one that waited); frames drawn as the surface asks are as before, so a window drawing every frame does not make the others paint whole again.
  - Test: `TestUnshownFrameAfterAnotherWindowDrew` (atlases of its own: a wedge's frame captured, not shown; another window draws a different wedge; the first then shows, pixel for pixel as the same view drawn alone). It fails without the fix.

Tests on mac-mini: `./ui` passes, but for the known `TestWebViewPlacement` (0.31 px).

## `v1.0.0-beta.17-actnow.10`

Origin: Refto (Act) thread #210 (2026-12-30, a PDF shown in PDFKit's `PDFView` on Refto's item page, `ui.NativeView`, in place of WebKit's PDF plugin): the touchpad's gestures over the view went to it alone, so Refto's paging (two fingers past the top or bottom go to the item before or after), pinch in to close and sideways swipes never heard them; and over a toast or menu Refto painted over the view, the view's own cursor (the I-beam) showed.

- **A touchpad's gestures over a view of a native module are shared as a web view's are** (`ui.SetNativeGestures`, `ui.NativeGestures`; `platform.ViewGestures`, `platform.GestureView`; `internal/darwin/view_events.go`):
  - The window's `sendEvent:` (MyGoWindow, MyGoPanel) sees the scrolls, pinches, smart zooms and swipes over such a view first, and routes them as `SetGestures` does a web view's (`webview_gestures.go`, wheelroute): sideways first, a pinch whose fingers close first, those going first toward an edge the view's scroll view is scrolled to go to the content; the rest, and all of them while `ZoomedIn` says the view is zoomed in, go to the view. A gesture's events held until it is decided are sent through `sendEvent:` again (`replay`).
  - The view's scroll view under the pointer says exactly which edges it is at (`viewPinned`; all four where nothing scrolls): `wheelroute.Routing.Exact` decides toward a pinned edge at once, without asking the page as a web view's does.
  - A view gone forgets its gestures (its handle may be another's). Set before or after the view is hosted, in every window showing it.
  - Tests: `TestNativeGestures` (ui), `TestDecide` exact cases (wheelroute), `view_events_test.go` (`pinnedEdges`, flipped or not).
- **Where the content paints over such a view, the view does not set the cursor** (`viewEvent`: `cursorUpdate` of its tracking areas dropped there, and the content's cursor set again after a move the view heard). Checked on mac-mini (Refto's `scripts/pdfkit-check.sh`, `tools/cursor-watch`): over a toast covering the PDF the cursor stays the arrow; over the PDF's text, PDFKit's I-beam.
- The view's keys and Tab come back to the content as a web view's (`byWebView` holds views of native modules too).

Tests on mac-mini: `./ui` passes, but for the known `TestWebViewPlacement` (0.31 px); `./internal/wheelroute`; `./internal/darwin` fails as on actnow.9 alone (`TestNonASCIIKeyEquivalent`, `TestSecretSetEmpty*`: the mini's keyboard layout and keychain).

## `v1.0.0-beta.17-actnow.9`

Origin: Refto (Act) thread #210 (2026-12-30, the user on mac-air): in Refto's infinite canvas, after selecting and clicking about, a card's drag image stayed on the pointer; clicks did nothing, deselecting did not clear it, only switching the grid's layout did. The trigger was not reproduced on mac-mini (real HID sliding taps, synthetic window events); these close the ways MyGo's drag state can outlive the gesture.

- **No drag of data starts as the button goes up** (`ui/input.go` `pointerUp`, `ui/dragdrop.go` `move`, `Engine.releaseMove`):
  - Cause: a release at another point than the last move runs the move first; past the 4-DIP threshold that started a drag of data (`DragData`/`DragDataFrom`) with the button already up, a system drag session (macOS: `beginDraggingSession` on the last mouse-down) with no button to end it.
  - Fix: the release's move starts no drag of data (a value drag still may, and ends at once as before); on macOS `startDraggingItems` also refuses a drag when no button is down (`pressedMouseButtons`), answering canceled, as file drags already did.
  - Test: `TestReleaseMoveStartsNoDataDrag` (a press, the release 12 DIPs off: a click, no drag; press and move still drag).
- **A press gives up a drag of data left over** (`dragger.press`):
  - Cause: a drag of data waits after the release for the system's end (`Done`); where that never came, the drag stayed active and every press after it went to it, not to the window.
  - Fix: a new press while such a drag is active cancels it (`cancelDataDrag`) and ends it here, as switching the view did.
  - Test: `TestPressEndsAStaleDataDrag` (the drag's result canceled, the click after it goes through).
- **A source that goes mid-drag still hears the end** (`valueDrag.dragging`, `dragger.end`):
  - Cause: `OnDragging(false)` went only to the source still in the tree; a source rebuilt or removed while dragged (a cell scrolled or relaid out) never heard it, and Refto's dimmed card stayed dimmed.
  - Fix: the drag keeps the `OnDragging` it started with and calls it at the end when the source is gone.
  - Test: `TestDataDragSourceGoneHearsTheEnd`.

Tests on mac-mini: `./ui` passes, but for the known `TestWebViewPlacement` (0.31 px); `GOOS=darwin go vet ./internal/darwin/`.

## `v1.0.0-beta.17-actnow.8`

Origin: Refto (Act) thread #210 (2026-12-30, the beta.24 smoke test on the Win11 ARM64 VM, 1439×931 at 96 DPI): right-clicking an item in the upper part of Refto's grid opened its menu (about 24 items, 710 DIPs, in a window 880 high) cut off at the window's bottom; "Ask AI", "More", "Archive" and "Delete" were reachable only with the keys, behind a thin scroll bar. Refto draws its menus in the window on Windows (`SetMenuPresentation(PopoverMenus)`); right-clicking lower down, the menu flipped above and showed whole.

- **A context menu with room neither below the pointer nor above it moves into the window** (`ui/layer.go` `layoutLayer`):
  - Cause: a layer placed at a point (a context menu: no anchor, zero width) went below the pointer, or above where there was more room, and was cut to the room on that side, scrolling, even where the window was higher than the menu.
  - Fix: where the menu is higher than the room on the side it goes to, it is moved into the window, as the system's menus are: below, its bottom at the window's (less the margin); above, its top at the window's. It is cut, and scrolls, only where the window is lower than the menu. Menus by a button (anchored) are as they were.
  - Test: `TestPopoverMenuMovesIntoTheWindow` (8 items in a window 330 high, right-clicked at y 120: all of it in the window, its bottom at the window's; in a window 120 high it fills it from the top). Refto: `TestItemMenuMovesIntoTheWindow` (`internal/apptest/browser`), which fails on actnow.7.
- **A Win32 menu taller than the screen shows its scroll arrows** (`internal/windows/menudraw.go` `menuInside`, `paintMenuArrows`, `repaintMenuArrows`):
  - Cause: Windows puts the arrows of a scrolling menu in its window's frame, above and below the items (the window 910 high, its client 866, for 60 items on the VM). MyGo's `WM_NCPAINT` painted the whole frame in the menu's background and returned, so the arrows never showed: the menu looked cut off, with blank bands at the top and bottom.
  - Fix: MyGo paints the arrows itself in those bands, in WinUI's look: Segoe Fluent Icons' ChevronUpMed/ChevronDownMed in the secondary text color, over the menu's background (or the veil, with the material). Windows also draws its classic grey bands and triangles outside `WM_NCPAINT`, when the menu scrolls (a held arrow, the keys) and when the pointer goes over an arrow, so the frame is painted again after `WM_PAINT`, `WM_TIMER` and `MN_SELECTITEM`.
  - Verified on the VM with a repro program (60 items, light and dark): the arrows show; holding the down arrow and pressing Down scroll the menu with the chevrons kept, and the pointer over an arrow leaves no grey triangle. As in Windows' own menus (checked against a WinForms `ContextMenu` there), resting the pointer on an arrow without pressing and the mouse wheel do not scroll a Win32 menu.

Tests on mac-mini: `./ui` passes, but for the known `TestWebViewPlacement` (0.31 px); `GOOS=windows GOARCH=arm64 go vet ./internal/windows/`.

## `v1.0.0-beta.17-actnow.7`

Origin: Refto (Act) thread #215 (2026-12-29, the whole app in Japanese, Spanish (Latin America), Korean, French, Brazilian Portuguese and German): MyGo's own strings (controls, menus, dialogs, the Windows installer) had no Korean, French, German or Brazilian Portuguese, so Refto in those languages showed them in English.

- **MyGo's own strings in Korean, French, German and Brazilian Portuguese** (`locales/ko`, `locales/fr`, `locales/de`, `locales/pt`; `pt` is CLDR's Brazilian default, beside upstream's `pt-PT`):
  - All 238 messages of `internal/l10n/messages/en.json`, with the same placeholders and plural/select forms (`many` too for fr and pt).
  - Wording follows macOS's own in each language (menus as Apple names them, e.g. de "Widerrufen/Einsetzen/Im Dock ablegen", fr "Rétablir/Présentation/Placer dans le Dock", ko "오려두기/실행 복귀", pt-BR "Recortar/Salvar/Encerrar" in Apple's title case), except where Windows and Linux would read Apple's word oddly: de "Speichern/Datei/Minimieren" (not "Sichern/Ablage/Im Dock ablegen" for minimize), fr "Réduire", ko "바꾸기" for replace. German says du, French vous with narrow spacing before `?`/`:` and « », Korean is 해요체 in sentences and nouns in menus.
  - `go generate ./internal/l10n` wrote their `locale_gen.go`, `internal/l10n/languages_gen.go` and the Windows installer's imports (`cmd/mygo/locales_gen.go`); nothing else changed.
- **`Tester.TruncatedTexts`** (`ui/tester.go`): the texts the last frame drew cut (`truncatedDrawn`), in tree order, skipping hidden and exiting nodes, so that Refto's screenshot tests can find strings too long in a language. Test: `TestTesterTruncatedTexts`.

Tests on mac-mini: `./internal/l10n/...` (its catalog test imports the new locales), `./i18n`, `./cmd/mygo`, `.` and `./ui` (`Locale|Lang|L10n|Message|TestTester`) pass.

## `v1.0.0-beta.17-actnow.6`

Origin: Refto (Act) thread #208 (2026-12-29, annotating a video in its detail page): over a video playing in a placed web view, Refto's annotation mode sets a pin cursor on the content that covers the page; at the first mouse move the cursor turned into the arrow and stayed (or flickered between the two each move). In a 60 fps ScreenCaptureKit recording on mac-mini (macOS 26.5.1) the pin cursor lasted one frame after each scripted move.

- **Where the content covers a placed web view, WebKit's mouse tracking no longer hears the mouse** (`internal/darwin/webview_tracking.go`, called from `registerWebViewClass`):
  - Cause: a WKWebView's tracking areas are owned by a `WKMouseTrackingObserver`, not the view (seen on macOS 26.5.1: two areas owned by the observer, options 551 and 577, and one by the view). AppKit sends their `mouseMoved:`, `mouseEntered:` and `cursorUpdate:` to the observer, which passes them to the page without going through `MyGoWebView`'s overrides (which already drop them where covered, `webview.go`). So the page set its own cursor under the content.
  - Fix: once WebKit is open, those of the three methods `WKMouseTrackingObserver` defines itself (on macOS 26.5 `mouseMoved:` and `mouseEntered:`; an inherited one is left alone) are replaced (`method_setImplementation`) by ones that drop the event where the content covers every web view under the pointer (`surface.webViewAt` is nil while a placed web view's clip holds the point), telling such a page once that the pointer left it; elsewhere, or with no surface, they call WebKit's own. `mouseExited:` is left as it is. Where WebKit has no such class nothing changes.
  - Test: `TestTrackingObserverPatched` (with WebKit loaded, `mouseMoved:` is replaced; no event is not covered).
  - Verified in Refto: a 60 fps recording of the annotation mode over a playing video (the pin cursor stays through moves and at rest), and the pages of a post and of a web page in Refto's detail view keep their link hand and text I-beam.

- Also in this tag (a test only): Refto #203: a drawn menu scrolled to an item as it opens (`ScrollIntoView` asked as the item's content is made, or in its first frames) paints its rows where they scrolled — Refto's #182 workaround (asking again in 12 frames with `Repaint`) was for beta.9-actnow.4.14 and is not needed on beta.17. Test: `TestMenuScrolledAsItOpensPaints` (each frame's incremental render equals a whole one; a full repaint changes nothing).

## `v1.0.0-beta.17-actnow.5`

Origin: Refto (Act) thread #197 (2026-12-28, the Windows smoke test on the Win11 ARM64 VM): on a board, Ctrl+A, Ctrl+C and Ctrl+V did nothing (the context menu's Paste, Delete, Ctrl+Z and Ctrl+G worked), and exporting a board as "poster", typed over the suggested "画板 2.png", saved a file with no extension. (Made first on the 4.x line as `v1.0.0-beta.9-actnow.4.17`, `c5d858ef7` and `c1f38b019`, which Refto never shipped.)

- **Where the window sees the keys first, an edit command the content left goes to what observes input around the focus** (`ui/hooks.go` `commandKey`, `menuKeysFirst`, `observesCommands`):
  - On Windows the key reaches the content first. A key the content leaves goes to the menu's edit role, which asks `SurfaceCommandEnabled` before it runs.
  - Off macOS, `commandKey` used to say no, so the item stayed grayed and the key was dropped.
  - Now Select All, Copy, Cut and Paste (the `platform.EditCommands`) are enabled and taken when an element around the focus has `ObserveInput`. That element sees the command as `InputCommand`, as macOS's responder chain hands the view its `selectAll:`. With no such element, nothing changes.
  - Zoom stays with its key, and macOS still sends an edit command to the shortcuts of its key.
  - Tests: `TestEditCommandsReachObserversWhereKeysComeFirst`, `TestEditCommandsGoToShortcutsWhereMenusComeFirst`.
- **Windows: a save dialog adds the default name's extension to a name typed without one** (`internal/windows/dialog.go`, `platform.SaveExtension`):
  - Upstream's `IFileDialog::SetDefaultExtension` (#4372) takes the extension only from the filters, and Refto's export gives none.
  - The extension now comes from `DefaultPath`'s name first, then from the filters.
  - With no `Filters`, the dialog shows that type as its one file type ("PNG (*.png)") instead of an empty Save as type.
  - Test: `TestSaveExtension`.

## `v1.0.0-beta.17-actnow.4`

- 4.16's patch (Refto #196, below under `v1.0.0-beta.9-actnow.4.16`): a key that types in the focused field is the field's — `engine.key` skips the `OnKey` of its ancestors (on beta.17 the handler is `ext.more.onKey`); `ui.Sidebar` leaves a field inside it its keys; `Tester.TypeKey`. Tests `TestTypingKeys*`. (4.15's `DragOptions.Origins`, Refto #193, has been in this line since actnow.1.)

## `v1.0.0-beta.17-actnow.3`

- Upstream's sidebar keys now scroll the item they choose into view; a sidebar with entries not built (`SidebarEntry`, ours) leaves that to the app, which builds the rows in view and brings the chosen one there itself: the reveal went to a row's place as last laid out while the app was moving it (Refto's folder tree, `TestFolderTreeKeysOutOfView`). Test `TestSidebarEntryKeysLeaveScroll`.

## `v1.0.0-beta.17-actnow.2`

- `mygo.Protocol` kept as a thin forward to package `protocol` (`protocol_compat.go`), because actnowkit's `feedbackui` (v0.25.0) still calls `mygo.Protocol.Handle/IsHandled`. Build tag `mygo_nocompat` leaves it out; `TestLinksNoHTTP` checks with it so the no-HTTP link guarantee still holds. New code uses package `protocol`.

## `v1.0.0-beta.17-actnow.1` (Rebased Onto Upstream `v1.0.0-beta.17`)

Origin: Refto (Act) thread #188 (2026-12-28, the 2026-12 upgrade). The `v1.0.0-beta.9-actnow.4.x` line (103 patches, last `v1.0.0-beta.9-actnow.4.15` = `f70418505`) is replayed onto upstream `v1.0.0-beta.17` with `git rebase --onto v1.0.0-beta.17 v1.0.0-beta.9`. 101 patches stay; every patch Refto names as required (d20f04b35, 83a2d0db9, 73be017f3, 9c59b057b, 49cf3a2e2, e1178b366, 783def50f, 201ed312a, 184df92c4, 360417760, 9c40962c6, 1c7b7f979, 6f8483691, 748df61e6, 763caba76, f70418505) is in it.

Dropped, as upstream now does the same:

- `a515fcddd` notification buttons and text replies (Inboxly): upstream `NotificationOptions.Actions` + `OnNotificationAction`. Refto uses neither.
- `3708c491a` `Passive` / `NotificationStatus` (Inboxly): upstream `NotificationOptions.Level` (`NotificationPassive`). Refto does not use `NotificationStatus`.

Partly absorbed (the rest kept):

- `96019281a` posed clips: absorbed. The `frameClip` half is upstream #3352 (`scene.MovedClipOp` folds the scale), and the `markEnclosing` posed check is upstream #3340, which cuts a clip that shares the drawing's transform in the shader (upstream's `TestScaledSquareClipSharesTheDrawing` failed with ours). Our `TestPosedClipsCutInTheShader` stays.
- `73be017f3` opacity groups: retiring a node's transient layers is upstream's `letGoOfLayers`. The canvas sweep under churn and the instance floor of 64 for small layers stay.
- `fa90dccf3` stable parent: upstream `e.kept(c.parent)`. Only the test stays.
- `e1178b366` 4.6 parity: hiding hover tips on a scroll is upstream's `tipState.scrolled(id)`. The rest stays, with fields on `x.more` / `x.scroll`. The secondary press told to `OnPointer` before a context menu now skips elements that hear upstream's `OnMenuPress` (a terminal, a collection's rows), which learn of it that way, and the press goes to what is under the pointer after an `OnPointer` rebuilt it.
- `a8d622189` updater transport and resume: resuming a download moved into `internal/updatehttp` (`Get` resumes with Range/If-Range, `TestGetResumes`). `Updater.SetTransport` is dropped for upstream `plugins/updater.SetHTTPClient`.

Kept and adapted:

- `9c59b057b` idle style reclaim: still needed. Upstream's `tidy` frees a window's retired nodes only while it is out of sight; a host holding frames while the window shows (`TestStylesBetweenFrames`, rebuild) still grows without it. A binding's layer now changes its style in place upstream, so every path that grows the table (`commit`, `addOwn`, resolved styles: `styleTable.grew`) asks the idle sweep, and retiring a node asks for the idle recycle as before.
- `cursorImg` and `onExpand` moved to `moreExt`: `nodeExt` stays in the 128-byte class (`TestNodeExtPackedSize`).
- `webview_gestures.go`'s private selectors are named in `spi.go` (empty in `spi_appstore.go`; `TestSPIOnlyInSPIFiles`).

Tests on mac-mini (`go test ./...`, darwin): everything passes but what also fails at `v1.0.0-beta.9-actnow.4.15` or upstream `v1.0.0-beta.17` on that machine: the keychain's `TestSecretSetEmpty*`, `TestNonASCIIKeyEquivalent`, `TestRegisterFontVariation`, `plugins/render` `TestRateLimitsAndColorimetry`, `TestWebViewPlacement`. `go vet` passes for darwin, windows and linux.

Merged with an upstream API of the same name (apps change as noted):

- `14a4489f7` release signature: kept beside upstream `signature2`. The updater takes `signature2`, or else `Release` when the app has no post-quantum key. `mygo build` writes both.
- `e90655ffe` gesture phases: upstream added `ScrollEvent.Phase` (`ScrollPhase`). Ours is now `ScrollEvent.Gesture` (`GesturePhase`) and `platform.SurfaceEvent.Gesture`. Apps reading `ev.Phase` as a `GesturePhase` read `ev.Gesture`. `Pinch.Phase` is unchanged.
- `45aaf1607` drag: `DragOptions.Local` is dropped for upstream `DragOptions.LocalOperations` (same meaning). The multi-item preview frames sit on upstream's promise items.
- `4242a1a26` `DropEffect`: kept as the untyped fallback in upstream's `valueOperation`. A typed `OnDropOperation` wins; `None` passes to the ancestors.
- `c0937c1f3` Windows local drag operations: the `localDragState` (in-process targets negotiate `LocalOperations`; OLE sees only `Operations`) sits on upstream's `runDataDrag` and `oleEffect`. Its drop flag is `localDropped`, apart from upstream's `dropped` (QueryContinueDrag).
- `65707d758` `SetSystemGuard`: also guards upstream's new `Shell.RevealItem` (`GuardShowItem`) and `Shell.LaunchExecutable` / `LaunchAppWithOptions` (`GuardLaunchApp`).
- `locales/es`: upstream's 11 new strings are translated.
- Theme `AccentFill` is palette token 23, as upstream's `MenuHighlight` took 21 and 22. `Context` keeps upstream's `scaleSig`; ours is `pixelScaleSig`.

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
- **Settle layout after right-click `OnPointer` before `ContextMenu` hit-test** (`ui/input.go`, `ui/parity46_test.go`): When secondary-press pre-notification (`OnPointer(PointerPress)`) mutates signals that synchronously rebuild a `ui.Dynamic` subtree (leaving newly created nodes at `0×0`), run `e.layout()` whenever `e.needsLayout()` is true before re-running `e.deepHit(p)` for `e.contextMenu`, ensuring right-click menus on dynamic canvases open reliably under both `SystemMenus` and `PopoverMenus` (and stay open across `WM_RBUTTONUP`) (`TestRightClickOnPointerBeforeContextMenu/Dynamic_rebuild_in_OnPointer_still_opens_ContextMenu`).
- **Fix Windows ARM64 WebView2 cross-origin zoom reset overshoot** (`internal/windows/webview_zoom.go`, `webview_zoom_test.go`, `abi_arm64.go`, `abi_amd64.go`, `webview.go`, `window.go`): Track ARM64 CSS-compensated zoom via `scriptZoomState` across `LoadURL`/`LoadHTML`/`navigationStarting`/`navigationCompleted` and `SetZoom`. When WebView2 resets controller `ZoomFactor` on cross-origin navigation while a navigation is in flight, sync `userZoom` without multiplying `f/old` into `w.zoom` (preventing `userZoom=2.0 -> SetZoom(1.0) -> origin reset 1.0` from overshooting to `0.500`), while still re-applying `style.zoom = w.zoom / userZoom` on same-origin `navigationCompleted` and tracking in-page `Ctrl+Wheel` normally (`TestScriptZoomCrossOriginResetDoesNotOvershoot`, `TestScriptZoomSameOriginPreservesCSSCompensation`, `TestScriptZoomInPageCtrlWheelAndUserCrossOriginNavigation`, `TestScriptZoomAppTargetAcrossOriginAndCancelledNav`).

### `v1.0.0-beta.9-actnow.4.9` (macOS Embedded WebView Loading / `EdgesPage` Residual Momentum Drop)

- **Drop residual trackpad momentum glides on embedded macOS WebViews during loading and `EdgesPage`** (`internal/wheelroute/wheelroute.go`, `wheelroute_test.go`, `internal/darwin/webview.go`, `webview_gestures.go`, `window.go`):
  - Add `(*wheelroute.Router).ResetGlide()` to release held events, finalize dropped-glide logging, and reset gesture state to `routeNone` without altering `Routing`.
  - In `(*wheelroute.Router).Scroll`, keep dropping orphaned `Momentum` events in `routeNone` even when `!r.routing.Active()` (`EdgesPage`, `Sideways: false`), while fast-pathing fresh `PhaseBegan`/`PhaseMayBegin` gestures directly into `routePage` with zero 3pt buffering or `AskWait` delay so new user scrolls and their own momentum reach the page immediately (`TestRouterDropsOrphanedMomentumWhenInactive`, `TestRouterResetGlideDropsNextMomentum`).
  - Route all embedded `MyGoWebView` `scrollWheel:` events (excluding `ScrollToContainer`) through `w.routeScroll(ev)` instead of gating on `w.gest.routesScroll()`, initialize `w.scroll.Env` in `NewWebView` (with nil-guard fallback in `routeScroll`), keep `swipeWithEvent:`'s `w.gest.routesScroll()` gate unchanged, and call `w.scroll.ResetGlide()` in `LoadURL`, `LoadHTML`, and `LoadFile` for embedded WebViews (`w.host != nil`).

### `v1.0.0-beta.9-actnow.4.10` (Mutable `LightDark` Pairs for App Themes)

Origin: Refto (Act) branch `pi/themes` (2026-12-18; initially trialled as `v1.0.0-beta.9-actnow.4.9-themes.1` / `360417760` and promoted into `.4.10` on merge to `main`): six colour themes (Midnight Purple, Snow Blue, Sakura Pink, Graphite Gold, Pine Green, Sunset Orange), each with a light and a dark variant. Refto's ~700 static design colours are `style.LightDark` pairs (paint-time light/dark, no per-element closure); a theme switch has to change what they show without rebuilding views.

- **`style.NewLightDark` and `style.SetLightDark`** (`style/color.go`, `style/color_test.go`): `NewLightDark(light, dark)` takes a pair of its own (never shared through `LightDark`'s de-duplication index, even for the same colours); `SetLightDark(c, light, dark)` swaps such a pair whole (pairs are now `atomic.Pointer[[2]Color]`, so painting still reads them without the lock), and refuses `LightDark`'s shared pairs and plain colours. Elements holding the colour show the new sides on their next paint; the app gives each window its theme again (`Context.SetTheme`), which already marks every node for repaint (`TestSetLightDark`).

### `v1.0.0-beta.9-actnow.4.11` (Groups Paint Again After Their Parent Leaves Z Order)

Origin: Refto (Act) thread #99 (2026-12-22, grid video cards): a card's chosen outline (`DynamicOn`) built while the video's hover frames (`ZIndex(5)`) showed was never drawn again once the frames went, so a chosen video looked unchosen. Refto worked around it by giving the outline a ZIndex of its own (Act `9923d439`); this fixes the engine.

- **A parent painting in z order invalidates its groups' ink and indexed rows, not only their paint marks** (`ui/zorder.go` `settleGroups`, `ui/zorder_groups_test.go`): while any child (groups flattened) has a ZIndex or is sticky, the parent paints its groups' children itself and `settleGroups` cleared the groups' `painted`/`dirtyPaint` each frame. The marks are what tells a group's cached ink (`engine.inks`, `inkOf`) to be worked out anew, so what came into a group meanwhile (an element where the group had been empty) left it with the ink it had before — empty — and once the ZIndex child went and the parent painted in tree order again, `node` culled the group as out of view (`inkOutOfView`) on every frame. `settleGroups` now also drops the group's ink (`inks[c].ok = false`) and, for a group with a flow index (a long `For`), widens its painted range (`flow.visA/visB = 0, len`) so that the first paint by the index unmarks rows that painted in z order but are out of view now (else, scrolled away in the frame the parent left z order, they would later copy ops from a scene that no longer holds them). Tests: Refto's case (`TestZIndexGroupJoinedWhileOrdered`); every order of a ZIndex strip and a ring coming and going five steps deep, in `Dynamic`/`DynamicOn`/`Show`/nested/`For` wraps, the strip above and below, the parent clipping or not, each step checked and checked again a frame later for reuse (`TestZIndexGroupsEveryOrder`); rows of an indexed `For` grown and shrunk while ordered (`TestZIndexGroupFlowRows`), and scrolled away in the frame the parent leaves z order then back (`TestZIndexGroupFlowScrolled`).

### `v1.0.0-beta.9-actnow.4.12` (A Focused Text Input Keeps the Keys That Type)

Origin: Refto (Act) thread #119 (2026-12-24, a user's report): in the inspector's tag field (and every other field) the letter C typed nothing and the toast said "Copied 1 file". The grid's single keys (C copies the card under the pointer, P pins, E shows in Finder…) are `OverlayShortcut`s; a text input does not take a plain letter in its key handler (its text comes from the input method after the key), so the overlay took it and the key was reported handled, which on macOS keeps it from `interpretKeyEvents:` — no `c`, no pinyin composition. `Tester.Type` sends only text, so Refto's tests (and MyGo's) never saw it.

- **A key that types, left by an editable text input with the focus, goes to no overlay's or window's shortcut** (`ui/input.go` `engine.key`, `focusTypes`; `ui/typing_keys_test.go`): after the focused element and its parents have seen the key, a key `typingKey` tells (a letter, a digit, punctuation or Space, with Shift; with Option on macOS only, where it types ™ and the like) while an editable `textEdit` has the focus is reported not taken, so the platform hands it to the input method. Read-only inputs, buttons and other focus, `TextClient` elements (which take their keys themselves), and keys with Cmd/Ctrl or that do not type (Escape, arrows, Enter) reach `OverlayShortcut`/`Shortcut` as before (`TestTypingKeysStayInTextInput`).

### `v1.0.0-beta.9-actnow.4.13` (A Surface Window's First Responder Is Made in Its Window)

Origin: Refto (Act) thread #167 (2026-12-26): every Refto start logged AppKit's `ERROR: Setting <…> as the first responder for window <MyGoWindow …>, but it is in a different window ((null))! This would eventually crash…`. `fillWindow` made the surface view the first responder before the view was the window's content, i.e. while it was in no window.

- **`fillWindow` sets the content view first, then makes the surface the first responder** (`internal/darwin/window.go`): the error is gone from the unified log of a Refto start on mac-mini (it was there on every start with `actnow.4.12`); the surface still takes the keyboard at once.

### `v1.0.0-beta.9-actnow.4.14` (A Posed Web View Is Clipped Where Its Clip Shows)

Origin: Refto (Act) thread #169 (2026-12-26, live web pages on a board): a page laid out at its card's size inside a posed (scaled, moved) box spilled past the canvas's clip once the card reached the canvas's edge, or was cut where the box had been laid out rather than where it shows.

- **`place` clips a posed web view by the shown clip of its ancestors** (`ui/webview.go`): it used to pose the unposed clip (`clipOf`) with the web view's own pose, which is right only while no ancestor clip cuts the element. It now takes `shownClipOf` (the ancestors' clips where they show) intersected with the posed frame (`TestWebViewScaledClippedWhereItShows`: inside, past the right edge, and laid out outside but moved inside the clip). `TestWebViewPlacement` (unposed, H 249.31 vs 249) fails on mac-mini with and without this change.

### `v1.0.0-beta.9-actnow.4.15` (A Data Drag Lifts Its Previews From Where They Show)

Origin: Refto (Act) thread #193 (2026-12-28, the notch shelf's drag out, after the user's recording of Photos): Photos' (and Finder's) multi-item drag lifts each picture from its own cell and gathers them under the pointer as a pile; a drag given up sends each back to its cell. MyGo started every item at the pointer, so neither could be done.

- **`transfer.DragOptions.Origins` / `OriginsFrom`** (`transfer/drag.go`, `ui/dragdrop.go`, `drag.go`, `internal/platform/drag.go`): where each preview starts, in the source window's DIPs (as `Element.Bounds`); `OriginsFrom` is asked on the main thread as the drag starts, after `PreviewFrom` (`TestDragOrigins`). Each preview keeps its size, centred on its origin.
- **macOS: items start at their origins and the session's `draggingFormation` is `NSDraggingFormationPile`** (`internal/darwin/surface_drag.go`): AppKit animates them to a pile under the pointer (its count badge as before), and `animatesToStartingPositionsOnCancelOrFail` now sends each back to its origin. Without `Origins` nothing changes. Other platforms ignore it.

### `v1.0.0-beta.9-actnow.4.16` (A Key That Types in a Field Is the Field's, Not the Elements' Around It)

Origin: Refto (Act) thread #196 (2026-12-28, a user's recording): a new folder's name, in a field in place of its row in the sidebar, took nothing typed — neither ABC nor Pinyin — and after a while the sidebar chose its item "AI 待确认" and the page went there. `engine.key` hands a key to the focused element and then to each of its parents' `OnKey` before 4.11's `focusTypes` guard (#119) is reached; `ui.Sidebar`'s `OnKey` chooses an item by the letters typed, so it took every letter (reporting the key handled, which on macOS keeps it from `interpretKeyEvents:` — no text, no composition), and the "a" of a Pinyin syllable chose the one item whose label starts with a Latin letter. `Tester.Type` sends only text, so the tests never saw it.

- **A key that types in an editable text input with the focus goes to that input's own `OnKey` only, not to its parents'** (`ui/input.go` `engine.key`): `focusTypes` is asked before the chain, and the chain stops at the focused element. Keys with Cmd/Ctrl and keys that do not type (Escape, Return, Tab, the arrows) still go up the chain to the parents' `OnKey`, and on to the shortcuts, as before; read-only inputs, buttons and `TextClient` elements are unchanged (`TestTypingKeysSkipAncestors`: letters, Shift+letter, digits, Space and punctuation type in a field inside a sidebar whose `OnKey` sees none of them; Escape, Return and Cmd+B reach that `OnKey`, Cmd+K the window's shortcut; the sidebar focused, its letters and digits still choose).
- **`ui.Sidebar` leaves the arrows, Home and End to a text input inside it with the focus** (`ui/sidebar.go`): an item renamed in place keeps its caret keys instead of the sidebar choosing another item (Tab still leaves the sidebar).
- **`Tester.TypeKey(mods, key, text) bool`** (`ui/tester_text.go`): the key, then the text only when the content left the key unhandled, as macOS's `keyDown:` does; it reports whether the content took the key. Tests of fields inside containers with an `OnKey` use it instead of `Type` alone.
