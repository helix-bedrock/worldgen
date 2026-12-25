package overworld

import (
	"slices"

	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/entityname"
	"github.com/helix-bedrock/world/nbtkey"
)

// Pillager outposts, written from BDS 1.26.52: PillagerOutpostFeature
// (constructor, chunk test, start) and
// PillagerOutpostPiece (constructor, postProcess,
// markers). Bedrock builds outposts from template pieces, not
// jigsaw pools:
//   - the watchtower at the start chunk's corner, turned a random quarter,
//     with its overgrown overlay at integrity 0.05;
//   - four feature spots around it, each kept 9 times in 10, with its own
//     turn and one of seven templates.
//
// Bedrock differs from Java: there is no check for nearby villages, and a
// piece's height comes from five height-map samples (middle and the four
// edge middles), the lowest raised to sea level: the tower sits between
// the highest and lowest (or 4 under the highest when they are more than 8
// apart), a feature at its middle and only when they are within 8.
// The templates' markers place the caged iron golem, the allays (one to
// three) and any marked pillagers or captain once, as the chunk is made;
// the watchtower's spawn area (spawnarea.go) keeps spawning pillagers and
// captains after that.
// VERIFY: heights in BDS come from the live world of the first chunk that
// builds the piece; here from the undecorated terrain.

// Pillager outpost placement: triangular spread.
const (
	outpostSalt       = 165745296
	outpostSpacing    = 80
	outpostSeparation = 24
)

// outpostBiomes are the biomes an outpost starts in.
func outpostBiomes() []string {
	return []string{biome.Plains, biome.SunflowerPlains, biome.Savanna, biome.IcePlains, biome.Taiga, biome.TaigaHills,
		biome.ColdTaiga, biome.ColdTaigaHills, biome.Desert, biome.Meadow, biome.FrozenPeaks, biome.JaggedPeaks, biome.StonyPeaks,
		biome.SnowySlopes, biome.CherryGrove, biome.Grove}
}

// outpostFeatures are the feature templates in BDS's table order
func outpostFeatures() [7]string {
	return [...]string{"feature_cage1", "feature_cage2", "feature_cage_with_allays", "feature_logs",
		"feature_targets", "feature_tent1", "feature_tent2"}
}

// Pillager outpost layout.
const (
	// outpostSpreadDraws is how many draws the region spread made before
	// the start continues the same random.
	outpostSpreadDraws = 4
	// outpostOvergrownIntegrity is the overgrown overlay's integrity.
	outpostOvergrownIntegrity = 0.05
	// outpostSpotInset is how far inside the turned tower's corner the
	// feature spots are measured from.
	outpostSpotInset = 8
	// outpostSpotNear and outpostSpotFar are a feature spot's offset on an
	// axis from that point, toward the high or the low side.
	outpostSpotNear = 12
	outpostSpotFar  = -20
	// outpostSpotJitter bounds the random shift of each spot on each axis.
	outpostSpotJitter = 8
	// outpostFeatureChance is the chance a feature spot is kept.
	outpostFeatureChance = 0.9
	// outpostFeatureSpread is the most the samples under a feature may
	// differ.
	outpostFeatureSpread = 8
	// outpostTowerSpread is the sample spread from which the tower stops
	// sitting midway and sits outpostTowerDrop under the highest sample.
	outpostTowerSpread = 9
	outpostTowerDrop   = 4
	// outpostAllayDraws is the bound the allay marker draws its count with.
	outpostAllayDraws = 3
	// outpostReachChunks is how far, in chunks, an outpost's pieces reach
	// from its start.
	outpostReachChunks = 3
)

// outpostPiece is one template of an outpost.
type outpostPiece struct {
	path      string
	x, z      int32
	rot       int
	integrity float32
	feature   bool
}

// outpostPick is the chunk an outpost region picks.
func (o *Overworld) outpostPick(rx, rz int32) (int32, int32) {
	if x, z, ok := o.forcedPick(skOutpost, rx, rz); ok {
		return x, z
	}
	var r rand.MT
	structureSeed(&r, o.seed, rx, rz, o.place[skOutpost].salt)
	n := o.place[skOutpost].spacing - o.place[skOutpost].separation
	a := r.IntN(n)
	x := rx*o.place[skOutpost].spacing + (a+r.IntN(n))/2
	b := r.IntN(n)
	return x, rz*o.place[skOutpost].spacing + (b+r.IntN(n))/2
}

