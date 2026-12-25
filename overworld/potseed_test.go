package overworld

import (
	"testing"

	"github.com/helix-bedrock/world/nbtkey"
)

// TestPotDrawsLootSeed checks the loot seeds of containers that trial chambers place after a
// decorated pot without a loot table, against the ones BDS 1.26.70 saves.
func TestPotDrawsLootSeed(t *testing.T) {
	const seed = 5550123987654
	for pos, want := range map[[3]int32]int32{
		{114, 2, -303}: -2067660909, {113, -15, -298}: 395638386, {-1369, -30, 607}: 452013449,
	} {
		if got := blockEntityAt(t, seed, pos).Data[nbtkey.LootTableSeed]; got != want {
			t.Errorf("%v: loot seed %v, want %d", pos, got, want)
		}
	}
}
