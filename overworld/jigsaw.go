package overworld

import (
	"iter"
	"strings"

	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/internal/mathx"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/world/nbtkey"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// Jigsaw structures (villages for now), after BDS 1.26.52:
//   start start piece, moved onto the ground at its centre
//   loop per piece: its jigsaw blocks shuffled, then each
//                           tried against its target pool, then the fallback
//   fit candidates from a weighted shuffle of the pool,
//                           4 rotations shuffled, candidate jigsaws shuffled
// Shuffles are BDS's forward one: for i = 1..n-1, j = rand % (i+1), swap.
// VERIFY: the y rules and the free-space test follow the structure of
// and Java's JigsawPlacement; both are to be compared block by
// block with BDS villages.

// jigsawAssembly holds the state of one structure being assembled.
type jigsawAssembly struct {
	o        *Overworld
	r        *rand.MT
	height   func(x, z int32) int32
	maxDepth int
	pieces   []*structure.Piece
	// order is the order fit tries a candidate's jigsaws in, reused.
	order []int32
}

// assembleJigsaw builds a structure from a start pool at pos (y ignored:
// the start piece sits on the ground at its centre), as BDS does:
// depth first, each new piece's children built before its
// parent's next jigsaw is tried.
func (o *Overworld) assembleJigsaw(start *structure.Pool, pos [3]int32, rotation int, maxDepth int, r *rand.MT, height func(x, z int32) int32) []*structure.Piece {
	if start == nil || len(start.Entries) == 0 {
		return nil
	}
	// The start element is drawn from the weight-expanded pool
	all := start.Expanded()
	el := all[r.IntN(int32(len(all)))]
	tpl := o.elementTemplate(el)
	if tpl == nil {
		return nil
	}
	p := &structure.Piece{Element: el, Template: tpl, Pos: pos, Rotation: rotation}
	p.BB = structure.TemplateBox(tpl.Template, pos, rotation)
	// The ground is probed at the box's middle column, rounded up as BDS
	// does: min + (max - min + 1) / 2.
	cx, cz := p.BB.X0+(p.BB.X1-p.BB.X0+1)/2, p.BB.Z0+(p.BB.Z1-p.BB.Z0+1)/2
	// Ground level delta 1: the bottom layer replaces the surface block.
	dy := height(cx, cz) - 1 - p.BB.Y0
	p.Pos[1] += dy
	p.BB = p.BB.Raise(dy)
	p.Ground = 1
	a := &jigsawAssembly{o: o, r: r, height: height, maxDepth: maxDepth, pieces: []*structure.Piece{p}}
	a.children(p)
	return a.pieces
}

// children tries each jigsaw block of piece p: the pool,
// unless p is at the last depth, then its fallback if the pool placed
// nothing. A placed piece's own children are built at once.
func (a *jigsawAssembly) children(p *structure.Piece) {
	if p.Depth > a.maxDepth {
		return
	}
	js := p.PlacedJigsaws()
	structure.Shuffle(js, a.r)
	// inner are the pieces placed inside p's box, which only they and p
	// itself limit.
	var inner []structure.Box
	for _, j := range js {
		pool := a.o.jigsaw.Pools[j.Pool]
		if pool == nil || len(pool.Entries) == 0 {
			continue
		}
		fallback := a.o.jigsaw.Pools[pool.Fallback]
		if fallback != nil && len(fallback.Entries) == 0 {
			fallback = nil
		}
		if p.Depth != a.maxDepth && a.fit(p, j, pool, &inner) {
			continue
		}
		if fallback != nil {
			a.fit(p, j, fallback, &inner)
		}
	}
}

// overlaps2D reports whether two boxes share a column (touching counts):
// BDS tests village pieces in x and z only.
func overlaps2D(b, c structure.Box) bool {
	return b.X1 >= c.X0 && b.X0 <= c.X1 && b.Z1 >= c.Z0 && b.Z0 <= c.Z1
}

// fit tries the elements of pool at jigsaw j of p and
// places the first that fits, with its children.
func (a *jigsawAssembly) fit(p *structure.Piece, j structure.JigsawBlock, pool *structure.Pool, inner *[]structure.Box) bool {
	dir := structure.JigsawDir(j.Facing)
	target := [3]int32{j.Pos[0] + dir[0], j.Pos[1] + dir[1], j.Pos[2] + dir[2]}
	insideParent := p.BB.Contains(target)
	surface := int32(-1 << 30)
	want, joins := structure.Opposite(j.Facing), classicTarget(j)
	for _, el := range pool.WeightedShuffle(a.r) {
		// An empty element places nothing and ends the search, as a
		// success: the fallback is not tried either.
		if el.Template == "" && el.Feature == "" {
			return true
		}
		tpl := a.o.elementTemplate(el)
		if tpl == nil {
			// A template that does not exist (the plains houses pool
			// names one with a typo) still shuffles its turns, then has
			// no jigsaw to join.
			a.rotations()
			continue
		}
		for _, rot := range a.rotations() {
			a.order = tpl.AppendJigsawOrder(a.order[:0])
			structure.Shuffle(a.order, a.r)
			for _, i := range a.order {
				if t := &tpl.Jigsaws[i]; structure.RotateFacing(t.Facing, rot) != want || classicName(*t) != joins {
					continue
				}
				cj := tpl.PlacedJigsaw(int(i), [3]int32{}, rot)
				// A missing joint is rollable here, also for vertical jigsaws.
				if (j.Facing == "up" || j.Facing == "down") && j.Joint == "aligned" && villageTop(j, p.Rotation) != villageTop(cj, rot) {
					continue
				}
				off := [3]int32{target[0] - cj.Pos[0], target[1] - cj.Pos[1], target[2] - cj.Pos[2]}
				bb := structure.TemplateBox(tpl.Template, off, rot)
				// The new box's bottom: from the parent's bottom when
				// both pieces are rigid, else from the ground at the
				// parent's jigsaw minus one, each plus the jigsaw's
				// height in the parent and its vertical direction.
				base := p.BB.Y0
				if p.Element.TerrainMatching || el.TerrainMatching {
					if surface == -1<<30 {
						surface = a.height(j.Pos[0], j.Pos[2])
					}
					base = surface - 1
				}
				y := dir[1] + base + j.Pos[1] - cj.Pos[1] - p.BB.Y0
				dy := y - bb.Y0
				bb = bb.Raise(dy)
				if insideParent {
					if bb.X0 < p.BB.X0 || bb.X1 > p.BB.X1 || bb.Z0 < p.BB.Z0 || bb.Z1 > p.BB.Z1 {
						continue
					}
					clear := true
					for _, q := range *inner {
						if overlaps2D(bb, q) {
							clear = false
							break
						}
					}
					if !clear {
						continue
					}
					*inner = append(*inner, bb)
				} else {
					clear := true
					for _, q := range a.pieces {
						if overlaps2D(bb, q.BB) {
							clear = false
							break
						}
					}
					if !clear {
						continue
					}
				}
				cand := &structure.Piece{Element: el, Template: tpl, Rotation: rot,
					Pos: [3]int32{off[0], off[1] + dy, off[2]}, BB: bb, Depth: p.Depth + 1,
					// The joining jigsaw's height in the piece is its ground.
					Ground: cj.Pos[1]}
				a.pieces = append(a.pieces, cand)
				a.children(cand)
				return true
			}
		}
	}
	return false
}

// classicName is the name a classic village jigsaw is joined by: its name
// tag, else its attachment type, as BDS reads it.
func classicName(j structure.JigsawBlock) string {
	if j.Name != "" {
		return j.Name
	}
	return j.Attachment
}

// classicTarget is the name a classic village jigsaw joins: its target tag,
// else its own name.
func classicTarget(j structure.JigsawBlock) string {
	if j.Target != "" {
		return j.Target
	}
	return classicName(j)
}

// villageTop is the top of a vertical jigsaw turned by rot: an old
// template's jigsaw has no top and keeps north before the turn.
func villageTop(j structure.JigsawBlock, rot int) string {
	if j.Top != "" {
		return j.Top
	}
	return structure.RotateFacing("north", rot)
}

// rotations are the four turns in BDS's order: 1, 2, 3, 0
// with each of the last three swapped with a random earlier one.
func (a *jigsawAssembly) rotations() [4]int {
	r := [4]int{1, 2, 3, 0}
	if a.r.Uint32()&1 == 0 {
		r[0], r[1] = r[1], r[0]
	}
	if i := a.r.Uint32() % 3; i != 2 {
		r[2], r[i] = r[i], r[2]
	}
	if i := a.r.Uint32() & 3; i != 3 {
		r[3], r[i] = r[i], r[3]
	}
	return r
}

// abandonedVillageChance is how many of the villages are abandoned, with zombie
// villagers for villagers.
const abandonedVillageChance = 0.02

// village is an assembled village and the chunk range it covers.
type village struct {
	pieces []*structure.Piece
	bb     structure.Box
}

// villageAt assembles the village starting in chunk (cx, cz), if any. Its
// heights come from the terrain fill without structures, as BDS's come from
// the generator's height map before any structure adjusts the terrain;
// the village's own beards then reshape the terrain.
// VERIFY: whether BDS's height map includes adjustments of structures
// assembled earlier.
func (o *Overworld) villageAt(cx, cz int32) *village {
	if v, ok := o.villages.Load([2]int32{cx, cz}); ok {
		vv, _ := v.(*village)
		return vv
	}
	var vil *village
	if o.jigsaw != nil && o.IsVillageChunk(cx, cz) {
		var r rand.MT
		// The start is built with the region's random after the spread
		// draws (VERIFY:'s caller).
		rx, rz := structure.Region(cx, o.place[skVillage].spacing), structure.Region(cz, o.place[skVillage].spacing)
		structureSeed(&r, o.seed, rx, rz, o.place[skVillage].salt)
		for range 4 {
			r.IntN(o.place[skVillage].spacing - o.place[skVillage].separation)
		}
		rotation := int(r.IntN(4))
		abandoned := r.Float() < abandonedVillageChance
		y := prelimSurface(o.column(cx*4, cz*4))
		kind := o.villageKind(cx, cz)
		name := "minecraft:village/" + kind + "/town_centers"
		if abandoned {
			name = "minecraft:village/abandoned/" + kind + "/town_centers"
		}
		pieces := o.assembleJigsaw(o.jigsaw.Pools[name], [3]int32{cx * 16, y, cz * 16}, rotation, 6, &r, o.villageHeight)
		if len(pieces) > 0 {
			vil = &village{pieces: pieces, bb: pieces[0].BB}
			for _, p := range pieces[1:] {
				vil.bb = structure.NewBox(min(vil.bb.X0, p.BB.X0), min(vil.bb.Y0, p.BB.Y0), min(vil.bb.Z0, p.BB.Z0),
					max(vil.bb.X1, p.BB.X1), max(vil.bb.Y1, p.BB.Y1), max(vil.bb.Z1, p.BB.Z1))

			}
		}
	}
	v, _ := o.villages.LoadOrStore([2]int32{cx, cz}, vil)
	vil, _ = v.(*village)
	return vil
}

// villageHeight is the ground height a village is assembled on: the terrain
// height without structures, never below the sea level, as BDS clamps it.
func (o *Overworld) villageHeight(x, z int32) int32 {
	return max(o.surfaceNoStructures(x, z), o.seaLevel)
}

// placeVillages writes the parts of nearby villages inside chunk (cx, cz)
// into c. height gives surface heights from the undecorated terrain.
// villagePieces gives its containers their loot seeds.
func (o *Overworld) placeVillages(cx, cz int32, c *Chunk, height func(x, z int32) int32) {
	for p := range o.villagePiecesIn(cx, cz) {
		if p.Element.Feature == "" {
			o.placePiece(p, chunkWorld{o, c}, wholeChunk(cx, cz), height, nil)
		}
	}
}

// wholeChunk is the box of chunk (cx, cz).
func wholeChunk(cx, cz int32) structure.Box {
	return structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)
}