// isOutpostChunk reports whether a pillager outpost starts in chunk
// (cx, cz).
func (o *Overworld) isOutpostChunk(cx, cz int32) bool {
	x, z := o.outpostPick(structure.Region(cx, o.place[skOutpost].spacing), structure.Region(cz, o.place[skOutpost].spacing))
	if x != cx || z != cz {
		return false
	}
	if o.isForced(skOutpost, cx, cz) {
		return true
	}
	if !o.structOK(skOutpost, cx, cz) {
		return false
	}
	b := o.BiomeAt(cx*16+8, o.structureY(cx, cz, noSurfaceY), cz*16+8)
	return int(b) < len(o.outpostBiome) && o.outpostBiome[b]
}

// outpostAt returns the pieces of the outpost starting in chunk (cx, cz),
// nil if none does. It is computed once per start.
func (o *Overworld) outpostAt(cx, cz int32) []outpostPiece {
	k := [2]int32{cx, cz}
	if v, ok := o.outposts.Load(k); ok {
		p, _ := v.([]outpostPiece)
		return p
	}
	var pieces []outpostPiece
	if o.isOutpostChunk(cx, cz) {
		// The start continues the region's random after the spread draws,
		// as villages do (the rotation matches BDS's outposts).
		var r rand.MT
		structureSeed(&r, o.seed, structure.Region(cx, o.place[skOutpost].spacing), structure.Region(cz, o.place[skOutpost].spacing), o.place[skOutpost].salt)
		for range outpostSpreadDraws {
			r.IntN(o.place[skOutpost].spacing - o.place[skOutpost].separation)
		}
		rot := int(r.IntN(structRotations))
		x, z := cx*16, cz*16
		pieces = append(pieces,
			outpostPiece{"pillageroutpost/watchtower", x, z, rot, 1, false},
			outpostPiece{"pillageroutpost/watchtower_overgrown", x, z, rot, outpostOvergrownIntegrity, false})
		// The spots are measured from inside the turned tower's corner.
		mx, mz := min(x, x+ruinMainX()[rot])+outpostSpotInset, min(z, z+ruinMainZ()[rot])+outpostSpotInset
		var spots [4][2]int32
		for i, s := range [4][2]int32{{outpostSpotNear, outpostSpotNear}, {outpostSpotFar, outpostSpotNear},
			{outpostSpotNear, outpostSpotFar}, {outpostSpotFar, outpostSpotFar}} {
			a := r.IntN(outpostSpotJitter)
			b := r.IntN(outpostSpotJitter)
			spots[i] = [2]int32{a + s[0], b + s[1]}
		}
		for _, s := range spots {
			if r.Float() >= outpostFeatureChance {
				continue
			}
			frot := int(r.IntN(structRotations))
			feats := outpostFeatures()
			pieces = append(pieces, outpostPiece{"pillageroutpost/" + feats[r.IntN(int32(len(feats)))], mx + s[0], mz + s[1], frot, 1, true})
		}
	}
	o.outposts.Store(k, pieces)
	return pieces
}

// outpostBox is the area a piece covers.
func (o *Overworld) outpostBox(p outpostPiece) (structure.Box, *structure.JigsawTemplate) {
	jt := o.st.Template(p.path)
	if jt == nil {
		return structure.Box{}, nil
	}
	e := structure.RotatePos([3]int32{jt.Template.Size[0] - 1, 0, jt.Template.Size[2] - 1}, p.rot)
	return structure.NewBox(min(p.x, p.x+e[0]), MinY, min(p.z, p.z+e[2]), max(p.x, p.x+e[0]), MaxY-1, max(p.z, p.z+e[2])), jt
}

