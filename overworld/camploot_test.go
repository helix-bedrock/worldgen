package overworld

import (
	"testing"

	"github.com/helix-bedrock/world/nbtkey"
)

// TestCampLootSeeds checks the loot seeds of an abandoned camp's containers
// against a BDS world of the same seed (camp at 285 69 237).
func TestCampLootSeeds(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(3584570025660704405, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	want := map[[3]int32]int32{
		{282, 69, 235}: -1655741826,
		{282, 68, 235}: 559298348,
		{287, 69, 244}: -1144155751,
		{286, 69, 243}: 36513062,
	}
	got := map[[3]int32]int32{}
	var c Chunk
	tc := NewTerrainCache(o, 64)
	for _, p := range [][2]int32{{17, 14}, {17, 15}} {
		tc.Generate(p[0], p[1], &c)
		for _, be := range c.BlockEntities {
			if s, ok := be.Data[nbtkey.LootTableSeed].(int32); ok {
				got[[3]int32{be.X, be.Y, be.Z}] = s
			}
		}
	}
	for pos, w := range want {
		if got[pos] != w {
			t.Errorf("container at %v: loot seed %d, want %d", pos, got[pos], w)
		}
	}
}
