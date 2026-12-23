package overworld

import (
	"math"

	"github.com/helix-bedrock/worldgen/structure"
)

// Terrain adjustments around structure pieces, after BDS 1.26.52
// (FeatureTerrainAdjustments). Ancient city pieces register a "beard and
// shaver" (setBeardAndShaver, with 1.0 and 5.0) in every
// chunk their box reaches within 12 blocks; the terrain fill
// adds the adjustment to each block's density after the
// noodle caves and before the aquifer. Below a piece's ground level it
// fills, above it carves, which leaves the city standing in a cave.

// beardKernel is BDS's 24x24x24 beard kernel, indexed
// (y) + 24(x) + 576(z), computed in float32 as BDS does, with the
// fast inverse square root.
func beardKernel() []float32 {
	k := make([]float32, 24*24*24)
	e := float32(2.7182817)
	for z := range int32(24) {
		for x := range int32(24) {
			r2 := (z-12)*(z-12) + (x-12)*(x-12)
			r16 := float32(r2) * 0.0625
			r1 := float32(r2) * 0.5
			for y := range int32(24) {
				fy := float32(float64(y-12) + 0.5)
				y2 := float32(fy * fy)
				ex := float32(math.Pow(float64(e), float64(-(float32(y2*0.0625) + r16))))
				h := float32(float32(y2*0.5) + r1)
				g := math.Float32frombits(0x5F3759DF - math.Float32bits(h)>>1)
				inv := float32(float32(1.5-float32(float32(h*0.5)*g)*g) * g)
				k[y+24*x+576*z] = float32(float32(-fy*inv)*0.5) * ex
			}
		}
	}
	return k
}

// kernelAt is the kernel at an offset, 0 outside [-12, 11] on any axis.
func (o *Overworld) kernelAt(dx, dy, dz int32) float32 {
	if dx < -12 || dx > 11 || dy < -12 || dy > 11 || dz < -12 || dz > 11 {
		return 0
	}
	return o.kernel[dy+24*dx+576*dz+7212]
}

// beardShaver is one registered beard and shaver: the piece box widened by
// 2, its ground level, and a sphere around its middle.
type beardShaver struct {
	x0, y0, z0, x1, y1, z1 int32
	ground, cx, cz         int32
	radius                 float32
}

const (
	// shaverBelow and shaverAbove widen the sphere below and above the
	// ground level (the two floats of setBeardAndShaver for cities).
	shaverBelow = 1.0
	shaverAbove = 5.0
)

func newBeardShaver(bb structure.Box, groundDelta int32) beardShaver {
	w, d := bb.X1-bb.X0+5, bb.Z1-bb.Z0+5
	return beardShaver{
		x0: bb.X0 - 2, y0: bb.Y0, z0: bb.Z0 - 2, x1: bb.X1 + 2, y1: bb.Y1, z1: bb.Z1 + 2,
		ground: bb.Y0 + groundDelta, cx: w/2 + bb.X0 - 2, cz: d/2 + bb.Z0 - 2,
		radius: max(float32(d)*0.5, float32(w)*0.5),
	}
}

// cityAdjustments lists the beard and shavers registered in chunk
// (chunkX, chunkZ), in the order BDS registers them: by city, then by piece
// in assembly order. It is nil when there are none.
func (o *Overworld) cityAdjustments(chunkX, chunkZ int32) []beardShaver {
	if o.city == nil {
		return nil
	}
	var out []beardShaver
	r := int32(cityReach + 1)
	r0x, r1x := structure.Region(chunkX-r, o.place[skAncientCity].spacing), structure.Region(chunkX+r, o.place[skAncientCity].spacing)
	r0z, r1z := structure.Region(chunkZ-r, o.place[skAncientCity].spacing), structure.Region(chunkZ+r, o.place[skAncientCity].spacing)
	for rx := r0x; rx <= r1x; rx++ {
		for rz := r0z; rz <= r1z; rz++ {
			c := o.cityAt(rx, rz)
			if c == nil {
				continue
			}
			for _, p := range c.pieces {
				// A piece is registered in the chunks its box reaches within
				// 12 blocks.
				if (p.BB.X0-12)>>4 <= chunkX && chunkX <= (p.BB.X1+12)>>4 &&
					(p.BB.Z0-12)>>4 <= chunkZ && chunkZ <= (p.BB.Z1+12)>>4 {
					out = append(out, newBeardShaver(p.BB, p.Ground))
				}
			}
		}
	}
	return out
}

// beardBox is one registered beard (kind 0 of a jigsaw
// piece: every rigid village piece): the piece box widened by 2 on x and z,
// and its ground level.
type beardBox struct {
	x0, z0, x1, z1, ground int32
}

func newBeardBox(bb structure.Box, groundDelta int32) beardBox {
	return beardBox{x0: bb.X0 - 2, z0: bb.Z0 - 2, x1: bb.X1 + 2, z1: bb.Z1 + 2, ground: bb.Y0 + groundDelta}
}

