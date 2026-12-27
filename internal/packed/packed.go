// Package packed stores the blocks of generated chunks compactly while the chunks around them are
// made: a sub-chunk of one block is just that block, any other a palette and one to eight bits a
// block, or two bytes in the rare case of more than 256 states. A block of a chunk is at index
// y<<8 | z<<4 | x, y from the lowest block on.
package packed

import "math/bits"

const (
	// Height is the height of a sub-chunk in blocks.
	Height = 16
	// Blocks is the number of blocks in a sub-chunk.
	Blocks = 16 * 16 * Height
	// Shift is Blocks' log2: the sub-chunk of a block index is index >> Shift.
	Shift = 12
)

// Sub is a sub-chunk of blocks or biomes. It is small, as most of a chunk's sub-chunks are a single block or the same as in
// another stage of the chunk, which then share cells and over.
type Sub struct {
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
	base  *Sub
	words uint64   // which 64-block words have blocks that differ
	bits  []uint64 // the blocks that differ in each of those words
	first []uint16 // where in vals those of each of those words start
	vals  []uint16
}

// maxOverlay is the most differing blocks a subOverlay is used for: past it, a sub-chunk of 16
// states takes no more memory on its own.
const maxOverlay = 640

// IsOne reports whether the sub-chunk is a single block.
func (s *Sub) IsOne() bool { return s.cells == nil && s.over == nil }

// IsOnly reports whether the sub-chunk is nothing but block b.
func (s *Sub) IsOnly(b uint32) bool {
	return s.IsOne() && uint32(s.one) == b
}

// At returns the value at index i of the chunk of a sub-chunk.
func (s *Sub) At(i int) uint16 {
	i &= Blocks - 1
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

// bytePaletteSize is the most states a sub-chunk palette indexed by one byte
// can hold.
const bytePaletteSize = 256

// Set is a set of a chunk's sub-chunks, bit 0 the lowest.
type Set uint32

// Add puts the sub-chunk of the block at index i of the chunk in the set.
func (s *Set) Add(i int) { *s |= 1 << (i >> Shift) }

// has reports whether sub-chunk sub is in the set.
func (s Set) has(sub int) bool { return s>>sub&1 != 0 }

// Pack packs src (index order) into one Sub per sub-chunk.
func Pack(subs []Sub, src []uint16) {
	for s := range subs {
		subs[s] = packSub(src[s<<Shift : (s+1)<<Shift])
	}
}

// PackChanged is Pack for blocks that were base but for the sub-chunks in changed. Those are
// packed over base's where they differ little from it.
func PackChanged(subs []Sub, src []uint16, base []Sub, changed Set) {
	for s := range subs {
		if !changed.has(s) {
			subs[s] = base[s]
			continue
		}
		vals := src[s<<Shift : (s+1)<<Shift]
		if !overlaySub(&subs[s], vals, &base[s]) {
			subs[s] = packSub(vals)
		}
	}
}

// overlaySub packs vals into sub as a difference from base, or as base itself when there is
// none; false if there are too many.
func overlaySub(sub *Sub, vals []uint16, base *Sub) bool {
	var was [Blocks]uint16
	unpackSub(base, was[:])
	var diff [Blocks / 64]uint64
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
	*sub = Sub{over: o}
	return true
}

// packSub packs the blocks of a sub-chunk with the fewest bits a block that
// its palette fits: 1, 2, 4 or 8. Terrain before its features is mostly one to
// four states a sub-chunk (stone, deepslate, air, water).
func packSub(vals []uint16) Sub {
	// Every block as the one before it: nearly half of a chunk is air, and most biomes are alone.
	if [Blocks - 1]uint16(vals) == [Blocks - 1]uint16(vals[1:]) {
		return Sub{one: vals[0]}
	}
	var pal [bytePaletteSize]uint16
	var scratch [Blocks]uint8
	n := paletteOf(vals, &pal, &scratch)
	if n > bytePaletteSize {
		return Sub{cells: &subCells{wide: append([]uint16(nil), vals...)}}
	}
	var s Sub
	for n > 1<<(1<<s.log) {
		s.log++
	}
	s.mask = uint8(1<<(1<<s.log) - 1)
	idx := make([]uint8, Blocks>>(3-s.log))
	for i, k := range scratch {
		idx[i>>(3-s.log)] |= k << (i & (7 >> s.log) << s.log)
	}
	s.cells = &subCells{palette: append([]uint16(nil), pal[:n]...), idx: idx}
	return s
}

// paletteOf fills pal with the distinct values of vals in order of first
// appearance and idx with each value's palette index, and returns how many
// there are. Past bytePaletteSize it stops and returns bytePaletteSize+1.
func paletteOf(vals []uint16, pal *[bytePaletteSize]uint16, idx *[Blocks]uint8) int {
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

// Unpack writes packed sub-chunks back into dst (index order).
func Unpack(subs []Sub, dst []uint16) {
	for s := range subs {
		unpackSub(&subs[s], dst[s<<Shift:(s+1)<<Shift])
	}
}

// unpackSub writes a packed sub-chunk back into d.
func unpackSub(sub *Sub, d []uint16) {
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
