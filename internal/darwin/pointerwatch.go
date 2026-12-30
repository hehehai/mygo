//go:build darwin && !ios

package darwin

import (
	"math"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
)

// The pointer as it moves in any app (platform.PointerWatcher): AppKit
// sends an app's windows no mouse moves while another app is active, and
// an event monitor of other apps' moves wakes the app at every one of
// them, wherever the pointer goes (2,000 times a second with a hand at
// work elsewhere, 12-30). So the pointer is read on a timer while there
// are watchers, the less often the farther it is from their regions
// (platform.PointerRegioner): 30 times a second near them, 10 a little
// farther, 4 far or with none — a pointer at its fastest is near before
// the next read (pollPaceFor). Once it has rested (pollRest reads found
// it where it was) the timer stops, and a monitor of other apps' moves
// waits for the next one: the first move takes the monitor away and
// starts the timer again (a timer at rest woke the app some 250 times a
// second, 12-30) — but for the active app, whose moves no such monitor
// hears: it reads twice a second (pollActiveRest), and one becoming
// active reads on the timer again. One global monitor (other apps) of the primary
// button's presses and releases, and one local monitor (the app's own
// events, moves too) serve all watchers: content dragged (the drag
// pasteboard changed since the press) is looked for at each read while
// the button is down. The monitors and the timer go with the last
// watcher.

// pointerWatchers are the watchers' callbacks by id. Main thread only.
var (
	pointerWatchers = map[int]func(platform.Point, bool){}
	pointerWatchID  int
	pointerMonitors [2]id
	// pointerRegions are where the watchers look (PointerRegions), in
	// screen coordinates.
	pointerRegions []platform.Rect
	// pointerPoll reads the pointer; pollEveryNow is its interval, polled
	// where it was last read, still how many reads in a row found it there.
	pointerPoll  id
	pollEveryNow float64
	polled       NSPoint
	still        int
	// restWatch is the monitor of other apps' moves while the pointer
	// rests (the timer stopped).
	restWatch id
	restBlock objc.Block
	pollBlock objc.Block
	// held: the primary button is down (a press seen, its release not
	// yet). dragCount is the drag pasteboard's change count as it went
	// down; dragging tells that it changed since (content is being
	// dragged), until the button goes up.
	held      bool
	dragCount int
	dragging  bool
)

// NSEventMask: the global monitor's left mouse down and up; the local
// monitor's moves and drags too; the monitor at rest's moves and drags.
const (
	globalPointerMask = 1<<1 | 1<<2
	localPointerMask  = 1<<1 | 1<<2 | 1<<6 | 1<<5
	restPointerMask   = 1<<5 | 1<<6
)

// How often the pointer is read (seconds): pollNear within nearDistance
// points of a region, pollMid within farDistance, pollFar beyond or
// with no region; after pollRest reads found it where it was it rests
// (the timer stops).
const (
	pollNear = 1.0 / 30
	pollMid  = 1.0 / 10
	pollFar  = 1.0 / 4
	pollRest = 15
	// pollActiveRest is the pace at rest while the app is active: the
	// moves go to its key window then, not to other apps' (the monitor
	// at rest hears none), and its own monitor hears only those its
	// windows are sent — read twice a second instead (Refto's guard did
	// so beside the timer, 12-30).
	pollActiveRest = 1.0 / 2
	nearDistance   = 300
	farDistance    = 1000
)

// pollPaceFor is the interval between reads for a pointer dist points
// from the nearest region (negative: no region). A pointer crosses
// farDistance in no less than pollFar (4,000 points a second), and the
// rest of the way in no less than pollMid.
func pollPaceFor(dist float64) float64 {
	switch {
	case dist < 0:
		return pollFar
	case dist < nearDistance:
		return pollNear
	case dist < farDistance:
		return pollMid
	}
	return pollFar
}

// regionDistance is how far p is from the nearest of rs (0 inside one),
// -1 with none.
func regionDistance(p platform.Point, rs []platform.Rect) float64 {
	best := -1.0
	for _, r := range rs {
		dx := max(r.X-p.X, 0, p.X-(r.X+r.Width-1))
		dy := max(r.Y-p.Y, 0, p.Y-(r.Y+r.Height-1))
		d := math.Hypot(float64(dx), float64(dy))
		if best < 0 || d < best {
			best = d
		}
	}
	return best
}

// WatchPointer calls fn with the pointer (screen coordinates) and whether
// content is being dragged, on the main thread, as it moves (as often as
// the pace says), and at every press and release of the primary button,
// in any app.
func (screen) WatchPointer(fn func(p platform.Point, dragging bool)) (stop func()) {
	pointerWatchID++
	n := pointerWatchID
	pointerWatchers[n] = fn
	watchPointer()
	pollPointer(true)
	return func() {
		delete(pointerWatchers, n)
		if len(pointerWatchers) == 0 { // nobody to tell
			pollPointer(false)
			restUnwatch()
			unwatchPointer()
			held, dragging = false, false
		}
	}
}

