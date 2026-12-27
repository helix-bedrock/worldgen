package nether

import (
	"fmt"
	"sync"

	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/feature"
	"github.com/helix-bedrock/worldgen/internal/lru"
	"github.com/helix-bedrock/worldgen/internal/packed"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
)

// Decoration is BDS's NetherGenerator postProcess: a fixed
// sequence of features run from each chunk, the origin, on the 3x3 chunks
// around it. Springs, fire, glowstone and mushrooms sit at the origin's
// corner plus 8 (Java's old offset), so they reach into the chunks east
// and south; the ores sit inside the origin and reach a few blocks further.
//
// As in the overworld (see featureWorld there), an origin's features see
// the undecorated terrain plus their own placements only, never another
// origin's, so a chunk's decoration does not depend on the order chunks are
// made in. BDS instead sees whatever its neighbours placed first.

// regionSize is the width of the 3x3 chunks an origin decorates.
const regionSize = 48

// mushroomCoverReach is how far from a mushroom the columns lie that must be
// covered.
const mushroomCoverReach = 2

// originPhases is how many phases origin chunks are decorated in.
const originPhases = 4

// originPhase is the phase origin chunk (ox, oz) is decorated in, as in the
// overworld: the chunks of a phase form a grid two chunks apart, and every
// origin sees all that earlier phases placed.
func originPhase(ox, oz int32) int {
	x, z := int(ox&1), int(oz&1)
	return z<<1 | (x ^ z)
}

// region is the block view one origin's features read and write: the
// terrain of the 3x3 chunks around it with what the origins of earlier
// phases placed there, plus its placements.
type region struct {
	n      *Nether
	x0, z0 int32 // world coordinates of the north-west corner
	// biome is the origin's biome for its feature rules: BDS takes the one
	// at the chunk's stored maximum corner (LevelChunk, after the
	// minimum), the south-east column.
	biome  uint32
	blocks [regionSize * regionSize * Height]uint16
	// chunk holds the blocks of one of the chunks while they are loaded.
	chunk [16 * 16 * Height]uint16
	// slots holds the placements in each of the 3x3 chunks, in order.
	slots [9]writeList
}

// writeList is an origin's placements in one chunk: the Chunk index and
// the state of each.
type writeList struct {
	pos []uint16
	blk []uint16
}

func (r *region) index(x, y, z int32) (int, bool) {
	lx, lz := x-r.x0, z-r.z0
	if uint32(lx) >= regionSize || uint32(lz) >= regionSize || uint32(y) >= Height {
		return 0, false
	}
	return (int(y)*regionSize+int(lz))*regionSize + int(lx), true
}

// hasAround reports whether the region has every column up to reach blocks
// from (x, z) along each axis.
func (r *region) hasAround(x, z, reach int32) bool {
	lx, lz := x-r.x0, z-r.z0
	return min(lx, lz) >= reach && max(lx, lz) < regionSize-reach
}

// at returns the block at a world position. Outside the region and the
// world height it is air, as BDS's generation block source reads it.
func (r *region) at(x, y, z int32) uint32 {
	i, ok := r.index(x, y, z)
	if !ok {
		return r.n.ids.air
	}
	return uint32(r.blocks[i])
}

// set places a block; it is dropped outside the region and the world
// height.
func (r *region) set(x, y, z int32, b uint32) {
	i, ok := r.index(x, y, z)
	if !ok {
		return
	}
	r.blocks[i] = uint16(b)
	lx, lz := x-r.x0, z-r.z0
	l := &r.slots[(lx>>4)*3+(lz>>4)]
	l.pos = append(l.pos, uint16(y)<<8|uint16(lz&15)<<4|uint16(lx&15))
	l.blk = append(l.blk, uint16(b))
}

