package noise

import "github.com/helix-bedrock/worldgen/rand"

// legacyOctave is one octave of the old-style Perlin noise the terrain's base
// 3D noise is built from. Unlike Perlin, its origin is drawn with nextFloat,
// and it is only sampled on a whole density grid at once, the way BDS does
// (see AddGrid).
type legacyOctave struct {
	ox, oy, oz float32
	p          [512]int32
}

// originDraw draws one origin coordinate in [0, 1). An xoroshiro generator
// gives it from 53 bits, rounded to float32, where Float would cut it to 24.
func originDraw(r Random) float32 {
	if x, ok := r.(*rand.Xoroshiro); ok {
		return float32(x.Double())
	}
	return r.Float()
}

func newLegacyOctave(r Random) legacyOctave {
	var n legacyOctave
	n.ox = originDraw(r) * 256
	n.oy = originDraw(r) * 256
	n.oz = originDraw(r) * 256
	for i := range 256 {
		n.p[i] = int32(i)
	}
	for i := range int32(256) {
		j := i + r.IntN(256-i)
		n.p[i], n.p[j] = n.p[j], n.p[i]
		n.p[i+256] = n.p[i]
	}
	return n
}

// Grid is the density grid's layout: 5 x 41 x 5 corners, index
// (x*5+z)*41 + y.
const (
	GridXZ = 5
	GridY  = 41
)

// GridValues holds one value per density grid corner.
type GridValues [GridXZ * GridY * GridXZ]float32

// addGrid adds this octave, times invAmp, to every corner of the grid whose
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
func (n *legacyOctave) addGrid(out []float32, nxz, ny int, x0, y0, z0 float32, sx, sy, sz, invAmp float32) {
	// What depends on the height alone is worked out once for all columns.
	var levels [maxGridY]gridLevel
	ls := levels[:ny]
	start := 0*sy + n.oy
	startCell := int32(start)
	startFrac := start - float32(int32(start))
	for j := range ls {
		l := &ls[j]
		fy := (float32(j)+y0)*sy + n.oy
		fly := floor32(fy)
		l.cell = int32(uint8(int32(fly)))
		yf := fy - fly
		l.smooth = smooth(yf)
		if startCell == int32(fy) {
			l.fresh = true
			l.frac = startFrac
		} else {
			l.frac = yf - floor32(yf/sy)*sy
		}
	}
	lastCell := int32(-1)
	var c0, c1, c2, c3 float32
	for i := range nxz {
		fx := (float32(i)+x0)*sx + n.ox
		flx := floor32(fx)
		xi := int32(uint8(int32(flx)))
		xf := fx - flx
		xs := smooth(xf)
		pa, pb := n.p[xi], n.p[xi+1]
		for k := range nxz {
			fz := (float32(k)+z0)*sz + n.oz
			flz := floor32(fz)
			zi := int32(uint8(int32(flz)))
			zf := fz - flz
			zs := smooth(zf)
			row := out[(i*nxz+k)*ny:][:len(ls)]
			for j := range ls {
				l := &ls[j]
				if l.fresh || l.cell != lastCell {
					yf := l.frac
					a, b := pa+l.cell, pb+l.cell
					aa, ab := n.p[a]+zi, n.p[a+1]+zi
					ba, bb := n.p[b]+zi, n.p[b+1]+zi
					c0 = lerp(xs, grad(int(n.p[aa]), xf, yf, zf), grad(int(n.p[ba]), xf-1, yf, zf))
					c1 = lerp(xs, grad(int(n.p[ab]), xf, yf-1, zf), grad(int(n.p[bb]), xf-1, yf-1, zf))
					c2 = lerp(xs, grad(int(n.p[aa+1]), xf, yf, zf-1), grad(int(n.p[ba+1]), xf-1, yf, zf-1))
					c3 = lerp(xs, grad(int(n.p[ab+1]), xf, yf-1, zf-1), grad(int(n.p[bb+1]), xf-1, yf-1, zf-1))
					lastCell = l.cell
				}
				row[j] += lerp(zs, lerp(l.smooth, c0, c1), lerp(l.smooth, c2, c3)) * invAmp
			}
		}
	}
}

// maxGridY is the most corners a sampled grid has along y.
const maxGridY = GridY

// gridLevel is what addGrid needs to know of one height of its grid.
type gridLevel struct {
	// cell is the lattice cell, frac the y offset fed to the gradients and
	// smooth the smoothed plain fraction.
	cell         int32
	frac, smooth float32
	// fresh marks a height whose gradients are computed even when the corner
	// before it was in the same cell.
	fresh bool
}

// Blended is the terrain's base 3D noise: a selector noise blends two limit
// noises. It is sampled on a whole density grid per chunk. It is immutable
// after creation and safe for concurrent use.
type Blended struct {
	limitA, limitB, selector []legacyOctave
}

// NewBlended draws 16 octaves of the first limit noise, 16 of the second,
// then 8 of the selector, in that order, from r ("minecraft:terrain").
func NewBlended(r *rand.Xoroshiro) *Blended {
	b := &Blended{}
	for _, set := range []*[]legacyOctave{&b.limitA, &b.limitB, &b.selector} {
		n := 16
		if set == &b.selector {
			n = 8
		}
		*set = make([]legacyOctave, n)
		for i := range *set {
			(*set)[i] = newLegacyOctave(r)
		}
	}
	return b
}

