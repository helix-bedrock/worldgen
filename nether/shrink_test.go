package nether

import (
	"reflect"
	"testing"
)

// TestShrinkSameChunks checks that chunks come out the same from a cache taken back to its least
// before each of them.
func TestShrinkSameChunks(t *testing.T) {
	n := testNether(t, 1234)
	kept, small := NewCache(n, 1024), NewCache(n, 1024)
	var want, got Chunk
	for i := range int32(16) {
		x, z := 20+i%4, 30+i/4
		kept.Generate(x, z, &want)
		small.Generate(x, z, &got)
		small.Shrink(0)
		if !reflect.DeepEqual(&want, &got) {
			t.Fatalf("chunk %d %d differs after the cache shrank", x, z)
		}
	}
}