// villagePiecesIn yields the pieces of nearby villages that stand in chunk
// (cx, cz), village by village in piece order. A feature piece has no blocks,
// so its box ends one block before it starts: on the chunk border that way it
// meets no chunk's box, and BDS never places it.
func (o *Overworld) villagePiecesIn(cx, cz int32) iter.Seq[*structure.Piece] {
	return func(yield func(*structure.Piece) bool) {
		if o.jigsaw == nil {
			return
		}
		chunkBox, spacing := wholeChunk(cx, cz), o.place[skVillage].spacing
		for rx := structure.Region(cx-villageBoxReach, spacing); rx <= structure.Region(cx+villageBoxReach, spacing); rx++ {
			for rz := structure.Region(cz-villageBoxReach, spacing); rz <= structure.Region(cz+villageBoxReach, spacing); rz++ {
				v := o.villageAt(o.villagePick(rx, rz))
				if v == nil || !v.bb.Intersects(chunkBox) {
					continue
				}
				for _, p := range v.pieces {
					if p.BB.Intersects(chunkBox) && !yield(p) {
						return
					}
				}
			}
		}
	}
}

// villagePick is the chunk a region's village would start in.
func (o *Overworld) villagePick(rx, rz int32) (int32, int32) {
	if x, z, ok := o.forcedPick(skVillage, rx, rz); ok {
		return x, z
	}
	var r rand.MT
	structureSeed(&r, o.seed, rx, rz, o.place[skVillage].salt)
	n := o.place[skVillage].spacing - o.place[skVillage].separation
	a := r.IntN(n)
	x := rx*o.place[skVillage].spacing + (a+r.IntN(n))/2
	b := r.IntN(n)
	z := rz*o.place[skVillage].spacing + (b+r.IntN(n))/2
	return x, z
}

