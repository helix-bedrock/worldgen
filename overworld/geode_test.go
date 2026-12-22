package overworld

import "testing"

// TestGeodeStructures checks where a geode may not start: anywhere in the box of a structure,
// also between its pieces.
func TestGeodeStructures(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		at   [3]int32
		in   bool
	}{
		{"mineshaft, between the corridors", [3]int32{16, 23, 1936}, true},
		{"trial chambers", [3]int32{285, 0, 141}, true},
		{"nothing", [3]int32{3600, 26, 5920}, false},
	} {
		if got := o.insideStructure(c.at[0], c.at[1], c.at[2]); got != c.in {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
