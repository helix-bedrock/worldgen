package overworld

import (
	"encoding/binary"
	"maps"
	"slices"

	"github.com/helix-bedrock/worldgen/internal/packed"
	"github.com/helix-bedrock/worldgen/structure"
)

// PackedChunk is an undecorated chunk stored compactly for TerrainCache and
// Decorate's neighbour reads. A sub-chunk (16x16x16) of one block, such as
// the air above the terrain, is just that block; any other holds a palette
// and one to eight bits per block, or two bytes in the rare case of more than
// 256 states. A typical chunk takes about a tenth of a
// Chunk's memory, and a read is still two array lookups. It is immutable once made, so it may be
// read from many goroutines.
type PackedChunk struct {
	subs [Height / subChunkHeight]packed.Sub
	// biomes are shared by the chunk's stages: features do not change them.
	biomes *[Height / subChunkHeight]packed.Sub
	// biomeList holds the distinct biomes in BDS's order (see chunkBiomes).
	biomeList []uint32
	// water and blockEntities are those of structures placed in the
	// terrain; nil for plain terrain.
	water         *packedWater
	blockEntities []structure.BlockEntity
	// entities are the mobs structures placed in the chunk.
	entities []structure.EntitySpawn
	// ground is the chunk's (see Chunk).
	ground *groundHeights
	// ticks are the tickCount pending fluid ticks of the terrain still on their
	// block, packed (see packTicks) in their order: the block of each is the
	// one at its spot, and tickX, tickZ are the world block coordinates of the
	// chunk's corner. Generated terrain holds thousands of fluid ticks per
	// chunk, most of them right beside the one before.
	ticks        []byte
	tickCount    int
	tickX, tickZ int32
	// wideTicks holds the ticks instead when one is outside the chunk or has a
	// negative delay.
	wideTicks []Tick
	// base is, for a chunk staged for a decoration phase, the chunk before
	// any feature ran (see stageChunk); nil when this is that chunk.
	base *PackedChunk
	// terrain is, for a chunk with structures placed (villages), the same
	// chunk without them: BDS's height map is fixed before structures.
	terrain *PackedChunk
}

// packedWater is a chunk's Water by sub-chunk, nil where nothing holds any. A decoration stage
// shares what it did not change.
type packedWater [Height / subChunkHeight]*[subChunkBlocks / 64]uint64

// has reports whether the block at Chunk index i holds water.
func (w *packedWater) has(i int) bool {
	if w == nil {
		return false
	}
	sub := w[i>>subChunkShift]
	return sub != nil && sub[i>>6&(subChunkBlocks/64-1)]&(1<<(i&63)) != 0
}

// packWater packs a chunk's Water, sharing the sub-chunks that are as in base; nil if dry.
func packWater(src *[Height * 16 * 16 / 64]uint64, base *packedWater) *packedWater {
	var out packedWater
	wet, same := false, base != nil
	for s := range out {
		bits := (*[subChunkBlocks / 64]uint64)(src[s<<(subChunkShift-6):])
		if base != nil && base[s] != nil && *base[s] == *bits {
			out[s], wet = base[s], true
			continue
		}
		if *bits != ([subChunkBlocks / 64]uint64{}) {
			own := *bits
			out[s], wet, same = &own, true, false
		} else if base != nil && base[s] != nil {
			same = false
		}
	}
	switch {
	case !wet:
		return nil
	case same:
		return base
	}
	return &out
}

// unpack writes the water back into dst.
func (w *packedWater) unpack(dst *[Height * 16 * 16 / 64]uint64) {
	clear(dst[:])
	if w == nil {
		return
	}
	for s, bits := range w {
		if bits != nil {
			copy(dst[s<<(subChunkShift-6):], bits[:])
		}
	}
}

// at returns the state at Chunk index i.
func (p *PackedChunk) at(i int) uint32 {
	return uint32(p.subs[i>>subChunkShift].At(i))
}

// Block returns the state index at local (x, z) and world y.
func (p *PackedChunk) Block(x, y, z int) uint32 {
	return p.at((y-MinY)<<8 | z<<4 | x)
}

// Biome returns the biome ID at local (x, z) and world y.
func (p *PackedChunk) Biome(x, y, z int) uint32 {
	i := (y-MinY)<<8 | z<<4 | x
	return uint32(p.biomes[i>>subChunkShift].At(i))
}

// Pack returns a compact copy of c, with its water bits and block entities
// when it has any.
func Pack(c *Chunk) *PackedChunk {
	p := &PackedChunk{biomeList: chunkBiomes(c), biomes: new([Height / subChunkHeight]packed.Sub), water: packWater(&c.Water, nil), ground: c.ground}
	if len(c.BlockEntities) > 0 {
		p.blockEntities = append([]structure.BlockEntity(nil), c.BlockEntities...)
	}
	if len(c.Entities) > 0 {
		p.entities = append([]structure.EntitySpawn(nil), c.Entities...)
	}
	p.packTicks(c)
	packed.Pack(p.subs[:], c.Blocks[:])
	packed.Pack(p.biomes[:], c.Biomes[:])
	return p
}