// PointerRegions takes where the watchers look (platform.PointerRegioner):
// the pointer is read at the pace its distance from them says.
func (screen) PointerRegions(rs []platform.Rect) {
	pointerRegions = append(pointerRegions[:0], rs...)
	pollRepace()
}

// watchPointer makes the monitors, if they are not there.
func watchPointer() {
	if pointerMonitors[0] != 0 {
		return
	}
	global := newBlock(func(_ objc.Block, ev id) { pointerEvent(ev) })
	local := newBlock(func(_ objc.Block, ev id) id {
		pointerEvent(ev)
		return ev
	})
	ev := class("NSEvent")
	pointerMonitors[0] = retain(send(ev, "addGlobalMonitorForEventsMatchingMask:handler:", globalPointerMask, uintptr(global)))
	pointerMonitors[1] = retain(send(ev, "addLocalMonitorForEventsMatchingMask:handler:", localPointerMask, uintptr(local)))
}

// unwatchPointer removes the monitors.
func unwatchPointer() {
	for i, m := range pointerMonitors {
		if m != 0 {
			send(class("NSEvent"), "removeMonitor:", uintptr(m))
			release(m)
			pointerMonitors[i] = 0
		}
	}
}

// pollPointer starts or stops reading the pointer.
func pollPointer(on bool) {
	if !on {
		if pointerPoll != 0 {
			send(pointerPoll, "invalidate")
			release(pointerPoll)
			pointerPoll = 0
		}
		return
	}
	if pointerPoll != 0 {
		return
	}
	restUnwatch()
	still = 0
	pollStart(pollPaceFor(pointerDistance(polled)))
}

// restWatchArm stops the timer and waits for the pointer's next move in
// another app (the app's own come to the local monitor).
func restWatchArm() {
	pollPointer(false)
	if restWatch != 0 {
		return
	}
	if restBlock == 0 { // one for every rest
		restBlock = newBlock(func(_ objc.Block, ev id) { pointerEvent(ev) }) // it takes the monitor away
	}
	restWatch = retain(send(class("NSEvent"), "addGlobalMonitorForEventsMatchingMask:handler:", restPointerMask, uintptr(restBlock)))
}

// restUnwatch takes the monitor at rest away.
func restUnwatch() {
	if restWatch != 0 {
		send(class("NSEvent"), "removeMonitor:", uintptr(restWatch))
		release(restWatch)
		restWatch = 0
	}
}

// appActive reports whether the app is the active one.
func appActive() bool { return theBackend != nil && sendBool(theBackend.app, "isActive") }

// pollAt reads the pointer every every seconds from now, if it is read
// on the timer at another pace.
func pollAt(every float64) {
	if pointerPoll == 0 || every == pollEveryNow {
		return
	}
	send(pointerPoll, "invalidate")
	release(pointerPoll)
	pollStart(every)
}

// pointerAppActive: the app became the active one; a pointer at rest is
// read on the timer again (at pollActiveRest once it rests again).
func pointerAppActive() {
	if restWatch != 0 {
		pollWake()
	}
}

// pollWake reads the pointer on the timer again after a rest, if there
// are watchers.
func pollWake() {
	if pointerPoll != 0 || len(pointerWatchers) == 0 {
		return
	}
	pollPointer(true)
}

// pointerDistance is how far the pointer at mac (AppKit's coordinates)
// is from the nearest region, -1 with none.
func pointerDistance(mac NSPoint) float64 {
	if len(pointerRegions) == 0 {
		return -1
	}
	return regionDistance(screenPoint(mac), pointerRegions)
}

// screenPoint is mac (AppKit's coordinates) in screen coordinates.
func screenPoint(mac NSPoint) platform.Point {
	return platform.Point{X: int(math.Floor(mac.X)), Y: int(math.Floor(primaryScreenHeight() - mac.Y))}
}

// pollStart reads the pointer every every seconds.
func pollStart(every float64) {
	loadSurface() // msgTimerBlock
	pollEveryNow = every
	if pollBlock == 0 { // one for every timer
		pollBlock = newBlock(func(_ objc.Block, t id) { pollRead() })
	}
	pointerPoll = retain(msgTimerBlock(class("NSTimer"), sel("timerWithTimeInterval:repeats:block:"), every, true, uintptr(pollBlock)))
	msgSetFloat(pointerPoll, sel("setTolerance:"), every/5) // fires with the system's other timers
	send(send(class("NSRunLoop"), "mainRunLoop"), "addTimer:forMode:", uintptr(pointerPoll), kCFRunLoopCommonModes)
}

