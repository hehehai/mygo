//go:build darwin

package metal

// Objective-C messages that allocate nothing (Refto #230). purego.SyscallN
// is variadic and go:uintptrescapes, so the slice of arguments of every
// call goes to the heap: with the renderer's few hundred messages a frame
// that was half of what a frame of a gesture allocated, and the collections
// it brought. msgCall makes the same call — purego's trampoline
// (syscallXABI0, what SyscallN runs on the system stack through
// runtime.cgocall) — with an argument block from a pool, as SyscallN itself
// does, but from a slice that stays on the caller's stack.

import (
	"structs"
	"sync"
	"unsafe"
)

// msgArgs is purego's syscallArgs (syscall.go), the block its trampoline
// reads the function and arguments from and writes the results to; its
// layout is the C struct's. TestMsgCallMatchesSyscallN checks the two
// agree.
type msgArgs struct {
	_  structs.HostLayout
	fn uintptr
	a  [32]uintptr // a1…a32: a1–a3 are r1, r2 and errno after the call
	f  [8]uintptr
	r8 uintptr
}

// msgBlocks is a pool, not one block: a message can call back into Go
// (a delegate, a block), which sends messages of its own.
var msgBlocks = sync.Pool{New: func() any { return new(msgArgs) }}

//go:linkname runtimeCgocall runtime.cgocall
func runtimeCgocall(fn uintptr, arg unsafe.Pointer) int32

//go:linkname puregoSyscallX github.com/ebitengine/purego.syscallXABI0
var puregoSyscallX uintptr

// msgCall calls fn with the integer arguments args (at most 32) and returns
// its first result. The memory args point to must outlive the call: an
// address converted from a Go pointer in the call itself goes through a
// go:uintptrescapes function (sendp).
func msgCall(fn uintptr, args []uintptr) uintptr {
	if len(args) > 32 {
		panic("metal: too many arguments")
	}
	b := msgBlocks.Get().(*msgArgs)
	b.fn = fn
	n := copy(b.a[:], args)
	clear(b.a[n:])
	b.f = [8]uintptr{}
	b.r8 = 0
	runtimeCgocall(puregoSyscallX, unsafe.Pointer(b))
	r := b.a[0]
	msgBlocks.Put(b)
	return r
}
