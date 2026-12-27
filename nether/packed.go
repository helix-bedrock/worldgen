package nether

import (
	"maps"
	"slices"

	"github.com/helix-bedrock/worldgen/internal/packed"
	"github.com/helix-bedrock/worldgen/structure"
)

// packedChunk is an undecorated chunk as Cache keeps it: its blocks packed, which take a small
// part of a Chunk's 64 KB. It is immutable once made, so many goroutines may read it.
type packedChunk struct {
	subs          [Height / packed.Height]packed.Sub
	biomes        [16 * 16]uint16
	blockEntities []structure.BlockEntity
	entities      []structure.EntitySpawn
}

// pack returns a compact copy of c, which keeps c's block entities and entities.
func pack(c *Chunk) *packedChunk {
	p := &packedChunk{biomes: c.Biomes, blockEntities: c.BlockEntities, entities: c.Entities}
	packed.Pack(p.subs[:], c.Blocks[:])
	return p
}

// unpack writes the chunk into c, with block entities and entities of its own, data too.
func (p *packedChunk) unpack(c *Chunk) {
	packed.Unpack(p.subs[:], c.Blocks[:])
	c.Biomes = p.biomes
	c.BlockEntities = make([]structure.BlockEntity, len(p.blockEntities))
	for i, be := range p.blockEntities {
		be.Data = maps.Clone(be.Data)
		c.BlockEntities[i] = be
	}
	c.Entities = slices.Clone(p.entities)
}

// biome returns the biome ID at local (x, z).
func (p *packedChunk) biome(x, z int) uint32 { return uint32(p.biomes[z<<4|x]) }
