package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

func TestDragDropAllowedOperationsNeverLeaksLocalMove(t *testing.T) {
	cases := []struct {
		name      string
		req       platform.DragRequest
		wantExt   transfer.Operation
		wantLocal transfer.Operation
	}{
		{
			name:      "zero defaults to copy",
			req:       platform.DragRequest{},
			wantExt:   transfer.Copy,
			wantLocal: transfer.Copy,
		},
		{
			name:      "external copy only",
			req:       platform.DragRequest{Operations: transfer.Copy},
			wantExt:   transfer.Copy,
			wantLocal: transfer.Copy,
		},
		{
			name:      "external copy with local copy+move never exposes move to OLE",
			req:       platform.DragRequest{Operations: transfer.Copy, LocalOperations: transfer.Copy | transfer.Move},
			wantExt:   transfer.Copy,
			wantLocal: transfer.Copy | transfer.Move,
		},
		{
			name:      "external copy with local move-only never exposes move to OLE",
			req:       platform.DragRequest{Operations: transfer.Copy, LocalOperations: transfer.Move},
			wantExt:   transfer.Copy,
			wantLocal: transfer.Copy | transfer.Move,
		},
		{
			name:      "external none with local move never exposes move to OLE",
			req:       platform.DragRequest{LocalOperations: transfer.Move},
			wantExt:   transfer.Copy,
			wantLocal: transfer.Move,
		},
		{
			name:      "explicit external move preserved",
			req:       platform.DragRequest{Operations: transfer.Move},
			wantExt:   transfer.Move,
			wantLocal: transfer.Move,
		},
		{
			name:      "explicit external copy+move preserved",
			req:       platform.DragRequest{Operations: transfer.Copy | transfer.Move},
			wantExt:   transfer.Copy | transfer.Move,
			wantLocal: transfer.Copy | transfer.Move,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dragDropAllowedOperations(tc.req); got != tc.wantExt {
				t.Errorf("dragDropAllowedOperations = %v, want %v", got, tc.wantExt)
			}
			if got := dragLocalOperations(tc.req); got != tc.wantLocal {
				t.Errorf("dragLocalOperations = %v, want %v", got, tc.wantLocal)
			}
		})
	}
}

func TestClampOLEEffect(t *testing.T) {
	cases := []struct {
		name    string
		localOp transfer.Operation
		allowed uint32
		want    uint32
	}{
		{"none returns none", transfer.None, dropEffectCopy, dropEffectNone},
		{"copy within copy", transfer.Copy, dropEffectCopy, dropEffectCopy},
		{"move clamped to copy when OLE only allows copy", transfer.Move, dropEffectCopy, dropEffectCopy},
		{"move kept when OLE allows move", transfer.Move, dropEffectCopy | dropEffectMove, dropEffectMove},
		{"copy clamped to move when OLE only allows move", transfer.Copy, dropEffectMove, dropEffectMove},
		{"fallback to link if only link allowed", transfer.Move, dropEffectLink, dropEffectLink},
		{"zero allowed returns none", transfer.Move, dropEffectNone, dropEffectNone},
	}
	for _, tc := range cases {
		if got := clampOLEEffect(tc.localOp, tc.allowed); got != tc.want {
			t.Errorf("%s: clampOLEEffect(%v, %d) = %d, want %d", tc.name, tc.localOp, tc.allowed, got, tc.want)
		}
	}
}

func TestLocalDragStateHoverCursorAndDropResult(t *testing.T) {
	const dropEffectScroll = 0x80000000

	req := platform.DragRequest{
		Session:         "tok-123",
		Operations:      transfer.Copy,
		LocalOperations: transfer.Copy | transfer.Move,
	}

	t.Run("in-app move hover, cursor feedback, and move drop", func(t *testing.T) {
		st := initLocalDragState(req)
		if st.extOps != transfer.Copy || st.localOps != transfer.Copy|transfer.Move {
			t.Fatalf("init state ops = (ext=%v, local=%v), want (Copy, Copy|Move)", st.extOps, st.localOps)
		}

		// Initially outside any in-app target: use OLE default cursors.
		if st.useMoveCursor(dropEffectCopy) {
			t.Fatal("useMoveCursor should be false before entering an in-app target")
		}

		// Hovering an in-app target that chooses Move: OLE gets clamped Copy,
		// GiveFeedback switches to plain IDC_ARROW (even with DROPEFFECT_SCROLL).
		st.setHover(transfer.Move)
		if !st.useMoveCursor(dropEffectCopy) {
			t.Fatal("useMoveCursor should be true while hovering in-app Move target")
		}
		if !st.useMoveCursor(dropEffectCopy | dropEffectScroll) {
			t.Fatal("useMoveCursor should stay true when DROPEFFECT_SCROLL accompanies DROPEFFECT_COPY")
		}

		// Hovering an in-app Copy target falls back to OLE's '+' copy cursor.
		st.setHover(transfer.Copy)
		if st.useMoveCursor(dropEffectCopy) {
			t.Fatal("useMoveCursor should be false for in-app Copy target")
		}

		// Returning to Move target, then OLE reporting DROPEFFECT_NONE clears
		// hover state and uses default No-Drop cursor.
		st.setHover(transfer.Move)
		if st.useMoveCursor(dropEffectNone) || st.inApp || st.localOp != transfer.None {
			t.Fatalf("DROPEFFECT_NONE should clear hover and return false: inApp=%v localOp=%v", st.inApp, st.localOp)
		}
		if st.useMoveCursor(dropEffectScroll) {
			t.Fatal("DROPEFFECT_SCROLL alone without Copy/Move/Link must not use Move cursor")
		}

		// Hovering Move target and completing Drop: OLE receives clamped
		// DROPEFFECT_COPY while DragRequest.Done receives transfer.Move.
		st.setHover(transfer.Move)
		oleEffect := st.recordDrop(transfer.Move)
		if oleEffect != dropEffectCopy {
			t.Fatalf("recordDrop(Move) OLE effect = %d, want %d (DROPEFFECT_COPY)", oleEffect, dropEffectCopy)
		}
		// Hover state is cleared on drop/leave, but finalOperation reports Move.
		st.clearHover()
		if got := st.finalOperation(oleEffect); got != transfer.Move {
			t.Fatalf("finalOperation = %v, want Move", got)
		}
	})

	t.Run("leaving in-app Move target and dropping on external app yields Copy", func(t *testing.T) {
		st := initLocalDragState(req)
		st.setHover(transfer.Move)
		if !st.useMoveCursor(dropEffectCopy) {
			t.Fatal("expected Move cursor over in-app target")
		}
		// DragLeave clears hover state before entering Explorer.
		st.clearHover()
		if st.useMoveCursor(dropEffectCopy) {
			t.Fatal("Move cursor must not linger after DragLeave")
		}
		// Explorer completes drop with DROPEFFECT_COPY (never Drop on our target).
		if got := st.finalOperation(dropEffectCopy); got != transfer.Copy {
			t.Fatalf("external drop finalOperation = %v, want Copy", got)
		}
	})

	t.Run("rejected in-app drop reports None", func(t *testing.T) {
		st := initLocalDragState(req)
		st.setHover(transfer.Move)
		if eff := st.recordDrop(transfer.None); eff != dropEffectNone {
			t.Fatalf("recordDrop(None) = %d, want 0", eff)
		}
		if got := st.finalOperation(dropEffectNone); got != transfer.None {
			t.Fatalf("rejected drop finalOperation = %v, want None", got)
		}
	})
}
