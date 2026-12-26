package overworld

import (
	"slices"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// LiveStructure is a structure put together for a running world, as BDS's /place structure and
// /place jigsaw make one. Its chunks are placed one by one with [LiveStructure.PlaceChunk], so
// those that are not loaded can wait. It is immutable: any goroutine may use it.
type LiveStructure struct {
	o *Overworld
	s *djStructure
}

// LiveStructureOptions is how a [LiveStructure] is placed.
type LiveStructureOptions struct {
	// KeepJigsaws leaves the jigsaw blocks instead of what they turn into.
	KeepJigsaws bool
	// LeaveOutEntities places no mobs.
	LeaveOutEntities bool
	// IgnoreWater keeps blocks that can hold water dry where they replace water.
	IgnoreWater bool
}

// maxJigsawDistance is how far from its start /place jigsaw builds, in blocks along X and Z. Up
// and down it goes as far as the world does.
const maxJigsawDistance = 128

// StructureNames are the structures [Overworld.AssembleStructure] knows, in order.
func (o *Overworld) StructureNames() []string {
	var out []string
	for _, d := range o.dataJigsaws {
		if len(d.variants) == 0 {
			out = append(out, d.id)
		}
		for _, v := range d.variants {
			out = append(out, v.d.id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// liveDef is the structure id, nil for none.
func (o *Overworld) liveDef(id string) *djDef {
	for _, d := range o.dataJigsaws {
		if len(d.variants) == 0 && d.id == id {
			return d
		}
		for _, v := range d.variants {
			if v.d.id == id {
				return v.d
			}
		}
	}
	return nil
}

// HasStructure reports whether [Overworld.AssembleStructure] knows the structure id
// ("minecraft:" may be left out).
func (o *Overworld) HasStructure(id string) bool { return o.liveDef(fullID(id)) != nil }

// AssembleStructure puts the structure id ("minecraft:" may be left out) together at a position,
// whatever the biome. It starts at the structure's own height, raised to what surface gives where
// the structure wants that, or with ownHeight false at the position's. The same position gives the
// same structure every time. ok is false when it is not known or cannot start there.
func (o *Overworld) AssembleStructure(id string, at [3]int32, ownHeight bool, surface func(x, z int32) int32) (s *LiveStructure, ok bool) {
	d := o.liveDef(fullID(id))
	if d == nil {
		return nil, false
	}
	var r rand.Java
	largeFeatureSeed(&r, o.seed, at[0]>>4, at[2]>>4)
	// Only a structure that keeps away from the world's bottom and top is checked against them.
	st := djStart{pos: at, checkHeight: d.padBottom != 0 || d.padTop != 0}
	if ownHeight {
		st.pos[1] = d.startHeight(&r)
		if d.project {
			st.surface = surface
		}
	}
	return o.live(d.assembleAt(o, &r, st))
}

// AssembleJigsaw puts a structure together from a template pool, the jigsaw named target of its
// first piece at a position, depth pieces deep. ok is false when the pool is not known or none of
// the first piece's jigsaws has the name.
func (o *Overworld) AssembleJigsaw(pool, target string, depth int, at [3]int32) (s *LiveStructure, ok bool) {
	for _, d := range o.dataJigsaws {
		pools := d.pools
		if len(d.variants) > 0 {
			pools = d.variants[0].d.pools
		}
		if pools[pool] == nil {
			continue
		}
		var r rand.Java
		largeFeatureSeed(&r, o.seed, at[0]>>4, at[2]>>4)
		from := &djDef{id: pool, pools: pools, start: pool, maxDepth: depth, maxH: maxJigsawDistance, maxV: MaxY - MinY}
		return o.live(from.assembleAt(o, &r, djStart{pos: at, jigsaw: target}))
	}
	return nil, false
}

// live is an assembled structure for a running world, false for none.
func (o *Overworld) live(s *djStructure) (*LiveStructure, bool) {
	if s == nil {
		return nil, false
	}
	return &LiveStructure{o: o, s: s}, true
}

// Bounds is the box around all pieces.
func (s *LiveStructure) Bounds() structure.Box { return s.s.bb }

// Within reports whether at least one piece lies whole from minY up to below maxY, the bottom and
// top of the dimension it is placed in.
func (s *LiveStructure) Within(minY, maxY int32) bool {
	return slices.ContainsFunc(s.s.pieces, func(p *structure.Piece) bool { return p.BB.Y0 >= minY && p.BB.Y1 < maxY })
}

// PlaceChunk places the part of the structure in chunk (cx, cz) of a live world. As with
// [Overworld.PlaceFeature] nothing is written to w: the caller applies what it returns.
func (s *LiveStructure) PlaceChunk(cx, cz int32, w LiveWorld, opts LiveStructureOptions) Placed {
	o := s.o
	box := structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)
	placed, _ := o.placeLive(s.s.id, cx<<4, 0, cz<<4, w, func(fw *featureWorld) bool {
		chunkLoot := o.st.ChunkLootRandom(cx, cz)
		loot := o.st.LootRandom(cx, cz, &chunkLoot)
		to := liveStructureWorld{originWorld{w: fw}, opts}
		for _, p := range s.s.pieces {
			o.placeFeaturePiece(fw, p, cx, cz)
			if p.Element.Feature != "" || !p.BB.Intersects(box) {
				continue
			}
			o.st.PlacePieceLoot(p, to, box, nil, loot)
			if opts.KeepJigsaws {
				o.keepJigsaws(p, to, box)
			}
		}
		return true
	})
	return placed
}

// keepJigsaws puts the jigsaw blocks of a placed piece back over what they turned into.
func (o *Overworld) keepJigsaws(p *structure.Piece, w structure.World, box structure.Box) {
	states := o.st.TemplateStates(p.Template, p.Rotation)
	for _, b := range p.Template.Template.Blocks {
		if p.Template.Template.Palette[b.State].Name != blockname.Jigsaw || !states[b.State].OK {
			continue
		}
		at := structure.RotatePos(b.Pos, p.Rotation)
		at = [3]int32{at[0] + p.Pos[0], at[1] + p.Pos[1], at[2] + p.Pos[2]}
		if box.Contains(at) {
			w.Set(at[0], at[1], at[2], states[b.State].ID, false)
		}
	}
}

// liveStructureWorld places the pieces of a structure into a live world: like an origin's
// features, but with every block entity and with mobs.
type liveStructureWorld struct {
	originWorld
	// opts are what the caller asked for.
	opts LiveStructureOptions
}

// Block returns the block at a position; water reads as air where it is ignored.
func (w liveStructureWorld) Block(x, y, z int32) uint32 {
	b := w.originWorld.Block(x, y, z)
	if w.opts.IgnoreWater && b == w.w.o.ids.water {
		return w.w.o.ids.air
	}
	return b
}

// Set places a block. Water that is ignored goes first, so that the block does not keep it.
func (w liveStructureWorld) Set(x, y, z int32, id uint32, water bool) bool {
	if w.opts.IgnoreWater && w.originWorld.Block(x, y, z) == w.w.o.ids.water {
		w.w.set(x, y, z, w.w.o.ids.air)
	}
	return w.originWorld.Set(x, y, z, id, water)
}

// Entity keeps every block entity.
func (w liveStructureWorld) Entity(be structure.BlockEntity) { w.w.setEntity(be) }

// Mob keeps a mob, unless they are left out.
func (w liveStructureWorld) Mob(m structure.EntitySpawn) {
	if !w.opts.LeaveOutEntities {
		w.w.placed.Mobs = append(w.w.placed.Mobs, m)
	}
}
