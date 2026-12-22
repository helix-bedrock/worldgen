package overworld

import "testing"

// TestCampBeards checks a camp dug into a hill: its campsite, two blocks lower
// than the tent it hangs on, levels the ground at the tent's height, as does
// the tent's spruce, and their connection adds two junctions (compared with a BDS world).
func TestCampBeards(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	e := o.encapsulations(-36, 118)
	if e == nil || len(e.beards) != 3 || len(e.junctions) != 2 {
		t.Fatalf("encapsulations = %+v, want 3 beards and 2 junctions", e)
	}
	for _, b := range e.beards {
		if b.ground != 88 {
			t.Errorf("beard %+v: ground %d, want 88", b, b.ground)
		}
	}
	for _, j := range e.junctions {
		if j[1] != 88 {
			t.Errorf("junction %v: ground %d, want 88", j, j[1])
		}
	}
}
