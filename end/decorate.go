package end

import (
	"maps"
	"math"
	"sync"

	"github.com/helix-bedrock/worldgen/internal/mathx"

	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/cube"
	"github.com/helix-bedrock/worldgen/feature"
	"github.com/helix-bedrock/worldgen/internal/lru"
	"github.com/helix-bedrock/worldgen/internal/packed"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// Decoration is BDS's TheEndGenerator postProcess, run from
// each chunk, the origin, on the 3x3 chunks around it, with the origin's
// population random:
//   - the obsidian spikes whose square starts in the origin;
//   - more than 64 chunks out: small floating islands over the void, then,
//     on high ground, chorus plants and, one origin in 700, an end gateway.
//
// The End has no biome feature rules. As in the Nether, an origin's
// features see the undecorated terrain plus their own placements only,
// never another origin's, so a chunk's decoration does not depend on the
// order chunks are made in. BDS instead sees whatever its neighbours placed
// first.
// VERIFY: BDS places a gateway only if the four chunks around it are not
// yet past an internal state (LevelChunk <= 10); here it always does.

// regionSize is the width of the 3x3 chunks an origin decorates.
const regionSize = 48

// The decoration's numbers (the features it runs).
const (
	// spikeCount is the number of obsidian pillars; spikeRing is the radius
	// of the circle they stand on.
	spikeCount = 10
	spikeRing  = 42
	// spikeClearFrom is the lowest height cleared around a pillar, and
	// spikeClearAbove how far above its top the clearing reaches.
	spikeClearFrom  = 66
	spikeClearAbove = 10
	// cageReach is the cage's half width around a guarded pillar's top;
	// cageLid is the layer of its lid, above three layers of ring.
	cageReach = 2
	cageLid   = 3

	// A small island grows, one origin in smallIslandChance, where the
	// island height is below smallIslandBelow, smallIslandY to 15 above it;
	// one in four of those has a second one.
	smallIslandBelow  = -20
	smallIslandChance = 14
	smallIslandY      = 55

	// highGround is the island height above which chorus and gateways grow.
	highGround = 40
	// chorusTries bounds the chorus plants an origin tries; chorusSpread is
	// how far a plant's branches reach from its root, and chorusDepth the
	// deepest branch level that branches again.
	chorusTries  = 5
	chorusSpread = 8
	chorusDepth  = 3
	// deadFlowerAge is the age of the flower ending a branch.
	deadFlowerAge = 5

	// One origin in gatewayChance gets a gateway, gatewayRise plus up to
	// gatewayRiseRange-1 blocks above the ground.
	gatewayChance    = 700
	gatewayRise      = 3
	gatewayRiseRange = 7
)

// gatewayExit is the End's default exit point, which BDS gives a new
// gateway before it first ticks.
var gatewayExit = [3]int32{100, 50, 0}

// groundMap is one above the highest terrain block of each column of a
// chunk, 0 for none, index z<<4 | x.
type groundMap [16 * 16]int16

// builtChunk is a chunk's terrain with its End city pieces, before the
// decoration, its blocks packed: a Chunk takes 128 KB, and most of it is air. It is immutable
// once made, so many goroutines may read it.
type builtChunk struct {
	subs          [Height / packed.Height]packed.Sub
	biomes        [16 * 16]uint16
	blockEntities []structure.BlockEntity
	entities      []structure.EntitySpawn
	// ground is the terrain under the cities, nil in a chunk without one:
	// there the blocks tell.
	ground *groundMap
}

// build makes the built chunk (cx, cz) of its terrain t, which it adds the cities to and whose
// block entities and entities it keeps.
func (e *End) build(cx, cz int32, t *Chunk) *builtChunk {
	b := &builtChunk{}
	if e.cityReaches(cx, cz) {
		b.ground = e.groundOf(t)
		e.placeCities(cx, cz, t)
	}
	packed.Pack(b.subs[:], t.Blocks[:])
	b.biomes, b.blockEntities, b.entities = t.Biomes, t.BlockEntities, t.Entities
	return b
}

// groundOf is the ground of a chunk's terrain t.
func (e *End) groundOf(t *Chunk) *groundMap {
	ground := new(groundMap)
	for i := range ground {
		for y := Height - 1; y >= 0; y-- {
			if uint32(t.Blocks[y<<8|i]) != e.ids.air {
				ground[i] = int16(y + 1)
				break
			}
		}
	}
	return ground
}

// originPhases is how many phases origin chunks are decorated in.
const originPhases = 4

// originPhase is the phase origin chunk (ox, oz) is decorated in, as in the
// overworld: (even x, even z), (odd, even), (odd, odd), (even, odd). An
// origin sees all that earlier phases placed.
func originPhase(ox, oz int32) int {
	if oz&1 == 0 {
		return int(ox & 1)
	}
	return int(3 - ox&1)
}

// region is the block view one origin's features read and write: the
// built chunks (terrain and End cities) of the 3x3 around it with what the
// origins of earlier phases placed there, plus its placements.
// It loads the terrain the first time a feature reads or writes it.
type region struct {
	e         *End
	ox, oz    int32
	x0, z0    int32 // world coordinates of the north-west corner
	loaded    bool
	neighbour func(cx, cz int32) *builtChunk
	writes    func(ox, oz int32) *originWrites
	blocks    [regionSize * regionSize * Height]uint16
	// chunk holds the blocks of one of the chunks while they are loaded.
	chunk [16 * 16 * Height]uint16
	// ground is the ground of each of the 3x3 chunks, as in builtChunk.
	ground [9]*groundMap
	// slots holds the placements in each of the 3x3 chunks, in order.
	slots [9]writeList
	be    []structure.BlockEntity
	// hidden makes writes land in blocks, where later features see them,
	// but not in slots: a skipped feature still affects the draws and
	// reads of the features after it, as in vanilla, but places nothing.
	hidden bool
}

// writeList is an origin's placements in one chunk: the Chunk index and
// the state of each.
type writeList struct {
	pos []uint32
	blk []uint16
}

func (r *region) index(x, y, z int32) (int, bool) {
	lx, lz := x-r.x0, z-r.z0
	if uint32(lx) >= regionSize || uint32(lz) >= regionSize || uint32(y) >= Height {
		return 0, false
	}
	return (int(y)*regionSize+int(lz))*regionSize + int(lx), true
}

// at returns the block at a world position. Outside the region and the
// world height it is air, as BDS's generation block source reads it.
func (r *region) at(x, y, z int32) uint32 {
	i, ok := r.index(x, y, z)
	if !ok {
		return r.e.ids.air
	}
	r.load()
	return uint32(r.blocks[i])
}

// set places a block; it is dropped outside the region and the world
// height.
func (r *region) set(x, y, z int32, b uint32) {
	i, ok := r.index(x, y, z)
	if !ok {
		return
	}
	r.load()
	r.blocks[i] = uint16(b)
	if r.hidden {
		return
	}
	lx, lz := x-r.x0, z-r.z0
	l := &r.slots[(lx>>4)*3+(lz>>4)]
	l.pos = append(l.pos, uint32(y)<<8|uint32(lz&15)<<4|uint32(lx&15))
	l.blk = append(l.blk, uint16(b))
}

// height is the column's height map: one above its highest block that
// stops light, 0 for none. Chorus lets light through, and cities do not
// count: BDS fixes the height map before it builds the structures.
// VERIFY: BDS keeps the height map per chunk as blocks are set; only the
// blocks the End places are sorted here.
func (r *region) height(x, z int32) int32 {
	if _, ok := r.index(x, 0, z); !ok {
		return 0
	}
	r.load()
	if h := r.ground[(x-r.x0)>>4*3+(z-r.z0)>>4]; h != nil {
		return int32(h[z&15<<4|x&15])
	}
	for y := int32(Height - 1); y >= 0; y-- {
		switch b := r.at(x, y, z); b {
		case r.e.ids.air:
		default:
			if !r.e.isChorus(b) {
				return y + 1
			}
		}
	}
	return 0
}

// reset prepares the region for origin (ox, oz) without loading it.
func (r *region) reset(ox, oz int32, neighbour func(cx, cz int32) *builtChunk, writes func(ox, oz int32) *originWrites) {
	r.ox, r.oz = ox, oz
	r.x0, r.z0 = (ox-1)*16, (oz-1)*16
	r.loaded = false
	r.neighbour, r.writes = neighbour, writes
	r.be = nil
	for i := range r.slots {
		r.slots[i].pos = r.slots[i].pos[:0]
		r.slots[i].blk = r.slots[i].blk[:0]
	}
}

// load fills the region once, from the built chunks and the placements of
// the origins of earlier phases, phase by phase. A chunk neighbour cannot
// provide reads as air.
func (r *region) load() {
	if r.loaded {
		return
	}
	r.loaded = true
	air := uint16(r.e.ids.air)
	for cx := range int32(3) {
		for cz := range int32(3) {
			c := r.neighbour(r.ox-1+cx, r.oz-1+cz)
			r.ground[cx*3+cz] = nil
			if c != nil {
				r.ground[cx*3+cz] = c.ground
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
	for phase := range originPhase(r.ox, r.oz) {
		for dx := int32(-2); dx <= 2; dx++ {
			for dz := int32(-2); dz <= 2; dz++ {
				if originPhase(r.ox+dx, r.oz+dz) == phase {
					r.overlay(dx, dz, r.writes(r.ox+dx, r.oz+dz))
				}
			}
		}
	}
}

// overlay adds the placements of the origin dx, dz chunks from the region's
// to the region's blocks.
func (r *region) overlay(dx, dz int32, ow *originWrites) {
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
	pos []uint32
	blk []uint16
	be  []structure.BlockEntity
}

func (r *region) result() *originWrites {
	n := 0
	for i := range r.slots {
		n += len(r.slots[i].pos)
	}
	ow := &originWrites{pos: make([]uint32, 0, n), blk: make([]uint16, 0, n), be: r.be}
	for i := range r.slots {
		ow.off[i] = int32(len(ow.pos))
		ow.pos = append(ow.pos, r.slots[i].pos...)
		ow.blk = append(ow.blk, r.slots[i].blk...)
	}
	ow.off[9] = int32(n)
	return ow
}

// apply writes the placements in chunk slot to c, which is chunk (cx, cz).
func (ow *originWrites) apply(c *Chunk, slot int, cx, cz int32) {
	for k := ow.off[slot]; k < ow.off[slot+1]; k++ {
		c.Blocks[ow.pos[k]] = ow.blk[k]
	}
	for _, be := range ow.be {
		if be.X>>4 == cx && be.Z>>4 == cz {
			be.Data = maps.Clone(be.Data)
			c.BlockEntities = append(c.BlockEntities, be)
		}
	}
}

// decoIDs are the blocks the decoration places.
type decoIDs struct {
	obsidian, chorusPlant, chorusFlower, bedrock, gateway uint32
	// chorusJoined are chorus plants by the sides they join: bit k for
	// chorusSides()[k].
	chorusJoined [1 << len(chorusSideNames)]uint32
	// chorusJoins is the sides each chorus plant state joins, -1 for
	// other blocks, by state.
	chorusJoins []int8
	// ironBars by the sides they join: bit d for cube.Direction d.
	ironBars [16]uint32
	// frames are item frames by facing_direction.
	frames [6]uint32
	// endPortal and the exit portal's torches, by the side of the pillar
	// they are on.
	endPortal uint32
	torches   [4]uint32
}

func (e *End) loadDecoIDs() error {
	wants := make([]blocks.Want, 0, 6+len(e.deco.ironBars)+len(e.deco.chorusJoined)+len(e.deco.frames)+len(e.deco.torches))
	wants = append(wants, []blocks.Want{
		{Dst: &e.deco.obsidian, Name: blockname.Obsidian},
		{Dst: &e.deco.chorusPlant, Name: blockname.ChorusPlant},
		// A branch that ends grows a dead flower.
		{Dst: &e.deco.chorusFlower, Name: blockname.ChorusFlower, Props: map[string]any{statename.Age: int32(deadFlowerAge)}},
		// The gateway's bedrock burns forever (BDS sets the state to 1).
		{Dst: &e.deco.bedrock, Name: blockname.Bedrock, Props: map[string]any{statename.InfiniburnBit: true}},
		{Dst: &e.deco.gateway, Name: blockname.EndGateway},
		{Dst: &e.deco.endPortal, Name: blockname.EndPortal},
	}...)
	for join := range e.deco.ironBars {
		props := map[string]any{}
		for _, d := range cube.Directions() {
			props["minecraft:connection_"+d.String()] = join>>d&1 == 1
		}
		wants = append(wants, blocks.Want{Dst: &e.deco.ironBars[join], Name: blockname.IronBars, Props: props})
	}
	for join := range e.deco.chorusJoined {
		props := map[string]any{}
		for k, name := range chorusSideNames {
			props["minecraft:connection_"+name] = join>>k&1 == 1
		}
		wants = append(wants, blocks.Want{Dst: &e.deco.chorusJoined[join], Name: blockname.ChorusPlant, Props: props})
	}
	for _, f := range cube.Faces() {
		wants = append(wants, blocks.Want{Dst: &e.deco.frames[f], Name: blockname.Frame,
			Props: map[string]any{statename.FacingDirection: int32(f)}})
	}
	// A torch names the side it hangs from: the one toward the pillar.
	for _, d := range cube.Directions() {
		wants = append(wants, blocks.Want{Dst: &e.deco.torches[d], Name: blockname.Torch,
			Props: map[string]any{statename.TorchFacingDirection: d.Opposite().String()}})
	}
	if err := e.reg.Resolve(wants...); err != nil {
		return err
	}
	e.deco.chorusJoins = make([]int8, e.reg.Len())
	for i := range e.deco.chorusJoins {
		e.deco.chorusJoins[i] = -1
	}
	for join, id := range e.deco.chorusJoined {
		e.deco.chorusJoins[id] = int8(join)
	}
	return nil
}

// spike is one of the ten obsidian pillars around the main island.
type spike struct {
	x, z, radius, height int32
	// guarded spikes have an iron-bar cage on top.
	guarded bool
}

// spikes are the pillars of a seed: spikeCount spots on a
// circle of radius spikeRing, each given a size from 0 to 9 in an order
// shuffled from the world seed. Size s has radius s/3+2 and height 3s;
// sizes 1 and 2 are guarded.
func spikes(seed int64) [spikeCount]spike {
	mt := rand.NewMT(uint32(seed))
	var sizes [spikeCount]int32
	for i := range sizes {
		sizes[i] = int32(i)
	}
	// BDS swaps forward: entry i trades with one of entries 0..i.
	for i := uint32(1); i < spikeCount; i++ {
		j := mt.Uint32() % (i + 1)
		sizes[i], sizes[j] = sizes[j], sizes[i]
	}
	var out [spikeCount]spike
	for i := range out {
		// The angle steps by 2pi/spikeCount from -pi, in BDS's float32
		// constants, then goes through the sine table.
		a := float32(float32(i)*0.31415927) + -3.1415927
		t := float32(a+a) * sineScale
		sin := sineTable(uint16(int32(t)))
		cos := sineTable(uint16(int32(float32(t + sineQuarter))))
		size := sizes[i]
		out[i] = spike{
			x: int32(float32(cos * spikeRing)), z: int32(float32(sin * spikeRing)),
			radius: size/3 + 2, height: 3*size + 76, guarded: size == 1 || size == 2,
		}
	}
	return out
}

// BDS's sine table has sineEntries entries over a full turn: sineScale
// turns half-angles in radians into entries, and sineQuarter entries are a
// quarter turn (the cosine's offset).
const (
	sineEntries = 65536
	sineScale   = 10430.378
	sineQuarter = sineEntries / 4
)

// sineTable is entry i of BDS's sine table.
func sineTable(i uint16) float32 {
	return feature.SinTable()[i]
}

// populationSeed is BDS's decoration seed of a chunk.
func populationSeed(levelSeed int64, cx, cz int32) uint32 {
	s := uint32(levelSeed)
	m := rand.NewMT(s)
	a := m.Uint32()>>1 | 1
	b := m.Uint32()>>1 | 1
	return (b*uint32(cz) + a*uint32(cx)) ^ s
}

// decorate runs origin (ox, oz)'s decoration in r.
func (e *End) decorate(r *region, ox, oz int32) {
	mt := rand.NewMT(populationSeed(e.seed, ox, oz))
	// BDS draws once before the islands: every outer origin compared with
	// a BDS world matches with this draw and none without it.
	// VERIFY: where it comes from is not traced; the biome decoration step
	// runs first, though the End has no feature rules.
	mt.Uint32()
	r.hidden = false
	for _, s := range e.spikes {
		if (s.x-s.radius)&^15 == ox*16 && (s.z-s.radius)&^15 == oz*16 {
			r.hidden = e.skip.Pillars
			e.placeSpike(r, s)
			r.hidden = false
		}
	}
	if int64(ox)*int64(ox)+int64(oz)*int64(oz) <= outerIslandChunks2 {
		return
	}
	x0, z0 := ox*16, oz*16
	h := e.ChunkIslandHeight(ox, oz)
	if h < smallIslandBelow && mt.Uint32()%smallIslandChance == 0 {
		x := int32(mt.Uint32()&15) + x0 + 8
		y := int32(mt.Uint32()&15) + smallIslandY
		z := int32(mt.Uint32()&15) + z0 + 8
		r.hidden = e.skip.SmallIslands
		e.smallIsland(r, x, y, z, mt)
		if mt.Uint32()&3 == 0 {
			e.smallIsland(r, x, y, z, mt)
		}
		r.hidden = false
	}
	if h <= highGround {
		return
	}
	for n := mt.Uint32() % chorusTries; n > 0; n-- {
		x := (x0 | 8) + int32(mt.Uint32()&15)
		z := (z0 | 8) + int32(mt.Uint32()&15)
		y := r.height(x, z)
		if y <= 0 || r.at(x, y, z) != e.ids.air || r.at(x, y-1, z) != e.ids.endStone {
			continue
		}
		r.hidden = e.skip.Chorus
		r.set(x, y, z, e.deco.chorusPlant)
		e.growChorus(r, x, y, z, x, z, mt, chorusSpread, 0)
		r.hidden = false
	}
	if mt.Uint32()%gatewayChance == 0 {
		x := int32(mt.Uint32()&15) + x0 + 8
		z := int32(mt.Uint32()&15) + z0 + 8
		if y := r.height(x, z); y > 0 {
			y += gatewayRise + int32(mt.Uint32()%gatewayRiseRange)
			r.hidden = e.skip.Gateways
			e.gateway(r, x, y, z)
			r.hidden = false
		}
	}
}

// placeSpike builds a pillar: an obsidian disk from the
// bottom up to its height, the square around it cleared of everything
// from spikeClearFrom to spikeClearAbove above the top, and the cage of a
// guarded one.
func (e *End) placeSpike(r *region, s spike) { e.spikeBlocks(s, r.set) }

// spikeBlocks gives every block placeSpike sets to set, in its order.
func (e *End) spikeBlocks(s spike, set func(x, y, z int32, b uint32)) {
	top := s.height + spikeClearAbove
	for x := s.x - s.radius; x <= s.x+s.radius; x++ {
		for y := min(int32(0), top); y <= max(top, 0); y++ {
			for z := s.z - s.radius; z <= s.z+s.radius; z++ {
				dx, dz := x-s.x, z-s.z
				switch {
				case dx*dx+dz*dz <= s.radius*s.radius+1 && y < s.height:
					set(x, y, z, e.deco.obsidian)
				case y >= spikeClearFrom:
					set(x, y, z, e.ids.air)
				}
			}
		}
	}
	if !s.guarded {
		return
	}
	// The ring around the top three layers, then a full lid. Each bar
	// joins the bars beside it: BDS sets the joins once the cage stands,
	// and the cage has nothing else around it but air.
	for dx := int32(-cageReach); dx <= cageReach; dx++ {
		for dz := int32(-cageReach); dz <= cageReach; dz++ {
			for dy := range int32(cageLid + 1) {
				if !cageBar(dx, dy, dz) {
					continue
				}
				var join uint8
				for _, d := range cube.Directions() {
					sx, sz := d.Step()
					if cageBar(dx+sx, dy, dz+sz) {
						join |= 1 << d
					}
				}
				set(s.x+dx, s.height+dy, s.z+dz, e.deco.ironBars[join])
			}
		}
	}
}

// cageBar reports whether a guarded pillar's cage has a bar at (dx, dy, dz)
// from the middle of the pillar's top.
func cageBar(dx, dy, dz int32) bool {
	if mathx.Abs(dx) > cageReach || mathx.Abs(dz) > cageReach || dy < 0 || dy > cageLid {
		return false
	}
	return dy == cageLid || mathx.Abs(dx) == cageReach || mathx.Abs(dz) == cageReach
}

// smallIsland is a small floating island (EndIslandFeature): end
// stone disks, each smaller than the one above it.
func (e *End) smallIsland(r *region, x, y, z int32, mt *rand.MT) {
	islandShape(mt, func(dx, dy, dz int32) { r.set(x+dx, y+dy, z+dz, e.ids.endStone) })
}

// GatewayIsland lays out the small floating island BDS builds for a new end gateway
// that has nothing to stand on, centred on (x, y, z): set is called with each end stone
// block's position, top layer first. BDS seeds its random numbers from the position, so
// the same centre always gives the same island.
func GatewayIsland(x, y, z int32, set func(x, y, z int32)) {
	islandShape(rand.NewMT(islandSeed(x, y, z)), func(dx, dy, dz int32) { set(x+dx, y+dy, z+dz) })
}

// islandSeed is the random seed BDS takes from an island's centre: three hash-combine
// steps with the golden ratio constant, the first two in 64 bits.
func islandSeed(x, y, z int32) uint32 {
	const k = 0x9E3779B9
	c := uint64(int64(x)) + k
	h := ((c >> 2) + k + (c << 6) + uint64(int64(y))) ^ c
	return (uint32(h>>2) + k + uint32(z) + uint32(h)<<6) ^ uint32(h)
}

// islandShape is a small island's shape (EndIslandFeature): end stone discs from the
// centre down, the first 4 to 6 blocks across in radius, each next one 0.5 or 1.5
// smaller, until the radius is 0.5 or less. set gets each block's offset.
func islandShape(mt *rand.MT, set func(dx, dy, dz int32)) {
	rad := float32(mt.IntN(3)) + 4
	for dy := int32(0); rad > 0.5; dy-- {
		lo := int32(math.Floor(float64(-rad)))
		hi := int32(math.Ceil(float64(rad)))
		lim := float32(rad+1) * float32(rad+1)
		for dx := lo; dx <= hi; dx++ {
			for dz := lo; dz <= hi; dz++ {
				if lim >= float32(dx*dx+dz*dz) {
					set(dx, dy, dz)
				}
			}
		}
		rad -= float32(mt.IntN(2)) + 0.5
	}
}

// growChorus grows a chorus plant up from (x, y, z): a stem,
// then up to four side branches that each grow the same way, within
// spread blocks of the root (rx, rz) and four levels deep; a stem that
// branches nowhere ends in a dead flower. A stem whose side is blocked
// stops without one. A branch's side is drawn as a cube.Direction (BDS's
// lists them in that order).
func (e *End) growChorus(r *region, x, y, z, rx, rz int32, mt *rand.MT, spread, depth int32) {
	h := mt.IntN(4) + 1
	if depth == 0 {
		h++
	}
	for i := int32(1); i <= h; i++ {
		if !e.sidesClear(r, x, y+i, z) {
			return
		}
		r.set(x, y+i, z, e.deco.chorusPlant)
	}
	placed := false
	if depth <= chorusDepth {
		n := mt.IntN(4)
		if depth == 0 {
			n++
		}
		for range n {
			d := cube.Direction(mt.IntN(4))
			sx, sz := d.Step()
			bx, bz := x+sx, z+sz
			by := y + h
			if mathx.Abs(bx-rx) >= spread || mathx.Abs(bz-rz) >= spread ||
				r.at(bx, by, bz) != e.ids.air || r.at(bx, by-1, bz) != e.ids.air ||
				!e.sidesClearBut(r, bx, by, bz, d.Opposite()) {
				continue
			}
			r.set(bx, by, bz, e.deco.chorusPlant)
			e.growChorus(r, bx, by, bz, rx, rz, mt, spread, depth+1)
			placed = true
		}
	}
	if !placed {
		r.set(x, y+h, z, e.deco.chorusFlower)
	}
}

// chorusSideNames are the sides of a chorus plant's connection states, in
// the order of chorusSides.
var chorusSideNames = [6]string{"down", "up", "north", "south", "west", "east"}

// chorusSides are the offsets of chorusSideNames.
func chorusSides() [6][3]int32 {
	return [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
}

// joinChorus sets the connection states of the chorus plants the origin
// placed: a side joins a chorus plant or flower. The bottom of a generated plant does not
// join the end stone it stands on (matches BDS). Plants are grown with no
// connections, so the growth checks compare one state; the states are set
// once the origin is done. Neighbours another origin placed later are not seen.
func (e *End) joinChorus(r *region) {
	for s := range r.slots {
		l := &r.slots[s]
		for k, b := range l.blk {
			if uint32(b) != e.deco.chorusPlant {
				continue
			}
			x, y, z := r.slotPos(s, l.pos[k])
			if r.at(x, y, z) != e.deco.chorusPlant {
				continue // a later write (the end flower) replaced it
			}
			l.blk[k] = uint16(e.deco.chorusJoined[e.chorusJoins(r, x, y, z)])
		}
	}
}

// chorusJoins returns the sides a chorus plant at (x, y, z) joins, bit k
// for chorusSides()[k].
func (e *End) chorusJoins(r *region, x, y, z int32) int {
	join := 0
	for k, d := range chorusSides() {
		nb := r.at(x+d[0], y+d[1], z+d[2])
		if e.isChorus(nb) {
			join |= 1 << k
		}
	}
	return join
}

// joinChorusChunk sets again the connections of the chorus plants of a
// finished chunk toward neighbours inside it, which other origins may have
// placed after the plant's own origin set them. Sides across the chunk's
// edge keep what the origin set.
func (e *End) joinChorusChunk(c *Chunk) {
	air := uint16(e.ids.air)
	for i, b := range &c.Blocks {
		if b == air || int(b) >= len(e.deco.chorusJoins) || e.deco.chorusJoins[b] < 0 {
			continue
		}
		x, y, z := i&15, i>>8, i>>4&15
		join := int(e.deco.chorusJoins[b])
		for k, d := range chorusSides() {
			nx, ny, nz := x+int(d[0]), y+int(d[1]), z+int(d[2])
			if nx < 0 || nx > 15 || nz < 0 || nz > 15 || ny < 0 || ny >= Height {
				continue
			}
			nb := uint32(c.Blocks[ny<<8|nz<<4|nx])
			if e.isChorus(nb) {
				join |= 1 << k
			} else {
				join &^= 1 << k
			}
		}
		c.Blocks[i] = uint16(e.deco.chorusJoined[join])
	}
}

// isChorus reports whether b is a chorus plant in any state or the dead
// chorus flower the decoration grows.
func (e *End) isChorus(b uint32) bool {
	return b == e.deco.chorusFlower || int(b) < len(e.deco.chorusJoins) && e.deco.chorusJoins[b] >= 0
}

// slotPos returns the world position of index i of chunk slot s.
func (r *region) slotPos(s int, i uint32) (x, y, z int32) {
	return r.x0 + int32(s/3)*16 + int32(i&15), int32(i >> 8), r.z0 + int32(s%3)*16 + int32(i>>4&15)
}

// sidesClear reports whether the four sides of a block are air.
func (e *End) sidesClear(r *region, x, y, z int32) bool {
	for _, d := range cube.Directions() {
		if !e.sideClear(r, x, y, z, d) {
			return false
		}
	}
	return true
}

// sidesClearBut reports whether the sides of a block are air, but the side
// toward except.
func (e *End) sidesClearBut(r *region, x, y, z int32, except cube.Direction) bool {
	for _, d := range cube.Directions() {
		if d != except && !e.sideClear(r, x, y, z, d) {
			return false
		}
	}
	return true
}

// sideClear reports whether the block beside (x, y, z) toward d is air.
func (e *End) sideClear(r *region, x, y, z int32, d cube.Direction) bool {
	sx, sz := d.Step()
	return r.at(x+sx, y, z+sz) == e.ids.air
}

// gateway places an end gateway (EndGatewayFeature) in a
// bedrock frame: the gateway block in the middle, bedrock above and below
// it and around the layers next to it, air elsewhere in the 3x5x3 box. Its
// exit is gatewayExit.
func (e *End) gateway(r *region, x, y, z int32) {
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-2); dy <= 2; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				b := e.ids.air
				switch {
				case dx == 0 && dz == 0 && dy == 0:
					b = e.deco.gateway
				case dy == 0:
				case dx == 0 && dz == 0 && mathx.Abs(dy) == 2:
					b = e.deco.bedrock
				case (dx == 0 || dz == 0) && mathx.Abs(dy) != 2:
					b = e.deco.bedrock
				}
				r.set(x+dx, y+dy, z+dz, b)
			}
		}
	}
	if _, ok := r.index(x, y, z); ok && !r.hidden {
		r.be = append(r.be, structure.BlockEntity{X: x, Y: y, Z: z, Data: map[string]any{
			nbtkey.ID: nbtkey.BlockEntityEndGateway, nbtkey.X: x, nbtkey.Y: y, nbtkey.Z: z, nbtkey.Age: int32(0),
			"ExitPortal": []any{gatewayExit[0], gatewayExit[1], gatewayExit[2]},
		}})
	}
}

// originWrites runs origin (ox, oz)'s decoration on the built chunks
// neighbour provides and the placements of earlier phases' origins, which
// writes provides.
func (e *End) originWrites(ox, oz int32, neighbour func(cx, cz int32) *builtChunk, writes func(ox, oz int32) *originWrites) *originWrites {
	r, _ := e.regions.Get().(*region)
	if r == nil {
		r = &region{e: e}
	}
	defer e.regions.Put(r)
	r.reset(ox, oz, neighbour, writes)
	e.decorate(r, ox, oz)
	e.joinChorus(r)
	return r.result()
}

// Decorate finishes c, the GenerateChunk output for chunk (chunkX, chunkZ):
// the End city pieces in it, then the decoration, which grows around the
// cities of the neighbours too (BDS builds every structure of the 3x3 chunks
// first), then the pillars' crystals. neighbour must return the unchanged
// GenerateChunk output of any chunk within 8 chunks, the target's own
// included (nil for one it cannot provide: it reads as air). Cache does the
// same with the neighbours kept. It is safe to call from many goroutines if
// neighbour is.
func (e *End) Decorate(chunkX, chunkZ int32, c *Chunk, neighbour func(cx, cz int32) *Chunk) {
	built := map[[2]int32]*builtChunk{}
	around := func(cx, cz int32) *builtChunk {
		pos := [2]int32{cx, cz}
		b, ok := built[pos]
		if !ok {
			if n := neighbour(cx, cz); n != nil {
				b = e.build(cx, cz, &Chunk{Blocks: n.Blocks})
			}
			built[pos] = b
		}
		return b
	}
	e.placeCities(chunkX, chunkZ, c)
	made := map[[2]int32]*originWrites{}
	var writes func(ox, oz int32) *originWrites
	writes = func(ox, oz int32) *originWrites {
		pos := [2]int32{ox, oz}
		ow, ok := made[pos]
		if !ok {
			ow = e.originWrites(ox, oz, around, writes)
			made[pos] = ow
		}
		return ow
	}
	e.decorateWith(chunkX, chunkZ, c, writes)
	e.joinChorusChunk(c)
	e.placeCrystals(chunkX, chunkZ, c)
	e.finishChunk(c)
}

// decorateWith applies the placements of the nine origins around chunk
// (chunkX, chunkZ) to c, phase by phase.
func (e *End) decorateWith(chunkX, chunkZ int32, c *Chunk, writes func(ox, oz int32) *originWrites) {
	for phase := range originPhases {
		for ox := chunkX - 1; ox <= chunkX+1; ox++ {
			for oz := chunkZ - 1; oz <= chunkZ+1; oz++ {
				if originPhase(ox, oz) == phase {
					writes(ox, oz).apply(c, int(chunkX-ox+1)*3+int(chunkZ-oz+1), chunkX, chunkZ)
				}
			}
		}
	}
}

// Cache keeps recently built chunks (terrain and cities) and the placements of
// recent origins, so each is made once instead of once per chunk that reads
// it. It is safe for concurrent use.
type Cache struct {
	e      *End
	built  lru.LRU[*builtChunk]
	writes lru.LRU[*originWrites]
	// chunks are Chunks to make terrain in before it is packed.
	chunks sync.Pool
}

// writesScale widens a Cache for the origins earlier phases need.
// Placements are small next to the terrain.
const writesScale = 4

// NewCache returns a cache holding at most size built chunks and the
// placements of at most writesScale times as many origins. How many of them it keeps follows
// what is asked for (lru.NewForPlayers).
func NewCache(e *End, size int) *Cache {
	return &Cache{e: e, built: lru.NewForPlayers[*builtChunk](size, lru.GrowCheap), writes: lru.NewForPlayers[*originWrites](size*writesScale, lru.GrowCheap)}
}

// Shrink drops what players who stand still do not need to walk on: their views are across
// chunks wide together. A chunk comes out the same after it.
func (c *Cache) Shrink(across int) {
	c.built.Shrink(across)
	c.writes.Shrink(across)
}

// at returns the built chunk (cx, cz). It is shared: callers must not modify
// it.
func (c *Cache) at(cx, cz int32) *builtChunk {
	return c.built.Get([2]int32{cx, cz}, func() *builtChunk {
		t, _ := c.chunks.Get().(*Chunk)
		if t == nil {
			t = new(Chunk)
		}
		defer c.chunks.Put(t)
		*t = Chunk{}
		c.e.GenerateChunk(cx, cz, t)
		return c.e.build(cx, cz, t)
	})
}

// Generate writes the finished chunk at (chunkX, chunkZ), terrain, cities
// and decoration, into out.
func (c *Cache) Generate(chunkX, chunkZ int32, out *Chunk) {
	t := c.at(chunkX, chunkZ)
	packed.Unpack(t.subs[:], out.Blocks[:])
	out.Biomes = t.biomes
	out.BlockEntities = out.BlockEntities[:0]
	out.Entities = append(out.Entities[:0], t.entities...)
	for _, be := range t.blockEntities {
		be.Data = maps.Clone(be.Data)
		out.BlockEntities = append(out.BlockEntities, be)
	}
	c.e.decorateWith(chunkX, chunkZ, out, c.origin)
	c.e.joinChorusChunk(out)
	c.e.placeCrystals(chunkX, chunkZ, out)
	c.e.finishChunk(out)
}

// origin returns the placements of origin (ox, oz).
func (c *Cache) origin(ox, oz int32) *originWrites {
	return c.writes.Get([2]int32{ox, oz}, func() *originWrites { return c.e.originWrites(ox, oz, c.at, c.origin) })
}
