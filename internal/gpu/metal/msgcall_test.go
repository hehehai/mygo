//go:build darwin && !ios

package metal

import (
	"testing"

	"github.com/ebitengine/purego"
)

// TestMsgCallMatchesSyscallN (Refto #230): msgCall hands purego's
// trampoline the block SyscallN would — every argument, those in
// registers and those on the stack, and the result where SyscallN reads it
// — and a message costs no allocation.
func TestMsgCallMatchesSyscallN(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	fn := purego.NewCallback(func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11 uintptr) uintptr {
		return a1 + 2*a2 + 3*a3 + 4*a4 + 5*a5 + 6*a6 + 7*a7 + 8*a8 + 9*a9 + 10*a10 + 11*a11
	})
	args := []uintptr{1, 1 << 8, 1 << 16, 1 << 20, 1 << 24, 1 << 28, 1 << 32, 1 << 36, 1 << 40, 1 << 44, 1 << 48}
	want, _, _ := purego.SyscallN(fn, args...)
	if got := msgCall(fn, args); got != want {
		t.Fatalf("msgCall = %#x, SyscallN = %#x", got, want)
	}

	pool := msgCall(poolPush, nil)
	defer msgCall(poolPop, []uintptr{pool})
	const v = 1<<40 + 7
	n := send(class("NSNumber"), "numberWithLongLong:", v)
	if got := send(n, "longLongValue"); got != v {
		t.Fatalf("longLongValue = %d, want %d", got, v)
	}
	isEqual := sel("isEqual:")
	if a := testing.AllocsPerRun(200, func() {
		_ = send(n, "longLongValue")
		msg1(n, isEqual, n)
		msg2(n, isEqual, n, 0)
		msg5(n, isEqual, n, 0, 0, 0, 0)
	}); a != 0 {
		t.Fatalf("messages allocated %v times", a)
	}
}