// placePiece writes the blocks of a village piece that fall in chunkBox into w.
func (o *Overworld) placePiece(p *structure.Piece, w structure.World, chunkBox structure.Box, height func(x, z int32) int32, loot *structure.LootRandom) {
	o.st.PlacePieceLoot(p, w, chunkBox, height, loot)
	if o.opts.houseChests {
		o.placeHouseChest(p, w, chunkBox)
	}
}

// chunkWorld places into an overworld chunk.
type chunkWorld struct {
	o *Overworld
	c *Chunk
}

func (w chunkWorld) Bounds() (int32, int32) { return MinY, MaxY }

func (w chunkWorld) Block(x, y, z int32) uint32 {
	return uint32(w.c.Blocks[int(y-MinY)<<8|int(z&15)<<4|int(x&15)])
}

func (w chunkWorld) Set(x, y, z int32, id uint32, water bool) bool {
	i := int(y-MinY)<<8 | int(z&15)<<4 | int(x&15)
	if w.o.floorBedrock(uint32(w.c.Blocks[i]), y) {
		return false
	}
	w.c.Blocks[i] = uint16(id)
	if water {
		w.c.Water[i>>waterWordShift] |= 1 << (i & waterBitMask)
	} else {
		w.c.Water[i>>waterWordShift] &^= 1 << (i & waterBitMask)
	}
	return true
}

