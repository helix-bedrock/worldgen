package packed

import (
	"math/rand/v2"
	"testing"
)

// TestPack checks that sub-chunks of every palette size read and unpack as they were, on
// their own and over another one, and that an unchanged one shares its memory.
func TestPack(t *testing.T) {
	const subs = 3
	r := rand.New(rand.NewPCG(3, 4))
	for _, states := range []int{1, 2, 3, 4, 5, 16, 17, 256, 257} {
		for _, changes := range []int{-1, 0, 1, maxOverlay / 2, Blocks} {
			var src, got [subs * Blocks]uint16
			for i := range src {
				src[i] = uint16(100 + r.IntN(states))
			}
			var base, made [subs]Sub
			Pack(base[:], src[:])
			var changed Set
			for range changes {
				i := r.IntN(Blocks)
				src[i] = uint16(r.IntN(1000))
				changed.Add(i)
			}
			if changes < 0 {
				Pack(made[:], src[:])
			} else {
				PackChanged(made[:], src[:], base[:], changed)
			}
			Unpack(made[:], got[:])
			for i, b := range src {
				if v := made[i>>Shift].At(i); v != b || got[i] != b {
					t.Fatalf("%d states, %d changes: block %d reads %d and unpacks as %d, want %d", states, changes, i, v, got[i], b)
				}
			}
			if s := &made[1]; changes >= 0 && (s.cells != base[1].cells || s.over != nil) {
				t.Fatalf("%d states: an unchanged sub-chunk was packed again", states)
			}
		}
	}
}
