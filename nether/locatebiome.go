package nether

import "github.com/helix-bedrock/worldgen/structure"

// LocateBiome finds a biome as BDS's /locate biome does in the Nether from block (x, z) (the
// origin's height is not used): the overworld's search (see structure.LocateBiome) over
// the Nether's height, its biomes picked per 4-block column, its surface the floor under
// the roof's first opening. It may take long; it is safe for concurrent use.
func (n *Nether) LocateBiome(biome uint32, x, z int32) (rx, ry, rz int32, ok bool) {
	return structure.LocateBiome(structure.BiomeSearch{
		MinY: 0, MaxY: Height - 1,
		Biome:   func(x, _, z int32) bool { return n.biomes.pick(x>>2, z>>2) == biome },
		Surface: n.locateSurface,
	}, x, z)
}

// locateSurface is the height /locate biome reports in the Nether: in the chunk's terrain
// before caves and features, down from the top through the roof to the first air, then on
// down to the first solid block (or water), one above it.
func (n *Nether) locateSurface(x, z int32) int32 {
	var c Chunk
	n.terrain(x>>4, z>>4, &c)
	lx, lz := int(x&15), int(z&15)
	y := Height - 1
	for ; y >= 0 && c.Block(lx, y, lz) != n.ids.air; y-- {
	}
	for ; y >= 0; y-- {
		if b := c.Block(lx, y, lz); b != n.ids.air && b != n.ids.lava && b != n.ids.flowingLava {
			return int32(y + 1)
		}
	}
	return 0
}