func (w chunkWorld) Entity(be structure.BlockEntity) {
	w.c.BlockEntities = append(w.c.BlockEntities, be)
}

func (w chunkWorld) Mob(m structure.EntitySpawn) {
	w.c.Entities = append(w.c.Entities, m)
}

// originWorld places the pieces of structures as an origin's features do.
// Of their block entities only containers with loot are kept, and no mobs: the
// chunk with only the pieces has the others (see structureStage).
type originWorld struct {
	w *featureWorld
	// swap is what WithConfig places instead of a block of the structure, nil
	// for no change (see swapped).
	swap map[uint32]uint32
}

// Bounds is the overworld's lowest y and the y above its highest.
func (originWorld) Bounds() (minY, maxY int32) { return MinY, MaxY }

// Block returns the block at a position as the origin finds it.
func (w originWorld) Block(x, y, z int32) uint32 {
	b, _ := w.w.block(x, y, z)
	return b
}

// Set places a block and reports whether it did (never over the bottom
// bedrock).
func (w originWorld) Set(x, y, z int32, id uint32, water bool) bool {
	was := w.Block(x, y, z)
	if w.w.o.floorBedrock(was, y) {
		return false
	}
	if to, ok := w.swap[id]; ok && was != id {
		id = to
	}
	w.w.set(x, y, z, id)
	if water {
		w.w.setWet(x, y, z)
	}
	return true
}

// Entity keeps a container with loot, whose seed is known only here, where the
// features between the pieces draw too. It replaces the one the chunk has.
func (w originWorld) Entity(be structure.BlockEntity) {
	if be.LootTable != "" {
		w.w.setEntity(be)
	}
}

// Mob does nothing (see originWorld).
func (originWorld) Mob(structure.EntitySpawn) {}

// isDwelling reports whether a houses-pool template is a building one lives
// or works in: the pools also hold farms, animal pens, lamp posts and
// decorations, which get no extra chest.
func isDwelling(template string) bool {
	name := template[strings.LastIndex(template, "/")+1:]
	for _, s := range []string{"farm", "pen", "lamp", "decoration", "accessory", "meeting_point", "pond", "well"} {
		if strings.Contains(name, s) {
			return false
		}
	}
	return true
}

