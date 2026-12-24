package overworld

import (
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
)

// TestMineshaftStarts checks the kept chunks with a mineshaft against the test of each chunk.
func TestMineshaftStarts(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	var r rand.MT
	n := 0
	// Both sides of 0, and far enough out for the chance not to be lowered.
	for x := int32(-120); x < 40; x++ {
		for z := int32(-20); z < 120; z++ {
			want := o.isMineshaftChunk(&r, x, z)
			if got := o.mineshaftStarts(x, z); got != want {
				t.Fatalf("chunk %d %d: %v, want %v", x, z, got, want)
			}
			if want {
				n++
			}
		}
	}
	if n == 0 {
		t.Error("no mineshaft in the area")
	}
}
