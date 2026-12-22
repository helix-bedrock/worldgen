package nether

import (
	"github.com/helix-bedrock/worldgen/feature"
	"github.com/helix-bedrock/worldgen/noise"
)

// The terrain is the old 3D-noise generator: a selector noise blends two
// limit noises on a grid of 5 x 17 x 5 corners, 4 blocks apart across and 8
// tall, minus a height falloff that closes the floor and the roof (BDS's).
const (
	gridY = 17
	// Input scales of the selector and the limits, per octave amplitude 1.
	selectorXZ = 8.55515
	selectorY  = 34.220596
	limitXZ    = 684.412
	limitY     = 2053.2358
	// limitScale brings a limit noise to density units: 1/512.
	limitScale = 0.001953125
)

// falloff is subtracted from every corner at grid height j: a cosine wave
// over the height, pulled down hard within four corners of the floor and
// the roof.
func falloff() (f [gridY]float32) {
	for j := range gridY {
		d := float32(j)
		if j >= 9 {
			d = 16 - d
		}
		// BDS's 65536-entry sine table, read a quarter turn on: a cosine.
		a := float32(float32(float32(float32(float32(j)*3.1415927)*6)/17) * sinTurn)
		cos := feature.SinTable()[uint16(int32(a+16384))]
		v := cos + cos
		if d < 4 {
			v += (4 - d) * (4 - d) * (4 - d) * -10
		}
		f[j] = v
	}
	return f
}

// terrain fills c with netherrack where the density is positive, lava
// below the sea level and air above.
func (n *Nether) terrain(chunkX, chunkZ int32, c *Chunk) {
	var sel, lo, hi, d [densitySize]float32
	fall := falloff()
	x0, z0 := float32(chunkX*4), float32(chunkZ*4)
	n.selector.AddGrid(sel[:], gridY, x0, 0, z0, selectorXZ, selectorY)
	n.minLimit.AddGrid(lo[:], gridY, x0, 0, z0, limitXZ, limitY)
	n.maxLimit.AddGrid(hi[:], gridY, x0, 0, z0, limitXZ, limitY)
	for i := range d {
		j := i % gridY
		if j == gridY-1 {
			// The top corner is always -10 (its value times 0, minus 10).
			d[i] = -10
			continue
		}
		v := lo[i] * limitScale
		t := (sel[i]/10 + 1) * 0.5
		if t >= 0 {
			if t <= 1 {
				v += (hi[i]*0.001953125 - v) * t
			} else {
				v = hi[i] * limitScale
			}
		}
		v -= fall[j]
		// The two corners below the top slide toward -10.
		switch j {
		case gridY - 3:
			v = v*0.6666667 + -3.3333335
		case gridY - 2:
			v = v*0.33333334 + -6.666667
		}
		d[i] = v
	}
	for i := range noise.GridXZ - 1 {
		for k := range noise.GridXZ - 1 {
			for j := range gridY - 1 {
				if s := cellSign(&d, i, j, k); s != 0 {
					b := n.ids.netherrack
					if s < 0 {
						b = n.ids.lava
						if j*8 >= SeaLevel {
							b = n.ids.air
						}
					}
					c.fillCell(i, j, k, uint16(b))
					continue
				}
				for dx := range 4 {
					tx := 0.25 * float32(dx)
					for dz := range 4 {
						tz := 0.25 * float32(dz)
						z00 := lerp(tz, densityAt(&d, i, j, k), densityAt(&d, i, j, k+1))
						z10 := lerp(tz, densityAt(&d, i+1, j, k), densityAt(&d, i+1, j, k+1))
						z01 := lerp(tz, densityAt(&d, i, j+1, k), densityAt(&d, i, j+1, k+1))
						z11 := lerp(tz, densityAt(&d, i+1, j+1, k), densityAt(&d, i+1, j+1, k+1))
						lo, hi := lerp(tx, z00, z10), lerp(tx, z01, z11)
						for dy := range 8 {
							y := j*8 + dy
							b := n.ids.lava
							if y >= SeaLevel {
								b = n.ids.air
							}
							if lerp(0.125*float32(dy), lo, hi) > 0 {
								b = n.ids.netherrack
							}
							c.set(i*4+dx, y, k*4+dz, b)
						}
					}
				}
			}
		}
	}
}

// densitySize is the number of density corners in a chunk.
const densitySize = noise.GridXZ * gridY * noise.GridXZ

// densityAt returns the density corner (i, j, k) of d.
func densityAt(d *[densitySize]float32, i, j, k int) float32 {
	return d[(i*noise.GridXZ+k)*gridY+j]
}

// cellSign is 1 when all eight corners of cell (i, j, k) are above 0, -1 when
// none is, and 0 when they are mixed. A blend of numbers of one sign keeps the
// sign, so a cell that is not mixed is one block throughout.
func cellSign(d *[densitySize]float32, i, j, k int) int {
	above := 0
	for _, c := range [4]int{(i*noise.GridXZ + k) * gridY, (i*noise.GridXZ + k + 1) * gridY,
		((i+1)*noise.GridXZ + k) * gridY, ((i+1)*noise.GridXZ + k + 1) * gridY} {
		if d[c+j] > 0 {
			above++
		}
		if d[c+j+1] > 0 {
			above++
		}
	}
	switch above {
	case 0:
		return -1
	case 8:
		return 1
	}
	return 0
}

// fillCell fills the 4x8x4 blocks of density cell (i, j, k) with b.
func (c *Chunk) fillCell(i, j, k int, b uint16) {
	for y := j * 8; y < j*8+8; y++ {
		for z := k * 4; z < k*4+4; z++ {
			row := c.Blocks[y<<8|z<<4|i*4:][:4]
			row[0], row[1], row[2], row[3] = b, b, b, b
		}
	}
}

// lerp blends a toward b by t.
func lerp(t, a, b float32) float32 { return a + t*(b-a) }