// placeHouseChest puts the WithHouseChests chest of a house piece into w, if
// its spot is inside chunkBox.
func (o *Overworld) placeHouseChest(p *structure.Piece, w structure.World, chunkBox structure.Box) {
	i := strings.Index(p.Element.Template, "/houses/")
	if i < 0 || !isDwelling(p.Element.Template) {
		return
	}
	if pick := o.opts.houseChestsPick; pick != nil && !pick(p.Element.Template) {
		return
	}
	spot := p.Template.HouseChestSpot()
	if !spot.OK {
		return
	}
	rp := structure.RotatePos(spot.Pos, p.Rotation)
	x, y, z := rp[0]+p.Pos[0], rp[1]+p.Pos[1], rp[2]+p.Pos[2]
	if !chunkBox.Contains([3]int32{x, y, z}) {
		return
	}
	cs, _, ok := o.st.ConvertJavaState(structure.TemplateState{Name: blockname.Chest, Props: map[string]string{"facing": structure.RotateFacing(spot.Facing, p.Rotation)}})
	if !ok {
		return
	}
	if !w.Set(x, y, z, cs, false) {
		return
	}
	kind := strings.TrimPrefix(p.Element.Template[:i], "village/")
	d := o.st.BlockEntityFor(cs, x, y, z)
	be := structure.BlockEntity{X: x, Y: y, Z: z, Data: d, LootTable: "loot_tables/chests/village/village_" + kind + "_house.json"}
	d[nbtkey.LootTable] = be.LootTable
	d[nbtkey.LootTableSeed] = int32(structure.PositionSeed(o.seed, x, y, z))
	w.Entity(be)
}

// surfaceHeight is the y above the highest non-air block of a column in the
// noise terrain (Java's WORLD_SURFACE_WG), whatever the surface builders and the
// carvers did to it.
func (o *Overworld) surfaceHeight(terrain func(cx, cz int32) *PackedChunk, x, z int32) int32 {
	c := terrain(x>>4, z>>4)
	if c == nil {
		return SeaLevel + 1
	}
	lx, lz := int(x&15), int(z&15)
	if c.ground != nil {
		return int32(c.ground[lz<<4|lx]) + MinY
	}
	for sub := len(c.subs) - 1; sub >= 0; sub-- {
		// Whole sub-chunks of air (the sky) are skipped at once.
		if sb := &c.subs[sub]; sb.IsOnly(o.ids.air) {
			continue
		}
		for ly := 15; ly >= 0; ly-- {
			if c.at((sub<<4+ly)<<8|lz<<4|lx) != o.ids.air {
				return int32(sub<<4+ly) + MinY + 1
			}
		}
	}
	return MinY
}

// placeStructures writes the structures that reach chunk (cx, cz) into c,
// in BDS's order: villages, mineshafts, strongholds, ancient cities, scattered
// features, pillager outposts, woodland mansions, ocean monuments, ocean ruins, shipwrecks,
// buried treasure, ruined portals, then trail ruins and trial chambers (BDS's
// chambers cut through mineshafts). raw gives undecorated terrain.
// VERIFY: the order of the older structure types (walks the registry).
func (o *Overworld) placeStructures(cx, cz int32, c *Chunk, height func(x, z int32) int32, raw func(cx, cz int32) *PackedChunk,
	trace func(step string)) {
	o.swapped(skAncientCity, c, trace, func() { o.placeCityOverhang(cx, cz, c, height, raw) })
	o.placeStructurePieces(cx, cz, c, height, raw, trace)
	o.swapped(skAncientCity, c, trace, func() { o.placeCityPatches(cx, cz, c, raw) })
}

// placeStructurePieces is placeStructures without the features cities bring
// along.
func (o *Overworld) placeStructurePieces(cx, cz int32, c *Chunk, height func(x, z int32) int32, raw func(cx, cz int32) *PackedChunk,
	trace func(step string)) {
	// Template pieces of every type draw their containers' loot seeds from
	// one random per chunk.
	loot := o.st.ChunkLootRandom(cx, cz)
	o.swapped(skVillage, c, trace, func() { o.placeVillages(cx, cz, c, height) })
	o.swapped(skMineshaft, c, trace, func() { o.placeMineshafts(cx, cz, c, raw) })
	o.swapped(skStronghold, c, trace, func() { o.placeStrongholds(cx, cz, c) })
	o.swapped(skAncientCity, c, trace, func() { o.placeCities(cx, cz, c, &loot) })
	o.placeScattered(cx, cz, c, raw, trace)
	o.swapped(skOutpost, c, trace, func() { o.placeOutposts(cx, cz, c, raw) })
	o.swapped(skMansion, c, trace, func() { o.placeMansions(cx, cz, c, raw) })
	o.swapped(skMonument, c, trace, func() { o.placeMonuments(cx, cz, c) })
	o.swapped(skOceanRuin, c, trace, func() { o.placeRuins(cx, cz, c, raw) })
	o.swapped(skShipwreck, c, trace, func() { o.placeShips(cx, cz, c, raw) })
	o.swapped(skBuriedTreasure, c, trace, func() { o.placeTreasure(cx, cz, c, raw(cx, cz)) })
	o.swapped(skRuinedPortal, c, trace, func() { o.placePortals(cx, cz, c, raw) })
	o.placeDataJigsaws(cx, cz, c, &loot, trace)
}

