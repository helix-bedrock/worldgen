package overworld

import (
	"reflect"
	"testing"
)

// TestShrinkSameChunks checks that chunks come out the same from a cache taken back to its least
// before each of them.
func TestShrinkSameChunks(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	kept, small := NewTerrainCache(o, 1024), NewTerrainCache(o, 1024)
	var want, got Chunk
	for i := range int32(16) {
		x, z := 20+i%4, 30+i/4
		want, got = Chunk{}, Chunk{}
		kept.Generate(x, z, &want)
		small.Generate(x, z, &got)
		small.Shrink(0)
		if !reflect.DeepEqual(&want, &got) {
			t.Fatalf("chunk %d %d differs after the cache shrank", x, z)
		}
	}
}
