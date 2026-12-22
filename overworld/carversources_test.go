package overworld

import (
	"slices"
	"testing"
)

// TestCaveSourcesForgotten checks that a carver lays the tunnels of a source chunk out the same
// again once it has forgotten them, and that it does forget: a world explored for hours reads
// millions of source chunks.
func TestCaveSourcesForgotten(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, cv := range o.carvers {
		var first []carveNode
		x := int32(-1)
		for len(first) == 0 {
			x++
			first = cv.nodes(1, 3, 5, x, 0)
		}
		if again := cv.nodes(1, 3, 5, x, 0); &again[0] != &first[0] {
			t.Error("a source chunk read again at once was laid out again")
		}
		for i := range int32(carveSources) {
			cv.nodes(1, 3, 5, i, 1)
		}
		again := cv.nodes(1, 3, 5, x, 0)
		if &again[0] == &first[0] {
			t.Errorf("a source chunk is kept past %d others", carveSources)
		}
		if !slices.Equal(first, again) {
			t.Error("a source chunk's tunnels differ the second time")
		}
	}
}
