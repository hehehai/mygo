//go:build windows && (amd64 || arm64)

package windows

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

func TestTransferDataUnicodeText(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropOnce.Do(initDropTarget)

	const text = "中文 𠮷\n\n第二行\r\n\t😀\r末尾"
	const nativeText = "中文 𠮷\r\n\r\n第二行\r\n\t😀\r\n末尾"
	object := newTransferData(transfer.TextData(text), "", true, false)
	defer release(object)

	var want []byte
	for _, unit := range append(utf16.Encode([]rune(nativeText)), 0) {
		want = binary.LittleEndian.AppendUint16(want, unit)
	}
	if got, err := oleDataBytes(object, cfUnicodeText); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("CF_UNICODETEXT = %x, %v, want %x", got, err, want)
	}
	format := uint16(registerClipboardFormat(string(transfer.Text)))
	if got, err := oleDataBytes(object, format); err != nil || string(got) != text {
		t.Fatalf("text/plain = %q, %v, want %q", got, err, text)
	}
}

func TestTransferDataStreamPosition(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropOnce.Do(initDropTarget)

	format := uint16(registerClipboardFormat("application/vnd.mygo.stream-test"))
	for _, clipboard := range []bool{false, true} {
		for _, payload := range [][]byte{nil, {0, 1, 2, 0}, bytes.Repeat([]byte{1, 0}, 64<<10)} {
			checkTransferDataStream(t, format, clipboard, payload)
		}
	}
}

func checkTransferDataStream(t *testing.T, format uint16, clipboard bool, payload []byte) {
	t.Helper()
	data := transfer.New(transfer.NewItem(transfer.Bytes("application/vnd.mygo.stream-test", payload)))
	object := newTransferData(data, "", clipboard, false)
	defer release(object)
	f := nativeFormat(format)
	f.Tymed = tymedStream
	var medium stgMedium
	if hr := comCall(object, dataGetData, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&medium))); failed(hr) {
		t.Fatal(hresultError("IDataObject::GetData", hr))
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&medium)))
	if medium.Tymed != tymedStream || medium.Handle == 0 {
		t.Fatalf("GetData returned an invalid stream: %+v", medium)
	}
	var position uint64
	if hr := comCall(medium.Handle, 5, 0, 1, uintptr(unsafe.Pointer(&position))); failed(hr) { // STREAM_SEEK_CUR
		t.Fatal(hresultError("IStream::Seek", hr))
	}
	if position != uint64(len(payload)) {
		t.Fatalf("clipboard=%t: GetData stream position %d, want payload length %d", clipboard, position, len(payload))
	}
	if got, err := readDragStream(medium.Handle); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("clipboard=%t: readDragStream returned %d bytes: %v; want %d", clipboard, len(got), err, len(payload))
	}
	if got, err := oleDataBytes(object, format); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("clipboard=%t: oleDataBytes returned %d bytes: %v; want %d", clipboard, len(got), err, len(payload))
	}
}

