package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/world/nbtkey"
)

// TestTemplateItems checks the items that structure templates lay into their containers, under the
// names of today, against the ones BDS 1.26.70 saves: a mansion's flower chest, the water dispenser
// of trial chambers and a furnace of an ancient city.
func TestTemplateItems(t *testing.T) {
	type stack struct {
		slot, count uint8
		name        string
	}
	for _, c := range []struct {
		name  string
		seed  int64
		pos   [3]int32
		n     int
		first stack
	}{
		{"mansion", 77001234567, [3]int32{-3130, 138, 2830}, 8, stack{8, 1, blockname.Allium}},
		{"trial chambers", 8101937452, [3]int32{-7561, -27, -1601}, 1, stack{4, 1, itemname.WaterBucket}},
		{"ancient city", 8101937452, [3]int32{-4924, -49, -1882}, 2, stack{1, 1, itemname.WoodenShovel}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := blockEntityAt(t, c.seed, c.pos)
			items, _ := d.Data[nbtkey.Items].([]any)
			if len(items) != c.n {
				t.Fatalf("%d items, want %d: %v", len(items), c.n, items)
			}
			m, _ := items[0].(map[string]any)
			if m[nbtkey.Slot] != c.first.slot || m[nbtkey.Count] != c.first.count || m[nbtkey.Name] != c.first.name || m[nbtkey.Damage] != int16(0) {
				t.Errorf("first item %v, want %v", m, c.first)
			}
		})
	}
}

// TestCampStatue checks that a copper golem statue of a camp keeps its block entity, without which
// nobody can turn it or let its golem out.
func TestCampStatue(t *testing.T) {
	d := blockEntityAt(t, 77001234567, [3]int32{-1107, 99, 3236}).Data
	if d[nbtkey.ID] != nbtkey.BlockEntityCopperGolemStatue || d["Pose"] != int32(0) {
		t.Errorf("statue saved as %v", d)
	}
}

// blockEntityAt generates the chunk of a position and returns the block entity there.
func blockEntityAt(t *testing.T, seed int64, pos [3]int32) BlockEntity {
	t.Helper()
	reg, ids := testRegistry(t)
	o, err := NewOverworld(seed, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	var c Chunk
	NewTerrainCache(o, 256).Generate(pos[0]>>4, pos[2]>>4, &c)
	for _, b := range c.BlockEntities {
		if [3]int32{b.X, b.Y, b.Z} == pos {
			return b
		}
	}
	t.Fatalf("no block entity at %v", pos)
	return BlockEntity{}
}
