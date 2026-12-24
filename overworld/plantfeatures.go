package overworld

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// Small plant features around trees, written from BDS 1.26.52:
// FlowerBedFeature (leaf_litter_feature, wildflowers_feature; place),
// MushroomFeature (brown/red_mushroom_feature)
// and minecraft:horizontal_tree_decoration_feature (the shelf
// mushrooms on poplar and fallen logs).

// cardinalNames are the values of minecraft:cardinal_direction in BDS's
// enum order.
var cardinalNames = [4]string{statename.ValueSouth, statename.ValueWest, statename.ValueNorth, statename.ValueEast}

// facingCardinal is the cardinal_direction of a horizontal facing.
func facingCardinal(f uint8) string {
	switch f {
	case 2:
		return statename.ValueNorth
	case 3:
		return statename.ValueSouth
	case 4:
		return statename.ValueWest
	}
	return statename.ValueEast
}

// flowerBedFeature places one flower bed block (leaf litter, wildflowers)
// with a random amount (growth 0-3) and direction, into air on a
// dirt-tagged block (never sand or leaves): leaf litter, wildflowers and
// pink petals share the flower bed survive rule in BDS. Growth and
// direction are drawn before the checks, so a failed spot still uses two
// draws.
type flowerBedFeature struct {
	states [4][4]uint32 // [growth][cardinal direction]
	// anyGround is set for leaf litter, which lies on any full block (sand,
	// a log); the others need soil.
	anyGround bool
}

func (o *Overworld) newFlowerBed(name string) *flowerBedFeature {
	f := &flowerBedFeature{anyGround: name == blockname.LeafLitter}
	def, _ := o.reg.Default(name)
	for g := range 4 {
		for d := range 4 {
			id, ok := o.reg.Lookup(name, map[string]any{statename.Growth: int32(g), statename.CardinalDirection: cardinalNames[d]})
			if !ok {
				id = def
			}
			f.states[g][d] = id
		}
	}
	return f
}

func (f *flowerBedFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	g := r.IntN(4)
	d := r.IntN(4)
	if b, ok := w.block(x, y, z); !ok || b != w.o.ids.air {
		return blockPos{}, false
	}
	below, _ := w.block(x, y-1, z)
	if f.anyGround && !w.o.fullBlock(below) || !f.anyGround && !w.o.onSoil(w, x, y, z) {
		return blockPos{}, false
	}
	w.set(x, y, z, f.states[g][d])
	return blockPos{x, y, z}, true
}

// holdsPlant reports whether a mushroom stands on a block: a solid one that
// fully blocks light, so not on leaves.
// VERIFY: BDS reads a support flag per block.
func (o *Overworld) holdsPlant(b uint32) bool {
	return o.solidMaterial(b) && o.reg.LightDampening(b) >= 15
}

// mushroomFeature makes up to count tries around the origin; each puts the
// mushroom into air above a block that holds it, in the dark: on soil or on
// a plain log it always grows (VERIFY: the soil list was not read; taken to
// be mycelium and podzol), elsewhere the spot and twelve spots around it
// must be covered from the sky.
type mushroomFeature struct {
	// block is the mushroom block state placed.
	block uint32
	// count is the number of tries.
	count int
	// soil are the blocks a mushroom grows on with no further check.
	soil []uint32
	// logs are the block names of the plain logs (any axis; not stripped
	// logs or wood) a mushroom grows on with no cover or support check,
	// like soil.
	logs []string
}

func (f *mushroomFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	px, py, pz := x, y, z
	for range f.count {
		f.try(w, px, py, pz)
		dz := int32(r.Uint32() & 7)
		dz -= int32(r.Uint32() & 7)
		dy := int32(r.Uint32() & 3)
		dy -= int32(r.Uint32() & 3)
		dx := int32(r.Uint32() & 7)
		dx -= int32(r.Uint32() & 7)
		px, py, pz = x+dx, y+dy, z+dz
	}
	return blockPos{x, y, z}, true
}