// Selector scales, per octave amplitude 1.
const (
	selectorScaleXZ = 8.55515
	selectorScaleY  = 4.277575
	limitScale      = 684.412
)

func addOctaves(octs []legacyOctave, out *GridValues, x0, y0, z0, sxz, sy float32) {
	a := float32(1)
	for i := range octs {
		octs[i].addGrid(out[:], GridXZ, GridY, x0, y0, z0, sxz*a, sy*a, sxz*a, 1/a)
		a *= 0.5
	}
}

// Grid fills out with the blended value at every corner of the grid whose
// first corner is (x0, y0, z0) in cell units (4 blocks across, 8 tall).
func (b *Blended) Grid(out *GridValues, x0, y0, z0 float32) {
	var sel, lo, hi GridValues
	addOctaves(b.selector, &sel, x0, y0, z0, selectorScaleXZ, selectorScaleY)
	addOctaves(b.limitA, &lo, x0, y0, z0, limitScale, limitScale)
	addOctaves(b.limitB, &hi, x0, y0, z0, limitScale, limitScale)
	for i := range out {
		v := lo[i] * 0.001953125
		t := (sel[i]/10 + 1) * 0.5
		if t >= 0 {
			if t <= 1 {
				v += (hi[i]*0.001953125 - v) * t
			} else {
				v = hi[i] * 0.001953125
			}
		}
		out[i] = v
	}
}

// LegacyOctaves is a sum of old-style Perlin octaves, sampled on a whole
// grid of GridXZ x ny x GridXZ corners at once, as the Nether's and the
// End's terrain noises are. It is immutable after creation and safe for
// concurrent use.
type LegacyOctaves struct {
	octs  []legacyOctave
	scale float32
}

// NewLegacyOctaves draws n octaves from r, in order, as BDS does.
func NewLegacyOctaves(r Random, n int) *LegacyOctaves {
	o := &LegacyOctaves{octs: make([]legacyOctave, n)}
	var sum float32
	a := float32(1)
	for i := range o.octs {
		o.octs[i] = newLegacyOctave(r)
		sum += 1 / a
		a *= 0.5
	}
	if sum != 0 {
		o.scale = 1 / sum
	}
	return o
}

// Scale is 1 over the octaves' summed weights, which callers multiply a
// sample by to bring it to about [-1, 1].
func (o *LegacyOctaves) Scale() float32 { return o.scale }

// AddGrid adds the octave sum to out, a grid of GridXZ x ny x GridXZ
// corners, index (x*GridXZ+z)*ny + y, whose first corner is (x0, y0, z0)
// in cell units. Octave i is sampled at input scale s*2^-i and weighted
// 2^i, as BDS does per octave.
func (o *LegacyOctaves) AddGrid(out []float32, ny int, x0, y0, z0, sxz, sy float32) {
	o.AddGridN(out, GridXZ, ny, x0, y0, z0, sxz, sy)
}

// AddGridN is AddGrid on a grid nxz corners wide: the End's is 3.
func (o *LegacyOctaves) AddGridN(out []float32, nxz, ny int, x0, y0, z0, sxz, sy float32) {
	a := float32(1)
	for i := range o.octs {
		o.octs[i].addGrid(out, nxz, ny, x0, y0, z0, sxz*a, sy*a, sxz*a, 1/a)
		a *= 0.5
	}
}

// Sample returns the octave sum at one point: octave i at input scale 2^-i,
// weighted 2^i, as BDS does. The caller applies the set's scale.
func (o *LegacyOctaves) Sample(x, y, z float32) float32 {
	var v float32
	a := float32(1)
	for i := range o.octs {
		v += o.octs[i].sample(x*a, y*a, z*a) / a
		a *= 0.5
	}
	return v
}

// sample is one octave at one point, lerped along x, then y, then z.
func (n *legacyOctave) sample(x, y, z float32) float32 {
	x, y, z = x+n.ox, y+n.oy, z+n.oz
	flx, fly, flz := floor32(x), floor32(y), floor32(z)
	xi, yi, zi := int32(uint8(int32(flx))), int32(uint8(int32(fly))), int32(uint8(int32(flz)))
	xf, yf, zf := x-flx, y-fly, z-flz
	xs, ys, zs := smooth(xf), smooth(yf), smooth(zf)
	a := n.p[xi] + yi
	aa, ab := n.p[a], n.p[a+1]
	b := n.p[xi+1] + yi
	ba, bb := n.p[b], n.p[b+1]
	l0 := lerp(ys, lerp(xs, grad(int(n.p[aa+zi]), xf, yf, zf), grad(int(n.p[ba+zi]), xf-1, yf, zf)),
		lerp(xs, grad(int(n.p[ab+zi]), xf, yf-1, zf), grad(int(n.p[bb+zi]), xf-1, yf-1, zf)))
	l1 := lerp(ys, lerp(xs, grad(int(n.p[aa+zi+1]), xf, yf, zf-1), grad(int(n.p[ba+zi+1]), xf-1, yf, zf-1)),
		lerp(xs, grad(int(n.p[ab+zi+1]), xf, yf-1, zf-1), grad(int(n.p[bb+zi+1]), xf-1, yf-1, zf-1)))
	return lerp(zs, l0, l1)
}