// structuresReach reports whether a structure has a piece in chunk
// (cx, cz).
func (o *Overworld) structuresReach(cx, cz int32, raw func(cx, cz int32) *PackedChunk) bool {
	if o.skip.Structures {
		return false
	}
	return o.dataJigsawsReach(cx, cz) || o.villagesReach(cx, cz) || o.mineshaftReaches(cx, cz) || o.strongholdReaches(cx, cz) || o.citiesReach(cx, cz) ||
		o.scatteredReaches(cx, cz) || o.ruinReaches(cx, cz) ||
		o.shipReaches(cx, cz) || o.isTreasureChunk(cx, cz) || o.monumentReaches(cx, cz) ||
		o.outpostReaches(cx, cz) || o.portalReaches(cx, cz) || o.mansionReaches(cx, cz, raw)
}

// villagesReach reports whether a village has a piece in chunk (cx, cz).
func (o *Overworld) villagesReach(cx, cz int32) bool {
	for range o.villagePiecesIn(cx, cz) {
		return true
	}
	return false
}

// structuredView wraps a raw terrain source with the structures placed (see
// structureStage), for Decorate without a TerrainCache. It keeps what it
// builds for its own lifetime and is not safe for concurrent use.
func (o *Overworld) structuredView(raw func(cx, cz int32) *PackedChunk) func(cx, cz int32) *PackedChunk {
	height := surfaceHeights{o, raw}.at
	st := structureStage{o: o}
	st.pieces = remember(func(cx, cz int32) *PackedChunk {
		p := raw(cx, cz)
		if p == nil || !o.structuresReach(cx, cz, raw) {
			return p
		}
		full := new(Chunk)
		p.Unpack(full)
		o.placeStructures(cx, cz, full, height, raw, nil)
		s := Pack(full)
		s.terrain = p
		return s
	})
	st.writes = remember(func(ox, oz int32) *featureWrites { return o.stageFeatures(ox, oz, raw, st.pieces, nil) })
	return remember(func(cx, cz int32) *PackedChunk {
		return st.chunk(cx, cz, func() *Chunk { return new(Chunk) }, func(*Chunk) {})
	})
}

// remember wraps build so that it runs once for each chunk position. It is not
// safe for concurrent use.
func remember[T any](build func(cx, cz int32) T) func(cx, cz int32) T {
	done := map[[2]int32]T{}
	return func(cx, cz int32) T {
		k := [2]int32{cx, cz}
		v, ok := done[k]
		if !ok {
			v = build(cx, cz)
			done[k] = v
		}
		return v
	}
}

// villageKind is the pool name part of a village starting in chunk
// (cx, cz), from the start biome's village_type.
func (o *Overworld) villageKind(cx, cz int32) string {
	y := prelimSurface(o.column(cx*4, cz*4))
	biome := o.BiomeAt(cx*16+8, y, cz*16+8)
	if int(biome) >= len(o.villageType) {
		return "plains"
	}
	// BDS's village types: desert, ice (snowy pools),
	// savanna, taiga; anything else is plains.
	switch t := o.villageType[biome]; t {
	case "desert", "savanna", "taiga":
		return t
	case "ice":
		return "snowy"
	}
	return "plains"
}