// mushroomCover are the spots that must be covered, around the mushroom.
func mushroomCover() [13][2]int32 {
	return [13][2]int32{{0, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {-1, -1}, {1, 1}, {-1, 1}, {0, -2}, {2, 0}, {0, 2}, {-2, 0}}
}

func (f *mushroomFeature) try(w *featureWorld, x, y, z int32) {
	if b, ok := w.block(x, y, z); !ok || b != w.o.ids.air {
		return
	}
	below, ok := w.block(x, y-1, z)
	if !ok || below == w.o.ids.air {
		return
	}
	if !inList(f.soil, below) && !slices.Contains(f.logs, w.o.blockName(below)) {
		for _, c := range mushroomCover() {
			if !covered(w, x+c[0], y, z+c[1]) {
				return
			}
		}
		if !w.o.holdsPlant(below) {
			return
		}
	}
	w.set(x, y, z, f.block)
}

// covered reports whether a spot is out of the sky: below the
// column's height map, or with a block that is not fully translucent
// within ten blocks above.
// VERIFY: BDS takes the height map from a chunk its region returns without
// a position; reading the spot's own column matches 12 of 14 mushrooms in
// the dappled forest test area, the decorated chunk's column fewer.
func covered(w *featureWorld, x, y, z int32) bool {
	if y < w.heightmap(x, z) {
		return true
	}
	for k := int32(1); k <= 10; k++ {
		if b, ok := w.block(x, y+k, z); ok && w.o.reg.Translucency(b) < 1 {
			return true
		}
	}
	return false
}

// horizontalDecoration is minecraft:horizontal_tree_decoration_feature: a
// block (a shelf mushroom) on a random side of a log, facing away from it.
type horizontalDecoration struct {
	name          string
	states        [4][2]uint32 // [facing-2][growth]
	barkSideOnly  bool
	allowAdjacent bool
}

// rawHorizontalDecoration is the JSON of a minecraft:horizontal_tree_decoration_feature.
type rawHorizontalDecoration struct {
	Block         biome.Block `json:"places_block"`
	BarkSideOnly  bool        `json:"bark_side_only"`
	AllowAdjacent bool        `json:"allow_adjacent"`
}

func (o *Overworld) parseHorizontalDecoration(raw json.RawMessage) (placer, error) {
	var r rawHorizontalDecoration
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	def, ok := o.lookupBlock(r.Block)
	if !ok {
		return nil, fmt.Errorf("decoration block %s missing", r.Block.Name)
	}
	s, _ := o.reg.State(def)
	_, hasDir := s.Props[statename.CardinalDirection]
	_, hasGrowth := s.Props[statename.Growth]
	if !hasDir || !hasGrowth {
		// BDS logs the missing state and places nothing.
		return &horizontalDecoration{}, nil
	}
	f := &horizontalDecoration{name: s.Name, barkSideOnly: r.BarkSideOnly, allowAdjacent: r.AllowAdjacent}
	for i := range 4 {
		for g := range 2 {
			id, ok := o.reg.Lookup(s.Name, map[string]any{statename.CardinalDirection: facingCardinal(uint8(i + 2)), statename.Growth: int32(g)})
			if !ok {
				id = def
			}
			f.states[i][g] = id
		}
	}
	return f, nil
}

func (f *horizontalDecoration) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	if f.name == "" {
		return blockPos{}, false
	}
	face := uint8(r.IntN(4) + 2)
	dx, dz := facingStep(face)
	tx, tz := x+dx, z+dz
	tb, ok := w.block(tx, y, tz)
	empty := ok && tb == w.o.ids.air
	alone := true
	if !f.allowAdjacent {
		for _, p := range [10][3]int32{
			{x, y, z - 1}, {x + 1, y, z}, {x, y, z + 1}, {x - 1, y, z},
			{tx, y + 1, tz}, {tx, y - 1, tz}, {tx, y, tz - 1}, {tx, y, tz + 1}, {tx - 1, y, tz}, {tx + 1, y, tz},
		} {
			if b, ok := w.block(p[0], p[1], p[2]); ok && w.o.blockName(b) == f.name {
				alone = false
				break
			}
		}
	}
	side := true
	if f.barkSideOnly {
		lb, _ := w.block(x, y, z)
		s, _ := w.o.reg.State(lb)
		axis, ok := s.Props[statename.PillarAxis].(string)
		if !ok {
			return blockPos{}, false
		}
		if (face == 4 || face == 5) && axis == "x" {
			return blockPos{}, false
		}
		side = !(axis == "z" && (face == 2 || face == 3))
	}
	if !side || !alone || !empty {
		return blockPos{}, false
	}
	g := r.IntN(2)
	w.set(tx, y, tz, f.states[face-2][g])
	return blockPos{tx, y, tz}, true
}