// load fills the region around origin (ox, oz) from the undecorated
// terrain. A chunk neighbour cannot provide reads as air.
func (r *region) load(ox, oz int32, neighbour func(cx, cz int32) *packedChunk) {
	r.x0, r.z0 = (ox-1)*16, (oz-1)*16
	for i := range r.slots {
		r.slots[i].pos = r.slots[i].pos[:0]
		r.slots[i].blk = r.slots[i].blk[:0]
	}
	air := uint16(r.n.ids.air)
	r.biome = ^uint32(0)
	if c := neighbour(ox, oz); c != nil {
		r.biome = c.biome(15, 15)
	}
	for cx := range int32(3) {
		for cz := range int32(3) {
			c := neighbour(ox-1+cx, oz-1+cz)
			if c != nil {
				packed.Unpack(c.subs[:], r.chunk[:])
			}
			for y := range Height {
				for z := range 16 {
					row := (y*regionSize+int(cz)*16+z)*regionSize + int(cx)*16
					if c == nil {
						for x := range 16 {
							r.blocks[row+x] = air
						}
						continue
					}
					copy(r.blocks[row:row+16], r.chunk[y<<8|z<<4:y<<8|z<<4+16])
				}
			}
		}
	}
}

// overlay adds what the origins of the phases before (ox, oz)'s placed in
// the region, phase by phase.
func (r *region) overlay(ox, oz int32, writes func(ox, oz int32) *originWrites) {
	for phase := range originPhase(ox, oz) {
		for px := ox - 2; px <= ox+2; px++ {
			for pz := oz - 2; pz <= oz+2; pz++ {
				if originPhase(px, pz) == phase {
					r.overlayOrigin(px-ox, pz-oz, writes(px, pz))
				}
			}
		}
	}
}

// overlayOrigin adds the placements of the origin dx, dz chunks from the
// region's to the region's blocks.
func (r *region) overlayOrigin(dx, dz int32, ow *originWrites) {
	for slot := range int32(9) {
		// The chunk's place in the region, 0 to 2 on each axis.
		cx, cz := dx+slot/3, dz+slot%3
		if uint32(cx) > 2 || uint32(cz) > 2 {
			continue
		}
		for k := ow.off[slot]; k < ow.off[slot+1]; k++ {
			p := int32(ow.pos[k])
			r.blocks[((p>>8)*regionSize+cz*16+p>>4&15)*regionSize+cx*16+p&15] = ow.blk[k]
		}
	}
}

// originWrites is everything one origin places, for the 3x3 chunks around
// it. It is immutable once made.
type originWrites struct {
	off [10]int32 // slot i holds pos/blk[off[i]:off[i+1]]
	pos []uint16
	blk []uint16
}

func (r *region) result() *originWrites {
	n := 0
	for i := range r.slots {
		n += len(r.slots[i].pos)
	}
	ow := &originWrites{pos: make([]uint16, 0, n), blk: make([]uint16, 0, n)}
	for i := range r.slots {
		ow.off[i] = int32(len(ow.pos))
		ow.pos = append(ow.pos, r.slots[i].pos...)
		ow.blk = append(ow.blk, r.slots[i].blk...)
	}
	ow.off[9] = int32(n)
	return ow
}

// apply writes the placements in chunk slot to c.
func (ow *originWrites) apply(c *Chunk, slot int) {
	for k := ow.off[slot]; k < ow.off[slot+1]; k++ {
		c.Blocks[ow.pos[k]] = ow.blk[k]
	}
}

// decoIDs are the blocks the decoration places or looks for.
type decoIDs struct {
	fire, soulFire, soulSoil, soulSand, glowstone, basalt, blackstone uint32
	brownMushroom, redMushroom, podzol, mycelium                      uint32
	goldOre, quartzOre, magma, gravel, ancientDebris                  uint32
}

// blockTarget is a block name and the field its default state is loaded
// into.
type blockTarget struct {
	dst  *uint32
	name string
}

