package structure

import (
	"slices"
	"testing"
)

// visitOrder is the cells a search visits, in order, until it has n.
func visitOrder(search func(rx0, rz0, radius int32, try func(rx, rz int32) (Located, bool)) (Located, bool), n int) [][2]int32 {
	var got [][2]int32
	search(0, 0, 2, func(rx, rz int32) (Located, bool) {
		got = append(got, [2]int32{rx, rz})
		return Located{}, len(got) == n
	})
	return got
}

// TestLocateOrders checks the two cell orders against the ones read from BDS.
func TestLocateOrders(t *testing.T) {
	spiral := [][2]int32{{0, 0}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {1, 2}, {0, 2}}
	if got := visitOrder(LocateSpiral, len(spiral)); !slices.Equal(got, spiral) {
		t.Errorf("spiral order %v, want %v", got, spiral)
	}
	rings := [][2]int32{{0, 0}, {-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, -1}, {1, 0}, {1, 1}, {-2, -2}}
	if got := visitOrder(LocateRings, len(rings)); !slices.Equal(got, rings) {
		t.Errorf("ring order %v, want %v", got, rings)
	}
	if got := visitOrder(LocateSpiral, 100); len(got) != 25 {
		t.Errorf("spiral of radius 2 visits %d cells, want 25", len(got))
	}
	if got := visitOrder(LocateRings, 100); len(got) != 25 {
		t.Errorf("rings of radius 2 visit %d cells, want 25", len(got))
	}
}