// Flowers and sweet berry bushes, written from BDS 1.26.52:
// LegacyFlowerFeature (minecraft:legacy:*_flower_feature; place,
// flower choice), the meadow flower feature
// and CentralSpikedFeature (sweet_berry_bush_feature;).
// Each makes one try in new worlds (picks the
// count by base game version, as for mushrooms).

type flowerKind uint8

const (
	flowersFlowerForest flowerKind = iota
	flowersForest
	flowersOverworld
	flowersPlains
	flowersSwamp
)

// legacyFlowerFeature picks one flower for the call, then makes count tries
// around the origin, which must be air.
type legacyFlowerFeature struct {
	kind  flowerKind
	count int
	// forest is the flower forest list in BDS's flower type order; the
	// other kinds use the named fields.
	forest                                       [11]uint32
	poppy, dandelion, lily, orchid, bluet, daisy uint32
	cornflower                                   uint32
	tulips                                       [4]uint32
}

func (o *Overworld) newLegacyFlower(kind flowerKind, id func(string) uint32) *legacyFlowerFeature {
	f := &legacyFlowerFeature{kind: kind, count: 1,
		poppy: id(blockname.Poppy), dandelion: id(blockname.Dandelion), lily: id(blockname.LilyOfTheValley),
		orchid: id(blockname.BlueOrchid), bluet: id(blockname.AzureBluet), daisy: id(blockname.OxeyeDaisy),
		cornflower: id(blockname.Cornflower)}
	for i, t := range []string{"red", "orange", "white", "pink"} {
		f.tulips[i] = id("minecraft:" + t + "_tulip")
	}
	f.forest = [11]uint32{f.poppy, f.orchid, id(blockname.Allium), f.bluet, f.tulips[0], f.tulips[1], f.tulips[2],
		f.tulips[3], f.daisy, f.cornflower, f.lily}
	return f
}

// flowerNoise is the one-octave simplex noise (seed 2345) the flower
// features build for themselves; it is the same noise as the frozen-ocean
// temperature's second noise.
func (o *Overworld) flowerNoise(x, z float32) float32 {
	n := o.surfNoise.frozenB
	return n.Sum2(x, z) * n.Scale
}

// noiseIndex maps a noise value in about [-1, 1] to an index below n.
func noiseIndex(v float32, max float32, n int) int {
	t := (v + 1) * 0.5
	if t > max {
		t = max
	}
	return int(float32(math.Max(float64(t), 0)) * float32(n))
}

func (f *legacyFlowerFeature) pick(w *featureWorld, x, z int32, r *rand.MT) uint32 {
	switch f.kind {
	case flowersFlowerForest:
		b := f.forest[noiseIndex(w.o.flowerNoise(float32(x)/48, float32(z)/48), math.Float32frombits(0x3F7FF972), len(f.forest))]
		if b == f.orchid {
			return f.poppy
		}
		return b
	case flowersForest:
		if nextBool(r) {
			return f.lily
		}
		return f.dandelion
	case flowersPlains:
		if w.o.flowerNoise(float32(x)/200, float32(z)/200) < -0.8 {
			return f.tulips[r.IntN(4)]
		}
		if r.IntN(4) == 0 {
			return f.dandelion
		}
		switch r.IntN(4) {
		case 0:
			return f.poppy
		case 1:
			return f.bluet
		case 2:
			return f.daisy
		}
		return f.cornflower
	case flowersSwamp:
		return f.orchid
	}
	if r.IntN(3) == 0 {
		return f.dandelion
	}
	return f.poppy
}

