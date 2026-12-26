package overworld

import (
	"fmt"
	"math"

	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// LiveWorld is a running world a feature is placed into outside of generation, as BDS places
// a tree when a sapling grows. Blocks are state indices in the generator's registry. Block's
// ok is false where the world has no loaded chunk; the feature treats it as BDS treats an
// unloaded block.
type LiveWorld interface {
	// Block returns the block at a position.
	Block(x, y, z int32) (state uint32, ok bool)
	// Biome returns the biome ID at a position.
	Biome(x, y, z int32) (id uint32, ok bool)
	// Height is the y above the column's highest fully opaque block.
	Height(x, z int32) int32
}

// PlacedBlock is one block a feature placed into a live world.
type PlacedBlock struct {
	X, Y, Z int32
	Block   uint32
	// Waterlogged is set when the block also holds source water in its
	// liquid layer.
	Waterlogged bool
}

// Placed is what a feature placed into a live world, in placement order: blocks (a position
// may appear more than once; the last write wins), block entities, pending block ticks and, of a
// structure, mobs.
type Placed struct {
	Blocks   []PlacedBlock
	Entities []structure.BlockEntity
	Ticks    []Tick
	Mobs     []structure.EntitySpawn
}

// PlaceFeature places the feature id ("minecraft:" may be left out) at (x, y, z) into a live
// world, drawing from r, and returns what it placed and whether the feature reports success.
// Nothing is written to w: the caller applies Placed. A failed feature may still have placed
// blocks, as BDS's do into the level; BDS keeps them. The feature sees w plus its own writes,
// and nothing of generation (no chunk overlays). An unknown feature
// places nothing. It may be called from many goroutines at once with different worlds.
func (o *Overworld) PlaceFeature(id string, x, y, z int32, r *rand.MT, w LiveWorld) (p Placed, ok bool) {
	if w == nil || r == nil || o.features == nil {
		return Placed{}, false
	}
	feat, found := o.features.get(fullID(id))
	if !found {
		return Placed{}, false
	}
	return o.placeLive(id, x, y, z, w, func(fw *featureWorld) bool {
		_, ok := feat.place(fw, x, y, z, r)
		return ok
	})
}

// PlaceFeatureRule runs the feature rule id ("minecraft:" may be left out) once for the chunk
// at (cx, cz) of a live world, as BDS's /place featurerule does: the rule's chance, iterations
// and positions apply, its biome filter does not. The rule draws from the world's seed and
// its own name, so the same chunk gets the same positions every time. ok reports whether any
// feature was placed. As with [Overworld.PlaceFeature] nothing is written to w, and an
// unknown rule places nothing.
func (o *Overworld) PlaceFeatureRule(id string, cx, cz int32, w LiveWorld) (p Placed, ok bool) {
	r := o.liveRule(id)
	if w == nil || r == nil {
		return Placed{}, false
	}
	return o.placeLive(id, cx<<4, 0, cz<<4, w, func(fw *featureWorld) bool {
		seed := ruleSeed(uint32(o.seed), r.hash) //nolint:gosec // BDS mixes the seed's low half
		fw.origin = [3]int32{cx << 4, 0, cz << 4}
		fw.biomeSource = false
		fw.featSeed = seed
		fw.pop = rand.NewMT(seed)
		var feat rand.MT
		var world [3]int32
		return o.runRule(fw, r, rand.NewMT(seed), &feat, &world, true, 0)
	})
}

// HasFeature reports whether [Overworld.PlaceFeature] knows the feature id.
func (o *Overworld) HasFeature(id string) bool {
	if o.features == nil {
		return false
	}
	_, ok := o.features.get(fullID(id))
	return ok
}

// HasFeatureRule reports whether [Overworld.PlaceFeatureRule] knows the rule id.
func (o *Overworld) HasFeatureRule(id string) bool { return o.liveRule(id) != nil }

// liveRule is the loaded rule id whose feature can be built, nil for none.
func (o *Overworld) liveRule(id string) *featureRule {
	if o.rules == nil {
		return nil
	}
	r := o.rules.byID[fullID(id)]
	if r == nil || r.drawOnly {
		return nil
	}
	return r
}

// placeLive runs place on a feature world over the live world w, around (x, y, z), and returns
// what it placed. A panic in it is logged under id and counts as a failure.
func (o *Overworld) placeLive(id string, x, y, z int32, w LiveWorld, place func(fw *featureWorld) bool) (p Placed, ok bool) {
	fw := &featureWorld{o: o, ox: x >> 4, oz: z >> 4, lastX: math.MaxInt32, live: w, biomeSource: true,
		overlay: map[[2]int32]*overlayChunk{}}
	defer fw.release()
	defer func() {
		if rec := recover(); rec != nil {
			ok = false
			if c := o.opts.cfg; c != nil && c.Logger != nil {
				c.Logger.Error("worldgen: live feature panicked", "feature", id, "panic", fmt.Sprint(rec), "x", x, "y", y, "z", z)
			}
		}
		p = fw.placed
	}()
	return fw.placed, place(fw)
}
