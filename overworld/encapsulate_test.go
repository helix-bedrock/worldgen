package overworld

import (
	"math/rand/v2"
	"testing"

	"github.com/helix-bedrock/worldgen/structure"
)

// TestEncapsulationWithin checks that the pieces and junctions left for a cell add to every block
// of it exactly what all of them do.
func TestEncapsulationWithin(t *testing.T) {
	o := &Overworld{encTable: encapsulateTable(), kernel: beardKernel()}
	r := rand.New(rand.NewPCG(1, 2))
	at := func() int32 { return r.Int32N(64) }
	var e, buf encapsulation
	for range 6 {
		x, y, z := at(), at(), at()
		e.boxes = append(e.boxes, structure.NewBox(x, y, z, x+at()/8, y+at()/8, z+at()/8))
		e.beards = append(e.beards, beardBox{x0: z, z0: x, x1: z + at()/8, z1: x + at()/8, ground: at()})
		e.buried = append(e.buried, beardBox{x0: y, z0: x, x1: y + at()/8, z1: x + at()/8, ground: at()})
		e.junctions = append(e.junctions, [3]int32{at(), at(), at()})
	}
	none, fewer := 0, 0
	for range 2000 {
		x0, y0, z0 := at()*2-32, at()*2-32, at()*2-32
		cell := e.within(structure.NewBox(x0, y0, z0, x0+cellXZ-1, y0+cellY-1, z0+cellXZ-1), &buf)
		if cell == nil {
			none++
			cell = &encapsulation{}
		} else if len(cell.boxes) < len(e.boxes) {
			fewer++
		}
		for x := x0; x < x0+cellXZ; x++ {
			for y := y0; y < y0+cellY; y++ {
				for z := z0; z < z0+cellXZ; z++ {
					if got, want := o.encapsulationAt(cell, x, y, z), o.encapsulationAt(&e, x, y, z); got != want {
						t.Fatalf("at %d %d %d: %v, want %v", x, y, z, got, want)
					}
				}
			}
		}
	}
	if none == 0 || fewer == 0 {
		t.Errorf("%d cells with nothing near and %d with less, want some of both", none, fewer)
	}
}

// TestAdjustmentsWithin checks that the pieces of cities, villages and strongholds left for a
// cell give every block of it exactly the density all of them do.
func TestAdjustmentsWithin(t *testing.T) {
	o := &Overworld{encTable: encapsulateTable(), kernel: beardKernel()}
	r := rand.New(rand.NewPCG(3, 4))
	at := func() int32 { return r.Int32N(64) }
	box := func() structure.Box {
		x, y, z := at(), at(), at()
		return structure.NewBox(x, y, z, x+at()/4, y+at()/4, z+at()/4)
	}
	none, fewer := 0, 0
	for range 40 {
		var all, buf adjustments
		for range 1 + r.IntN(3) {
			// A ground level below, in and above its piece.
			all.shavers = append(all.shavers, newBeardShaver(box(), at()/2-8))
			all.beards = append(all.beards, newBeardBox(box(), at()/8))
			all.bury = append(all.bury, box())
		}
		for range 100 {
			x0, y0, z0 := at()*2-32, at()*2-32, at()*2-32
			cell := all.within(structure.NewBox(x0, y0, z0, x0+cellXZ-1, y0+cellY-1, z0+cellXZ-1), &buf)
			if cell == nil {
				none++
				cell = &adjustments{}
			} else if len(cell.shavers) < len(all.shavers) {
				fewer++
			}
			for x := x0; x < x0+cellXZ; x++ {
				for y := y0; y < y0+cellY; y++ {
					for z := z0; z < z0+cellXZ; z++ {
						d := r.Float32() - 0.5
						if got, want := o.adjustedDensity(cell, d, x, y, z), o.adjustedDensity(&all, d, x, y, z); got != want {
							t.Fatalf("at %d %d %d: %v, want %v", x, y, z, got, want)
						}
					}
				}
			}
		}
	}
	if none == 0 || fewer == 0 {
		t.Errorf("%d cells with nothing near and %d with less, want some of both", none, fewer)
	}
}