func (f *legacyFlowerFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	if b, ok := w.block(x, y, z); !ok || b != w.o.ids.air {
		return blockPos{}, false
	}
	flower := f.pick(w, x, z, r)
	px, py, pz := x, y, z
	for range f.count {
		if b, ok := w.block(px, py, pz); ok && b == w.o.ids.air && w.o.onSoil(w, px, py, pz) {
			w.set(px, py, pz, flower)
		}
		dz := int32(r.Uint32() & 7)
		dz -= int32(r.Uint32() & 7)
		dy := int32(r.Uint32() & 3)
		dy -= int32(r.Uint32() & 3)
		dx := int32(r.Uint32() & 7)
		dx -= int32(r.Uint32() & 7)
		px, py, pz = x+dx, y+dy, z+dz
	}
	return blockPos{x, y, z}, true
}

// onSoil reports whether a plant that grows on dirt may stand here (the
// flowers' canSurvive): a dirt-tagged block below.
func (o *Overworld) onSoil(w *featureWorld, x, y, z int32) bool {
	below, ok := w.block(x, y-1, z)
	return ok && o.hasBlockTag(below, blocks.TagDirt)
}

// meadowFlowerFeature places one plant chosen by noise alone: how many
// candidates, which ones, and which candidate. It always
// reports failure, as BDS does.
type meadowFlowerFeature struct {
	blocks [8]uint32
}

func (f *meadowFlowerFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	const scale = 0.0005
	fx, fz := float32(x), float32(z)
	v := (w.o.flowerNoise(fx*scale, fz*scale) + 1) * 0.5
	n := 1
	switch {
	case v > 1:
		n = 4
	case v >= 0:
		n = int(v*3 + 1)
	}
	var picks [4]uint32
	for i := range n {
		t := w.o.flowerNoise(float32(x+234349*int32(i))*scale, fz*scale)
		picks[i] = f.blocks[noiseIndex(t, math.Float32frombits(0x3F7FFFFE), 8)]
	}
	k := 0
	if n != 1 {
		k = noiseIndex(w.o.flowerNoise(fx*0.1, fz*0.1), math.Float32frombits(0x3F7FFFFE), n)
	}
	if w.o.onSoil(w, x, y, z) {
		// Only the lower half of tall grass is picked here, and it does not stay
		// without the upper one: BDS leaves the spot empty.
		if b, ok := w.block(x, y, z); ok && b == w.o.ids.air && w.o.blockName(picks[k]) != blockname.TallGrass {
			w.set(x, y, z, picks[k])
		}
	}
	return blockPos{}, false
}

// sweetBerryFeature is CentralSpikedFeature with sweet berry bushes: count
// tries, each into air on grass, at a random growth.
type sweetBerryFeature struct {
	growth [8]uint32
	grass  uint32
	count  int
}

func (o *Overworld) newSweetBerry() *sweetBerryFeature {
	f := &sweetBerryFeature{count: 1}
	f.grass, _ = o.reg.Default(blockname.GrassBlock)
	def, _ := o.reg.Default(blockname.SweetBerryBush)
	for g := range 8 {
		id, ok := o.reg.Lookup(blockname.SweetBerryBush, map[string]any{statename.Growth: int32(g)})
		if !ok {
			id = def
		}
		f.growth[g] = id
	}
	return f
}

func (f *sweetBerryFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	px, py, pz := x, y, z
	for range f.count {
		if b, ok := w.block(px, py, pz); ok && b == w.o.ids.air {
			if below, ok := w.block(px, py-1, pz); ok && below == f.grass {
				w.set(px, py, pz, f.growth[r.IntN(8)])
			}
		}
		dx := int32(r.Uint32() & 7)
		dx -= int32(r.Uint32() & 7)
		dz := int32(r.Uint32() & 7)
		dz -= int32(r.Uint32() & 7)
		dy := int32(r.Uint32() & 3)
		dy -= int32(r.Uint32() & 3)
		px, py, pz = x+dx, y+dy, z+dz
	}
	return blockPos{x, y, z}, true
}