func (n *Nether) loadDecoIDs() error {
	for _, b := range []blockTarget{
		{&n.deco.fire, blockname.Fire},
		{&n.deco.soulFire, blockname.SoulFire},
		{&n.deco.soulSoil, blockname.SoulSoil},
		{&n.deco.soulSand, blockname.SoulSand},
		{&n.deco.glowstone, blockname.Glowstone},
		{&n.deco.basalt, blockname.Basalt},
		{&n.deco.blackstone, blockname.Blackstone},
		{&n.deco.brownMushroom, blockname.BrownMushroom},
		{&n.deco.podzol, blockname.Podzol},
		{&n.deco.mycelium, blockname.Mycelium},
		{&n.deco.redMushroom, blockname.RedMushroom},
		{&n.deco.goldOre, blockname.NetherGoldOre},
		{&n.deco.quartzOre, blockname.QuartzOre},
		{&n.deco.magma, blockname.Magma},
		{&n.deco.gravel, blockname.Gravel},
		{&n.deco.ancientDebris, blockname.AncientDebris},
	} {
		id, ok := n.reg.Default(b.name)
		if !ok {
			return fmt.Errorf("worldgen: block %s missing from the block list", b.name)
		}
		*b.dst = id
	}
	n.basaltStates = make([]bool, n.reg.Len())
	for i := range n.basaltStates {
		if s, ok := n.reg.State(uint32(i)); ok && s.Name == blockname.Basalt {
			n.basaltStates[i] = true
		}
	}
	return n.loadSupport()
}

// populationSeed is BDS's per-chunk decoration seed, the same as the
// overworld's: a Mersenne Twister on the level seed gives two odd
// multipliers for the chunk position, XORed with the seed again.
func populationSeed(levelSeed int64, chunkX, chunkZ int32) uint32 {
	s := uint32(levelSeed)
	m := rand.NewMT(s)
	a := m.Uint32()>>1 | 1
	b := m.Uint32()>>1 | 1
	return (b*uint32(chunkZ) + a*uint32(chunkX)) ^ s
}

// decoDraw draws feature positions in an origin chunk.
type decoDraw struct {
	mt     *rand.MT
	bx, bz int32
}

// pos draws a position x, y, z: x and z in the chunk plus off, y from yn
// values plus y0.
func (d *decoDraw) pos(off, yn, y0 int32) (int32, int32, int32) {
	x := d.bx + off + d.mt.IntN(16)
	y := d.mt.IntN(yn) + y0
	z := d.bz + off + d.mt.IntN(16)
	return x, y, z
}

// decoOre places times ore veins of count at positions drawn by d, each
// turning the replace blocks into place.
func (n *Nether) decoOre(r *region, d *decoDraw, count int32, place uint32, replace []uint32, times int, yn, y0 int32) {
	for range times {
		x, y, z := d.pos(0, yn, y0)
		feature.OreVein(count, x, y, z, d.mt, func(bx, by, bz int32) {
			cur := r.at(bx, by, bz)
			if cur == place {
				return
			}
			for _, m := range replace {
				if cur == m {
					r.set(bx, by, bz, place)
					return
				}
			}
		})
	}
}

