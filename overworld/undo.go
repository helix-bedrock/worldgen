package overworld

// stagedWrite is one block of the overlay as it was before a staged write.
type stagedWrite struct {
	// x and z are the column, index the Chunk index.
	x, z, index int32
	// block is the overlay's block and wet its water bit; placed is false
	// when the origin had placed nothing there.
	block       uint32
	placed, wet bool
}

// worldMark is how much a featureWorld had recorded at some moment, for
// undoing what was placed since.
type worldMark struct {
	// staged is the length of featureWorld.staged.
	staged int
	// slots, entities, ticks and wet are the lengths of the lists by slot.
	slots, entities, ticks, wet [16]int
	// liveBlocks, liveEntities and liveTicks are the lengths of what was
	// placed into a live world.
	liveBlocks, liveEntities, liveTicks int
}

// stage starts keeping what later writes replace, until commit or undo is
// called with the mark. Stages may nest.
func (w *featureWorld) stage() worldMark {
	w.stages++
	m := worldMark{staged: len(w.staged), liveBlocks: len(w.placed.Blocks), liveEntities: len(w.placed.Entities), liveTicks: len(w.placed.Ticks)}
	for i := range w.slots {
		m.slots[i], m.entities[i], m.ticks[i], m.wet[i] = len(w.slots[i].pos), len(w.entities[i]), len(w.ticks[i]), len(w.wet[i])
	}
	return m
}

// commit keeps what was placed since the last stage.
func (w *featureWorld) commit() {
	if w.stages--; w.stages == 0 {
		w.staged = w.staged[:0]
	}
}

// undo takes back everything placed since the stage that returned m.
func (w *featureWorld) undo(m worldMark) {
	for i := len(w.staged) - 1; i >= m.staged; i-- {
		s := &w.staged[i]
		oc, bit := w.overlayAt(s.x>>4, s.z>>4, true), uint64(1)<<(s.index&63)
		oc.blocks[s.index] = s.block
		oc.set[s.index>>6] &^= bit
		oc.water[s.index>>6] &^= bit
		if s.placed {
			oc.set[s.index>>6] |= bit
		}
		if s.wet {
			oc.water[s.index>>6] |= bit
		}
	}
	w.staged = w.staged[:m.staged]
	for i := range w.slots {
		w.slots[i].pos, w.slots[i].blk = w.slots[i].pos[:m.slots[i]], w.slots[i].blk[:m.slots[i]]
		w.entities[i], w.ticks[i], w.wet[i] = w.entities[i][:m.entities[i]], w.ticks[i][:m.ticks[i]], w.wet[i][:m.wet[i]]
	}
	w.placed = Placed{Blocks: w.placed.Blocks[:m.liveBlocks], Entities: w.placed.Entities[:m.liveEntities], Ticks: w.placed.Ticks[:m.liveTicks]}
	w.commit()
}

// keep records the overlay's block at a Chunk index before a staged write.
func (w *featureWorld) keep(oc *overlayChunk, x, z, index int32) {
	if w.stages == 0 {
		return
	}
	bit := uint64(1) << (index & 63)
	w.staged = append(w.staged, stagedWrite{x: x, z: z, index: index, block: oc.blocks[index],
		placed: oc.set[index>>6]&bit != 0, wet: oc.water[index>>6]&bit != 0})
}
