package windows

// This file has no build constraint: OLE drag operation filtering,
// in-process LocalOperations negotiation, effect clamping, and move-cursor
// state transitions are plain Go, tested on every platform.

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

const (
	dropEffectNone = 0
	dropEffectCopy = 1
	dropEffectMove = 2
	dropEffectLink = 4
)

// dragDropAllowedOperations returns the OLE dwOKEffects bitmask for
// DoDragDrop. Strictly only r.Operations is exposed to OLE so external drop
// targets (Windows Explorer, Shift-drag, right-click "Move here", or
// third-party file managers that ignore Preferred DropEffect) can never move
// source files when Move is permitted only in r.LocalOperations.
func dragDropAllowedOperations(r platform.DragRequest) transfer.Operation {
	allowed := r.Operations & (transfer.Copy | transfer.Move)
	if allowed == transfer.None {
		return transfer.Copy
	}
	return allowed
}

// dragLocalOperations returns the operation mask offered to in-process drop
// targets, combining external Operations with LocalOperations.
func dragLocalOperations(r platform.DragRequest) transfer.Operation {
	allowed := (r.Operations | r.LocalOperations) & (transfer.Copy | transfer.Move)
	if allowed == transfer.None {
		return transfer.Copy
	}
	return allowed
}

// clampOLEEffect maps an in-process target's chosen operation onto a
// DROPEFFECT bit permitted by OLE's dwOKEffects (allowed) so OLE allows the
// drop even when Move is excluded from dwOKEffects.
func clampOLEEffect(localOp transfer.Operation, allowed uint32) uint32 {
	op := localOp & (transfer.Copy | transfer.Move)
	if op == transfer.None {
		return dropEffectNone
	}
	if uint32(op)&allowed != 0 {
		return uint32(op)
	}
	switch {
	case allowed&dropEffectCopy != 0:
		return dropEffectCopy
	case allowed&dropEffectMove != 0:
		return dropEffectMove
	case allowed&dropEffectLink != 0:
		return dropEffectLink
	default:
		return dropEffectNone
	}
}

// localDragState tracks the real in-process operation negotiated by this
// process's own drop targets while DoDragDrop exposes only extOps to OLE.
type localDragState struct {
	session      string
	extOps       transfer.Operation
	localOps     transfer.Operation
	inApp        bool
	localOp      transfer.Operation
	localDropped bool
	dropOp       transfer.Operation
}

func initLocalDragState(r platform.DragRequest) localDragState {
	return localDragState{
		session:  r.Session,
		extOps:   dragDropAllowedOperations(r),
		localOps: dragLocalOperations(r),
	}
}

func (d *localDragState) setHover(op transfer.Operation) {
	op &= transfer.Copy | transfer.Move
	d.inApp = op != transfer.None
	d.localOp = op
}

func (d *localDragState) clearHover() {
	d.inApp = false
	d.localOp = transfer.None
}

// recordDrop records the true in-process drop operation and returns the
// clamped OLE DROPEFFECT to write back into *pdwEffect.
func (d *localDragState) recordDrop(op transfer.Operation) uint32 {
	op &= transfer.Copy | transfer.Move
	d.clearHover()
	if op == transfer.None {
		d.localDropped = false
		d.dropOp = transfer.None
		return dropEffectNone
	}
	d.localDropped = true
	d.dropOp = op
	return clampOLEEffect(op, uint32(d.extOps))
}

// useMoveCursor reports whether IDropSource::GiveFeedback should display a
// plain arrow cursor (IDC_ARROW, without the '+' copy badge) instead of
// OLE's default cursors. When OLE reports no drop effect it clears any
// lingering hover state and falls back to default cursors.
func (d *localDragState) useMoveCursor(oleEffect uint32) bool {
	if oleEffect&(dropEffectCopy|dropEffectMove|dropEffectLink) == 0 {
		d.clearHover()
		return false
	}
	return d.inApp && d.localOp == transfer.Move
}

// finalOperation returns the operation to report to DragRequest.Done once
// DoDragDrop completes with DRAGDROP_S_DROP: the real in-process drop
// operation if localDropped on this process's target, otherwise the OLE effect.
func (d *localDragState) finalOperation(oleEffect uint32) transfer.Operation {
	if d.localDropped {
		return d.dropOp & (transfer.Copy | transfer.Move)
	}
	return transfer.Operation(oleEffect) & (transfer.Copy | transfer.Move)
}
