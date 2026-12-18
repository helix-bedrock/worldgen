package overworld

import (
	"math"

	"github.com/helix-bedrock/worldgen/structure"
)

// Terrain encapsulation of data-driven jigsaw structures (trial chambers),
// matching BDS 1.26.70: every piece wraps itself in solid ground that fades
// out over 12 blocks, and every jigsaw connection adds a beard (solid below
// the connection's ground height, carved above it). Both go into one sum,
// in float64, which is added to the block density after the noodle caves and
// before the other terrain adjustments.

// encapsulateTable is the 24x24x24 falloff table of encapsulation, indexed
// z + 24y + 576x with each axis offset by 12: 1 - |p|/6 with p the offset
// halved, at least 0, stored as float32 as BDS does.
func encapsulateTable() []float32 {
	t := make([]float32, 24*24*24)
	for a := range 24 {
		fa := float64(a-12) * 0.5
		for b := range 24 {
			fb := float64(b-12) * 0.5
			for c := range 24 {
				fc := float64(c-12) * 0.5
				v := 1 - math.Sqrt(fc*fc+fb*fb+fa*fa)*(1.0/6)
				t[c+24*b+576*a] = float32(max(v, 0))
			}
		}
	}
	return t
}

// encapsulation is what the encapsulating structures near one chunk add to
// the terrain density.
type encapsulation struct {
	// boxes are the piece boxes that reach the chunk within 12 blocks.
	boxes []structure.Box
	// junctions are the jigsaw junctions (x, ground y, z) near the chunk.
	junctions [][3]int32
}

// encapsulations lists the pieces and junctions of encapsulating
// structures near chunk (cx, cz); nil when there are none.
func (o *Overworld) encapsulations(cx, cz int32) *encapsulation {
	var e encapsulation
	area := structure.NewBox(cx*16-12, MinY, cz*16-12, cx*16+27, MaxY-1, cz*16+27)
	for _, d := range o.dataJigsaws {
		if !d.encapsulate {
			continue
		}
		d.near(o, cx, cz, func(s *djStructure) {
			if !s.bb.Intersects(area) {
				return
			}
			for _, p := range s.pieces {
				if p.BB.Intersects(area) {
					e.boxes = append(e.boxes, p.BB)
				}
			}
			for _, j := range s.junctions {
				if area.Contains(j) {
					e.junctions = append(e.junctions, j)
				}
			}
		})
	}
	if e.boxes == nil && e.junctions == nil {
		return nil
	}
	return &e
}

// encapsulationAt is the density e adds at block (x, y, z): 0.8 times the falloff of the
// distance to each piece box, plus 0.4 times the beard of each junction.
func (o *Overworld) encapsulationAt(e *encapsulation, x, y, z int32) float64 {
	var sum float64
	for _, b := range e.boxes {
		dx := max(b.X0-x, x-b.X1, 0)
		dz := max(b.Z0-z, z-b.Z1, 0)
		dy := max(b.Y0-y, y-b.Y1, 0)
		if dx >= 12 || dy >= 12 || dz >= 12 {
			continue
		}
		sum += float64(o.encTable[dy+24*dz+576*dx+7212]) * 0.8
	}
	var js float64
	for _, j := range e.junctions {
		js += float64(o.kernelAt(x-j[0], y-j[1], z-j[2])) * 0.4
	}
	return sum + js
}
