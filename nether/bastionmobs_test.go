package nether

import (
	"math"
	"testing"

	"github.com/helix-bedrock/helix-data/entityname"
	"github.com/helix-bedrock/helix-data/itemname"
	"github.com/helix-bedrock/world/nbtkey"
)

// TestBastionMobs checks that a bastion's piglins and brutes come out of its templates, turned with
// their pieces, where BDS 1.26.70 shows them. They fall a block as they come: their piece's floor is
// one lower.
func TestBastionMobs(t *testing.T) {
	c := NewCache(testNether(t, 236621124415672384), 256)
	for _, w := range []struct {
		kind    string
		x, y, z float64
		item    string
	}{
		{entityname.PiglinBrute, -135.70, 41, -87.37, itemname.GoldenAxe},
		{entityname.PiglinBrute, -124.37, 36, -59.30, itemname.GoldenAxe},
		{entityname.PiglinBrute, 846.30, 81, 763.63, itemname.GoldenAxe},
		{entityname.Piglin, -158.45, 51, -66.60, itemname.Crossbow},
		{entityname.Piglin, 216.55, 48, -1354.60, itemname.Crossbow},
		{entityname.Piglin, 223.37, 36, -1355.66, itemname.GoldenSword},
		{entityname.Piglin, 838.63, 68, 703.66, itemname.GoldenSword},
	} {
		var ch Chunk
		x, z := int32(math.Floor(w.x)), int32(math.Floor(w.z))
		c.Generate(x>>4, z>>4, &ch)
		found := false
		for _, m := range ch.Entities {
			if m.Identifier != w.kind || math.Abs(m.X-w.x) > 0.06 || m.Y != w.y+1 || math.Abs(m.Z-w.z) > 0.06 {
				continue
			}
			found = true
			hand, _ := m.NBT[nbtkey.Mainhand].([]any)
			held, _ := hand[0].(map[string]any)
			if held[nbtkey.Name] != w.item || !m.Persistent {
				t.Errorf("%s at %v %v %v holds %v, persistent %v", w.kind, w.x, w.y, w.z, held[nbtkey.Name], m.Persistent)
			}
			home, ok := m.NBT[nbtkey.HomePos].([]any)
			if ok != (w.kind == entityname.PiglinBrute) {
				t.Errorf("%s at %v %v %v has home %v", w.kind, w.x, w.y, w.z, home)
			} else if ok && (math.Abs(float64(home[0].(float32))-w.x) > 1 || math.Abs(float64(home[2].(float32))-w.z) > 1) {
				t.Errorf("brute at %v %v has its home away from it, at %v", w.x, w.z, home)
			}
		}
		if !found {
			t.Errorf("no %s at %v %v %v", w.kind, w.x, w.y, w.z)
		}
	}
}