// decorate runs origin (ox, oz)'s features on r, in BDS's order.
func (n *Nether) decorate(r *region, ox, oz int32) {
	mt := rand.NewMT(populationSeed(n.seed, ox, oz))
	d := decoDraw{mt: mt, bx: ox * 16, bz: oz * 16}
	for range 8 {
		x, y, z := d.pos(8, 120, 4)
		n.spring(r, x, y, z, false)
	}
	for i := mt.IntN(mt.IntN(10)+1) + 1; i > 0; i-- {
		x, y, z := d.pos(8, 120, 4)
		n.firePatch(r, x, y, z, mt)
	}
	for i := mt.IntN(mt.IntN(10) + 1); i > 0; i-- {
		x, y, z := d.pos(8, 120, 4)
		n.glowstoneBlob(r, x, y, z, mt)
	}
	for range 10 {
		x, y, z := d.pos(8, 128, 0)
		n.glowstoneBlob(r, x, y, z, mt)
	}
	for _, b := range [2]uint32{n.deco.brownMushroom, n.deco.redMushroom} {
		if mt.IntN(1) == 0 {
			x, y, z := d.pos(8, 128, 0)
			n.mushroomPatch(r, x, y, z, b, mt)
		}
	}
	netherrack := []uint32{n.ids.netherrack}
	// The counts and blocks are VanillaFeatures' registrations;
	// BDS gates gold ore, blackstone and ancient debris on
	// the world's base game version, which every new world passes.
	n.decoOre(r, &d, 10, n.deco.goldOre, netherrack, 10, 108, 10)
	n.decoOre(r, &d, 14, n.deco.quartzOre, netherrack, 16, 108, 10)
	for range 16 {
		x, y, z := d.pos(0, 108, 10)
		n.spring(r, x, y, z, true)
	}
	n.decoOre(r, &d, 28, n.deco.magma, []uint32{n.ids.netherrack, n.deco.blackstone}, 9, 14, 23)
	n.decoOre(r, &d, 33, n.deco.gravel, netherrack, 2, 32, 5)
	n.decoOre(r, &d, 33, n.deco.blackstone, netherrack, 2, 32, 5)
	// The random starts over for the biomes' feature rules and the
	// ancient debris.
	mt.Seed(populationSeed(n.seed, ox, oz))
	n.runRules(r, ox, oz, r.biome, mt)
	// One draw happens between the rules, whose math.random iterations read
	// this random from its start, and the debris: matching BDS's debris
	// positions needs exactly one (113 of 120 hit with it, 3 without).
	// VERIFY: which call makes it.
	mt.Uint32()
	for range 2 {
		x, y, z := d.pos(0, 16, 8)
		n.debris(r, x, y, z, 0, 4, mt)
	}
	for range 3 {
		x, y, z := d.pos(0, 112, 8)
		n.debris(r, x, y, z, 0, 3, mt)
	}
}

// spring is BDS's NetherSpringFeature: lava where netherrack
// is above and, of the four sides and below, four are netherrack and one
// is air, or all five are netherrack. A hidden spring needs all five.
func (n *Nether) spring(r *region, x, y, z int32, hidden bool) {
	nr := n.ids.netherrack
	if r.at(x, y+1, z) != nr {
		return
	}
	if cur := r.at(x, y, z); cur != n.ids.air && cur != nr {
		return
	}
	rock, air := 0, 0
	for _, d := range [5][3]int32{{-1, 0, 0}, {1, 0, 0}, {0, 0, -1}, {0, 0, 1}, {0, -1, 0}} {
		switch r.at(x+d[0], y+d[1], z+d[2]) {
		case nr:
			rock++
		case n.ids.air:
			air++
		}
	}
	if (air == 1 && !hidden && rock == 4) || rock == 5 {
		r.set(x, y, z, n.ids.lava)
	}
}

// pairOffset draws two raw values and returns the difference of their low
// bits (mask 7: -7 to 7), BDS's triangular scatter.
func pairOffset(mt *rand.MT, mask uint32) int32 {
	a := int32(mt.Uint32() & mask)
	return a - int32(mt.Uint32()&mask)
}

// firePatch is BDS's fire patch: 64 tries scattered around
// the position, z, then y, then x; fire on netherrack, soul fire on soul
// soil.
func (n *Nether) firePatch(r *region, x, y, z int32, mt *rand.MT) {
	for range 64 {
		dz := pairOffset(mt, 7)
		dy := pairOffset(mt, 3)
		dx := pairOffset(mt, 7)
		px, py, pz := x+dx, y+dy, z+dz
		if r.at(px, py, pz) != n.ids.air {
			continue
		}
		switch r.at(px, py-1, pz) {
		case n.ids.netherrack:
			r.set(px, py, pz, n.deco.fire)
		case n.deco.soulSoil:
			r.set(px, py, pz, n.deco.soulFire)
		}
	}
}

