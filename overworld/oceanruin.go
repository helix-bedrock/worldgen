package overworld

import (
	"fmt"
	"slices"

	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// Ocean ruins, written from BDS 1.26.52: OceanRuinFeature (constructor,
// chunk test, start, piece choice)
// and OceanRuinPiece (postProcess, chest marker).
// The pieces are LegacyStructureTemplate placements
//
// Bedrock differs from Java here, and the differences are kept:
//   - a ruin never starts within 5 chunks of an ocean monument start;
//   - the chance of a large ruin and of a cluster comes from the start
//     biome: 0.3/0.25 for ocean, cold and frozen oceans,
//     0.5/0.4 for their deep forms, 0.3/0.5 for warm and lukewarm ones;
//   - cold groups have a plain "ruin4" as their first small template;
//   - a piece's height is the height map at its corner, lowered to the
//     lowest floor under it when most of its columns are more than 3 blocks
//     deeper;
//   - air in a template turns to water below sea level, and blocks that
//     can hold water there are waterlogged;
//   - a chest marker puts the chest one block under it and fills the marker
//     with water (warm: sandstone; a few templates: gravel or stone bricks).
//
// BDS computes a piece's height again in every chunk it builds, from that
// chunk's world, so a later chunk can see the parts placed before it. Here
// every chunk uses the undecorated terrain.
// VERIFY: heights against BDS ruins that cross chunks.
// REFINE: the archaeology processor (up to 5 sand or gravel blocks turned
// suspicious, StructurePoolBlockPredicateCappedArcheologyBlockReplacement,
// Xoroshiro seeded from the piece corner) is not applied.

// Ocean ruin placement: linear spread. Worlds with the legacy
// flag use 12 and 7.
const (
	ruinSalt       = 14357621
	ruinSpacing    = 20
	ruinSeparation = 8
)

// Ocean monument placement: triangular spread.
const (
	monumentSalt       = 10387313
	monumentSpacing    = 32
	monumentSeparation = 5
)

// ruinBiome is a biome's ocean ruin settings (..).
type ruinBiome struct {
	ok             bool
	warm           bool
	large, cluster float32
}

// Ocean ruin start chances by biome kind.
const (
	// ruinLargeShallow is a shallow or warm ocean's large ruin chance.
	ruinLargeShallow = 0.3
	// ruinLargeDeep is a deep cold or plain ocean's large ruin chance.
	ruinLargeDeep = 0.5
	// ruinClusterShallow is a shallow cold or plain ocean's cluster chance.
	ruinClusterShallow = 0.25
	// ruinClusterDeep is a deep cold or plain ocean's cluster chance.
	ruinClusterDeep = 0.4
	// ruinClusterWarm is a warm or lukewarm ocean's cluster chance.
	ruinClusterWarm = 0.5
)

// ruinBiomes are the biomes ocean ruins start in with their
// settings. It is only read when the generator is built.
func ruinBiomes() map[string]ruinBiome {
	shallow := ruinBiome{true, false, ruinLargeShallow, ruinClusterShallow}
	deep := ruinBiome{true, false, ruinLargeDeep, ruinClusterDeep}
	warm := ruinBiome{true, true, ruinLargeShallow, ruinClusterWarm}
	return map[string]ruinBiome{
		biome.Ocean:             shallow,
		biome.DeepOcean:         deep,
		biome.ColdOcean:         shallow,
		biome.DeepColdOcean:     deep,
		biome.FrozenOcean:       shallow,
		biome.DeepFrozenOcean:   deep,
		biome.WarmOcean:         warm,
		biome.DeepWarmOcean:     warm,
		biome.LukewarmOcean:     warm,
		biome.DeepLukewarmOcean: warm,
	}
}

// monumentDeepBiomes are the biomes a monument's middle must be in
func monumentDeepBiomes() []string {
	return []string{biome.DeepOcean, biome.DeepColdOcean, biome.DeepLukewarmOcean, biome.DeepWarmOcean, biome.DeepFrozenOcean}
}

// monumentWaterBiomes are the biomes all around a monument.
func monumentWaterBiomes() []string {
	return []string{biome.Ocean, biome.DeepOcean, biome.ColdOcean, biome.DeepColdOcean, biome.FrozenOcean, biome.DeepFrozenOcean,
		biome.LukewarmOcean, biome.DeepLukewarmOcean, biome.WarmOcean, biome.DeepWarmOcean, biome.FrozenRiver, biome.River}
}

// Monument biome test radii in blocks.
const (
	monumentDeepReach  = 16
	monumentWaterReach = 29
)

// ruinWarmSmall, ruinWarmBig, ruinColdSmall and ruinColdBig are the ruin
// templates in BDS's table order; the index is drawn.
func ruinWarmSmall() []string {
	return []string{"ruin_warm1", "ruin_warm2", "ruin_warm3", "ruin_warm4", "ruin_warm5", "ruin_warm6",
		"ruin_warm7", "ruin_warm8"}
}

func ruinWarmBig() []string {
	return []string{"big_ruin_warm4", "big_ruin_warm5", "big_ruin_warm6", "big_ruin_warm7"}
}

func ruinColdSmall() []string {
	return []string{"ruin4", "ruin1_%s", "ruin2_%s", "ruin3_%s", "ruin4_%s", "ruin5_%s", "ruin6_%s",
		"ruin7_%s", "ruin8_%s"}
}

func ruinColdBig() []string {
	return []string{"big_ruin1_%s", "big_ruin2_%s", "big_ruin3_%s", "big_ruin8_%s"}
}

// Ruin piece sizes: the main piece's box reaches ruinMainSize blocks on
// each axis; a cluster piece's box reaches ruinClusterLong by
// ruinClusterShort.
const (
	ruinMainSize     = 15
	ruinClusterLong  = 6
	ruinClusterShort = 5
)

// Rotated offsets by rotation 0..3: the main piece's corner inside the start
// chunk, its box and a cluster piece's box.
func ruinCornerX() [structRotations]int32 { return [...]int32{0, ruinMainSize, ruinMainSize, 0} }

func ruinCornerZ() [structRotations]int32 { return [...]int32{0, 0, ruinMainSize, ruinMainSize} }

func ruinMainX() [structRotations]int32 {
	return [...]int32{ruinMainSize, -ruinMainSize, -ruinMainSize, ruinMainSize}
}

func ruinMainZ() [structRotations]int32 {
	return [...]int32{ruinMainSize, ruinMainSize, -ruinMainSize, -ruinMainSize}
}

func ruinClusterX() [structRotations]int32 {
	return [...]int32{ruinClusterShort, -ruinClusterLong, -ruinClusterShort, ruinClusterLong}
}

func ruinClusterZ() [structRotations]int32 {
	return [...]int32{ruinClusterLong, ruinClusterShort, -ruinClusterLong, -ruinClusterShort}
}

// Ocean ruin layout.
const (
	// ruinMonumentGap is how many chunks around a ruin start must hold no
	// monument start (the box runs from -ruinMonumentGap to
	// ruinMonumentGap-1).
	ruinMonumentGap = 5
	// monumentSpreadDraws is how many draws a monument region's pick takes:
	// two averaged per axis.
	monumentSpreadDraws = 4
	// ruinSmallIntegrity and ruinBigIntegrity are the main piece's
	// integrity; cluster pieces are small.
	ruinSmallIntegrity = 0.8
	ruinBigIntegrity   = 0.9
	// ruinCrackedIntegrity and ruinMossyIntegrity are a cold ruin's upper
	// layers' integrity.
	ruinCrackedIntegrity = 0.7
	ruinMossyIntegrity   = 0.5
	// ruinClusterMin is the fewest cluster pieces tried; ruinClusterExtra
	// bounds how many more are drawn.
	ruinClusterMin   = 4
	ruinClusterExtra = 4
	// ruinReachChunks is how far, in chunks, a ruin's pieces reach from its
	// start chunk.
	ruinReachChunks = 3
	// ruinDeepDrop is how much deeper than the corner height a column's
	// floor must be to count as deep.
	ruinDeepDrop = 3
	// ruinDeepMargin is how many fewer deep columns than the box's width
	// still lower the piece.
	ruinDeepMargin = 2
	// ruinSuspicious is how many blocks of a piece hide loot in one chunk.
	ruinSuspicious = 5
	// ruinNoFloor starts the lowest floor search above any world height.
	ruinNoFloor = 512
	// ruinChestFacing is the chest's minecraft:cardinal_direction index
	// (east).
	ruinChestFacing = 3
)

// ruinClusterSpots are the cluster spots (Java's addClusterRuins): x
// range, x offset, z range and z offset from the main piece's low corner.
func ruinClusterSpots() [8][4]int32 {
	return [...][4]int32{
		{7, -15, 6, 17}, {7, -15, 6, 1}, {7, -15, 4, -12}, {6, 1, 6, 17},
		{6, 1, 2, -12}, {6, 17, 5, 19}, {6, 17, 6, 1}, {6, 17, 4, -12},
	}
}

// ruinPiece is one template of a ruin.
type ruinPiece struct {
	path      string
	x, z      int32
	rot       int
	integrity float32
	big, warm bool
}

// initOceanStructures fills the per-biome ocean structure tables.
func (o *Overworld) initOceanStructures(biomeIDs map[string]uint32, n uint32) error {
	o.ruinBiome = make([]ruinBiome, n)
	o.ruinOcean = ruinBiomes()[biome.Ocean]
	o.outsideBiome = ^uint32(0)
	if id, ok := biomeIDs[biome.Ocean]; ok {
		o.outsideBiome = id
	}
	for name, rb := range ruinBiomes() {
		if id, ok := biomeIDs[name]; ok {
			o.ruinBiome[id] = rb
		}
	}
	o.monumentDeep, o.monumentWater = biomeMask(biomeIDs, n, monumentDeepBiomes()), biomeMask(biomeIDs, n, monumentWaterBiomes())
	o.shipBiome, o.shipBeach = biomeMask(biomeIDs, n, shipBiomes()), biomeMask(biomeIDs, n, shipBeaches())
	o.treasureBiome = biomeMask(biomeIDs, n, treasureBiomes())
	o.outpostBiome = biomeMask(biomeIDs, n, outpostBiomes())
	o.mansionBiome = biomeMask(biomeIDs, n, mansionBiomes())
	h, err := structure.LoadLiquidHolders()
	if err != nil {
		return err
	}
	o.holdsLiquid = h
	return o.loadWaterPlantRules()
}

// loadWaterPlantRules works out, for every state, whether seagrass, kelp
// and sea pickles may stand on it, as BDS 1.26.70 decides it. Seagrass and
// kelp never stand on magma, soul sand or a wooden fence. Beyond that,
// seagrass and sea pickles need a top face that holds a block at its centre
// (helix-data's support table: so a top-half trapdoor or a nether brick
// fence holds them, leaves and shulker boxes do not), and kelp needs a full
// cube that blocks motion (property cube_shaped, material blocks motion and
// is buildable) or a top-half slab. Such a cube is also solid blocking. It
// notes the material's solid flag too.
func (o *Overworld) loadWaterPlantRules() error {
	rules, err := blocktable.SupportRules()
	if err != nil {
		return fmt.Errorf("worldgen: read support: %w", err)
	}
	faces := o.reg.Support(rules)
	o.support = faces
	o.fullSupport = o.reg.FullSupport(rules)
	flags, err := blockTypeFlags()
	if err != nil {
		return err
	}
	o.waterPlant = make([]uint8, o.reg.Len())
	o.typeProperties = make([]uint32, o.reg.Len())
	for i := range o.waterPlant {
		s, _ := o.reg.State(uint32(i))
		top := faces[i]&(1<<blocks.FaceUp) != 0
		if top {
			o.waterPlant[i] |= holdsPickle
		}
		fl := flags[s.Name]
		o.typeProperties[i] = uint32(fl.Properties) //nolint:gosec // the bits read here are all low ones
		if fl.MaterialFlags&blocks.MaterialSolid != 0 {
			o.waterPlant[i] |= solidFlag
		}
		if fl.MaterialFlags&(blocks.MaterialBlocksMotion|blocks.MaterialLiquid) == blocks.MaterialBlocksMotion && !o.hasBlockTag(uint32(i), blocks.TagLeaves) {
			o.waterPlant[i] |= motionFlag
		}
		if fl.MaterialFlags&blocks.MaterialBlocksMotion != 0 && fl.Properties&blocks.PropertyCubeShaped != 0 {
			o.waterPlant[i] |= holdsVine
		}
		cube := fl.MaterialFlags&(blocks.MaterialNeverBuildable|blocks.MaterialBlocksMotion) == blocks.MaterialBlocksMotion &&
			fl.Properties&blocks.PropertyCubeShaped != 0
		if cube {
			o.waterPlant[i] |= solidBlocking
		}
		switch {
		case s.Name == blockname.Magma, s.Name == blockname.SoulSand,
			o.isFence(uint32(i)) && s.Name != blockname.NetherBrickFence:
			continue
		}
		if top {
			o.waterPlant[i] |= holdsSeagrass
		}
		slab := fl.Properties&blocks.PropertyHalfSlab != 0 && s.Props[statename.VerticalHalf] == statename.ValueTop
		if cube || slab {
			o.waterPlant[i] |= holdsKelp
		}
	}
	return nil
}

// structureY is the y a structure test reads the biome at: the preliminary
// surface of the chunk's corner column, or none if there is none.
func (o *Overworld) structureY(cx, cz, none int32) int32 {
	if y := prelimSurface(o.column(cx*quartsPerChunk, cz*quartsPerChunk)); y != noSurface {
		return y
	}
	return none
}

// monumentPick is the chunk a monument region picks.
func (o *Overworld) monumentPick(rx, rz int32) (int32, int32) {
	if x, z, ok := o.forcedPick(skMonument, rx, rz); ok {
		return x, z
	}
	var r rand.MT
	structureSeed(&r, o.seed, rx, rz, o.place[skMonument].salt)
	n := o.place[skMonument].spacing - o.place[skMonument].separation
	a := r.IntN(n)
	x := rx*o.place[skMonument].spacing + (a+r.IntN(n))/2
	b := r.IntN(n)
	return x, rz*o.place[skMonument].spacing + (b+r.IntN(n))/2
}

// isMonumentChunk reports whether an ocean monument starts in chunk
// (cx, cz).
func (o *Overworld) isMonumentChunk(cx, cz int32) bool {
	x, z := o.monumentPick(structure.Region(cx, o.place[skMonument].spacing), structure.Region(cz, o.place[skMonument].spacing))
	if x != cx || z != cz {
		return false
	}
	if o.isForced(skMonument, cx, cz) {
		return true
	}
	y := o.structureY(cx, cz, noSurfaceY)
	return o.biomesOnly(cx*16+8, y, cz*16+8, monumentDeepReach, o.monumentDeep) &&
		o.biomesOnly(cx*16+8, y, cz*16+8, monumentWaterReach, o.monumentWater)
}

// monumentNear reports whether a monument starts in chunks cx0..cx1,
// cz0..cz1 (the ruin test asks each chunk; only region picks can answer).
func (o *Overworld) monumentNear(cx0, cz0, cx1, cz1 int32) bool {
	for rx := structure.Region(cx0, o.place[skMonument].spacing); rx <= structure.Region(cx1, o.place[skMonument].spacing); rx++ {
		for rz := structure.Region(cz0, o.place[skMonument].spacing); rz <= structure.Region(cz1, o.place[skMonument].spacing); rz++ {
			x, z := o.monumentPick(rx, rz)
			if x >= cx0 && x <= cx1 && z >= cz0 && z <= cz1 && o.isMonumentChunk(x, z) {
				return true
			}
		}
	}
	return false
}

// ruinPick is the chunk a ruin region picks.
func (o *Overworld) ruinPick(rx, rz int32) (int32, int32) {
	if x, z, ok := o.forcedPick(skOceanRuin, rx, rz); ok {
		return x, z
	}
	var r rand.MT
	structureSeed(&r, o.seed, rx, rz, o.place[skOceanRuin].salt)
	n := o.place[skOceanRuin].spacing - o.place[skOceanRuin].separation
	x := rx*o.place[skOceanRuin].spacing + r.IntN(n)
	return x, rz*o.place[skOceanRuin].spacing + r.IntN(n)
}

// ruinAt returns the settings of the ocean ruin starting in chunk (cx, cz);
// ok is false if none does.
func (o *Overworld) ruinAt(cx, cz int32) ruinBiome {
	x, z := o.ruinPick(structure.Region(cx, o.place[skOceanRuin].spacing), structure.Region(cz, o.place[skOceanRuin].spacing))
	if x != cx || z != cz {
		return ruinBiome{}
	}
	if o.isForced(skOceanRuin, cx, cz) {
		return o.forcedRuin(cx, cz)
	}
	if !o.structOK(skOceanRuin, cx, cz) {
		return ruinBiome{}
	}
	b := o.BiomeAt(cx*16+8, o.structureY(cx, cz, noSurfaceY), cz*16+8)
	if int(b) >= len(o.ruinBiome) || !o.ruinBiome[b].ok {
		return ruinBiome{}
	}
	if o.monumentNear(cx-ruinMonumentGap, cz-ruinMonumentGap, cx+ruinMonumentGap-1, cz+ruinMonumentGap-1) {
		return ruinBiome{}
	}
	// The start reads its settings at the same spot, at 0 when the column
	// has no surface.
	b = o.BiomeAt(cx*16+8, o.structureY(cx, cz, 0), cz*16+8)
	if int(b) >= len(o.ruinBiome) || !o.ruinBiome[b].ok {
		return ruinBiome{}
	}
	return o.ruinBiome[b]
}

// ruinRandom is the random a ruin starting in chunk (cx, cz) is laid out with.
// The start goes on with the one its last test left behind: the test for a
// monument nearby seeds it anew for every chunk it asks about, so it is that of
// the monument region of the last chunk, after the region's spread draws.
func (o *Overworld) ruinRandom(cx, cz int32) *rand.MT {
	p := o.place[skMonument]
	r := new(rand.MT)
	structureSeed(r, o.seed, structure.Region(cx+ruinMonumentGap-1, p.spacing), structure.Region(cz+ruinMonumentGap-1, p.spacing), p.salt)
	for range monumentSpreadDraws {
		r.IntN(p.spacing - p.separation)
	}
	return r
}

// ruinPieces lays out the ruin starting in chunk (cx, cz):
// the main ruin and, for a large one, a cluster of small ones around it.
func (o *Overworld) ruinPieces(cx, cz int32, cfg ruinBiome) []ruinPiece {
	r := o.ruinRandom(cx, cz)
	rot := int(r.IntN(structRotations))
	x0, z0 := cx*16+ruinCornerX()[rot], cz*16+ruinCornerZ()[rot]
	f := r.Float()
	big := cfg.large >= f
	integrity := float32(ruinSmallIntegrity)
	if big {
		integrity = ruinBigIntegrity
	}
	pieces := addRuin(nil, r, x0, z0, rot, integrity, big, cfg.warm)
	if !big || cfg.cluster < r.Float() {
		return pieces
	}
	minX, maxX := min(x0, x0+ruinMainX()[rot]), max(x0, x0+ruinMainX()[rot])
	minZ, maxZ := min(z0, z0+ruinMainZ()[rot]), max(z0, z0+ruinMainZ()[rot])
	// The cluster spots (Java's addClusterRuins), each drawn x then z.
	table := ruinClusterSpots()
	spots := make([][2]int32, 0, len(table))
	for _, s := range table {
		dx := r.IntN(s[0])
		dz := r.IntN(s[2])
		spots = append(spots, [2]int32{minX + s[1] + dx, minZ + s[3] + dz})
	}
	for range r.IntN(ruinClusterExtra) + ruinClusterMin {
		i := r.IntN(int32(len(spots)))
		p := spots[i]
		spots = slices.Delete(spots, int(i), int(i)+1)
		crot := int(r.IntN(structRotations))
		ex, ez := p[0]+ruinClusterX()[crot], p[1]+ruinClusterZ()[crot]
		if min(p[1], ez) > maxZ || max(p[0], ex) < minX || min(p[0], ex) > maxX || max(p[1], ez) < minZ {
			pieces = addRuin(pieces, r, p[0], p[1], crot, ruinSmallIntegrity, false, cfg.warm)
		}
	}
	return pieces
}

// addRuin adds one ruin's pieces: a warm template, or a cold
// one in three layers (brick, cracked at 0.7, mossy at 0.5).
func addRuin(pieces []ruinPiece, r *rand.MT, x, z int32, rot int, integrity float32, big, warm bool) []ruinPiece {
	if warm {
		group := ruinWarmSmall()
		if big {
			group = ruinWarmBig()
		}
		return append(pieces, ruinPiece{"ruin/" + group[r.IntN(int32(len(group)))], x, z, rot, integrity, big, warm})
	}
	group := ruinColdSmall()
	if big {
		group = ruinColdBig()
	}
	name := group[r.IntN(int32(len(group)))]
	return append(pieces,
		ruinLayer(name, "brick", x, z, rot, integrity, big, warm),
		ruinLayer(name, "cracked", x, z, rot, ruinCrackedIntegrity, big, warm),
		ruinLayer(name, "mossy", x, z, rot, ruinMossyIntegrity, big, warm))
}

// ruinStart returns the pieces of the ruin starting in chunk (sx, sz), nil
// if none does, computed once per start.
func (o *Overworld) ruinStart(sx, sz int32) []ruinPiece {
	k := [2]int32{sx, sz}
	if v, ok := o.ruins.Load(k); ok {
		pieces, _ := v.([]ruinPiece)
		return pieces
	}
	var pieces []ruinPiece
	if cfg := o.ruinAt(sx, sz); cfg.ok {
		pieces = o.ruinPieces(sx, sz, cfg)
	}
	o.ruins.Store(k, pieces)
	return pieces
}

// ruinBox is the area a piece covers.
func (o *Overworld) ruinBox(p ruinPiece) (structure.Box, *structure.JigsawTemplate) {
	jt := o.st.Template(p.path)
	if jt == nil {
		return structure.Box{}, nil
	}
	e := structure.RotatePos([3]int32{jt.Template.Size[0] - 1, 0, jt.Template.Size[2] - 1}, p.rot)
	return structure.NewBox(min(p.x, p.x+e[0]), MinY, min(p.z, p.z+e[2]), max(p.x, p.x+e[0]), MaxY-1, max(p.z, p.z+e[2])), jt
}

// ruinsReach calls f for each ruin start with a piece in chunk (cx, cz),
// with its pieces. Pieces reach at most 3 chunks from the start.
func (o *Overworld) ruinsReach(cx, cz int32, f func(sx, sz int32, pieces []ruinPiece)) {
	chunk := structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)
	for rx := structure.Region(cx-ruinReachChunks, o.place[skOceanRuin].spacing); rx <= structure.Region(cx+ruinReachChunks, o.place[skOceanRuin].spacing); rx++ {
		for rz := structure.Region(cz-ruinReachChunks, o.place[skOceanRuin].spacing); rz <= structure.Region(cz+ruinReachChunks, o.place[skOceanRuin].spacing); rz++ {
			sx, sz := o.ruinPick(rx, rz)
			if sx < cx-ruinReachChunks || sx > cx+ruinReachChunks || sz < cz-ruinReachChunks || sz > cz+ruinReachChunks {
				continue
			}
			pieces := o.ruinStart(sx, sz)
			for _, p := range pieces {
				if b, jt := o.ruinBox(p); jt != nil && b.Intersects(chunk) {
					f(sx, sz, pieces)
					break
				}
			}
		}
	}
}

