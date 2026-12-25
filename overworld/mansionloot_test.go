package overworld

import (
	"testing"

	"github.com/helix-bedrock/world/nbtkey"
)

// TestMansionChestSeeds checks the loot seeds of a mansion's chests against the ones BDS 1.26.70
// saves: one behind fifteen empty chests and three groups of allays, one in a chunk that has only a
// part of the allay room, and one with nothing before it.
func TestMansionChestSeeds(t *testing.T) {
	const seed = 77001234567
	for pos, want := range map[[3]int32]int32{
		{-3150, 119, 2811}: 267136923, {-3121, 144, 2808}: 1293472500, {-3149, 119, 2788}: 2008763284,
		{-3092, 110, 2777}: 645167458, {-3098, 110, 2777}: 2123061864,
	} {
		if got := blockEntityAt(t, seed, pos).Data[nbtkey.LootTableSeed]; got != want {
			t.Errorf("%v: loot seed %v, want %d", pos, got, want)
		}
	}
}