// glowstoneBlob is BDS's glowstone feature: glowstone in air
// under netherrack, basalt or blackstone, then 1500 tries below it, each
// kept where exactly one of the six neighbours is glowstone.
func (n *Nether) glowstoneBlob(r *region, x, y, z int32, mt *rand.MT) {
	if r.at(x, y, z) != n.ids.air {
		return
	}
	if above := r.at(x, y+1, z); above != n.ids.netherrack && above != n.deco.blackstone && !n.basaltStates[above] {
		return
	}
	g := n.deco.glowstone
	r.set(x, y, z, g)
	for range 1500 {
		dz := pairOffset(mt, 7)
		dy := mt.IntN(12)
		dx := pairOffset(mt, 7)
		px, py, pz := x+dx, y-dy, z+dz
		if r.at(px, py, pz) != n.ids.air {
			continue
		}
		count := 0
		for _, d := range [6][3]int32{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
			if r.at(px+d[0], py+d[1], pz+d[2]) == g {
				count++
			}
		}
		if count == 1 {
			r.set(px, py, pz, g)
		}
	}
}

// mushroomPatch is BDS's 64-try plant patch: the first try is
// the position itself, each later one scattered around it, z, then y, then
// x. A mushroom goes in air on a block that holds it.
func (n *Nether) mushroomPatch(r *region, x, y, z int32, b uint32, mt *rand.MT) {
	px, py, pz := x, y, z
	for range 64 {
		if r.at(px, py, pz) == n.ids.air {
			if below := r.at(px, py-1, pz); below != n.ids.air && n.holdsMushroom(below) && (n.mushroomSoil(below) || r.mushroomCovered(px, pz)) {
				r.set(px, py, pz, b)
			}
		}
		dz := pairOffset(mt, 7)
		dy := pairOffset(mt, 3)
		dx := pairOffset(mt, 7)
		px, py, pz = x+dx, y+dy, z+dz
	}
}

// holdsMushroom is the mushroom's rule for the block below, the overworld's:
// mushroom soil always holds one; any other block must hold what stands at the
// centre of its top, as a fence does.
func (n *Nether) holdsMushroom(b uint32) bool { return n.mushroomSoil(b) || n.holdsOnTop(b) }

// mushroomSoil reports whether a mushroom grows on a block covered or not.
func (n *Nether) mushroomSoil(b uint32) bool {
	switch b {
	case n.deco.podzol, n.deco.mycelium, n.fungi.crimsonNylium, n.fungi.warpedNylium:
		return true
	}
	return false
}

// mushroomCovered reports whether the columns around a mushroom are covered.
// The bedrock roof covers every column the region has; nothing covers one
// outside it.
func (r *region) mushroomCovered(x, z int32) bool { return r.hasAround(x, z, mushroomCoverReach) }