// Unpack writes the chunk back into c.
func (p *PackedChunk) Unpack(c *Chunk) {
	p.water.unpack(&c.Water)
	c.BlockEntities = c.BlockEntities[:0]
	c.Entities = append(c.Entities[:0], p.entities...)
	c.Ticks = append(c.Ticks[:0], p.wideTicks...)
	c.Ticks = slices.Grow(c.Ticks, p.tickCount)
	r := deltaReader{b: p.ticks}
	for range p.tickCount {
		i, delay := r.next()
		c.Ticks = append(c.Ticks, Tick{
			X: p.tickX + int32(i&15), Y: int32(i>>8) + MinY, Z: p.tickZ + int32(i>>4&15),
			Block: p.at(int(i)), Delay: int32(delay), //nolint:gosec // written from an int32
		})
	}
	for _, be := range p.blockEntities {
		// Each chunk gets its own data: servers fill chests in it.
		be.Data = maps.Clone(be.Data)
		c.BlockEntities = append(c.BlockEntities, be)
	}
	packed.Unpack(p.subs[:], c.Blocks[:])
	packed.Unpack(p.biomes[:], c.Biomes[:])
}

// appendDelta appends a Chunk index i with a value v to a list whose last entry
// was at with last: the step from it as a varint with a low bit saying that the
// value is another one, which then follows. Neighbours with the same value,
// which most fluid ticks and feature blocks are, take a byte or two.
func appendDelta(b []byte, i, v uint32, at, last *uint32) []byte {
	step := int32(i) - int32(*at)              //nolint:gosec // Chunk indices are small
	head := uint64(uint32(step<<1 ^ step>>31)) //nolint:gosec // zigzag, as raw bits
	if v == *last {
		b = binary.AppendUvarint(b, head<<1)
	} else {
		b = binary.AppendUvarint(binary.AppendUvarint(b, head<<1|1), uint64(v))
	}
	*at, *last = i, v
	return b
}

// deltaReader reads what appendDelta wrote, starting from index 0 and value 0.
type deltaReader struct {
	b     []byte
	i     uint32
	value uint32
}

// next returns the next index and value.
func (r *deltaReader) next() (i, v uint32) {
	head := r.uvarint()
	z := head >> 1
	r.i += z>>1 ^ -(z & 1)
	if head&1 != 0 {
		r.value = r.uvarint()
	}
	return r.i, r.value
}

// uvarint reads a varint of at most 32 bits.
func (r *deltaReader) uvarint() uint32 {
	var x uint32
	for k, c := range r.b {
		x |= uint32(c&0x7f) << (7 * k)
		if c < 0x80 {
			r.b = r.b[k+1:]
			return x
		}
	}
	r.b = nil
	return x
}

// packTicks keeps c's pending ticks whose block is still in place; a carver or
// structure that replaced the fluid made its tick one that would never run.
// They are packed (see appendDelta) when all are inside the chunk, and kept
// whole otherwise.
func (p *PackedChunk) packTicks(c *Chunk) {
	live, fits := 0, true
	for _, t := range c.Ticks {
		if c.Block(int(t.X&15), int(t.Y), int(t.Z&15)) != t.Block {
			continue
		}
		if live == 0 {
			p.tickX, p.tickZ = t.X&^15, t.Z&^15
		}
		live++
		if t.X&^15 != p.tickX || t.Z&^15 != p.tickZ || t.Y < MinY || t.Y >= MinY+Height || t.Delay < 0 {
			fits = false
		}
	}
	if live == 0 {
		p.tickX, p.tickZ = 0, 0
		return
	}
	if !fits {
		p.tickX, p.tickZ = 0, 0
		p.wideTicks = make([]Tick, 0, live)
		for _, t := range c.Ticks {
			if c.Block(int(t.X&15), int(t.Y), int(t.Z&15)) == t.Block {
				p.wideTicks = append(p.wideTicks, t)
			}
		}
		return
	}
	p.tickCount = live
	var at, last uint32
	list := make([]byte, 0, 2*live)
	for _, t := range c.Ticks {
		if c.Block(int(t.X&15), int(t.Y), int(t.Z&15)) == t.Block {
			i := (int(t.Y)-MinY)<<8 | int(t.Z&15)<<4 | int(t.X&15)
			list = appendDelta(list, uint32(i), uint32(t.Delay), &at, &last) //nolint:gosec // index and delay checked above
		}
	}
	p.ticks = append([]byte(nil), list...)
}
