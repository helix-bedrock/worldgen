package overworld

import (
	"maps"
	"testing"
)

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

// TestOutpostAtSea checks an outpost at a coast as BDS 1.26.70 builds it: the water counts as
// ground under the tower, and a feature with water under it is left out.
func TestOutpostAtSea(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(31415926535, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	raw := newRawChunks(o)
	pieces := o.outpostAt(-273, -116)
	if len(pieces) == 0 {
		t.Fatal("no outpost")
	}
	if y, ok := o.outpostY(pieces[0], raw.get); !ok || y != SeaLevel {
		t.Errorf("tower at y %d (%v), want %d", y, ok, SeaLevel)
	}
	placed := map[string]bool{}
	for _, p := range pieces {
		if _, ok := o.outpostY(p, raw.get); ok && p.feature {
			placed[p.path] = true
		}
	}
	if want := (map[string]bool{"pillageroutpost/feature_cage1": true}); !maps.Equal(placed, want) {
		t.Errorf("features %v, want %v", placed, want)
	}
}

// TestOutpostOnPowderSnow checks that a cage on snowy slopes stands on the powder snow, as BDS 1.26.70
// builds it.
func TestOutpostOnPowderSnow(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(31415926535, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	raw := newRawChunks(o)
	for _, p := range o.outpostAt(103, -277) {
		if y, ok := o.outpostY(p, raw.get); ok && p.path == "pillageroutpost/feature_cage2" && y == 97 {
			return
		}
	}
	t.Error("no cage at y 97")
}