// NearestVillage finds the village start nearest to block (x, z), searching
// placement regions ring by ring up to maxRings out. kind limits it to one
// village type ("plains", "desert", "savanna", "snowy", "taiga"); empty
// takes any. It returns the centre of the start chunk and its preliminary
// surface height.
func (o *Overworld) NearestVillage(x, z int32, kind string, maxRings int32) (vx, vy, vz int32, ok bool) {
	rx0, rz0 := structure.Region(x>>4, o.place[skVillage].spacing), structure.Region(z>>4, o.place[skVillage].spacing)
	best := int64(-1)
	for ring := int32(0); ring <= maxRings; ring++ {
		for rx := rx0 - ring; rx <= rx0+ring; rx++ {
			for rz := rz0 - ring; rz <= rz0+ring; rz++ {
				if max(mathx.Abs(rx-rx0), mathx.Abs(rz-rz0)) != ring {
					continue
				}
				cx, cz := o.villagePick(rx, rz)
				if !o.IsVillageChunk(cx, cz) || (kind != "" && o.villageKind(cx, cz) != kind) {
					continue
				}
				bx, bz := cx*16+8, cz*16+8
				d := int64(bx-x)*int64(bx-x) + int64(bz-z)*int64(bz-z)
				if best < 0 || d < best {
					best, vx, vz = d, bx, bz
					vy = prelimSurface(o.column(cx*4, cz*4))
				}
			}
		}
		// A start one ring further out can still be nearer; stop after it.
		if best >= 0 && ring > 0 {
			return vx, vy, vz, true
		}
	}
	return vx, vy, vz, best >= 0
}

// villagePieces places the pieces of the villages standing in origin chunk
// (ox, oz) in piece order, the template pieces and the feature ones (hay, melon
// and pumpkin piles, trees, berry bushes), with the structure post-process
// random: a Mersenne Twister seeded with the chunk's population seed. A
// feature finds only the pieces before it, and a later house goes over what it
// placed. A template piece draws one number per chest it places in the chunk,
// for the chest's loot seed, as dataJigsawFeatures does for camps, then fills
// its foundation (foundationFill) with the same random. height gives surface
// heights from the undecorated terrain.
// VERIFY: the order of villages against other structures in the chunk.
func (o *Overworld) villagePieces(w *featureWorld, ox, oz int32, pop uint32, height func(x, z int32) int32) {
	chunkBox := wholeChunk(ox, oz)
	r := rand.NewMT(pop)
	loot := &structure.LootRandom{Legacy: r}
	for p := range o.villagePiecesIn(ox, oz) {
		if p.Element.Feature == "" {
			o.placePiece(p, originWorld{w, o.swaps[skVillage]}, chunkBox, height, loot)
			bb := p.BB
			o.joinIn(w, structure.NewBox(max(bb.X0-1, chunkBox.X0), bb.Y0-1, max(bb.Z0-1, chunkBox.Z0), min(bb.X1+1, chunkBox.X1), bb.Y1+1, min(bb.Z1+1, chunkBox.Z1)))
			if !p.Element.TerrainMatching {
				o.foundationFill(w, p, ox, oz, r)
			}
			o.holdHangingSand(w, p, chunkBox)
			continue
		}
		f, ok := o.features.get(p.Element.Feature)
		if !ok {
			continue
		}
		f.place(w, p.Pos[0], p.Pos[1], p.Pos[2], r)
		at := p.Pos
		o.joinIn(w, structure.NewBox(at[0]-pileReach, at[1]-pileReach, at[2]-pileReach, at[0]+pileReach, at[1]+pileReach, at[2]+pileReach))
	}
}

// pileReach is how far from its middle a village feature can touch a fence.
const pileReach = 4

// PieceInfo describes one placed jigsaw piece, for tools.
type PieceInfo struct {
	Template string
	// Box is the inclusive box x0, y0, z0, x1, y1, z1.
	Box      [6]int32
	Rotation int
	Depth    int
}

// VillagePieces returns the pieces, in assembly order, of the village
// that starts in the region holding chunk (cx, cz), if any. It is meant
// for tools.
func (o *Overworld) VillagePieces(cx, cz int32) []PieceInfo {
	if o.jigsaw == nil {
		return nil
	}
	sx, sz := o.villagePick(structure.Region(cx, o.place[skVillage].spacing), structure.Region(cz, o.place[skVillage].spacing))
	v := o.villageAt(sx, sz)
	if v == nil {
		return nil
	}
	out := make([]PieceInfo, 0, len(v.pieces))
	for _, p := range v.pieces {
		name := p.Element.Template
		if name == "" {
			name = "feature:" + p.Element.Feature
		}
		out = append(out, PieceInfo{Template: name, Box: [6]int32{p.BB.X0, p.BB.Y0, p.BB.Z0, p.BB.X1, p.BB.Y1, p.BB.Z1},
			Rotation: p.Rotation, Depth: p.Depth})
	}
	return out
}