// ruinReaches reports whether an ocean ruin has a piece in chunk (cx, cz).
func (o *Overworld) ruinReaches(cx, cz int32) bool {
	found := false
	o.ruinsReach(cx, cz, func(int32, int32, []ruinPiece) { found = true })
	return found
}

// placeRuins writes the ocean ruins that reach chunk (cx, cz) into c. raw
// gives undecorated terrain.
func (o *Overworld) placeRuins(cx, cz int32, c *Chunk, raw func(cx, cz int32) *PackedChunk) {
	var b *scBuild
	o.ruinsReach(cx, cz, func(_, _ int32, pieces []ruinPiece) {
		if b == nil {
			b = &scBuild{o: o, c: c, cbox: structure.NewBox(cx*16, MinY, cz*16, cx*16+15, MaxY-1, cz*16+15)}
			b.ids()
			// The chunk's random gives the chests their loot seeds.
			b.r.Seed(populationSeed(o.seed, cx, cz))
		}
		for _, p := range pieces {
			b.ruinPiece(p, raw)
		}
	})
}

// ruinY is a piece's bottom y: the height map at its corner (water counts),
// moved down to the lowest floor under the piece when that floor is more
// than 3 below and most columns are that deep, then one lower. The floors are
// read from the world as it is, so in the chunk b builds a piece can stand on
// an earlier one; b is nil for the undecorated terrain.
func (o *Overworld) ruinY(p ruinPiece, area structure.Box, raw func(cx, cz int32) *PackedChunk, b *scBuild) int32 {
	h := int32(MinY)
	for y := MaxY - 1; y >= MinY; y-- {
		if s := o.rawBlock(raw, p.x, int32(y), p.z); s != o.ids.air {
			h = int32(y + 1)
			break
		}
	}
	lowest, deep := int32(ruinNoFloor), int32(0)
	for x := area.X0; x <= area.X1; x++ {
		for z := area.Z0; z <= area.Z1; z++ {
			y := h - 1
			for y > MinY+1 {
				var s uint32
				if at := [3]int32{x, y, z}; b != nil && b.cbox.Contains(at) {
					s = b.c.Block(int(x&15), int(y), int(z&15))
				} else {
					s = o.rawBlock(raw, x, y, z)
				}
				if s != o.ids.air && s != o.ids.water && s != o.ids.flowingWater {
					break
				}
				y--
			}
			lowest = min(lowest, y)
			if y < h-ruinDeepDrop {
				deep++
			}
		}
	}
	if lowest-h < -ruinDeepDrop && deep > area.X1-area.X0-ruinDeepMargin {
		h = lowest + 1
	}
	return h - 1
}