// outpostsReach calls f for each outpost with a piece in chunk (cx, cz).
// Pieces reach at most 3 chunks from the start.
func (o *Overworld) outpostsReach(cx, cz int32, f func(pieces []outpostPiece)) {
	chunk := structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)
	for rx := structure.Region(cx-outpostReachChunks, o.place[skOutpost].spacing); rx <= structure.Region(cx+outpostReachChunks, o.place[skOutpost].spacing); rx++ {
		for rz := structure.Region(cz-outpostReachChunks, o.place[skOutpost].spacing); rz <= structure.Region(cz+outpostReachChunks, o.place[skOutpost].spacing); rz++ {
			sx, sz := o.outpostPick(rx, rz)
			if sx < cx-outpostReachChunks || sx > cx+outpostReachChunks || sz < cz-outpostReachChunks || sz > cz+outpostReachChunks {
				continue
			}
			pieces := o.outpostAt(sx, sz)
			for _, p := range pieces {
				if bb, jt := o.outpostBox(p); jt != nil && bb.Intersects(chunk) {
					f(pieces)
					break
				}
			}
		}
	}
}

// outpostReaches reports whether an outpost has a piece in chunk (cx, cz).
func (o *Overworld) outpostReaches(cx, cz int32) bool {
	found := false
	o.outpostsReach(cx, cz, func([]outpostPiece) { found = true })
	return found
}

// outpostY is a piece's bottom y, ok false when a feature is not placed. The
// ground is sampled at the middle and the sides of the piece's box, which is a
// block larger sideways than the piece (turnedBox).
func (o *Overworld) outpostY(p outpostPiece, raw func(cx, cz int32) *PackedChunk) (int32, bool) {
	jt := o.st.Template(p.path)
	if jt == nil {
		return 0, false
	}
	bb := turnedBox(jt.Template.Size, p.x, p.z, p.rot, 0, 0)
	hw, hd := (bb.X1-bb.X0+1)/2, (bb.Z1-bb.Z0+1)/2
	samples := [5][2]int32{
		{bb.X0 + hw, bb.Z0 + hd}, {bb.X0 + 2*hw, bb.Z0 + hd}, {bb.X0 + hw, bb.Z0 + 2*hd},
		{bb.X0, bb.Z0 + hd}, {bb.X0 + hw, bb.Z0},
	}
	var hs [5]int32
	lo, hi := int32(MaxY), int32(MinY)
	for i, s := range samples {
		hs[i] = o.rawHeight(raw, s[0], s[1])
		lo, hi = min(lo, hs[i]), max(hi, hs[i])
	}
	lo = max(lo, SeaLevel)
	if p.feature {
		// A piece waits for its height at sea level, so a feature with water
		// under a sample is left out.
		for _, s := range samples {
			if o.liquidMaterial(o.rawBlock(raw, s[0], SeaLevel-1, s[1])) {
				return 0, false
			}
		}
		if hi-lo > outpostFeatureSpread {
			return 0, false
		}
		return hs[0], true
	}
	if hi-lo < outpostTowerSpread {
		return (hi + lo) / 2, true
	}
	return hi - outpostTowerDrop, true
}

// placeOutposts writes the outposts that reach chunk (cx, cz) into c. raw
// gives undecorated terrain.
func (o *Overworld) placeOutposts(cx, cz int32, c *Chunk, raw func(cx, cz int32) *PackedChunk) {
	var b *scBuild
	o.outpostsReach(cx, cz, func(pieces []outpostPiece) {
		if b == nil {
			b = &scBuild{o: o, c: c, cbox: structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)}
			b.ids()
			// The chunk's random rolls the allays and the chest seed.
			b.r.Seed(populationSeed(o.seed, cx, cz))
		}
		placed := make([]structure.Box, 0, len(pieces))
		for _, p := range pieces {
			if bb, ok := b.outpostPiece(p, raw); ok {
				placed = append(placed, bb)
			}
		}
		b.outpostFoundations(placed)
	})
}