// foundationFill fills under template piece p in chunk (cx, cz) as BDS does
// after placing a jigsaw piece: for each column of the piece's bottom layer
// in the chunk (x outer, z inner) whose block is not air and not leaves, it
// draws n = nextInt(3) from r and fills the support block down through air
// and liquids, at most n+2 blocks below that layer, stopping at the first
// other block. The support block is the biome's top material, with a grass
// block turned into dirt. The draws are shared with the structure's later
// pieces in the chunk. Terrain-matching pieces (streets) get no fill.
func (o *Overworld) foundationFill(w *featureWorld, p *structure.Piece, cx, cz int32, r *rand.MT) {
	x0, x1 := max(p.BB.X0, cx*16), min(p.BB.X1, cx*16+15)
	z0, z1 := max(p.BB.Z0, cz*16), min(p.BB.Z1, cz*16+15)
	y := max(p.BB.Y0, MinY)
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			b, ok := w.block(x, y, z)
			if !ok || b == o.ids.air || o.hasProperty(b, blocks.PropertyLeaves) {
				continue
			}
			sup := o.supportBlock(w.biome(x, y, z))
			n := r.IntN(3)
			for yy := y - 1; yy > y-n-3 && yy >= MinY; yy-- {
				c, _ := w.block(x, yy, z)
				if c != o.ids.air && !o.fillsThrough(c) {
					break
				}
				w.set(x, yy, z, sup)
			}
		}
	}
}

// sandHoldReach is how far from the middle of a piece, along x and z, it holds up hanging sand.
const sandHoldReach = 12

// holdHangingSand puts stone under the sand and gravel that hangs level with the block below piece
// p, over air or water, so nothing falls beside a village; matches BDS. It looks around the
// middle of the part of p in chunkBox, so it also reaches past the piece, but not past the chunk.
// VERIFY: BDS holds up a little sand of the chunks around as well, some of it only; which chunk
// comes first seems to decide that, and its order is not known.
func (o *Overworld) holdHangingSand(w *featureWorld, p *structure.Piece, chunkBox structure.Box) {
	x0, x1 := max(p.BB.X0, chunkBox.X0), min(p.BB.X1, chunkBox.X1)
	z0, z1 := max(p.BB.Z0, chunkBox.Z0), min(p.BB.Z1, chunkBox.Z1)
	mx, mz := x0+(x1-x0+1)/2, z0+(z1-z0+1)/2
	top := max(p.BB.Y0, MinY) - 1
	for x := max(mx-sandHoldReach, chunkBox.X0); x <= min(mx+sandHoldReach, chunkBox.X1); x++ {
		for z := max(mz-sandHoldReach, chunkBox.Z0); z <= min(mz+sandHoldReach, chunkBox.Z1); z++ {
			b, _ := w.block(x, top, z)
			hold, ok := o.sandHolder(b)
			if !ok {
				continue
			}
			for y := top - 1; y > MinY; y-- {
				b, _ = w.block(x, y, z)
				if _, ok := o.sandHolder(b); ok {
					continue
				}
				if b == o.ids.air || b == o.ids.water {
					w.set(x, y, z, hold)
				}
				break
			}
		}
	}
}

// sandHolder is the block that holds up b where it hangs: sandstone of its colour under sand,
// stone under gravel. ok is false for a block that does not fall.
func (o *Overworld) sandHolder(b uint32) (hold uint32, ok bool) {
	switch b {
	case o.ids.sand:
		return o.ids.sandstone, true
	case o.ids.redSand:
		return o.ids.redSandstone, true
	case o.ids.gravel:
		return o.ids.stone, true
	}
	return 0, false
}

// supportBlock is the block foundationFill places in a biome: its surface
// top material, dirt for a grass block or when the biome has none.
func (o *Overworld) supportBlock(biome uint32) uint32 {
	if int(biome) < len(o.surfaces) && o.surfaces[biome] != nil {
		if t := o.surfaces[biome].mats.top; t != noBlock && t != o.ids.grass {
			return t
		}
	}
	return o.ids.dirt
}

// fillsThrough reports whether foundationFill goes on below a block: a
// liquid (water or lava material).
func (o *Overworld) fillsThrough(b uint32) bool {
	if o.waterMaterial(b) {
		return true
	}
	switch o.blockName(b) {
	case blockname.Lava, blockname.FlowingLava:
		return true
	}
	return false
}
