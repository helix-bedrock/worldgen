// Package feature holds feature shapes shared by the dimensions' generators.
// Each shape draws from the caller's random exactly as BDS does and reports
// the blocks it covers; the caller decides what to place there.
package feature

import (
	"math"

	"github.com/helix-bedrock/helix-data/sinetable"
	"github.com/helix-bedrock/worldgen/rand"
)

type oreSphere struct{ x, y, z, r2, r float32 }

// oreDisc is a sphere of a vein as one column of blocks meets it.
type oreDisc struct {
	y, r2  float32 // its middle's height and its squared radius
	xx, zz float32 // the squared distances of the column from its middle
}

// holds reports whether the sphere holds the block with its middle at height fy.
func (d *oreDisc) holds(fy float32) bool {
	ddy := fy - d.y
	return d.r2 > d.zz+(d.xx+ddy*ddy)
}

// anyHolds reports whether one of discs does, and which. It looks at the one at last first: a
// block's neighbour is mostly in the same sphere.
func anyHolds(discs []oreDisc, last int, fy float32) (int, bool) {
	if discs[last].holds(fy) {
		return last, true
	}
	for i := range discs {
		if discs[i].holds(fy) {
			return i, true
		}
	}
	return last, false
}

// oreLine is the line a vein's spheres lie on. BDS skips a block farther from
// the line than the largest sphere's radius before it looks at the spheres.
// No sphere holds such a block, but the distance is taken in world
// coordinates, whose float steps grow away from the world's centre: there a
// block on the edge of a sphere is skipped now and then.
type oreLine struct {
	x, y, z    float32 // the start of the line
	dx, dy, dz float32 // its direction, 0 for a line without length
	hx, hz     float32 // its direction seen from above
	r2         float32 // the largest sphere's squared radius
}

// minLineLength is the length under which a line has no direction.
const minLineLength = 0.0001

// newOreLine returns the line from (x, y, z) along (dx, dy, dz).
func newOreLine(x, y, z, dx, dy, dz float32) oreLine {
	l := oreLine{x: x, y: y, z: z}
	if n := sqrt32((dx*dx + dy*dy) + dz*dz); n >= minLineLength {
		l.dx, l.dy, l.dz = dx/n, dy/n, dz/n
	}
	if n := sqrt32(l.dx*l.dx + l.dz*l.dz); n >= minLineLength {
		l.hx, l.hz = l.dx/n, l.dz/n
	}
	return l
}

func sqrt32(v float32) float32 { return float32(math.Sqrt(float64(v))) }

// nearColumn reports whether the column at (x, z) is near the line seen from
// above.
func (l *oreLine) nearColumn(x, z float32) bool {
	t := l.hz*(z-l.z) + (x-l.x)*l.hx
	ex, ez := x-(t*l.hx+l.x), z-(t*l.hz+l.z)
	return ex*ex+ez*ez <= l.r2
}

// near reports whether (x, y, z) is near the line.
func (l *oreLine) near(x, y, z float32) bool {
	t := ((y-l.y)*l.dy + (x-l.x)*l.dx) + (z-l.z)*l.dz
	ex, ey, ez := x-(t*l.dx+l.x), y-(t*l.dy+l.y), z-(t*l.dz+l.z)
	return (ex*ex+ey*ey)+ez*ez <= l.r2
}

