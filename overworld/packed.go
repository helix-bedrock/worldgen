package overworld

import (
	"maps"

	"github.com/helix-bedrock/worldgen/structure"
)

// PackedChunk is an undecorated chunk stored compactly for TerrainCache and
// Decorate's neighbour reads. A sub-chunk (16x16x16) of one block, such as
// the air above the terrain, is just that block; any other holds a palette
// and half a byte per block (up to 16 states), one byte, or two bytes in the
// rare case of more than 256 states. A typical chunk takes about a tenth of a
// Chunk's memory, and a read is still two array lookups. It is immutable once made, so it may be
// read from many goroutines.
type PackedChunk struct {
	subs   [Height / subChunkHeight]packedSub
	biomes [Height / subChunkHeight]packedSub
	// biomeList holds the distinct biomes in BDS's order (see chunkBiomes).
	biomeList []uint32
	// water and blockEntities are those of structures placed in the
	// terrain; nil for plain terrain.
	water         []uint64
	blockEntities []structure.BlockEntity
	// entities are the mobs structures placed in the chunk.
	entities []structure.EntitySpawn
	// ticks are the terrain's pending fluid ticks still on their block, packed
	// (see packedTick) in their order: the block of each is the one at its
	// spot, and tickX, tickZ are the world block coordinates of the chunk's
	// corner. Generated terrain holds thousands of fluid ticks per chunk, so
	// this takes 4 bytes a tick instead of a Tick's 20.
	ticks        []packedTick
	tickX, tickZ int32
	// wideTicks holds the ticks instead when one does not fit a packedTick:
	// outside the chunk, or with a delay of 1<<15 ticks or more.
	wideTicks []Tick
	// base is, for a chunk staged for a decoration phase, the chunk before
	// any feature ran (see stageChunk); nil when this is that chunk.
	base *PackedChunk
	// terrain is, for a chunk with structures placed (villages), the same
	// chunk without them: BDS's height map is fixed before structures.
	terrain *PackedChunk
}

type packedSub struct {
	one     uint16 // the block, when the sub-chunk is a single block
	palette []uint16
	idx     []uint8  // palette index per block, two a byte (low nibble first) when it is half a sub-chunk long; nil if single or wide
	wide    []uint16 // states per block, when the palette is over 256
}

// at returns the state at Chunk index i.
func (p *PackedChunk) at(i int) uint32 {
	return uint32(p.subs[i>>subChunkShift].at(i))
}

// Block returns the state index at local (x, z) and world y.
func (p *PackedChunk) Block(x, y, z int) uint32 {
	return p.at((y-MinY)<<8 | z<<4 | x)
}

// Biome returns the biome ID at local (x, z) and world y.
func (p *PackedChunk) Biome(x, y, z int) uint32 {
	i := (y-MinY)<<8 | z<<4 | x
	return uint32(p.biomes[i>>subChunkShift].at(i))
}

// at returns the value at Chunk index i of a sub-chunk.
func (s *packedSub) at(i int) uint16 {
	if len(s.idx) == subChunkBlocks/2 {
		i &= subChunkBlocks - 1
		return s.palette[s.idx[i>>1]>>(i&1<<2)&15]
	}
	if s.idx != nil {
		return s.palette[s.idx[i&(subChunkBlocks-1)]]
	}
	if s.wide != nil {
		return s.wide[i&(subChunkBlocks-1)]
	}
	return s.one
}

// Pack returns a compact copy of c, with its water bits and block entities
// when it has any.
func Pack(c *Chunk) *PackedChunk {
	p := &PackedChunk{biomeList: chunkBiomes(c)}
	for _, w := range c.Water {
		if w != 0 {
			p.water = append([]uint64(nil), c.Water[:]...)
			break
		}
	}
	if len(c.BlockEntities) > 0 {
		p.blockEntities = append([]structure.BlockEntity(nil), c.BlockEntities...)
	}
	if len(c.Entities) > 0 {
		p.entities = append([]structure.EntitySpawn(nil), c.Entities...)
	}
	p.packTicks(c)
	packSubs(&p.subs, c.Blocks[:])
	packSubs(&p.biomes, c.Biomes[:])
	return p
}

// packSubs packs src (Chunk index order) into one packedSub per sub-chunk.
// bytePaletteSize is the most states a sub-chunk palette indexed by one byte
// can hold.
const bytePaletteSize = 256

func packSubs(subs *[Height / subChunkHeight]packedSub, src []uint16) {
	var pal [bytePaletteSize]uint16
	var scratch [subChunkBlocks]uint8
	for s := range subs {
		vals := src[s<<subChunkShift : (s+1)<<subChunkShift]
		subs[s] = packedSub{}
		n := paletteOf(vals, &pal, &scratch)
		switch {
		case n == 1:
			subs[s].one = vals[0]
		case n > bytePaletteSize:
			subs[s].wide = append([]uint16(nil), vals...)
		case n <= nibblePaletteSize:
			subs[s].palette = append([]uint16(nil), pal[:n]...)
			idx := make([]uint8, subChunkBlocks/2)
			for j := range idx {
				idx[j] = scratch[2*j] | scratch[2*j+1]<<4
			}
			subs[s].idx = idx
		default:
			subs[s].palette = append([]uint16(nil), pal[:n]...)
			subs[s].idx = append([]uint8(nil), scratch[:]...)
		}
	}
}

