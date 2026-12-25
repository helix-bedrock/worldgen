package nether

import (
	"testing"

	"github.com/helix-bedrock/world/nbtkey"
)

// TestBastionChestSeeds checks the loot tables and seeds of chests of a bridge, a hoglin stable and
// a housing unit bastion, two of one chunk among them, against the ones BDS 1.26.70 saves.
func TestBastionChestSeeds(t *testing.T) {
	for _, c := range []struct {
		seed  int64
		pos   [3]int32
		table string
		loot  int32
	}{
		{8101937452, [3]int32{-1833, 80, 972}, "bastion_bridge", 668308530},
		{8101937452, [3]int32{-1833, 73, 984}, "bastion_other", 505151410},
		{8101937452, [3]int32{-1833, 73, 985}, "bastion_other", 2046839016},
		{77001234567, [3]int32{-1836, 33, 1094}, "bastion_hoglin_stable", 1512111867},
		{5550123987654, [3]int32{-1576, 40, -1235}, "bastion_other", 1660773840},
	} {
		var ch Chunk
		NewCache(testNether(t, c.seed), 256).Generate(c.pos[0]>>4, c.pos[2]>>4, &ch)
		found := false
		for _, b := range ch.BlockEntities {
			if [3]int32{b.X, b.Y, b.Z} != c.pos {
				continue
			}
			found = true
			if got := b.Data[nbtkey.LootTableSeed]; b.LootTable != "loot_tables/chests/"+c.table+".json" || got != c.loot {
				t.Errorf("chest at %v: %s with seed %v, want %s with %d", c.pos, b.LootTable, got, c.table, c.loot)
			}
		}
		if !found {
			t.Errorf("no chest at %v", c.pos)
		}
	}
}
