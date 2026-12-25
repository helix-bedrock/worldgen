package overworld

import (
	"testing"

	"github.com/helix-bedrock/world/nbtkey"
)

// TestRuinLooseBlocks: the suspicious blocks of ocean ruins and their loot
// seeds as in the vanilla game: in a layer under the air of the later layers,
// on land.
func TestRuinLooseBlocks(t *testing.T) {
	const seed = -3141592653589
	for _, c := range []struct {
		pos  [3]int32
		seed int32
	}{
		{[3]int32{-9156, 65, 5218}, 1523761296},
	} {
		if got := blockEntityAt(t, seed, c.pos).Data[nbtkey.LootTableSeed]; got != c.seed {
			t.Errorf("%v: loot seed %v, want %d", c.pos, got, c.seed)
		}
	}
}