// nibblePaletteSize is the most states a sub-chunk palette indexed by four
// bits can hold. Most sub-chunks of terrain hold no more (stone, deepslate,
// ores, dirt, gravel, air, water), so their indices take half the memory.
const nibblePaletteSize = 16

// paletteOf fills pal with the distinct values of vals in order of first
// appearance and idx with each value's palette index, and returns how many
// there are. Past bytePaletteSize it stops and returns bytePaletteSize+1.
func paletteOf(vals []uint16, pal *[bytePaletteSize]uint16, idx *[subChunkBlocks]uint8) int {
	pal[0] = vals[0]
	n, last, lastIdx := 1, vals[0], uint8(0)
	for j, b := range vals {
		if b != last {
			k := 0
			for k < n && pal[k] != b {
				k++
			}
			if k == n {
				if n == len(pal) {
					return bytePaletteSize + 1
				}
				pal[n] = b
				n++
			}
			last, lastIdx = b, uint8(k) //nolint:gosec // k < bytePaletteSize
		}
		idx[j] = lastIdx
	}
	return n
}

// unpackSubs writes packed sub-chunks back into dst (Chunk index order).
func unpackSubs(subs *[Height / subChunkHeight]packedSub, dst []uint16) {
	for s := range subs {
		sub := &subs[s]
		d := dst[s<<subChunkShift : (s+1)<<subChunkShift]
		switch {
		case len(sub.idx) == subChunkBlocks/2:
			for j, k := range sub.idx {
				d[2*j], d[2*j+1] = sub.palette[k&15], sub.palette[k>>4]
			}
		case sub.idx != nil:
			for j, k := range sub.idx {
				d[j] = sub.palette[k]
			}
		case sub.wide != nil:
			copy(d, sub.wide)
		default:
			b := sub.one
			for j := range d {
				d[j] = b
			}
		}
	}
}

// Unpack writes the chunk back into c.
func (p *PackedChunk) Unpack(c *Chunk) {
	clear(c.Water[:])
	copy(c.Water[:], p.water)
	c.BlockEntities = c.BlockEntities[:0]
	c.Entities = append(c.Entities[:0], p.entities...)
	c.Ticks = append(c.Ticks[:0], p.wideTicks...)
	for _, t := range p.ticks {
		i := int(t & packedTickIndex)
		c.Ticks = append(c.Ticks, Tick{
			X: p.tickX + int32(i&15), Y: int32(i>>8 + MinY), Z: p.tickZ + int32(i>>4&15),
			Block: p.at(i), Delay: int32(t >> packedTickDelayShift),
		})
	}
	for _, be := range p.blockEntities {
		// Each chunk gets its own data: servers fill chests in it.
		be.Data = maps.Clone(be.Data)
		c.BlockEntities = append(c.BlockEntities, be)
	}
	unpackSubs(&p.subs, c.Blocks[:])
	unpackSubs(&p.biomes, c.Biomes[:])
}

// packedTick is a pending tick inside a PackedChunk: the Chunk index of its
// block in the low packedTickDelayShift bits and its delay above them.
type packedTick uint32

const (
	// packedTickDelayShift is where a packedTick's delay starts; the Chunk
	// index (under 16*16*Height = 98,304) fits below it.
	packedTickDelayShift = 17
	// packedTickIndex masks a packedTick's Chunk index.
	packedTickIndex = 1<<packedTickDelayShift - 1
	// packedTickMaxDelay is the longest delay a packedTick holds.
	packedTickMaxDelay = 1<<(32-packedTickDelayShift) - 1
)

// packTicks keeps c's pending ticks whose block is still in place; a carver or
// structure that replaced the fluid made its tick one that would never run.
// They are packed when all fit a packedTick, and kept whole otherwise.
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
		if t.X&^15 != p.tickX || t.Z&^15 != p.tickZ || t.Y < MinY || t.Y >= MinY+Height || t.Delay < 0 || t.Delay > packedTickMaxDelay {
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
	p.ticks = make([]packedTick, 0, live)
	for _, t := range c.Ticks {
		if c.Block(int(t.X&15), int(t.Y), int(t.Z&15)) == t.Block {
			i := (int(t.Y)-MinY)<<8 | int(t.Z&15)<<4 | int(t.X&15)
			p.ticks = append(p.ticks, packedTick(i)|packedTick(t.Delay)<<packedTickDelayShift) //nolint:gosec // index and delay checked above
		}
	}
}
