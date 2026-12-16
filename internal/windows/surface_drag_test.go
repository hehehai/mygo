//go:build windows && (amd64 || arm64)

package windows

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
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

type failHDropObject struct {
	vtbl *[12]uintptr
}

type dragEventHandler struct {
	platform.WindowHandler
	over *platform.DataDragEvent
	drop *platform.DataDragEvent
}

func (h *dragEventHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	switch ev.Kind {
	case platform.DataDragOver:
		h.over = ev.Drag
		if slices.Contains(ev.Drag.Offer.Formats, transfer.FileList) {
			ev.Drag.Formats = []transfer.Format{transfer.FileList}
			ev.Drag.Operation = transfer.Copy
			return true
		}
	case platform.DataDrop:
		h.drop = ev.Drag
		return true
	}
	return false
}

func TestOleOfferHoverFiles(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropOnce.Do(initDropTarget)

	dir := t.TempDir()
	p1 := filepath.Join(dir, "my photo #1 %20.png")
	p2 := filepath.Join(dir, "note.txt")
	for _, p := range []string{p1, p2} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	paths := []string{p1, p2}
	obj := newTestDataObject(paths)
	defer release(obj)
	drag, _ := oleOffer(obj, dropEffectCopy, 0)
	if !drag.HasFiles || !slices.Equal(drag.Offer.Files, paths) {
		t.Fatalf("newTestDataObject oleOffer: HasFiles=%v Files=%#v; want true, %#v", drag.HasFiles, drag.Offer.Files, paths)
	}

	// In-process drag objects (dragDataObject) leave Offer.Files nil during
	// hover and never invoke a lazy FileList provider until drop.
	fileData, err := transfer.FileData(p1, p2)
	if err != nil {
		t.Fatal(err)
	}
	fileObj := newTransferData(fileData, "", false, false)
	defer release(fileObj)
	fileDrag, _ := oleOffer(fileObj, dropEffectCopy, 0)
	if !fileDrag.HasFiles || fileDrag.Offer.Files != nil {
		t.Fatalf("in-process FileData oleOffer: HasFiles=%v Files=%#v; want true, nil", fileDrag.HasFiles, fileDrag.Offer.Files)
	}

	fileBytes, err := fileData.Read(transfer.FileList)
	if err != nil {
		t.Fatal(err)
	}
	lazyCalls := 0
	lazyData := transfer.New(transfer.NewItem(transfer.Lazy(transfer.FileList, func() ([]byte, error) {
		lazyCalls++
		return fileBytes, nil
	})))
	lazyObj := newDragData(platform.DragRequest{Data: lazyData.Snapshot(), Operations: transfer.Copy})
	defer release(lazyObj)
	h := &dragEventHandler{}
	dt := &dropTarget{vtbl: &dropTargetVtbl, refs: 1, s: &surface{w: &window{h: h}}}
	defer dt.leave()
	dt.enter(lazyObj, dropEffectCopy, 0)
	effect := uint32(dropEffectCopy)
	dt.over(0, 0, uintptr(unsafe.Pointer(&effect)))
	if lazyCalls != 0 {
		t.Fatalf("in-process DragEnter/DragOver invoked lazy FileList provider %d times; want 0", lazyCalls)
	}
	if h.over == nil || !h.over.HasFiles || h.over.Offer.Files != nil || effect != dropEffectCopy {
		t.Fatalf("in-process DragOver: HasFiles=%v Files=%#v effect=%d; want true, nil, %d", h.over != nil && h.over.HasFiles, h.over.Offer.Files, effect, dropEffectCopy)
	}
	dt.drop(lazyObj, 0, 0, uintptr(unsafe.Pointer(&effect)))
	if lazyCalls != 1 {
		t.Fatalf("in-process Drop invoked lazy FileList provider %d times; want 1", lazyCalls)
	}
	if h.drop == nil || effect != dropEffectCopy {
		t.Fatalf("in-process Drop: drop=%+v effect=%d; want non-nil, %d", h.drop, effect, dropEffectCopy)
	}
	if gotFiles, err := h.drop.Data.Files(); err != nil || !slices.Equal(gotFiles, paths) {
		t.Fatalf("in-process Drop Files() = %#v, %v; want %#v", gotFiles, err, paths)
	}

	textObj := newTransferData(transfer.TextData("hello"), "", false, false)
	defer release(textObj)
	textDrag, _ := oleOffer(textObj, dropEffectCopy, 0)
	if textDrag.HasFiles || textDrag.Offer.Files != nil {
		t.Fatalf("TextData oleOffer: HasFiles=%v Files=%#v; want false, nil", textDrag.HasFiles, textDrag.Offer.Files)
	}

	// Simulated promised/unreadable CF_HDROP object: QueryGetData advertises
	// cfHDrop, while GetData returns eFail so Offer.Files remains nil.
	stub := syscall.NewCallback(func(this, a, b, c, d uintptr) uintptr { return eFail })
	vtbl := [12]uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr { return eNoInterface }),
		syscall.NewCallback(func(this uintptr) uintptr { return 2 }),
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		syscall.NewCallback(func(this, fePtr, medPtr uintptr) uintptr { return eFail }), // GetData
		stub, // GetDataHere
		syscall.NewCallback(func(this, fePtr uintptr) uintptr { // QueryGetData
			fe := (*formatEtc)(native(fePtr))
			if fe.Format == cfHDrop && fe.Tymed&tymedHGlobal != 0 {
				return sOK
			}
			return eFail
		}),
		stub, stub,
		syscall.NewCallback(func(this, dir, out uintptr) uintptr { return eFail }), // EnumFormatEtc
		stub, stub, stub,
	}
	failObj := &failHDropObject{vtbl: &vtbl}
	failDrag, _ := oleOffer(uintptr(unsafe.Pointer(failObj)), dropEffectCopy, 0)
	runtime.KeepAlive(failObj)
	if !failDrag.HasFiles || failDrag.Offer.Files != nil {
		t.Fatalf("failing CF_HDROP oleOffer: HasFiles=%v Files=%#v; want true, nil", failDrag.HasFiles, failDrag.Offer.Files)
	}
}

func TestOleEffectAndMods(t *testing.T) {
	if got := oleEffect(dropEffectCopy, transfer.Move, true); got != dropEffectCopy {
		t.Fatalf("resolved Move with Copy-only source = %d; want Copy", got)
	}
	if got := oleEffect(dropEffectMove, transfer.Copy, true); got != dropEffectMove {
		t.Fatalf("resolved Copy with Move-only source = %d; want Move", got)
	}
	if got := oleEffect(dropEffectCopy, transfer.Move, false); got != dropEffectNone {
		t.Fatalf("external Move with Copy-only source = %d; want None", got)
	}
	if got := oleEffect(dropEffectCopy|dropEffectMove, transfer.Move, false); got != dropEffectMove {
		t.Fatalf("Move with Copy|Move source = %d; want Move", got)
	}
	if got := oleMods(4 | 8 | 32); got != platform.ModShift|platform.ModCtrl|platform.ModAlt {
		t.Fatalf("oleMods = %v; want Shift|Ctrl|Alt", got)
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