// OreVein draws the vein of minecraft:ore_feature, as BDS does:
// count spheres along a short line through (x+8, y, z+8). It
// calls visit for every block inside a sphere, in BDS's order, x outer, then
// z, then y. Draw order: angle, start y, end y, then one radius per sphere;
// visit may draw too (air-exposure rolls), as BDS does while placing. It
// returns false when every sphere was dropped.
func OreVein(count int32, x, y, z int32, r *rand.MT, visit func(bx, by, bz int32)) bool {
	countF := float32(count)
	a := r.Float() * 3.1415927 * 10430.378
	sinA := sinetable.Table()[uint16(int32(a))]
	cosA := sinetable.Table()[uint16(int32(a+16384))]
	s := countF * 0.125
	sx := sinA * s
	cz := s * cosA
	startZ := (cz + 8) + float32(z)
	startX := (sx + 8) + float32(x)
	startY := (float32(r.IntN(3)) + -2) + float32(y)
	endZ := float32(z) + (8 - cz)
	endX := (8 - sx) + float32(x)
	endY := (float32(r.IntN(3)) + -2) + float32(y)
	dx, dy, dz := endX-startX, endY-startY, endZ-startZ

	inv := 1 / countF
	invPi := inv * 3.1415927
	var sphereBuf [64]oreSphere
	spheres := sphereBuf[:0]
	if int(count) > len(sphereBuf) {
		spheres = make([]oreSphere, 0, count)
	}
	spheres = spheres[:count]
	for i := range spheres {
		fi := float32(i)
		sp := &spheres[i]
		sp.x = inv*(fi*dx) + startX
		sp.y = inv*(fi*dy) + startY
		sp.z = (dz*fi)*inv + startZ
		nf := r.Float()
		sv := sinetable.At((fi * invPi) * 10430.378)
		rr := ((sv+1)*((nf*countF)*0.0625) + 1) * 0.5
		sp.r2 = rr * rr
		sp.r = float32(math.Sqrt(float64(sp.r2)))
	}
	// Drop spheres that a later, larger sphere contains. Filtering in place
	// is safe: only spheres after i are read once i is written.
	kept := spheres[:0]
	for i := range spheres {
		si := spheres[i]
		inside := false
		for j := i + 1; j < len(spheres); j++ {
			sj := spheres[j]
			ddz, ddx, ddy := sj.z-si.z, sj.x-si.x, sj.y-si.y
			d := float32(math.Sqrt(float64(ddz*ddz + (ddx*ddx + ddy*ddy))))
			if !(si.r > sj.r) && sj.r > d+si.r {
				inside = true
				break
			}
		}
		if !inside {
			kept = append(kept, si)
		}
	}
	if len(kept) == 0 {
		return false
	}
	minX, minY, minZ := int32(math.MaxInt32), int32(math.MaxInt32), int32(math.MaxInt32)
	maxX, maxY, maxZ := int32(math.MinInt32), int32(math.MinInt32), int32(math.MinInt32)
	for _, sp := range kept {
		minX = min(minX, int32(math.Floor(float64(sp.x-sp.r))))
		minY = min(minY, int32(math.Floor(float64(sp.y-sp.r))))
		minZ = min(minZ, int32(math.Floor(float64(sp.z-sp.r))))
		maxX = max(maxX, int32(math.Floor(float64(sp.x+sp.r))))
		maxY = max(maxY, int32(math.Floor(float64(sp.y+sp.r))))
		maxZ = max(maxZ, int32(math.Floor(float64(sp.z+sp.r))))
	}
	line := newOreLine(startX, startY, startZ, dx, dy, dz)
	for _, sp := range kept {
		line.r2 = max(line.r2, sp.r2)
	}
	// A sphere can hold a block only if the block's x (then z) distance
	// alone is inside it: float sums of squares never shrink, so this
	// prefilter is exact and the blocks are visited in the same order.
	var slabBuf [64]oreSphere
	var colBuf [64]oreDisc
	fx := float32(minX) + 0.5
	for bx := minX; bx <= maxX; bx, fx = bx+1, fx+1 {
		slab := slabBuf[:0]
		for _, sp := range kept {
			if ddx := fx - sp.x; sp.r2 > ddx*ddx {
				slab = append(slab, sp)
			}
		}
		if len(slab) == 0 {
			continue
		}
		fz := float32(minZ) + 0.5
		for bz := minZ; bz <= maxZ; bz, fz = bz+1, fz+1 {
			col := colBuf[:0]
			for _, sp := range slab {
				if ddz := fz - sp.z; sp.r2 > ddz*ddz {
					ddx := fx - sp.x
					col = append(col, oreDisc{y: sp.y, r2: sp.r2, xx: ddx * ddx, zz: ddz * ddz})
				}
			}
			if len(col) == 0 || !line.nearColumn(fx, fz) {
				continue
			}
			fy, last, in := float32(minY)+0.5, 0, false
			for by := minY; by <= maxY; by, fy = by+1, fy+1 {
				if last, in = anyHolds(col, last, fy); in && line.near(fx, fy, fz) {
					visit(bx, by, bz)
				}
			}
		}
	}
	return true
}