// ruinPiece places one ruin template into the chunk (with the
// piece's settings, then its chest markers).
func (b *scBuild) ruinPiece(p ruinPiece, raw func(cx, cz int32) *PackedChunk) {
	o := b.o
	area, jt := o.ruinBox(p)
	if jt == nil || !area.Intersects(b.cbox) {
		return
	}
	y0 := o.ruinY(p, area, raw, b)
	conv := o.st.TemplateStates(jt, p.rot)
	// Integrity draws one float per placed template block, inside the chunk
	// or not, from a random seeded with the chunk's population seed.
	var ir rand.MT
	ir.Seed(populationSeed(o.seed, b.cbox.X0>>4, b.cbox.Z0>>4))
	var markers []structure.Marker
	var loose [][3]int32
	cover := blockname.Gravel
	if p.warm {
		cover = blockname.Sand
	}
	for _, tb := range jt.Template.Blocks {
		st := jt.Template.Palette[tb.State]
		rp := structure.RotatePos(tb.Pos, p.rot)
		pos := [3]int32{p.x + rp[0], y0 + rp[1], p.z + rp[2]}
		switch st.Name {
		case blockname.StructureBlock:
			// Structure blocks and jigsaws are ignored before the draw.
			if m, _ := tb.NBT["metadata"].(string); m == "chest" {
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
		if !cs.OK || !b.cbox.Contains(pos) {
			continue
		}
		id, name := cs.ID, o.blockName(cs.ID)
		if name == cover {
			loose = append(loose, pos)
		}
		below := pos[1] < SeaLevel
		if id == o.ids.air && below {
			// Air leaves the ground and the water under the sea alone.
			continue
		}
		if !b.setWorld(pos[0], pos[1], pos[2], id) {
			continue
		}
		b.dropEntity(pos)
		if o.holdsLiquid[name] && (below || cs.Water) {
			i := (pos[1]-MinY)<<8 | (pos[2]&15)<<4 | pos[0]&15
			b.c.Water[i>>waterWordShift] |= 1 << (i & waterBitMask)
		}
		if d := o.st.BlockEntityFor(id, st.Name, pos[0], pos[1], pos[2]); d != nil {
			if d[nbtkey.ID] == nbtkey.BlockEntityChest {
				// Like every legacy template placement, a chest without a loot
				// seed draws one.
				d[nbtkey.LootTableSeed] = structure.LegacyLootSeed(&b.r)
			}
			b.c.BlockEntities = append(b.c.BlockEntities, structure.BlockEntity{X: pos[0], Y: pos[1], Z: pos[2], Data: d})
		}
	}
	b.ruinArchaeology(p, y0, loose)
	for _, m := range markers {
		b.ruinChest(p, m.Pos)
	}
}

// ruinArchaeology hides loot in up to ruinSuspicious of the gravel or sand
// blocks piece p placed in the chunk (loose, in template order), picked with
// a random seeded from the piece's position.
func (b *scBuild) ruinArchaeology(p ruinPiece, y0 int32, loose [][3]int32) {
	r := rand.NewXoroshiro(rand.Seed128(int64(int32(rand.PositionSeed(p.x, y0, p.z)))))
	for i := 1; i < len(loose); i++ {
		j := r.IntN(int32(i + 1))
		loose[i], loose[j] = loose[j], loose[i]
	}
	table := "loot_tables/entities/cold_ocean_ruins_brushable_block.json"
	if p.warm {
		table = "loot_tables/entities/warm_ocean_ruins_brushable_block.json"
	}
	for i, n := 0, 0; i < len(loose) && n < ruinSuspicious; i++ {
		at := loose[i]
		var sus string
		switch b.o.blockName(b.c.Block(int(at[0]&15), int(at[1]), int(at[2]&15))) {
		case blockname.Gravel:
			sus = blockname.SuspiciousGravel
		case blockname.Sand:
			sus = blockname.SuspiciousSand
		default:
			continue
		}
		n++
		id, _ := b.o.reg.Default(sus)
		if !b.setWorld(at[0], at[1], at[2], id) {
			continue
		}
		b.dropEntity(at)
		if d := b.o.st.BlockEntityFor(id, "", at[0], at[1], at[2]); d != nil {
			d[nbtkey.LootTable] = table
			d[nbtkey.LootTableSeed] = int32(uint32(r.Uint64()))
			b.c.BlockEntities = append(b.c.BlockEntities, structure.BlockEntity{X: at[0], Y: at[1], Z: at[2], Data: d, LootTable: table})
		}
	}
}

// ruinChest handles a chest marker: the marker spot is
// filled, the chest goes one block under it, waterlogged at or below sea
// level, and gets the big or small ruin loot.
func (b *scBuild) ruinChest(p ruinPiece, pos [3]int32) {
	o := b.o
	if !b.cbox.Contains(pos) {
		return
	}
	fill := blockname.Water
	if p.warm {
		fill = blockname.Sandstone
	}
	switch p.path {
	case "ruin/big_ruin1_brick", "ruin/big_ruin8_brick", "ruin/ruin2_brick":
		fill = blockname.Gravel
	case "ruin/ruin3_brick":
		fill = blockname.StoneBricks
	}
	fillID, _ := o.reg.Default(fill)
	if b.setWorld(pos[0], pos[1], pos[2], fillID) {
		b.dropEntity(pos)
	}
	cy := pos[1] - 1
	chest := o.state(blockname.Chest, map[string]any{statename.CardinalDirection: cardinalNames[ruinChestFacing]})
	if !b.setWorld(pos[0], cy, pos[2], chest) {
		return
	}
	b.dropEntity([3]int32{pos[0], cy, pos[2]})
	if pos[1] <= SeaLevel {
		i := (cy-MinY)<<8 | (pos[2]&15)<<4 | pos[0]&15
		b.c.Water[i>>waterWordShift] |= 1 << (i & waterBitMask)
	}
	table := "loot_tables/chests/underwater_ruin_small.json"
	if p.big {
		table = "loot_tables/chests/underwater_ruin_big.json"
	}
	if d := o.st.BlockEntityFor(chest, "", pos[0], cy, pos[2]); d != nil {
		d[nbtkey.LootTable] = table
		d[nbtkey.LootTableSeed] = structure.LegacyLootSeed(&b.r)
		b.c.BlockEntities = append(b.c.BlockEntities, structure.BlockEntity{X: pos[0], Y: cy, Z: pos[2], Data: d, LootTable: table})
	}
}

// NearestOceanRuin finds the ocean ruin nearest to block (x, z), searching
// maxRegions placement regions around it. Kind is "ocean_ruin_warm" or
// "ocean_ruin_cold"; X, Z are the main piece's corner and Y its bottom. It
// is safe for concurrent use.
func (o *Overworld) NearestOceanRuin(x, z int32, maxRegions int32) (Scattered, bool) {
	var cands []locateCand
	rx0, rz0 := structure.Region(x>>4, o.place[skOceanRuin].spacing), structure.Region(z>>4, o.place[skOceanRuin].spacing)
	for rx := rx0 - maxRegions; rx <= rx0+maxRegions; rx++ {
		for rz := rz0 - maxRegions; rz <= rz0+maxRegions; rz++ {
			cx, cz := o.ruinPick(rx, rz)
			dx, dz := int64(cx*16+8-x), int64(cz*16+8-z)
			cands = append(cands, locateCand{cx, cz, dx*dx + dz*dz})
		}
	}
	slices.SortFunc(cands, compareLocateCand)
	for _, c := range cands {
		cfg := o.ruinAt(c.cx, c.cz)
		if !cfg.ok {
			continue
		}
		p := o.ruinPieces(c.cx, c.cz, cfg)[0]
		area, jt := o.ruinBox(p)
		if jt == nil {
			continue
		}
		raw := newRawChunks(o)
		kind := "ocean_ruin_cold"
		if cfg.warm {
			kind = "ocean_ruin_warm"
		}
		return Scattered{Kind: kind, X: p.x, Y: o.ruinY(p, area, raw.get, nil), Z: p.z}, true
	}
	return Scattered{}, false
}

// dropEntity removes the block entity at a position, as replacing its
// block does in BDS (a later layer's chest replaces an earlier one's).
func (b *scBuild) dropEntity(p [3]int32) {
	b.c.BlockEntities = slices.DeleteFunc(b.c.BlockEntities, func(be structure.BlockEntity) bool {
		return be.X == p[0] && be.Y == p[1] && be.Z == p[2]
	})
}

// biomeMask marks the biomes of names in a slice of n biome IDs.
func biomeMask(biomeIDs map[string]uint32, n uint32, names []string) []bool {
	s := make([]bool, n)
	for _, name := range names {
		if id, ok := biomeIDs[name]; ok {
			s[id] = true
		}
	}
	return s
}

// ruinLayer is one layer of a cold ruin: template name with kind filled
// in (ruin4 has none).
func ruinLayer(name, kind string, x, z int32, rot int, integrity float32, big, warm bool) ruinPiece {
	path := name
	if path != "ruin4" {
		path = fmt.Sprintf(name, kind)
	}
	return ruinPiece{"ruin/" + path, x, z, rot, integrity, big, warm}
}

// forcedRuin is the settings of a ruin the Config placed: its biome's, or a
// plain ocean's when its biome has no ruins.
func (o *Overworld) forcedRuin(cx, cz int32) ruinBiome {
	b := o.BiomeAt(cx*16+8, o.structureY(cx, cz, 0), cz*16+8)
	if int(b) < len(o.ruinBiome) && o.ruinBiome[b].ok {
		return o.ruinBiome[b]
	}
	return o.ruinOcean
}
