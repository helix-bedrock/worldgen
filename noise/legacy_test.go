package noise

import (
	"math"
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
)

// addGridDirect is addGrid without its height table, as BDS computes it. It adds this octave, times invAmp, to every corner of the grid whose
// first corner is at (x0, y0, z0) in cell units, with the per-axis input
// scale s. It copies BDS's sampler exactly:
//
//   - corners are visited x, then z, then y;
//   - the y offset fed to the gradients is frac - floor(frac/sy)*sy (the
//     "y fudge"), while smoothing uses the plain fraction;
//   - when a corner's y lattice cell equals the previous corner's, the eight
//     gradient products are not recomputed: the previous corner's are reused,
//     even across columns. BDS never resets this between columns, so the
//     lowest octaves carry values over from one column to the next.
func (n *legacyOctave) addGridDirect(out []float32, nxz, ny int, x0, y0, z0 float32, sx, sy, sz, invAmp float32) {
	start := 0*sy + n.oy
	startCell := int32(start)
	startFrac := start - float32(int32(start))
	lastCell := int32(-1)
	var cache [4]float32
	idx := 0
	for i := range nxz {
		fx := (float32(i)+x0)*sx + n.ox
		flx := floor32(fx)
		xi := int32(uint8(int32(flx)))
		xf := fx - flx
		xs := smooth(xf)
		for k := range nxz {
			fz := (float32(k)+z0)*sz + n.oz
			flz := floor32(fz)
			zi := int32(uint8(int32(flz)))
			zf := fz - flz
			zs := smooth(zf)
			for j := range ny {
				fy := (float32(j)+y0)*sy + n.oy
				fly := floor32(fy)
				yi := int32(uint8(int32(fly)))
				yf := fy - fly
				compute := true
				var yUse float32
				if startCell != int32(fy) {
					if yi == lastCell {
						compute = false
					} else {
						yUse = yf - floor32(yf/sy)*sy
					}
				} else {
					yUse = startFrac
				}
				if compute {
					a := n.p[xi] + yi
					aa, ab := n.p[a], n.p[a+1]
					b := n.p[xi+1] + yi
					ba, bb := n.p[b], n.p[b+1]
					d0 := grad(int(n.p[aa+zi]), xf, yUse, zf)
					d1 := grad(int(n.p[ba+zi]), xf-1, yUse, zf)
					d2 := grad(int(n.p[ab+zi]), xf, yUse-1, zf)
					d3 := grad(int(n.p[bb+zi]), xf-1, yUse-1, zf)
					d4 := grad(int(n.p[aa+zi+1]), xf, yUse, zf-1)
					d5 := grad(int(n.p[ba+zi+1]), xf-1, yUse, zf-1)
					d6 := grad(int(n.p[ab+zi+1]), xf, yUse-1, zf-1)
					d7 := grad(int(n.p[bb+zi+1]), xf-1, yUse-1, zf-1)
					cache = [4]float32{lerp(xs, d0, d1), lerp(xs, d2, d3), lerp(xs, d4, d5), lerp(xs, d6, d7)}
					lastCell = yi
				}
				ys := smooth(yf)
				l0 := lerp(ys, cache[0], cache[1])
				l1 := lerp(ys, cache[2], cache[3])
				out[idx] += lerp(zs, l0, l1) * invAmp
				idx++
			}
		}
	}
}

// TestAddGrid checks the grid sampler against the direct one bit for bit, at
// the scales and grid sizes the dimensions use.
func TestAddGrid(t *testing.T) {
	r := rand.NewMT(5)
	for _, g := range []struct {
		nxz, ny int
		xz, y   float32
	}{{5, 41, 684.412, 684.412}, {5, 41, 8.55515, 4.277575}, {5, 17, 684.412, 2053.2358}, {5, 17, 8.55515, 34.220596}, {3, 33, 17.1103, 4.277575}} {
		for at := range 40 {
			n := newLegacyOctave(r)
			a := float32(math.Ldexp(1, -at%16))
			x0, z0 := float32(r.IntN(2_000_000)-1_000_000), float32(r.IntN(2000)-1000)
			y0 := float32(at%3) * -4
			got, want := make([]float32, g.nxz*g.nxz*g.ny), make([]float32, g.nxz*g.nxz*g.ny)
			n.addGrid(got, g.nxz, g.ny, x0, y0, z0, g.xz*a, g.y*a, g.xz*a, 1/a)
			n.addGridDirect(want, g.nxz, g.ny, x0, y0, z0, g.xz*a, g.y*a, g.xz*a, 1/a)
			for i := range want {
				if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
					t.Fatalf("grid %v at %v, %v, %v, corner %d: %v, want %v", g, x0, y0, z0, i, got[i], want[i])
				}
			}
		}
	}
}

// BenchmarkAddGrid samples one chunk's grid of the overworld's first limit
// noise.
func BenchmarkAddGrid(b *testing.B) {
	o := NewLegacyOctaves(rand.NewMT(5), 16)
	var out GridValues
	b.ReportAllocs()
	for i := range b.N {
		o.AddGrid(out[:], GridY, float32(i*4), 0, 8, limitScale, limitScale)
	}
}
