package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// Rebuilding a tree from shared styles can retire thousands of nodes
// without growing the style table. Bound both backlogs independently.
func (e *engine) maintenanceDue() bool {
	return len(e.retired) >= styleSweepAt || e.styles.due()
}

// maintainHeld runs as a separate main-thread task, never from within
// a style allocation or a binding. An AfterFlush alone would be too early:
// other bindings may still be merging layers. Don't drive layout, animation,
// input or presentation here: the pending frame belongs to SurfaceShown.
func (e *engine) maintainHeld() {
	e.maintenancePosted = false
	if e.closed || e.closing || e.inFrame || e.handling != 0 || e.ctx.parent != 0 || e.painting {
		return
	}
	if reactive.Flushing() || e.styles.taken != 0 || e.styles.evalTaken != 0 || e.layersAfter {
		return
	}
	if !e.maintenanceDue() || !e.outOfSight() {
		return
	}
	if len(e.retired) > 0 {
		// A real frame would have consumed these raw node IDs before reuse.
		// Other queues (animations, pending bindings) also carry a generation.
		removed := func(id nodeID) bool { return id != 0 && id != noCount && e.n(id).flags&flagRemoved != 0 }
		e.tightDirty = slices.DeleteFunc(e.tightDirty, removed)
		e.themeFades = slices.DeleteFunc(e.themeFades, removed)
		e.inertRoots = slices.DeleteFunc(e.inertRoots, removed)
		if removed(e.countAt) {
			e.countAt = noCount
		}
		if removed(e.textInput) {
			// Keep a nonzero sentinel until updateTextInput tells the IME
			// to detach or attaches the new editor on resume.
			e.textInput = noCount
		}
		// A sweep marks all nodes, including those awaiting recycling. Clear
		// them first; live nodes and unfinished exits keep their references.
		e.recycle()
	}
	if e.styles.due() {
		e.sweepStyles()
	}
}
