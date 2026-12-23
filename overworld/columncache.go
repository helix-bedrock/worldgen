package overworld

import "sync/atomic"

// columnTilesWide is how many chunks wide and deep the square of the world is that a columnCache
// holds without one chunk taking the place of another. Players farther apart share its places,
// but each only works on the few chunks at the edge of its view at a time.
const columnTilesWide = 64

// columnCache keeps the climate columns of the chunks last asked for. The aquifers of a chunk
// read some 300 columns up to three chunks away, so without it each is worked out again for every
// chunk around it. A full cache takes about 4 MB. It is safe for concurrent use.
type columnCache struct {
	// tiles holds chunk (cx, cz) at cx and cz modulo columnTilesWide; see slot.
	tiles [columnTilesWide * columnTilesWide]atomic.Pointer[columnTile]
}

// columnTile is the columns of one chunk, each worked out when first asked for.
type columnTile struct {
	// cx and cz are the chunk's coordinates.
	cx, cz int32
	// claimed has the bit of each column a goroutine writes or has written into columns, ready
	// that of each written one. They never go back to 0.
	claimed, ready atomic.Uint32
	// columns are the chunk's columns, by quarter x, then quarter z.
	columns [quartsPerChunk * quartsPerChunk]column
}

// tile returns the tile of chunk (cx, cz), a new one when the cache does not have it.
func (c *columnCache) tile(cx, cz int32) *columnTile {
	const mask = columnTilesWide - 1
	slot := &c.tiles[(cx&mask)*columnTilesWide+cz&mask]
	if t := slot.Load(); t != nil && t.cx == cx && t.cz == cz {
		return t
	}
	t := &columnTile{cx: cx, cz: cz}
	slot.Store(t)
	return t
}

// column returns the climate at quarter coordinates (qx, qz), one per 4 blocks, for those working
// on the chunk it is in or on one near. sampleColumn is for a search over a wide area.
func (o *Overworld) column(qx, qz int32) column {
	t := o.columns.tile(qx>>2, qz>>2)
	n := (qx&(quartsPerChunk-1))*quartsPerChunk + qz&(quartsPerChunk-1)
	bit := uint32(1) << n
	if t.ready.Load()&bit != 0 {
		return t.columns[n]
	}
	col := o.sampleColumn(qx, qz)
	if t.claimed.Or(bit)&bit == 0 {
		t.columns[n] = col
		t.ready.Or(bit)
	}
	return col
}
