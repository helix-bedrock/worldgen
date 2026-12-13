package overworld

import "github.com/helix-bedrock/worldgen/structure"

// SpawnAreas appends to dst the structure spawn areas of chunk (cx, cz): the boxes, clipped
// to the chunk, where the server keeps spawning a structure's mobs (BDS's hardcoded spawn
// areas, read from BDS 1.21.3). They follow from the seed alone, so a server rebuilds them
// when a chunk loads rather than saving them, as BDS 1.26.70 no longer saves them. Only
// outposts so far; swamp huts and monuments come next. Safe for use by many goroutines.
func (o *Overworld) SpawnAreas(cx, cz int32, dst []structure.SpawnArea) []structure.SpawnArea {
	chunk := structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)
	var raw *rawChunks
	o.outpostsReach(cx, cz, func(pieces []outpostPiece) {
		if len(pieces) == 0 {
			return
		}
		if raw == nil {
			raw = newRawChunks(o)
		}
		if bb, ok := o.outpostTower(pieces[0], raw); ok {
			dst = structure.AppendSpawnArea(dst, chunk, bb, structure.SpawnAreaOutpost)
		}
	})
	return dst
}

// outpostTower is the box of the outpost's watchtower, whose first piece is tower, with its
// height: the only outpost piece BDS gives a spawn area (the overgrown overlay shares its
// box; cages, tents, logs and targets get none). False when the template is missing.
func (o *Overworld) outpostTower(tower outpostPiece, raw *rawChunks) (structure.Box, bool) {
	k := [2]int32{tower.x >> 4, tower.z >> 4}
	if v, ok := o.outpostTowers.Load(k); ok {
		bb, _ := v.(structure.Box)
		return bb, bb != structure.Box{}
	}
	bb, jt := o.outpostBox(tower)
	if jt == nil {
		o.outpostTowers.Store(k, structure.Box{})
		return structure.Box{}, false
	}
	y0, _ := o.outpostY(tower, bb, raw.get)
	bb.Y0, bb.Y1 = y0, y0+jt.Template.Size[1]-1
	o.outpostTowers.Store(k, bb)
	return bb, true
}
