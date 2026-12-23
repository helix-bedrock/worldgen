package overworld

import (
	"github.com/helix-bedrock/worldgen/internal/mathx"
	"github.com/helix-bedrock/worldgen/noise"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// The terrain fill, copied from BDS (the overworld generator and
// its density grid): 5 x 41 x 5 corner samples per chunk, cells 4 blocks wide
// and 8 tall, interpolated per block. The grid covers the bottom 320 blocks
// of the overworld (y -64 to 255); everything above is air.
const (
	gridXZ     = 5
	fillHeight = 320
	gridY      = fillHeight/8 + 1
	cellXZ     = 4
	cellY      = 8
	minCellY   = MinY / cellY
	gridLen    = gridXZ * gridY * gridXZ
)

type densityGrid [gridLen]float32

func (g *densityGrid) at(i, j, k int) float32 {
	return g[(i*gridXZ+k)*gridY+j]
}

// Auxiliary grids sampled with the density: noodle caves and ore veins.
const (
	auxNoodle = iota
	auxNoodleThickness
	auxRidgeA
	auxRidgeB
	auxVeininess
	auxVeinA
	auxVeinB
	auxCount
)

// grids is everything the fill interpolates.
type grids struct {
	density densityGrid
	aux     [auxCount]densityGrid
}

// oreNoises are the noodle cave and ore vein noises.
type oreNoises struct {
	noodle, noodleThickness, ridgeA, ridgeB *noise.Normal
	veininess, veinA, veinB, gap            *noise.Normal
	pos                                     rand.Positional
}

func newOreNoises(world rand.Positional) oreNoises {
	r := world.FromHash("minecraft:ore")
	return oreNoises{
		noodle:          namedNoise(world, "noodle", -8, 1),
		noodleThickness: namedNoise(world, "noodle_thickness", -8, 1),
		ridgeA:          namedNoise(world, "noodle_ridge_a", -7, 1),
		ridgeB:          namedNoise(world, "noodle_ridge_b", -7, 1),
		veininess:       namedNoise(world, "ore_veininess", -8, 1),
		veinA:           namedNoise(world, "ore_vein_a", -7, 1),
		veinB:           namedNoise(world, "ore_vein_b", -7, 1),
		gap:             namedNoise(world, "ore_gap", -5, 1),
		pos:             r.Fork(),
	}
}

// fillDensity computes the density and the auxiliary values at each corner.
// Auxiliary values stay 1 where the density is below -150, as in BDS.
func (o *Overworld) fillDensity(chunkX, chunkZ int32, cols *[gridXZ * gridXZ]column, g *grids) {
	var base noise.GridValues
	o.blended.Grid(&base, float32(chunkX*4), minCellY, float32(chunkZ*4))
	for a := range g.aux {
		for i := range g.aux[a] {
			g.aux[a][i] = 1
		}
	}
	n := &o.ores
	for i := range gridXZ {
		cx := float32(chunkX*4 + int32(i))
		x := cx * cellXZ
		for k := range gridXZ {
			cz := float32(chunkZ*4 + int32(k))
			z := cz * cellXZ
			col := cols[i*gridXZ+k]
			for j := range gridY {
				cy := float32(j + minCellY)
				y := cy * cellY
				idx := (i*gridXZ+k)*gridY + j
				d := o.cornerDensity(cx, cy, cz, j, col, base[idx])
				g.density[idx] = d
				if d < -150 {
					continue
				}
				g.aux[auxVeininess][idx] = clamp1(n.veininess.Sample(x*1.5, y*1.5, z*1.5))
				g.aux[auxVeinA][idx] = clamp1(n.veinA.Sample(x*4, y*4, z*4))
				g.aux[auxVeinB][idx] = clamp1(n.veinB.Sample(x*4, y*4, z*4))
				g.aux[auxNoodle][idx] = clamp1(n.noodle.Sample(x, y, z))
				g.aux[auxNoodleThickness][idx] = clamp1(n.noodleThickness.Sample(x, y, z))
				rx, ry, rz := x*2.6666667, y*2.6666667, z*2.6666667
				g.aux[auxRidgeA][idx] = clamp1(n.ridgeA.Sample(rx, ry, rz))
				g.aux[auxRidgeB][idx] = clamp1(n.ridgeB.Sample(rx, ry, rz))
			}
		}
	}
}

func (o *Overworld) cornerDensity(cx, cy, cz float32, j int, col column, noise float32) float32 {
	term := ((cy*cellY)*-0.0078125 + 1 + col.offset + col.jag) * col.factor
	if term > 0 {
		term *= 4
	}
	d := term + noise
	d = o.caves.route(cx*cellXZ, cy*cellY, cz*cellXZ, d)

	// Top slide: the top two cells fade to -10.
	if s := float32(gridY-1-j) * 0.5; s < 0 {
		d = -10
	} else if s <= 1 {
		d = (d+10)*s - 10
	}
	// Bottom slide: the bottom three cells fade to.
	if t := float32(j) / 3; t <= 1 {
		d = (d-15)*t + 15
	}
	return d
}

func lerp(t, a, b float32) float32 { return a + t*(b-a) }

// cellRow interpolates the grids at the blocks of one column of a cell: cell (i, j, k), offsets
// (dx, dz). What the blocks share is worked out once for each grid read (see at).
type cellRow struct {
	g               *grids
	i, j, k, dx, dz int
	// lo and hi are each grid along the bottom and the top of the cell at the column, the
	// density last; have has a bit for each that is worked out.
	lo, hi [auxCount + 1]float32
	have   uint16
}

// densityRow is the density's place in a cellRow, behind the auxiliary grids.
const densityRow = auxCount

// at interpolates grid n (an aux constant or densityRow) at height dy in the cell, in BDS's
// order: along z, then x, then y.
func (r *cellRow) at(n, dy int) float32 {
	if r.have&(1<<n) == 0 {
		r.load(n)
	}
	return lerp(0.125*float32(dy), r.lo[n], r.hi[n])
}

// load works out lo and hi of grid n.
func (r *cellRow) load(n int) {
	g := &r.g.density
	if n != densityRow {
		g = &r.g.aux[n]
	}
	i, j, k := r.i, r.j, r.k
	tz := 0.25 * float32(r.dz)
	tx := 0.25 * float32(r.dx)
	z00 := lerp(tz, g.at(i, j, k), g.at(i, j, k+1))
	z10 := lerp(tz, g.at(i+1, j, k), g.at(i+1, j, k+1))
	z01 := lerp(tz, g.at(i, j+1, k), g.at(i, j+1, k+1))
	z11 := lerp(tz, g.at(i+1, j+1, k), g.at(i+1, j+1, k+1))
	r.lo[n], r.hi[n] = lerp(tx, z00, z10), lerp(tx, z01, z11)
	r.have |= 1 << n
}

// squeeze is the final density shaping; only its sign decides solid or not.
func squeeze(d float32) float32 {
	x := d * 0.005
	if 1 < x {
		x = 1
	} else {
		x = max(x, -1)
	}
	return x*0.5 + ((x*x)*x)/-24
}

// oreVein is one row of BDS's ore vein table.
type oreVein struct {
	ore, raw, filler uint32
	minY, maxY       int32
}

// fillBlocks interpolates the grids and places stone, deepslate, ore veins,
// aquifer fluids and air.
func (o *Overworld) fillBlocks(chunkX, chunkZ int32, g *grids, aq *aquifer, c *Chunk) {
	o.fillBlocksAdj(chunkX, chunkZ, g, aq, c, o.buryBoxes(chunkX, chunkZ), o.villageBeards(chunkX, chunkZ), o.encapsulations(chunkX, chunkZ))
}

// fillBlocksAdj is fillBlocks with the given buried structure boxes, village
// beards and encapsulation (each nil for none).
func (o *Overworld) fillBlocksAdj(chunkX, chunkZ int32, g *grids, aq *aquifer, c *Chunk, bury []structure.Box, beards []beardBox, enc *encapsulation) {
	adj := o.cityAdjustments(chunkX, chunkZ)
	for i := fillHeight << 8; i < len(c.Blocks); i++ {
		c.Blocks[i] = uint16(o.ids.air)
	}
	shaped := adj != nil || beards != nil || bury != nil
	adjusted := shaped || enc != nil
	var buf encapsulation
	for i := range gridXZ - 1 {
		for k := range gridXZ - 1 {
			cells := gridY - 1
			if !adjusted {
				cells = o.openCell(&g.density, i, k, aq.prelimAt(chunkX*4+int32(i), chunkZ*4+int32(k)))
				o.clearCells(c, i, k, cells)
			}
			for j := range cells {
				x0, y0, z0 := chunkX*16+int32(i*cellXZ), int32(MinY+j*cellY), chunkZ*16+int32(k*cellXZ)
				enc := enc.within(structure.NewBox(x0, y0, z0, x0+cellXZ-1, y0+cellY-1, z0+cellXZ-1), &buf)
				if !shaped && enc == nil && o.solidCell(g, i, j, k) {
					o.fillSolidCell(c, chunkX, chunkZ, i, j, k)
					continue
				}
				for dz := range cellXZ {
					for dx := range cellXZ {
						row := cellRow{g: g, i: i, j: j, k: k, dx: dx, dz: dz}
						for dy := range cellY {
							x, z := i*cellXZ+dx, k*cellXZ+dz
							y := MinY + j*cellY + dy
							wx, wy, wz := chunkX*16+int32(x), int32(y), chunkZ*16+int32(z)
							b, fluid := o.fillBlock(&row, dy, aq, adj, beards, bury, enc, wx, wy, wz)
							c.set(x, y, z, b)
							if fluid && aq.needsTick() {
								c.Ticks = append(c.Ticks, Tick{X: wx, Y: wy, Z: wz, Block: b, Delay: fluidTickDelay})
							}
						}
					}
				}
			}
		}
	}
}

const (
	// noodleRidge is what a noodle cave's two ridges are scaled by.
	noodleRidge = 1.5
	// noodleMaxWidth is half the width of the widest noodle cave.
	noodleMaxWidth = 0.1
	// veinMinVeininess is the size of the veininess from which there can be ore veins.
	veinMinVeininess = 0.4
	// cornerSlack is how far a cell's corners must be on one side of a limit for all of its
	// blocks to be: far more than interpolating between them rounds.
	cornerSlack = 1e-3
)

// solidCell reports whether every block of cell (i, j, k) is known from its corners to be plain
// stone or deepslate: the density is above 0 at all of them, no noodle cave reaches in, and the
// veininess is too low for a vein. The values of its blocks lie between those of the corners.
// Only for cells no structure adjusts.
func (o *Overworld) solidCell(g *grids, i, j, k int) bool {
	lo, _ := g.density.bounds(i, j, k)
	if !(lo > cornerSlack) {
		return false
	}
	if _, hi := g.aux[auxNoodle].bounds(i, j, k); !(hi < -cornerSlack) &&
		!g.aux[auxRidgeA].beyond(i, j, k, noodleMaxWidth/noodleRidge) && !g.aux[auxRidgeB].beyond(i, j, k, noodleMaxWidth/noodleRidge) {
		return false
	}
	if o.terrain.NoOreVeins {
		return true
	}
	lo, hi := g.aux[auxVeininess].bounds(i, j, k)
	return lo > cornerSlack-veinMinVeininess && hi < veinMinVeininess-cornerSlack
}

// bounds returns the least and the greatest value at the corners of cell (i, j, k).
func (g *densityGrid) bounds(i, j, k int) (lo, hi float32) {
	a, b, c, d := g.at(i, j, k), g.at(i, j, k+1), g.at(i+1, j, k), g.at(i+1, j, k+1)
	e, f, m, n := g.at(i, j+1, k), g.at(i, j+1, k+1), g.at(i+1, j+1, k), g.at(i+1, j+1, k+1)
	return min(a, b, c, d, e, f, m, n), max(a, b, c, d, e, f, m, n)
}

// beyond reports whether the values in cell (i, j, k) are all above limit or all below -limit.
func (g *densityGrid) beyond(i, j, k int, limit float32) bool {
	lo, hi := g.bounds(i, j, k)
	return lo > limit+cornerSlack || hi < -limit-cornerSlack
}

// fillSolidCell fills cell (i, j, k) with stone and deepslate.
func (o *Overworld) fillSolidCell(c *Chunk, chunkX, chunkZ int32, i, j, k int) {
	for dy := range cellY {
		y := MinY + j*cellY + dy
		for dz := range cellXZ {
			z := k*cellXZ + dz
			for dx := range cellXZ {
				x := i*cellXZ + dx
				c.set(x, y, z, o.stoneAt(chunkX*16+int32(x), int32(y), chunkZ*16+int32(z)))
			}
		}
	}
}

// openCell returns the first cell of cell column (i, k) that BDS leaves as
// air: above the cell of the sea level and of the preliminary surface level
// prelim, the cells with a negative density at all four lower corners are not filled
// at all, so no aquifer wall stands there either.
func (o *Overworld) openCell(g *densityGrid, i, k int, prelim int32) int {
	low := int(uint8(o.seaLevel-MinY)) / cellY
	low = max(low, int(uint8((prelim-MinY)/cellY)))
	top := gridY - 1
	for top-1 > low && g.at(i, top-1, k) < 0 && g.at(i, top-1, k+1) < 0 && g.at(i+1, top-1, k) < 0 && g.at(i+1, top-1, k+1) < 0 {
		top--
	}
	return top
}

// clearCells sets the blocks of cell column (i, k) from cell first up to air.
func (o *Overworld) clearCells(c *Chunk, i, k, first int) {
	air := uint16(o.ids.air)
	for y := first * cellY; y < fillHeight; y++ {
		for dz := range cellXZ {
			row := y<<8 | (k*cellXZ+dz)<<4 | i*cellXZ
			for dx := range cellXZ {
				c.Blocks[row+dx] = air
			}
		}
	}
}

// fillBlock returns the block at (x, y, z), dy blocks up in row's cell, and whether it is aquifer fluid.
func (o *Overworld) fillBlock(row *cellRow, dy int, aq *aquifer, adj []beardShaver, beards []beardBox, bury []structure.Box, enc *encapsulation, x, y, z int32) (uint32, bool) {
	d := squeeze(row.at(densityRow, dy))
	if y >= MinY+4 && d > 0 && row.at(auxNoodle, dy) >= 0 {
		t := (row.at(auxNoodleThickness, dy) + 1) * 0.5
		th := float32(0.05)
		if t >= 0 {
			th = noodleMaxWidth
			if t <= 1 {
				th = t*0.05 + 0.05
			}
		}
		a := mathx.AbsFloat(row.at(auxRidgeA, dy)*noodleRidge) - th
		b := mathx.AbsFloat(row.at(auxRidgeB, dy)*noodleRidge) - th
		d = min(max(b, a), d)
	}
	if enc != nil {
		// Encapsulation is summed in float64 and added first, as BDS does.
		d = float32(float64(d) + o.encapsulationAt(enc, x, y, z))
	}
	if adj != nil || beards != nil || bury != nil {
		var s float32
		if adj != nil || beards != nil {
			s = o.adjust(adj, beards, x, y, z)
		}
		// Bury fills only where the terrain is not solid so far.
		if bury != nil && !(float32(d+s) > 0) {
			s = float32(s + buryAt(bury, x, y, z))
		}
		d = float32(s + d)
	}
	if !(d > 0) {
		aq.sample(x, y, z)
		if !(d+aq.density > 0) {
			if y < aq.level {
				if aq.isLava {
					return o.ids.lava, true
				}
				return o.seaFluid, true
			}
			return o.ids.air, false
		}
	}
	block := o.stoneAt(x, y, z)
	if o.terrain.NoOreVeins {
		return block, false
	}
	return o.oreVein(row, dy, x, y, z, block), false
}

// oreVein places copper or iron veins in solid ground.
func (o *Overworld) oreVein(row *cellRow, dy int, x, y, z int32, block uint32) uint32 {
	v := row.at(auxVeininess, dy)
	vein := &o.ids.veins[0]
	if v <= 0 {
		vein = &o.ids.veins[1]
	}
	fy := float32(y)
	lo := fy - float32(vein.minY)
	if lo < 0 {
		return block
	}
	hi := float32(vein.maxY) - fy
	if hi < 0 {
		return block
	}
	e := min(hi, lo) / 20
	var edge float32
	if !(1 < e) {
		edge = e*0.2 + -0.2
	}
	av := mathx.AbsFloat(v)
	if !(edge+av >= veinMinVeininess) {
		return block
	}
	r := o.ores.pos.At(x, y, z)
	if !(r.Float() <= 0.7) {
		return block
	}
	a := mathx.AbsFloat(row.at(auxVeinA, dy)) + -0.08
	b := mathx.AbsFloat(row.at(auxVeinB, dy)) + -0.08
	if !(max(a, b) < 0) {
		return block
	}
	r2 := r.Float()
	rich := (av + -0.4) / 0.20000002
	richness := float32(0.1)
	if rich >= 0 {
		richness = 0.3
		if rich <= 1 {
			richness = rich*0.20000002 + 0.1
		}
	}
	gap := o.ores.gap.Sample(float32(x), fy, float32(z))
	if richness > r2 && gap >= -1 && min(1, gap) > -0.3 {
		if r.Float() < 0.02 {
			return vein.raw
		}
		return vein.ore
	}
	return vein.filler
}

// stoneAt is deepslate below y 0, stone from y 8, and a random mix between,
// deepslate with chance 1 - y/8.
func (o *Overworld) stoneAt(x, y, z int32) uint32 {
	if o.terrain.NoDeepslate {
		return o.ids.stone
	}
	if y < 0 {
		return o.ids.deepslate
	}
	if y > 8 {
		return o.ids.stone
	}
	r := o.deepRand.At(x, y, z)
	if 1-float32(y)*0.125 <= r.Float() {
		return o.ids.stone
	}
	return o.ids.deepslate
}

// DensityColumn returns the interpolated density of the block column at
// world (x, z), index y - MinY, before the squeeze and caves. It is a
// debugging aid for comparing terrain with BDS.
func (o *Overworld) DensityColumn(x, z int32) []float32 {
	chunkX, chunkZ := x>>4, z>>4
	var cols [gridXZ * gridXZ]column
	for i := range gridXZ {
		for k := range gridXZ {
			cols[i*gridXZ+k] = o.column(chunkX*4+int32(i), chunkZ*4+int32(k))
		}
	}
	g := new(grids)
	o.fillDensity(chunkX, chunkZ, &cols, g)
	lx, lz := int(x&15), int(z&15)
	out := make([]float32, Height)
	for j := range gridY - 1 {
		row := cellRow{g: g, i: lx / cellXZ, j: j, k: lz / cellXZ, dx: lx % cellXZ, dz: lz % cellXZ}
		for dy := range cellY {
			out[j*cellY+dy] = row.at(densityRow, dy)
		}
	}
	return out
}
