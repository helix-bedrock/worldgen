package overworld

import (
	"encoding/binary"
	"maps"
	"math/bits"
	"slices"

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
	subs [Height / subChunkHeight]packedSub
	// biomes are shared by the chunk's stages: features do not change them.
	biomes *[Height / subChunkHeight]packedSub
	// biomeList holds the distinct biomes in BDS's order (see chunkBiomes).
	biomeList []uint32
	// water and blockEntities are those of structures placed in the
	// terrain; nil for plain terrain.
	water         *packedWater
	blockEntities []structure.BlockEntity
	// entities are the mobs structures placed in the chunk.
	entities []structure.EntitySpawn
	// raised is the chunk's (see Chunk); nil in nearly every chunk.
	raised *raisedGround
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

// packedSub is small, as most of a chunk's sub-chunks are a single block or the same as in
// another stage of the chunk, which then share cells and over.
type packedSub struct {
	one   uint16 // the block, when cells and over are nil: the sub-chunk is a single block
	log   uint8  // log2 of the bits per palette index: 0 to 3
	mask  uint8  // of one palette index
	cells *subCells
	over  *subOverlay
}

// subCells are the blocks of a sub-chunk of more than one.
type subCells struct {
	palette []uint16
	idx     []uint8  // palette index per block, low bits of a byte first; nil if wide
	wide    []uint16 // states per block, when the palette is over 256
}

// subOverlay is a sub-chunk stored as what differs from another one: a decoration stage changes
// a few hundred blocks of most sub-chunks, ores above all.
type subOverlay struct {
	base  *packedSub
	words uint64   // which 64-block words have blocks that differ
	bits  []uint64 // the blocks that differ in each of those words
	first []uint16 // where in vals those of each of those words start
	vals  []uint16
}

// maxOverlay is the most differing blocks a subOverlay is used for: past it, a sub-chunk of 16
// states takes no more memory on its own.
const maxOverlay = 640

// isOne reports whether the sub-chunk is a single block.
func (s *packedSub) isOne() bool { return s.cells == nil && s.over == nil }

// isOnly reports whether the sub-chunk is nothing but block b.
func (s *packedSub) isOnly(b uint32) bool {
	return s.isOne() && uint32(s.one) == b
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
	i &= subChunkBlocks - 1
	if o := s.over; o != nil {
		if word := uint64(1) << (i >> 6); o.words&word != 0 {
			k := bits.OnesCount64(o.words & (word - 1))
			if w, bit := o.bits[k], uint64(1)<<(i&63); w&bit != 0 {
				return o.vals[int(o.first[k])+bits.OnesCount64(w&(bit-1))]
			}
		}
		s = o.base
	}
	c := s.cells
	if c == nil {
		return s.one
	}
	if c.idx != nil {
		return c.palette[c.idx[i>>(3-s.log)]>>(i&(7>>s.log)<<s.log)&s.mask]
	}
	return c.wide[i]
}

// Pack returns a compact copy of c, with its water bits and block entities
// when it has any.
func Pack(c *Chunk) *PackedChunk {
	p := &PackedChunk{biomeList: chunkBiomes(c), biomes: new([Height / subChunkHeight]packedSub), water: packWater(&c.Water, nil), raised: c.raised}
	if len(c.BlockEntities) > 0 {
		p.blockEntities = append([]structure.BlockEntity(nil), c.BlockEntities...)
	}
	if len(c.Entities) > 0 {
		p.entities = append([]structure.EntitySpawn(nil), c.Entities...)
	}
	p.packTicks(c)
	packSubs(&p.subs, c.Blocks[:])
	packSubs(p.biomes, c.Biomes[:])
	return p
}

// bytePaletteSize is the most states a sub-chunk palette indexed by one byte
// can hold.
const bytePaletteSize = 256

// subSet is a set of a chunk's sub-chunks, bit 0 the lowest.
type subSet uint32

// add puts the sub-chunk of the block at Chunk index i in the set.
func (s *subSet) add(i int) { *s |= 1 << (i >> subChunkShift) }

// has reports whether sub-chunk sub is in the set.
func (s subSet) has(sub int) bool { return s>>sub&1 != 0 }

// packSubs packs src (Chunk index order) into one packedSub per sub-chunk.
func packSubs(subs *[Height / subChunkHeight]packedSub, src []uint16) {
	for s := range subs {
		subs[s] = packSub(src[s<<subChunkShift : (s+1)<<subChunkShift])
	}
}

// packChanged is packSubs for blocks that were base but for the sub-chunks in changed. Those are
// packed over base's where they differ little from it.
func packChanged(subs *[Height / subChunkHeight]packedSub, src []uint16, base *[Height / subChunkHeight]packedSub, changed subSet) {
	for s := range subs {
		if !changed.has(s) {
			subs[s] = base[s]
			continue
		}
		vals := src[s<<subChunkShift : (s+1)<<subChunkShift]
		if !overlaySub(&subs[s], vals, &base[s]) {
			subs[s] = packSub(vals)
		}
	}
}

// overlaySub packs vals into sub as a difference from base, or as base itself when there is
// none; false if there are too many.
func overlaySub(sub *packedSub, vals []uint16, base *packedSub) bool {
	var was [subChunkBlocks]uint16
	unpackSub(base, was[:])
	var diff [subChunkBlocks / 64]uint64
	n, words := 0, uint64(0)
	for i, v := range vals {
		if v != was[i] {
			diff[i>>6] |= 1 << (i & 63)
			words |= 1 << (i >> 6)
			n++
		}
	}
	if n == 0 {
		*sub = *base
		return true
	}
	if n > maxOverlay || base.over != nil {
		return false
	}
	k := bits.OnesCount64(words)
	list := make([]uint16, k+n) // first and vals
	o := &subOverlay{base: base, words: words, bits: make([]uint64, 0, k), first: list[:0:k], vals: list[k:k]}
	for w, set := range diff {
		if set == 0 {
			continue
		}
		o.bits = append(o.bits, set)
		o.first = append(o.first, uint16(len(o.vals))) //nolint:gosec // at most maxOverlay
		for ; set != 0; set &= set - 1 {
			o.vals = append(o.vals, vals[w<<6|bits.TrailingZeros64(set)])
		}
	}
	*sub = packedSub{over: o}
	return true
}

// packSub packs the blocks of a sub-chunk with the fewest bits a block that
// its palette fits: 1, 2, 4 or 8. Terrain before its features is mostly one to
// four states a sub-chunk (stone, deepslate, air, water).
func packSub(vals []uint16) packedSub {
	// Every block as the one before it: nearly half of a chunk is air, and most biomes are alone.
	if [subChunkBlocks - 1]uint16(vals) == [subChunkBlocks - 1]uint16(vals[1:]) {
		return packedSub{one: vals[0]}
	}
	var pal [bytePaletteSize]uint16
	var scratch [subChunkBlocks]uint8
	n := paletteOf(vals, &pal, &scratch)
	if n > bytePaletteSize {
		return packedSub{cells: &subCells{wide: append([]uint16(nil), vals...)}}
	}
	var s packedSub
	for n > 1<<(1<<s.log) {
		s.log++
	}
	s.mask = uint8(1<<(1<<s.log) - 1)
	idx := make([]uint8, subChunkBlocks>>(3-s.log))
	for i, k := range scratch {
		idx[i>>(3-s.log)] |= k << (i & (7 >> s.log) << s.log)
	}
	s.cells = &subCells{palette: append([]uint16(nil), pal[:n]...), idx: idx}
	return s
}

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
		unpackSub(&subs[s], dst[s<<subChunkShift:(s+1)<<subChunkShift])
	}
}

// unpackSub writes a packed sub-chunk back into d.
func unpackSub(sub *packedSub, d []uint16) {
	switch {
	case sub.over != nil:
		unpackSub(sub.over.base, d)
		vals, k := sub.over.vals, 0
		for words := sub.over.words; words != 0; words &= words - 1 {
			w := bits.TrailingZeros64(words)
			for set := sub.over.bits[k]; set != 0; set &= set - 1 {
				d[w<<6|bits.TrailingZeros64(set)], vals = vals[0], vals[1:]
			}
			k++
		}
	case sub.cells == nil:
		d[0] = sub.one
		for n := 1; n < len(d); n *= 2 {
			copy(d[n:], d[:n])
		}
	case sub.cells.idx != nil:
		palette, perByte, width := sub.cells.palette, 8>>sub.log, 1<<sub.log
		for j, k := range sub.cells.idx {
			part := d[j*perByte : (j+1)*perByte]
			for i := range part {
				part[i] = palette[k&sub.mask]
				k >>= width
			}
		}
	default:
		copy(d, sub.cells.wide)
	}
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
	unpackSubs(&p.subs, c.Blocks[:])
	unpackSubs(p.biomes, c.Biomes[:])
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
