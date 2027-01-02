//go:build darwin

package darwin

import (
	"fmt"
	"os"
	"time"

	"github.com/ebitengine/purego"
)

// traceFrames (MYGO_TRACE_FRAMES) writes a line to stderr at each step from
// an input to its frame: a key or a menu item arriving, a frame asked for
// and how it will come (at once, the display link woken or already
// running), the link's ticks, the frames drawn — each with the wall clock
// in microseconds, for the delay from a key to the frame that shows it
// (Refto #230). Unset, nothing is written.
var traceFrames = os.Getenv("MYGO_TRACE_FRAMES") != ""

func tracef(format string, args ...any) {
	if !traceFrames {
		return
	}
	fmt.Fprintf(os.Stderr, "mygo-trace: %d "+format+"\n", append([]any{time.Now().UnixMicro()}, args...)...)
}

// eventAge is how long ago ev happened (its timestamp, the seconds since the
// system started, against the system's uptime now), in milliseconds.
func eventAge(ev id) float64 {
	if !traceFrames || ev == 0 {
		return 0
	}
	at := msgFloat(ev, sel("timestamp"))
	now := msgFloat(send(class("NSProcessInfo"), "processInfo"), sel("systemUptime"))
	return (now - at) * 1000
}

var cfRunLoopCopyCurrentMode uintptr

// loopMode is the main run loop's mode now, for the trace.
func loopMode() string {
	if !traceFrames {
		return ""
	}
	if cfRunLoopCopyCurrentMode == 0 {
		cfRunLoopCopyCurrentMode = mustDlsym(libCF, "CFRunLoopCopyCurrentMode")
	}
	m, _, _ := purego.SyscallN(cfRunLoopCopyCurrentMode, cfRunLoopGetMain())
	if m == 0 {
		return "none"
	}
	defer send(id(m), "release")
	return goString(id(m))
}

var sourceDepth int
