package end

import (
	"math"
	"testing"
)

// TestChunkHasLand checks the land query against the terrain itself along a line out of
// the main island, across the void and onto the outer islands of the TestMainIsland seed.
func TestChunkHasLand(t *testing.T) {
	e := testEnd(t, 236621124415672384)
	var ch Chunk
	seen := [2]int{}
	for cx := int32(-2); cx <= 90; cx++ {
		for _, cz := range []int32{0, 3} {
			ch = Chunk{}
			e.terrain(cx, cz, &ch)
			want := false
			for _, b := range ch.Blocks {
				if b != 0 && uint32(b) != e.ids.air {
					want = true
					break
				}
			}
			if got := e.ChunkHasLand(cx, cz); got != want {
				t.Fatalf("chunk %d, %d: land %v, terrain says %v", cx, cz, got, want)
			}
			if want {
				seen[1]++
			} else {
				seen[0]++
			}
		}
	}
	if seen[0] == 0 || seen[1] == 0 {
		t.Fatalf("line saw %d empty and %d land chunks; want both", seen[0], seen[1])
	}
}

// TestGatewayIsland checks the gateway island's seed and layer radii against BDS's
// numbers for four centres.
func TestGatewayIsland(t *testing.T) {
	for _, c := range []struct {
		x, y, z int32
		seed    uint32
		radii   []float32
	}{
		{0, 75, 0, 4216902448, []float32{4, 2.5, 2}},
		{96, 75, 0, 4216419198, []float32{6, 5.5, 5, 3.5, 3, 1.5, 1}},
		{1000, 75, -500, 4212708869, []float32{5, 3.5, 3, 1.5}},
		{-1017, 75, 300, 4204537382, []float32{6, 5.5, 4, 3.5, 2}},
	} {
		if got := islandSeed(c.x, c.y, c.z); got != c.seed {
			t.Errorf("seed of %d %d %d: %d, BDS has %d", c.x, c.y, c.z, got, c.seed)
		}
		layers := map[int32]int{}
		GatewayIsland(c.x, c.y, c.z, func(_, y, _ int32) { layers[c.y-y]++ })
		if len(layers) != len(c.radii) {
			t.Errorf("%d %d %d: %d layers, BDS has %d", c.x, c.y, c.z, len(layers), len(c.radii))
		}
		for i, r := range c.radii {
			want := 0
			lo, hi := int32(math.Floor(float64(-r))), int32(math.Ceil(float64(r)))
			for j := lo; j <= hi; j++ {
				for k := lo; k <= hi; k++ {
					if float32(j*j+k*k) <= (r+1)*(r+1) {
						want++
					}
				}
			}
			if layers[int32(i)] != want {
				t.Errorf("%d %d %d layer %d: %d blocks, radius %v gives %d", c.x, c.y, c.z, i, layers[int32(i)], r, want)
			}
		}
	}
}
