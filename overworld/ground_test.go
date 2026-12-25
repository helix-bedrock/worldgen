package overworld

import "testing"

// TestGroundOverCave checks that a street over a cave that opens the ground takes the height the
// ground had before the cave, as BDS 1.26.70 lays it.
func TestGroundOverCave(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(31415926535, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	raw := newRawChunks(o)
	const x, z = -4236, -995
	if top := o.rawHeight(raw.get, x, z); top != SeaLevel {
		t.Fatalf("height %d in the cave, want the water at %d", top, SeaLevel)
	}
	if got := (surfaceHeights{o, raw.get}).at(x, z); got != 72 {
		t.Errorf("ground at %d, want 72", got)
	}
}