// outpostFoundations extends the bottom of an outpost's placed pieces down
// to the ground, after all its pieces (PillagerOutpostStart postProcess,
// in BDS 1.26.60). Under each column of a piece's bottom layer
// whose block is not air or leaves (BDS's LeavesBlock flag, BlockType
// bit 0x20), the air and liquid below is filled with that block when it is
// solid (Block) and cobblestone otherwise, down to the first other
// block, stopping once y 2 is filled. This keeps a watchtower on a cliff
// edge or in a lake from floating.
func (b *scBuild) outpostFoundations(placed []structure.Box) {
	o := b.o
	for _, bb := range placed {
		y0 := bb.Y0
		for x := bb.X0; x <= bb.X1; x++ {
			for z := bb.Z0; z <= bb.Z1; z++ {
				if !b.cbox.Contains([3]int32{x, y0, z}) {
					continue
				}
				bottom := b.c.Block(int(x&15), int(y0), int(z&15))
				if bottom == o.ids.air || o.hasBlockTag(bottom, blocks.TagLeaves) {
					continue
				}
				fill := o.ids.cobblestone
				if o.solidMaterial(bottom) {
					fill = bottom
				}
				for y := y0 - 1; y >= outpostFoundationFloor; y-- {
					if cur := b.c.Block(int(x&15), int(y), int(z&15)); cur != o.ids.air && !o.liquidMaterial(cur) {
						break
					}
					b.setWorld(x, y, z, fill)
				}
			}
		}
	}
}

// outpostFoundationFloor is the lowest y an outpost's foundation fills:
// BDS stops after filling y 2.
const outpostFoundationFloor = 2

// outpostPiece places one outpost template into the chunk, then handles
// its markers. It returns the piece's box at its placed height, ok false
// when the piece is not placed.
func (b *scBuild) outpostPiece(p outpostPiece, raw func(cx, cz int32) *PackedChunk) (structure.Box, bool) {
	o := b.o
	bb, jt := o.outpostBox(p)
	if jt == nil || !bb.Intersects(b.cbox) {
		return structure.Box{}, false
	}
	y0, ok := o.outpostY(p, raw)
	if !ok {
		return structure.Box{}, false
	}
	bb.Y0, bb.Y1 = y0, y0+jt.Template.Size[1]-1
	conv := o.st.TemplateStates(jt, p.rot)
	var ir rand.MT
	ir.Seed(populationSeed(o.seed, b.cbox.X0>>4, b.cbox.Z0>>4))
	var markers []structure.Marker
	for _, tb := range jt.Template.Blocks {
		st := jt.Template.Palette[tb.State]
		rp := structure.RotatePos(tb.Pos, p.rot)
		pos := [3]int32{p.x + rp[0], y0 + rp[1], p.z + rp[2]}
		switch st.Name {
		case blockname.StructureBlock:
			if m, _ := tb.NBT["metadata"].(string); m != "" {
				markers = append(markers, structure.Marker{Pos: pos, Name: m})
			}
			continue
		case blockname.Jigsaw, blockname.StructureVoid:
			continue
		}
		if p.integrity < 1 && float64(p.integrity) < float64(ir.Uint32())*0x1p-32 {
			continue
		}
		cs := conv[tb.State]
		if !cs.OK || !b.cbox.Contains(pos) || !b.setWorld(pos[0], pos[1], pos[2], cs.ID) {
			continue
		}
		b.dropEntity(pos)
		if cs.Water && o.holdsLiquid[o.blockName(cs.ID)] {
			i := (pos[1]-MinY)<<8 | (pos[2]&15)<<4 | pos[0]&15
			b.c.Water[i>>waterWordShift] |= 1 << (i & waterBitMask)
		}
		if d := o.st.BlockEntityFor(cs.ID, st.Name, pos[0], pos[1], pos[2]); d != nil {
			if d[nbtkey.ID] == nbtkey.BlockEntityChest {
				// Every chest of a template draws a seed when it is placed; its
				// marker draws the one it keeps.
				structure.LegacyLootSeed(&b.r)
			}
			b.c.BlockEntities = append(b.c.BlockEntities, structure.BlockEntity{X: pos[0], Y: pos[1], Z: pos[2], Data: d})
		}
	}
	for _, m := range markers {
		if !b.cbox.Contains(m.Pos) {
			continue
		}
		switch m.Name {
		case "cage", "pillager", "captain":
			if b.setWorld(m.Pos[0], m.Pos[1], m.Pos[2], b.air) {
				b.dropEntity(m.Pos)
			}
			b.mob(m.Pos, outpostMob(m.Name))
		case "Group of Allays":
			if b.setWorld(m.Pos[0], m.Pos[1], m.Pos[2], b.air) {
				b.dropEntity(m.Pos)
			}
			for range b.r.IntN(outpostAllayDraws) + 1 {
				b.mob(m.Pos, structureMob{entityname.Allay, eventEntitySpawned})
			}
		case "topChest":
			cp := [3]int32{m.Pos[0], m.Pos[1] - 1, m.Pos[2]}
			for i := range b.c.BlockEntities {
				be := &b.c.BlockEntities[i]
				if be.X == cp[0] && be.Y == cp[1] && be.Z == cp[2] && o.blockName(b.c.Block(int(cp[0]&15), int(cp[1]), int(cp[2]&15))) == blockname.Chest {
					be.LootTable = "loot_tables/chests/pillager_outpost.json"
					be.Data[nbtkey.LootTable] = be.LootTable
					be.Data[nbtkey.LootTableSeed] = structure.LegacyLootSeed(&b.r)
				}
			}
		}
	}
	return bb, true
}