// pollRead is a read of the timer: the button while it is held (a drag
// beginning, its end), then the pointer.
func pollRead() {
	changed := false
	if held || dragging {
		changed = buttonCheck(sendInt(class("NSEvent"), "pressedMouseButtons"))
	} else if sendInt(class("NSEvent"), "pressedMouseButtons")&1 != 0 { // a press no monitor saw
		held, dragCount = true, dragPasteboardCount()
	}
	mac := msgPoint(class("NSEvent"), sel("mouseLocation"))
	if mac == polled && !changed {
		if still++; still >= pollRest && !held && !dragging {
			if appActive() {
				pollAt(pollActiveRest)
			} else {
				restWatchArm() // rested: a move wakes it
			}
		}
		return
	}
	if mac != polled {
		still = 0
	}
	polled = mac
	pollRepace()
	pointerAt(mac)
}

// buttonCheck follows the primary button as buttons (pressedMouseButtons)
// has it while it was held: content dragged once the drag pasteboard
// changed, the drag's end once it is up. It reports whether dragging
// changed.
func buttonCheck(buttons int) bool {
	was := dragging
	if buttons&1 == 0 {
		held, dragging = false, false
	} else if !dragging && dragPasteboardCount() != dragCount {
		dragging = true
	}
	return dragging != was
}

// pollRepace starts the timer again at the pace the pointer's distance
// and rest say, if it is not that already.
func pollRepace() {
	if pointerPoll == 0 {
		return
	}
	every := pollPaceFor(pointerDistance(polled))
	if held && every > pollMid { // a drag may begin: its start is looked for often
		every = pollMid
	}
	pollAt(every)
}

// pointerEvent tells the watchers of an event of a monitor.
func pointerEvent(ev id) {
	switch sendInt(ev, "type") {
	case 1: // NSEventTypeLeftMouseDown
		held, dragCount, dragging = true, dragPasteboardCount(), false
	case 2: // NSEventTypeLeftMouseUp
		held, dragging = false, false
	case 6: // NSEventTypeLeftMouseDragged (the app's own)
		if !dragging && dragPasteboardCount() != dragCount {
			dragging = true
		}
	}
	mac := msgPoint(class("NSEvent"), sel("mouseLocation"))
	polled, still = mac, 0
	pollWake()
	pollRepace()
	pointerAt(mac)
}

// pointerAt tells the watchers the pointer is at mac (AppKit's
// coordinates).
func pointerAt(mac NSPoint) {
	if len(pointerWatchers) == 0 {
		return
	}
	p := screenPoint(mac)
	for _, fn := range pointerWatchers {
		fn(p, dragging)
	}
}

// RefreshPointer reads the pointer and the buttons now
// (platform.PointerRefresher), and repairs the watching: a drag believed
// in with the primary button up ends (its release came to no monitor and
// no read saw it up yet), the pointer is read on a timer again if there
// are watchers and neither it nor the monitor at rest is there (or the
// pointer moved unheard), and the monitors are made if they are missing.
// The watchers are not told: the caller is.
func (screen) RefreshPointer() platform.PointerNow {
	mac := msgPoint(class("NSEvent"), sel("mouseLocation"))
	n := platform.PointerNow{
		Point:   platform.Point{X: int(math.Floor(mac.X)), Y: int(math.Floor(primaryScreenHeight() - mac.Y))},
		Buttons: sendInt(class("NSEvent"), "pressedMouseButtons"),
		Active:  theBackend != nil && sendBool(theBackend.app, "isActive"),
	}
	if dragStuck(dragging, n.Buttons) {
		dragging, held, n.Unstuck = false, false, true
	}
	if len(pointerWatchers) > 0 {
		if pointerMonitors[0] == 0 {
			watchPointer()
		}
		switch {
		case pointerPoll == 0 && restWatch == 0: // neither the timer nor the monitor at rest
			pollPointer(true)
			n.Repolled = true
		case pointerPoll == 0 && mac != polled: // a move the monitor at rest did not hear
			pollWake()
		}
	}
	n.Dragging, n.Polling, n.DragTimer = dragging, pointerPoll != 0 || restWatch != 0, held
	if pointerPoll != 0 {
		n.PollEvery = pollEveryNow
	}
	n.Monitors, n.Watchers = pointerMonitors[0] != 0 && pointerMonitors[1] != 0, len(pointerWatchers)
	return n
}

// dragStuck reports whether a drag believed in (dragging) is over: the
// primary button is not down (buttons, NSEvent.pressedMouseButtons).
func dragStuck(dragging bool, buttons int) bool { return dragging && buttons&1 == 0 }

func dragPasteboardCount() int {
	pb := send(class("NSPasteboard"), "pasteboardWithName:", uintptr(nsString("Apple CFPasteboard drag")))
	if pb == 0 {
		return 0
	}
	return sendInt(pb, "changeCount")
}
