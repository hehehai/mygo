package ui

import "github.com/egoist/mygo/internal/reactive"

// A host can hold all frames while still dispatching updates. Only under
// pressure, remember nodes made after the first maintenance turn, until
// the next frame. This excludes every ID the previous frame could have
// seen, even when a free slot was reused. No tracking on ordinary frames.
type idleMaintenance struct {
	fresh           map[nodeID]*reactive.Owner
	checked         int // retirements already considered, waiting for a frame
	posted, posting bool
}

// maintenanceDue reports whether style growth or unchecked node retirements
// have crossed the idle-maintenance threshold.
func (e *engine) maintenanceDue() bool {
	return e.styles.due() || len(e.retired)-e.idle.checked >= styleSweepAt
}

// postMaintenance requests one separate main-loop turn, never a frame.
// In particular neither commit nor AfterFlush is a safe place to collect:
// a binding, a merge or a nested handler may still hold temporary IDs.
func (e *engine) postMaintenance() {
	m := &e.idle
	if m.posted || e.inFrame || e.closed || e.closing || e.host == nil {
		return
	}
	m.posted, m.posting = true, true
	e.host.post(e.maintain)
	m.posting = false
}

func (e *engine) maintain() {
	m := &e.idle
	m.posted = false
	// A synchronous host or a nested event pump isn't a separate turn.
	// Retry on further allocation, never by spinning on the host queue.
	if m.posting || e.closed || e.closing || e.inFrame || e.handling != 0 ||
		e.ctx.parent != 0 || e.painting || len(current) != 0 || !reactive.Idle() ||
		e.layersAfter || e.styles.taken != 0 || e.styles.evalTaken != 0 {
		return
	}
	if !e.maintenanceDue() {
		return // a frame got there first
	}
	if len(e.retired) > m.checked {
		if m.fresh == nil {
			m.fresh = make(map[nodeID]*reactive.Owner)
		} else {
			e.recycleUnseen()
		}
		m.checked = len(e.retired)
	}
	if e.styles.due() {
		e.sweepStyles()
	}
}

// recycleUnseen leaves everything potentially visible to prior layout,
// input or a long-lived registration to the normal frame-end recycle.
// Exits and retained drag sources have not retired in the first place.
func (e *engine) recycleUnseen() {
	fresh := e.idle.fresh
	for _, s := range e.shortcuts {
		delete(fresh, s.at)
	}
	for _, l := range e.layers {
		delete(fresh, l.anchor)
	}
	if s, _ := e.inputs.(*inputState); s != nil {
		for id := range s.owners {
			delete(fresh, id)
		}
		for _, id := range s.pressers {
			delete(fresh, id)
		}
	}
	if d := e.madeDrops(); d != nil {
		delete(fresh, d.fileOver)
		delete(fresh, d.dataOver)
		delete(fresh, d.valueOver)
	}
	// Partition in place: retirements retained up front, reusable at end.
	keep := e.idle.checked
	for i := keep; i < len(e.retired); i++ {
		id := e.retired[i]
		// Remove can leave a binding alive (Text, Tooltip, ...). Until its
		// owner has disposed it, the binding can still write by bare ID.
		owner, ok := fresh[id]
		delete(fresh, id)
		_, hearsKeys := e.keyUps[id]
		if !ok || owner != nil && !owner.Disposed() || e.n(id).laid ||
			id == e.textInput || id == e.countAt || id == e.scopeFocus || e.onChange[id] != nil || hearsKeys {
			e.retired[keep], e.retired[i] = id, e.retired[keep]
			keep++
		}
	}
	e.recycleRetired(e.retired[keep:])
	e.retired = e.retired[:keep]
}