// NearestOutpost finds the pillager outpost nearest to block (x, z),
// searching maxRegions placement regions (80 chunks each) around it, and
// returns its watchtower's corner and bottom. It is safe for concurrent
// use.
func (o *Overworld) NearestOutpost(x, z int32, maxRegions int32) (Scattered, bool) {
	var cands []locateCand
	rx0, rz0 := structure.Region(x>>4, o.place[skOutpost].spacing), structure.Region(z>>4, o.place[skOutpost].spacing)
	for rx := rx0 - maxRegions; rx <= rx0+maxRegions; rx++ {
		for rz := rz0 - maxRegions; rz <= rz0+maxRegions; rz++ {
			cx, cz := o.outpostPick(rx, rz)
			dx, dz := int64(cx*16+8-x), int64(cz*16+8-z)
			cands = append(cands, locateCand{cx, cz, dx*dx + dz*dz})
		}
	}
	slices.SortFunc(cands, compareLocateCand)
	raw := newRawChunks(o)
	for _, c := range cands {
		pieces := o.outpostAt(c.cx, c.cz)
		if len(pieces) == 0 {
			continue
		}
		bb, jt := o.outpostBox(pieces[0])
		if jt == nil {
			continue
		}
		y, _ := o.outpostY(pieces[0], raw.get)
		return Scattered{Kind: "pillager_outpost", X: (bb.X0 + bb.X1) / 2, Y: y, Z: (bb.Z0 + bb.Z1) / 2}, true
	}
	return Scattered{}, false
}

// rawBlock is the block at (x, y, z) of the terrain raw gives; air where
// raw has no chunk.
func (o *Overworld) rawBlock(raw func(cx, cz int32) *PackedChunk, x, y, z int32) uint32 {
	c := raw(x>>4, z>>4)
	if c == nil {
		return o.ids.air
	}
	return c.at(int(y-MinY)<<8 | int(z&15)<<4 | int(x&15))
}

// rawHeight is the height map of undecorated terrain at column (x, z): one
// above its highest block that counts (topsHeightMap), or MinY.
func (o *Overworld) rawHeight(raw func(cx, cz int32) *PackedChunk, x, z int32) int32 {
	for y := int32(MaxY - 1); y >= MinY; y-- {
		if o.topsHeightMap(o.rawBlock(raw, x, y, z)) {
			return y + 1
		}
	}
	return MinY
}

// topsHeightMap reports whether BDS's height map can end on block b: one that
// dims light at all, so water, ice and powder snow count and a snow layer does
// not.
func (o *Overworld) topsHeightMap(b uint32) bool {
	return b != o.ids.air && o.reg.LightDampening(b) > 0
}

// fullLightDampening is the light dampening of a block no light passes.
const fullLightDampening = 15
