package overworld

import (
	"math"

	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/noise"
	"github.com/helix-bedrock/worldgen/overworld/terrain"
	"github.com/helix-bedrock/worldgen/rand"
)

// climate holds the named climate and terrain noises.
type climate struct {
	shift, continents, erosion, ridge, jagged *noise.Normal
	temperature, vegetation                   *noise.Normal
}

func normal(world rand.Positional, name string, first int, amps ...float32) *noise.Normal {
	r := world.FromHash(name)
	return noise.NewNormal(&r, first, amps)
}

func newClimate(world rand.Positional) climate {
	jag := make([]float32, 16)
	for i := range jag {
		jag[i] = 1
	}
	return climate{
		shift:       normal(world, "minecraft:offset", -3, 1, 1, 1, 0),
		continents:  normal(world, "minecraft:continentalness", -9, 1, 1, 2, 2, 2, 1, 1, 1, 1),
		erosion:     normal(world, "minecraft:erosion", -9, 1, 1, 0, 1, 1),
		ridge:       normal(world, "minecraft:ridge", -7, 1, 2, 1, 0, 0, 0),
		jagged:      normal(world, "minecraft:jagged", -16, jag...),
		temperature: normal(world, "minecraft:temperature", -10, 1.5, 0, 1, 0, 0, 0),
		vegetation:  normal(world, "minecraft:vegetation", -8, 1, 1, 0, 0, 0, 0),
	}
}

// column is the climate and terrain shape at one quarter-resolution column.
type column struct {
	offset, factor, jag float32
	erosion             float32
	// Quantized temperature, humidity, continentalness, erosion, weirdness.
	climate [5]int64
	// surface is the preliminary surface level; see prelimSurface.
	surface int32
}

// factorScale: BDS keeps density at 128x the vanilla Java scale (its final
// squeeze multiplies by 0.005 = 0.64/128, its slides go to -10 and), so
// the factor carries the 128.
const factorScale = 128

// sampleColumn works out the climate at quarter coordinates (qx, qz), one per 4
// blocks. column keeps it.
func (o *Overworld) sampleColumn(qx, qz int32) column {
	c := &o.climate
	x, z := float32(qx), float32(qz)
	dx := c.shift.Sample(x, 0, z)
	dz := c.shift.Sample(z, x, 0)
	sx, sz := x+4*dx, z+4*dz
	p := terrain.Point{
		Continents: c.continents.Sample(sx, 0, sz),
		Erosion:    c.erosion.Sample(sx, 0, sz),
		Weirdness:  c.ridge.Sample(sx, 0, sz),
	}
	p.PeaksValleys = terrain.PeaksValleys(p.Weirdness)

	col := column{
		offset:  o.shape.Offset(&p),
		erosion: p.Erosion,
		factor:  o.shape.Factor(&p) * factorScale,
		climate: [5]int64{
			quantize(c.temperature.Sample(sx, 0, sz)),
			quantize(c.vegetation.Sample(sx, 0, sz)),
			quantize(p.Continents),
			quantize(p.Erosion),
			quantize(p.Weirdness),
		},
	}
	if j := o.shape.Jaggedness(&p); j > 0 {
		bx, bz := float32(qx*4), float32(qz*4)
		n := c.jagged.Sample(bx*1500, 0, bz*1500)
		if n <= 0 {
			col.jag = n * j * 0.5
		} else {
			col.jag = n * j
		}
	}
	col.surface = prelimSurface(col)
	return col
}

// quantize turns a climate value into the x10000 integer the biome search
// uses, truncated toward zero like BDS.
func quantize(v float32) int64 { return int64(float64(v) * 10000) }

// Biome zoom, after BDS 1.26.52: biomes are searched on a grid every 8 blocks starting 8
// blocks before the chunk, each grid point is moved by a
// random offset, and every block takes the biome of the nearest moved point
// among the 8 around it.
const (
	zoomXZ = 4
	zoomY  = Height/8 + 2
)

