package overworld

import (
	"math"

	"github.com/helix-bedrock/worldgen/structure"
)

// Terrain adjustment of data-driven jigsaw structures, matching BDS 1.26.70:
// every trial chamber piece wraps itself in solid ground that fades out over
// 12 blocks, every abandoned camp piece has a beard, every trail ruins piece
// is buried, and every jigsaw connection of all three adds another beard
// (solid below the connection's ground height, carved above it). All go into one sum,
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

// encapsulation is what the encapsulating, bearded and buried data-driven structures
// near one chunk add to the terrain density.
type encapsulation struct {
	// boxes are the encapsulated piece boxes that reach the chunk within 12
	// blocks.
	boxes []structure.Box
	// beards are the bearded pieces that reach the chunk within 12 blocks. The
	// pieces of a structure share the ground height of its start piece.
	beards []beardBox
	// buried are the buried pieces that reach the chunk within 12 blocks, with
	// the ground height they share.
	buried []beardBox
	// junctions are the jigsaw junctions (x, ground y, z) near the chunk.
	junctions [][3]int32
}

// encapsulations lists the pieces and junctions of encapsulating, bearded and buried
// structures near chunk (cx, cz); nil when there are none.
func (o *Overworld) encapsulations(cx, cz int32) *encapsulation {
	var e encapsulation
	area := structure.NewBox(cx*16-12, MinY, cz*16-12, cx*16+27, MaxY-1, cz*16+27)
	for _, d := range o.dataJigsaws {
		if !d.encapsulate && !d.beard && !d.bury {
			continue
		}
		d.near(o, cx, cz, func(s *djStructure) {
			if !s.bb.Intersects(area) {
				return
			}
			for _, p := range s.pieces {
				switch {
				case !p.BB.Intersects(area):
				case d.beard:
					e.beards = append(e.beards, groundBox(p))
				case d.bury:
					e.buried = append(e.buried, groundBox(p))
				default:
					e.boxes = append(e.boxes, p.BB)
				}
			}
			for _, j := range s.junctions {
				// BDS leaves out the junctions west and north of the chunk.
				if area.Contains(j) && j[0] >= cx*16 && j[2] >= cz*16 {
					e.junctions = append(e.junctions, j)
				}
			}
		})
	}
	if e.boxes == nil && e.beards == nil && e.buried == nil && e.junctions == nil {
		return nil
	}
	return &e
}

// groundBox is the footprint of p with its ground height.
func groundBox(p *structure.Piece) beardBox {
	return beardBox{x0: p.BB.X0, z0: p.BB.Z0, x1: p.BB.X1, z1: p.BB.Z1, ground: p.BB.Y0 + p.Ground}
}

// encapsulationAt is the density e adds at block (x, y, z): 0.8 times the falloff of the
// distance to each encapsulated box, 0.8 times the beard of each bearded one, the falloff
// around the ground of each buried one (within 6 blocks sideways and 12 up and down), plus 0.4 times the beard of each junction.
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
	for _, b := range e.beards {
		dx := max(b.x0-x, x-b.x1, 0)
		dz := max(b.z0-z, z-b.z1, 0)
		sum += float64(o.kernelAt(dx, y-b.ground, dz)) * 0.8
	}
	for _, b := range e.buried {
		dx := max(b.x0-x, x-b.x1, 0)
		dz := max(b.z0-z, z-b.z1, 0)
		dy := y - b.ground
		if dx >= 6 || dz >= 6 || dy < -12 || dy >= 12 {
			continue
		}
		sum += float64(o.encTable[dy+48*dz+1152*dx+7212])
	}
	var js float64
	for _, j := range e.junctions {
		js += float64(o.kernelAt(x-j[0], y-j[1], z-j[2])) * 0.4
	}
	return sum + js
}
