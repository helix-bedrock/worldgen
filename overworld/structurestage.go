package overworld

import (
	"github.com/helix-bedrock/worldgen/rand"
)

// structureStage gives the chunks as decoration finds them: with the pieces of
// their structures and with what the features of village pieces (hay piles,
// trees, berry bushes) put into them. BDS places those features while it
// places the structures, before it decorates any chunk: they find no grass,
// snow or tree of a neighbour chunk, and decoration finds them.
type structureStage struct {
	o *Overworld
	// pieces returns a chunk with the pieces of its structures only: what the
	// features of the stage find. It may return nil for a chunk it lacks.
	pieces func(cx, cz int32) *PackedChunk
	// writes returns the placements of the stage's features standing in origin
	// chunk (ox, oz), nil for none (see stageFeatures).
	writes func(ox, oz int32) *featureWrites
}

// stageFeatures works out the placements of the village features of origin
// chunk (ox, oz), recording the writes to one position in tr when it is not
// nil. The chunk's village pieces go into its undecorated terrain, which raw
// returns, one after the other (villagePieces); its neighbours are as pieces
// returns them. The result has only what differs from the chunk with its pieces.
// It is nil where no village stands.
func (o *Overworld) stageFeatures(ox, oz int32, raw, pieces func(cx, cz int32) *PackedChunk, tr *featureTrace) *featureWrites {
	if o.skip.Structures || !o.villagesReach(ox, oz) {
		return nil
	}
	view := func(cx, cz int32) *PackedChunk {
		if cx == ox && cz == oz {
			return raw(cx, cz)
		}
		return pieces(cx, cz)
	}
	return o.runOrigin(ox, oz, view, tr, func(w *featureWorld, _ *PackedChunk) {
		pop := populationSeed(o.seed, ox, oz)
		w.pop = rand.NewMT(pop)
		w.traceStep("village features")
		o.villagePieces(w, ox, oz, pop, surfaceHeights{o, raw}.at)
		w.forget(pieces(ox, oz))
	})
}

// forget drops the placements in the origin chunk itself that end as the block
// c has there.
func (w *featureWorld) forget(c *PackedChunk) {
	oc := w.overlayAt(w.ox, w.oz, false)
	if oc == nil || c == nil {
		return
	}
	s := &w.slots[originSlot(0, 0)]
	n := 0
	for i, at := range s.pos {
		if oc.blocks[at] != c.at(int(at)) {
			s.pos[n], s.blk[n] = at, s.blk[i]
			n++
		}
	}
	s.pos, s.blk = s.pos[:n], s.blk[:n]
}

// chunk returns chunk (cx, cz) at the end of the stage. It is the chunk of
// pieces itself when no feature of the stage reaches it; otherwise it is
// made in the chunk scratch returns, which give takes back.
func (s structureStage) chunk(cx, cz int32, scratch func() *Chunk, give func(*Chunk)) *PackedChunk {
	p := s.pieces(cx, cz)
	if p == nil {
		return nil
	}
	var c *Chunk
	for ox := cx - originsBefore; ox <= cx+originsAfter; ox++ {
		for oz := cz - originsBefore; oz <= cz+originsAfter; oz++ {
			fw, slot := s.writes(ox, oz), originSlot(cx-ox, cz-oz)
			if fw == nil || fw.count[slot] == 0 && !fw.hasEntities(slot) {
				continue
			}
			if c == nil {
				c = scratch()
				p.Unpack(c)
			}
			s.o.applyWrites(c, p, fw, slot)
		}
	}
	if c == nil {
		return p
	}
	s.o.keepWater(c, p)
	s.o.dropOverwrittenBlockEntities(c)
	out := Pack(c)
	out.terrain = p.terrain
	if out.terrain == nil {
		out.terrain = p
	}
	give(c)
	return out
}