func TestDragDropAllowedOperations(t *testing.T) {
	cases := []struct {
		name string
		req  platform.DragRequest
		want transfer.Operation
	}{
		{
			name: "zero defaults to copy",
			req:  platform.DragRequest{},
			want: transfer.Copy,
		},
		{
			name: "operations only",
			req:  platform.DragRequest{Operations: transfer.Copy},
			want: transfer.Copy,
		},
		{
			name: "local move never leaks into external dwOKEffects",
			req:  platform.DragRequest{Operations: transfer.Copy, LocalOperations: transfer.Copy | transfer.Move},
			want: transfer.Copy,
		},
		{
			name: "local move-only never leaks into external dwOKEffects",
			req:  platform.DragRequest{Operations: transfer.Copy, LocalOperations: transfer.Move},
			want: transfer.Copy,
		},
		{
			name: "zero external with local move defaults to external copy only",
			req:  platform.DragRequest{LocalOperations: transfer.Move},
			want: transfer.Copy,
		},
		{
			name: "explicit external move preserved",
			req:  platform.DragRequest{Operations: transfer.Move},
			want: transfer.Move,
		},
	}
	for _, tc := range cases {
		if got := dragDropAllowedOperations(tc.req); got != tc.want {
			t.Errorf("%s: dragDropAllowedOperations = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNewDragDataPreferredDropEffect(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropOnce.Do(initDropTarget)

	format := uint16(registerClipboardFormat(winPreferredDropEffectFormat))
	if format == 0 {
		t.Fatal("failed to register Preferred DropEffect format")
	}

	// Copy externally + Move locally sets Preferred DropEffect = DROPEFFECT_COPY
	// and satisfies TYMED_HGLOBAL | TYMED_ISTREAM with TYMED_HGLOBAL as required
	// by Windows Shell.
	obj := newDragData(platform.DragRequest{
		Data:            transfer.TextData("item"),
		Operations:      transfer.Copy,
		LocalOperations: transfer.Copy | transfer.Move,
	})
	defer release(obj)

	f := nativeFormat(format)
	f.Tymed = tymedHGlobal | tymedStream
	var medium stgMedium
	if hr := comCall(obj, dataGetData, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&medium))); failed(hr) {
		t.Fatal(hresultError("IDataObject::GetData(Preferred DropEffect)", hr))
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&medium)))
	if medium.Tymed != tymedHGlobal || medium.Handle == 0 {
		t.Fatalf("Preferred DropEffect GetData(HGLOBAL|ISTREAM) returned tymed=%d handle=%#x, want TYMED_HGLOBAL", medium.Tymed, medium.Handle)
	}
	p, _, _ := procGlobalLock.Call(medium.Handle)
	if p == 0 {
		t.Fatal("GlobalLock failed on Preferred DropEffect HGLOBAL")
	}
	n, _, _ := procGlobalSize.Call(medium.Handle)
	raw := bytes.Clone(unsafe.Slice((*byte)(native(p)), n))
	procGlobalUnlock.Call(medium.Handle)
	want := []byte{dropEffectCopy, 0, 0, 0}
	if len(raw) < 4 || !bytes.Equal(raw[:4], want) {
		t.Fatalf("Preferred DropEffect HGLOBAL = %x, want prefix %x", raw, want)
	}

	if got, err := oleDataBytes(obj, format); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("oleDataBytes(Preferred DropEffect) = %x, %v, want %x", got, err, want)
	}

	// When Move is also offered externally, Preferred DropEffect is not injected.
	objBoth := newDragData(platform.DragRequest{
		Data:            transfer.TextData("item"),
		Operations:      transfer.Copy | transfer.Move,
		LocalOperations: transfer.Copy | transfer.Move,
	})
	defer release(objBoth)
	if _, err := oleDataBytes(objBoth, format); err == nil {
		t.Fatal("Preferred DropEffect should not be set when external Operations already allows Move")
	}
}

func TestDragSourceGiveFeedback(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropOnce.Do(initDropTarget)

	src := &oleDragSource{
		vtbl: &dragSourceVtbl,
		refs: 1,
		localDragState: initLocalDragState(platform.DragRequest{
			Session:         "feedback-session",
			Operations:      transfer.Copy,
			LocalOperations: transfer.Copy | transfer.Move,
		}),
	}
	p := uintptr(unsafe.Pointer(src))
	dragSources[p] = src
	defer release(p)

	const giveFeedback = 4 // IDropSource::GiveFeedback

	// Outside any in-app target: default OLE cursors.
	if hr := comCall(p, giveFeedback, dropEffectCopy); hr != dragDefaultCursors {
		t.Fatalf("GiveFeedback(Copy, outside) = %#x, want DRAGDROP_S_USEDEFAULTCURSORS (%#x)", hr, dragDefaultCursors)
	}

	// Over an in-app Move target while OLE sees clamped DROPEFFECT_COPY:
	// custom IDC_ARROW cursor (S_OK, no '+' copy badge).
	src.setHover(transfer.Move)
	if hr := comCall(p, giveFeedback, dropEffectCopy); hr != sOK {
		t.Fatalf("GiveFeedback(Copy, in-app Move) = %#x, want S_OK (0)", hr)
	}

	// Over an in-app Copy target: default OLE '+' copy cursor.
	src.setHover(transfer.Copy)
	if hr := comCall(p, giveFeedback, dropEffectCopy); hr != dragDefaultCursors {
		t.Fatalf("GiveFeedback(Copy, in-app Copy) = %#x, want DRAGDROP_S_USEDEFAULTCURSORS (%#x)", hr, dragDefaultCursors)
	}

	// DROPEFFECT_NONE clears hover state and uses default No-Drop cursor.
	src.setHover(transfer.Move)
	if hr := comCall(p, giveFeedback, dropEffectNone); hr != dragDefaultCursors {
		t.Fatalf("GiveFeedback(None, in-app Move) = %#x, want DRAGDROP_S_USEDEFAULTCURSORS (%#x)", hr, dragDefaultCursors)
	}
	if src.inApp || src.localOp != transfer.None {
		t.Fatalf("GiveFeedback(None) did not clear hover state: inApp=%v localOp=%v", src.inApp, src.localOp)
	}
}