// fillBiomes stores a biome for every block of chunk (chunkX, chunkZ).
func (o *Overworld) fillBiomes(chunkX, chunkZ int32, c *Chunk) {
	var grid [zoomXZ * zoomXZ * zoomY]uint16
	var offs [zoomXZ * zoomXZ * zoomY][3]float32
	x0, z0, y0 := chunkX*16-8, chunkZ*16-8, int32(MinY-8)
	var jr rand.Java
	seed := int64(uint32(o.seed))
	for i := range int32(zoomXZ) {
		for j := range int32(zoomXZ) {
			x, z := x0+8*i, z0+8*j
			col := o.column(x>>2, z>>2)
			// Each lookup of a column starts from the result of the one
			// 8 blocks below it, so of two biomes at the same climate
			// distance the lower one's wins (matches BDS). Columns start
			// fresh.
			var hint biome.Hint
			for k := range int32(zoomY) {
				y := y0 + 8*k
				n := (i*zoomXZ+j)*zoomY + k
				grid[n] = uint16(o.biomeInHint(col, float32(y), &hint))
				jr.Seed(rand.BlockSeed(x>>3, y>>3, z>>3) ^ seed)
				for a := range 3 {
					offs[n][a] = (jr.Float() - 0.5) * 0.9
				}
			}
		}
	}
	// The chunk is 2 cells of 8 blocks wide each way, one grid point in from the grid's edge.
	for i := range int32(2) {
		for j := range int32(2) {
			for k := range int32(Height / 8) {
				base := ((i+1)*zoomXZ+j+1)*zoomY + k + 1
				fillZoomCell(&grid, &offs, base, c.Biomes[k<<11|j<<7|i<<3:])
			}
		}
	}
}

// fillZoomCell writes the biomes of the 8x8x8 blocks of the cell at base to dst, a chunk's
// biomes from the cell's first block on.
func fillZoomCell(grid *[zoomXZ * zoomXZ * zoomY]uint16, offs *[zoomXZ * zoomXZ * zoomY][3]float32, base int32, dst []uint16) {
	if uniform(grid, base) {
		// All 8 corners agree, so the nearest one does too (BDS
		// skips these cells the same way).
		b := grid[base]
		for y := range 8 {
			for z := range 8 {
				row := dst[y<<8|z<<4:][:8]
				for x := range row {
					row[x] = b
				}
			}
		}
		return
	}
	// sq is the squared distance to each moved corner along x, y and z, for the 8 places of a
	// block in the cell.
	var (
		biomes [8]uint16
		sq     [8][3][8]float32
	)
	for n, cr := range zoomCorners() {
		biomes[n] = grid[base+cr.step]
		o := &offs[base+cr.step]
		for axis, d := range [3]float32{cr.dx, cr.dy, cr.dz} {
			for at := range 8 {
				v := float32(o[axis] + float32(float32(at)*0.125+d))
				sq[n][axis][at] = float32(v * v)
			}
		}
	}
	for y := range 8 {
		for z := range 8 {
			row := dst[y<<8|z<<4:][:8]
			for x := range row {
				// The nearest corner; a tie keeps the one tried first.
				best, bestD := 0, float32(math.MaxFloat32)
				for n := range sq {
					s := &sq[n]
					if d := float32(s[2][z] + float32(s[0][x]+s[1][y])); bestD > d {
						best, bestD = n, d
					}
				}
				row[x] = biomes[best]
			}
		}
	}
}

// zoomCorners are the grid steps to the 8 corners of a cell in the order
// BDS tries them (z, y, then x outermost), with the block's offset from
// each corner.
type zoomCorner struct {
	step       int32
	dx, dy, dz float32
}

func zoomCorners() [8]zoomCorner {
	return [8]zoomCorner{
		{0, 0, 0, 0}, {zoomY, 0, 0, -1}, {1, 0, -1, 0}, {zoomY + 1, 0, -1, -1},
		{zoomXZ * zoomY, -1, 0, 0}, {zoomXZ*zoomY + zoomY, -1, 0, -1},
		{zoomXZ*zoomY + 1, -1, -1, 0}, {zoomXZ*zoomY + zoomY + 1, -1, -1, -1},
	}
}

// uniform reports whether the 8 corners of the cell at base hold one biome.
func uniform(grid *[zoomXZ * zoomXZ * zoomY]uint16, base int32) bool {
	b := grid[base]
	corners := zoomCorners()
	for _, cr := range corners[1:] {
		if grid[base+cr.step] != b {
			return false
		}
	}
	return true
}