// villageBeards lists the beards registered in chunk (chunkX, chunkZ): the
// rigid pieces of the villages that reach it within 12 blocks, by village
// region, then in assembly order. It is nil when there are none.
func (o *Overworld) villageBeards(chunkX, chunkZ int32) []beardBox {
	if o.jigsaw == nil {
		return nil
	}
	var out []beardBox
	r0x, r1x := structure.Region(chunkX-7, o.place[skVillage].spacing), structure.Region(chunkX+7, o.place[skVillage].spacing)
	r0z, r1z := structure.Region(chunkZ-7, o.place[skVillage].spacing), structure.Region(chunkZ+7, o.place[skVillage].spacing)
	for rx := r0x; rx <= r1x; rx++ {
		for rz := r0z; rz <= r1z; rz++ {
			sx, sz := o.villagePick(rx, rz)
			v := o.villageAt(sx, sz)
			if v == nil {
				continue
			}
			for _, p := range v.pieces {
				// Feature pieces get a beard too, from their empty box at
				// the feature position (seen in BDS for a desert cactus).
				if p.Element.TerrainMatching {
					continue
				}
				if (p.BB.X0-12)>>4 <= chunkX && chunkX <= (p.BB.X1+12)>>4 &&
					(p.BB.Z0-12)>>4 <= chunkZ && chunkZ <= (p.BB.Z1+12)>>4 {
					out = append(out, newBeardBox(p.BB, p.Ground))
				}
			}
		}
	}
	return out
}

// adjustments is what the structures near a chunk, or near a cell of it, add to the density of
// the terrain. Each list is in the order BDS registers its pieces in.
type adjustments struct {
	// shavers are the pieces of ancient cities.
	shavers []beardShaver
	// beards are the rigid pieces of villages.
	beards []beardBox
	// bury are the pieces of strongholds, covered in ground.
	bury []structure.Box
	// enc is what data-driven structures add, nil for nothing.
	enc *encapsulation
	// encBuf is the memory of enc in an adjustments made by within.
	encBuf encapsulation
}

// any reports whether a structure is registered in the chunk, even where it adds nothing.
func (a *adjustments) any() bool {
	return a.shavers != nil || a.beards != nil || a.bury != nil || a.enc != nil
}

// within narrows a to what adds to the density of a block in area, in the same order, using
// buf's memory; nil when that is nothing. The sums over what is left are the same: all that is
// left out adds 0 there.
func (a *adjustments) within(area structure.Box, buf *adjustments) *adjustments {
	if !a.any() {
		return nil
	}
	near := reaching(area)
	buf.shavers, buf.beards, buf.bury = buf.shavers[:0], buf.beards[:0], buf.bury[:0]
	for i := range a.shavers {
		if a.shavers[i].shaped().Intersects(near) {
			buf.shavers = append(buf.shavers, a.shavers[i])
		}
	}
	for _, b := range a.beards {
		if b.onGround().Intersects(near) {
			buf.beards = append(buf.beards, b)
		}
	}
	for _, b := range a.bury {
		if b.Intersects(near) {
			buf.bury = append(buf.bury, b)
		}
	}
	buf.enc = a.enc.within(area, &buf.encBuf)
	if len(buf.shavers)+len(buf.beards)+len(buf.bury) == 0 && buf.enc == nil {
		return nil
	}
	return buf
}

// shaped is the box b fills and carves around: its piece from the ground level up.
func (b *beardShaver) shaped() structure.Box {
	return structure.NewBox(b.x0, min(b.ground, b.y1), b.z0, b.x1, max(b.ground, b.y1), b.z1)
}

// adjustedDensity is density d at block (x, y, z) with what a adds to it.
func (o *Overworld) adjustedDensity(a *adjustments, d float32, x, y, z int32) float32 {
	if a.enc != nil {
		// Encapsulation is summed in float64 and added first, as BDS does.
		d = float32(float64(d) + o.encapsulationAt(a.enc, x, y, z))
	}
	s := o.adjust(a.shavers, a.beards, x, y, z)
	// Bury fills only where the terrain is not solid so far.
	if len(a.bury) != 0 && !(float32(d+s) > 0) {
		s = float32(s + buryAt(a.bury, x, y, z))
	}
	return float32(s + d)
}

// adjust is the density added at block (x, y, z) by the beard and shavers,
// then the beards (the first two loops of).
func (o *Overworld) adjust(bs []beardShaver, beards []beardBox, x, y, z int32) float32 {
	var sum float32
	for i := range bs {
		b := &bs[i]
		dx := max(x-b.x1, b.x0-x, 0)
		dz := max(z-b.z1, b.z0-z, 0)
		if dx > 11 || dz > 11 {
			// The kernel is 0 there; adding 0 leaves the sum as it is.
			continue
		}
		cy := b.ground
		if y > b.ground {
			cy = y
		}
		if y > b.y1 {
			cy = b.y1
		}
		dy := y - cy
		k := o.kernelAt(dx, dy, dz)
		if k == 0 {
			continue
		}
		fx, fy, fz := float32(x-b.cx), float32(dy), float32(z-b.cz)
		dist := float32(math.Sqrt(float64(float32(float32(fz*fz) + float32(float32(fx*fx)+float32(fy*fy))))))
		r := b.radius + shaverBelow
		if y > b.ground {
			r = b.radius + shaverAbove
		}
		var w float32
		if r > 0 && dist <= r {
			w = float32(1.5 - float32(dist/r))
		}
		sum = float32(sum + float32(k*w))
	}
	for i := range beards {
		b := &beards[i]
		dx := max(b.x0-x, x-b.x1, 0)
		dz := max(b.z0-z, z-b.z1, 0)
		sum = float32(sum + float32(o.kernelAt(dx, y-b.ground, dz)*0.8))
	}
	return sum
}