// debris is BDS's NoSurfaceOreFeature with ancient debris:
// min + nextInt(max-min) tries, try i a walk of 2i random steps from the
// position; within 6 blocks of it, debris replaces netherrack that touches
// no air.
func (n *Nether) debris(r *region, x, y, z, lo, hi int32, mt *rand.MT) {
	count := lo
	if lo < hi-1 {
		count += mt.IntN(hi - lo)
	}
	steps := [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
	for i := range count {
		px, py, pz := x, y, z
		for range 2 * i {
			d := steps[mt.IntN(6)]
			px, py, pz = px+d[0], py+d[1], pz+d[2]
		}
		dx, dy, dz := int64(px-x), int64(py-y), int64(pz-z)
		if dx*dx+dy*dy+dz*dz > 36 || r.at(px, py, pz) != n.ids.netherrack {
			continue
		}
		exposed := false
		for _, d := range steps {
			if r.at(px+d[0], py+d[1], pz+d[2]) == n.ids.air {
				exposed = true
				break
			}
		}
		if !exposed {
			r.set(px, py, pz, n.deco.ancientDebris)
		}
	}
}

// originWrites runs origin (ox, oz)'s decoration on the undecorated terrain
// neighbour provides and the placements of earlier phases' origins, which
// writes provides.
func (n *Nether) originWrites(ox, oz int32, neighbour func(cx, cz int32) *packedChunk, writes func(ox, oz int32) *originWrites) *originWrites {
	r, _ := n.regions.Get().(*region)
	if r == nil {
		r = &region{n: n}
	}
	defer n.regions.Put(r)
	if n.skip.Decoration {
		return &originWrites{}
	}
	r.load(ox, oz, neighbour)
	r.overlay(ox, oz, writes)
	n.decorate(r, ox, oz)
	return r.result()
}

// Decorate adds the decoration to c, the GenerateChunk output for chunk
// (chunkX, chunkZ), and joins its fences. neighbour must return the
// unchanged GenerateChunk output of any chunk within 9 chunks, the target's
// own included (nil for one it cannot provide: it reads as air): the origins
// around the chunk depend on those of earlier phases around them. Cache does
// the same with the neighbours kept. It is safe to call from many goroutines if neighbour is.
func (n *Nether) Decorate(chunkX, chunkZ int32, c *Chunk, neighbour func(cx, cz int32) *Chunk) {
	kept := map[[2]int32]*packedChunk{}
	around := func(cx, cz int32) *packedChunk {
		pos := [2]int32{cx, cz}
		p, ok := kept[pos]
		if !ok {
			if t := neighbour(cx, cz); t != nil {
				p = pack(t)
			}
			kept[pos] = p
		}
		return p
	}
	w := originSource{n: n, neighbour: around, made: map[[2]int32]*originWrites{}}
	n.decorateWith(chunkX, chunkZ, c, w.writes)
	n.connectFences(c, chunkX, chunkZ, w.decorated)
	n.finishChunk(c)
}

// originSource computes origin writes from a chunk's undecorated
// neighbours for one Decorate call.
type originSource struct {
	n         *Nether
	neighbour func(cx, cz int32) *packedChunk
	// made holds the origins computed so far.
	made map[[2]int32]*originWrites
}

// writes is the placements of origin (ox, oz).
func (w originSource) writes(ox, oz int32) *originWrites {
	pos := [2]int32{ox, oz}
	ow, ok := w.made[pos]
	if !ok {
		ow = w.n.originWrites(ox, oz, w.neighbour, w.writes)
		w.made[pos] = ow
	}
	return ow
}

// decorated is the decorated chunk (cx, cz), without its fences joined.
func (w originSource) decorated(cx, cz int32) *Chunk {
	return w.n.decorated(cx, cz, w.neighbour, w.writes)
}

// decorateWith applies the placements of the nine origins around chunk
// (chunkX, chunkZ) to c, phase by phase.
func (n *Nether) decorateWith(chunkX, chunkZ int32, c *Chunk, writes func(ox, oz int32) *originWrites) {
	for phase := range originPhases {
		for ox := chunkX - 1; ox <= chunkX+1; ox++ {
			for oz := chunkZ - 1; oz <= chunkZ+1; oz++ {
				if originPhase(ox, oz) == phase {
					writes(ox, oz).apply(c, int(chunkX-ox+1)*3+int(chunkZ-oz+1))
				}
			}
		}
	}
}

// decorated is the decorated chunk (cx, cz), without its fences joined,
// for joining a neighbour's fences; nil where terrain has none.
func (n *Nether) decorated(cx, cz int32, terrain func(cx, cz int32) *packedChunk, writes func(ox, oz int32) *originWrites) *Chunk {
	t := terrain(cx, cz)
	if t == nil {
		return nil
	}
	c := new(Chunk)
	packed.Unpack(t.subs[:], c.Blocks[:])
	n.decorateWith(cx, cz, c, writes)
	return c
}

// Cache keeps recently generated undecorated chunks and the placements of
// recent origins, so each is made once instead of once per chunk that reads
// it. It is safe for concurrent use.
type Cache struct {
	n       *Nether
	terrain lru.LRU[*packedChunk]
	writes  lru.LRU[*originWrites]
	// chunks are Chunks to make terrain in before it is packed.
	chunks sync.Pool
}

// writesScale widens a Cache for the origins earlier phases need: loading a
// 24-chunk radius with a size of 1024 took 32 seconds without it and half as
// much more terrain, and 12 with them. Placements are small next to the
// terrain.
const writesScale = 4

// NewCache returns a cache holding at most 1.5 times size undecorated chunks and the
// placements of at most writesScale times size origins. Decorating a chunk reads the terrain
// around it and the origins of earlier phases up to 7 chunks away, so the
// cache should hold the ring of chunks being loaded around every player. How many of them it
// keeps follows what is asked for (lru.NewForPlayers).
func NewCache(n *Nether, size int) *Cache {
	return &Cache{n: n, terrain: lru.NewForPlayers[*packedChunk](size+size/2, lru.GrowCheap), writes: lru.NewForPlayers[*originWrites](size*writesScale, lru.GrowCheap)}
}

// Shrink drops what players who stand still do not need to walk on: their views are across
// chunks wide together. A chunk comes out the same after it.
func (c *Cache) Shrink(across int) {
	c.terrain.Shrink(across)
	c.writes.Shrink(across)
}

// at returns the undecorated chunk at (chunkX, chunkZ).
func (c *Cache) at(chunkX, chunkZ int32) *packedChunk {
	return c.terrain.Get([2]int32{chunkX, chunkZ}, func() *packedChunk {
		ch, _ := c.chunks.Get().(*Chunk)
		if ch == nil {
			ch = new(Chunk)
		}
		defer c.chunks.Put(ch)
		*ch = Chunk{}
		c.n.GenerateChunk(chunkX, chunkZ, ch)
		return pack(ch)
	})
}

// Generate writes the finished chunk at (chunkX, chunkZ), terrain and
// decoration, into out.
func (c *Cache) Generate(chunkX, chunkZ int32, out *Chunk) {
	c.at(chunkX, chunkZ).unpack(out)
	c.n.decorateWith(chunkX, chunkZ, out, c.origin)
	// BDS joins the fences after the decoration: a fence joins the
	// glowstone grown beside it.
	c.n.connectFences(out, chunkX, chunkZ, func(cx, cz int32) *Chunk {
		return c.n.decorated(cx, cz, c.at, c.origin)
	})
	c.n.finishChunk(out)
}

// origin returns the placements of origin (ox, oz).
func (c *Cache) origin(ox, oz int32) *originWrites {
	return c.writes.Get([2]int32{ox, oz}, func() *originWrites { return c.n.originWrites(ox, oz, c.at, c.origin) })
}

// loadSupport reads, for every state, the faces that hold a block attached
// at their centre (helix-data's support table), the block's own solid flag
// (helix-data's block_solid table) and its material's (the block type flags), all
// from BDS.
func (n *Nether) loadSupport() error {
	rules, err := blocktable.SupportRules()
	if err != nil {
		return fmt.Errorf("worldgen: read support: %w", err)
	}
	n.support = n.reg.Support(rules)
	names, err := blocktable.SolidBlocks()
	if err != nil {
		return fmt.Errorf("worldgen: read block solid: %w", err)
	}
	solid := make(map[string]bool, len(names))
	for _, name := range names {
		solid[name] = true
	}
	flags, err := blocktable.AllTypeFlags()
	if err != nil {
		return fmt.Errorf("worldgen: read block type flags: %w", err)
	}
	n.blockSolid = make([]bool, n.reg.Len())
	n.materialSolid = make([]bool, n.reg.Len())
	for i := range n.blockSolid {
		s, _ := n.reg.State(uint32(i))
		n.blockSolid[i] = solid[s.Name]
		n.materialSolid[i] = flags[s.Name].MaterialFlags&blocks.MaterialSolid != 0
	}
	return nil
}

// holdsOnTop reports whether b holds a block on its top face.
func (n *Nether) holdsOnTop(b uint32) bool {
	return int(b) < len(n.support) && n.support[b]&(1<<blocks.FaceUp) != 0
}
