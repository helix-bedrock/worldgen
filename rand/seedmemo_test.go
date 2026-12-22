package rand

import "testing"

// TestSeedMemo checks that an answer is only given for the seed it was
// stored for, also when seeds share a slot.
func TestSeedMemo(t *testing.T) {
	var m SeedMemo
	for seed := range uint32(1 << 16) {
		if _, ok := m.Lookup(seed); ok {
			t.Fatalf("seed %d known before it was stored", seed)
		}
		m.Store(seed, seed%3 == 0)
		if got, ok := m.Lookup(seed); !ok || got != (seed%3 == 0) {
			t.Fatalf("seed %d: %v, known %v", seed, got, ok)
		}
	}
	for seed := range uint32(1 << 16) {
		if got, ok := m.Lookup(seed); ok && got != (seed%3 == 0) {
			t.Fatalf("seed %d answers for another seed", seed)
		}
	}
}
