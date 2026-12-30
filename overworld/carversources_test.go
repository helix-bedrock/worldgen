package overworld

import (
	"slices"
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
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

// TestCaveNodesScratch checks that laying a source chunk out in a reused scratch slice gives the
// tunnels a fresh slice does, for many source chunks of several seeds.
func TestCaveNodesScratch(t *testing.T) {
	reg, ids := testRegistry(t)
	for _, seed := range []int64{1, 12345, -987654321} {
		o, err := NewOverworld(seed, reg, ids)
		if err != nil {
			t.Fatal(err)
		}
		for _, cv := range o.carvers {
			for sx := range int32(40) {
				for sz := range int32(40) {
					var fresh []carveNode
					cv.start(rand.NewMT(uint32(seed)^uint32(3*sx+5*sz)), sx, sz, &fresh)
					if got := cv.nodes(uint32(seed), 3, 5, sx, sz); !slices.Equal(got, fresh) || len(got) != cap(got) {
						t.Fatalf("seed %d source (%d, %d): %d nodes, %d laid out fresh", seed, sx, sz, len(got), len(fresh))
					}
				}
			}
		}
	}
}

// BenchmarkCaveNodes lays out the tunnels of source chunks none of which is cached, as a carver
// does for land nobody loaded lately.
func BenchmarkCaveNodes(b *testing.B) {
	reg, ids := testRegistry(b)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		b.Fatal(err)
	}
	cv := o.carvers[0]
	b.ReportAllocs()
	for i := int32(0); b.Loop(); i++ {
		cv.nodes(1, 3, 5, i, 0)
	}
}
