package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/entityname"
)

// TestAbandonedVillage checks an abandoned village: zombie villagers live in
// it, and neither villagers nor a golem.
func TestAbandonedVillage(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	const x, z = -4656, 1264
	if o.villageAt(x>>4, z>>4) == nil {
		t.Fatal("no village")
	}
	mobs := structureMobs(o, x, z, 5)
	if mobs[entityname.ZombieVillagerV2] == 0 || mobs[entityname.VillagerV2] != 0 || mobs[entityname.IronGolem] != 0 {
		t.Errorf("mobs %v, want zombie villagers, no villagers and no golem", mobs)
	}
}
