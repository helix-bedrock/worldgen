package overworld

import "testing"

// TestOutpostTowerY checks how high BDS 1.26.70 builds an outpost's tower on a slope, where one
// block more or less under the sampled spots counts.
func TestOutpostTowerY(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	if y, ok := o.outpostY(o.outpostAt(-39, 118)[0], newRawChunks(o).get); !ok || y != 86 {
		t.Errorf("tower at y %d (%v), want 86", y, ok)
	}
}
