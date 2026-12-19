package overworld

import "github.com/helix-bedrock/worldgen/structure"

// LocateBiome finds a biome as BDS's /locate biome does from block (x, z) (the origin's
// height is not used): the noise biome on a grid of 64 blocks out to 4000 blocks, then, when
// the biome is not at the surface there, a finer grid of 16 blocks around the hit. It
// returns the spot found: on the surface, or underground for a cave biome. It may take
// long; it is safe for concurrent use.
func (o *Overworld) LocateBiome(biome uint32, x, z int32) (rx, ry, rz int32, ok bool) {
	return structure.LocateBiome(structure.BiomeSearch{
		MinY: MinY, MaxY: MaxY - 1,
		Biome: func(x, y, z int32) bool { return o.BiomeAt(x, y, z) == biome },
		Surface: func(x, z int32) int32 {
			return o.locateSurface(x, z)
		},
	}, x, z)
}

// locateSurface is the height above the column's top block, water counted, in the chunk's
// terrain before features: BDS's /locate biome reports the ground under trees, flowers and
// huge mushrooms.
func (o *Overworld) locateSurface(x, z int32) int32 {
	var c Chunk
	o.GenerateChunk(x>>4, z>>4, &c)
	lx, lz := int(x&15), int(z&15)
	for y := MaxY - 1; y > MinY; y-- {
		if b := c.Block(lx, y, lz); b != o.ids.air || c.Waterlogged(lx, y, lz) {
			return int32(y + 1)
		}
	}
	return MinY
}
