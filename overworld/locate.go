package overworld

import "github.com/helix-bedrock/worldgen/biome"

// BiomeAt returns the biome ID the climate picks at a block position, the
// lookup BDS uses for single positions (locate, structure checks): the
// climate is sampled per 4 blocks across, but depth uses the block's own y.
// It may be called from many goroutines at once.
func (o *Overworld) BiomeAt(x, y, z int32) uint32 {
	col := o.sampleColumn(x>>2, z>>2)
	return o.biomeIn(col, float32(y))
}

// biomeIn is the climate's biome in column col at height y, a lookup with no
// previous result: a climate tie goes to the entry the tree search meets
// first (matches BDS's single-position lookup).
func (o *Overworld) biomeIn(col column, y float32) uint32 {
	return o.biomeInHint(col, y, &biome.Hint{})
}

// biomeInHint is biomeIn started from the previous lookup's result in h: of
// two biomes at the same climate distance the previous one wins (matches BDS).
func (o *Overworld) biomeInHint(col column, y float32, h *biome.Hint) uint32 {
	target := [7]int64{col.climate[0], col.climate[1], col.climate[2], col.climate[3],
		quantize(1 - y/128 + col.offset), col.climate[4], 0}
	id, _ := o.biomes.SearchHint(target, h)
	return id
}

// SurfaceBiomeAt returns the biome at the terrain surface of a column: the
// biome picked at depth 0, where the terrain shape puts the ground.
func (o *Overworld) SurfaceBiomeAt(x, z int32) uint32 {
	col := o.sampleColumn(x>>2, z>>2)
	target := [7]int64{col.climate[0], col.climate[1], col.climate[2], col.climate[3], 0, col.climate[4], 0}
	id, _ := o.biomes.Search(target)
	return id
}

// CaveBiomeAt returns the biome deep underground in a column, at depth 0.5
// (where lush caves, dripstone caves and sulfur caves are picked).
func (o *Overworld) CaveBiomeAt(x, z int32) uint32 {
	col := o.sampleColumn(x>>2, z>>2)
	target := [7]int64{col.climate[0], col.climate[1], col.climate[2], col.climate[3], 5000, col.climate[4], 0}
	id, _ := o.biomes.Search(target)
	return id
}

// DeepBiomeAt returns the biome near the bottom of the world in a column, at
// depth 1.1 (where the deep dark is picked).
func (o *Overworld) DeepBiomeAt(x, z int32) uint32 {
	col := o.sampleColumn(x>>2, z>>2)
	target := [7]int64{col.climate[0], col.climate[1], col.climate[2], col.climate[3], 11000, col.climate[4], 0}
	id, _ := o.biomes.Search(target)
	return id
}

// BiomeTags returns the tags of a biome ID, after the Config's SetTags, or
// nil for an unknown ID. Mob spawn rules pick biomes by these tags. The
// slice is shared; callers must not change it. It may be called from many
// goroutines at once.
func (o *Overworld) BiomeTags(id uint32) []string {
	if int(id) < len(o.biomeTags) {
		return o.biomeTags[id]
	}
	return nil
}
