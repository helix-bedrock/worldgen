package overworld

import "testing"

// locateSeed is the seed of the BDS 1.26.70 world the /locate answers below were read from.
const locateSeed = 236621124415672384

// TestLocateMatchesBDS checks Locate against /locate structure run on BDS 1.26.70 from
// block (0, 0) of a world with locateSeed.
func TestLocateMatchesBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(locateSeed, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]int32{
		"village": {-216, 88}, "mansion": {4344, -9816}, "monument": {-840, 264}, "stronghold": {-286, -846},
		"mineshaft": {-32, -112}, "temple": {584, 520}, "ruins": {424, -152}, "shipwreck": {536, -328},
		"buried_treasure": {72, 8}, "pillager_outpost": {-616, 1896}, "ruined_portal": {360, 296},
		"ancient_city": {-216, -1800}, "trail_ruins": {-338, 638}, "trial_chambers": {311, 119},
		"abandoned_camp_taiga": {-844, 2222}, "abandoned_camp_forest": {163, 404},
	} {
		l, ok := o.Locate("minecraft:"+name, 0, 0, nil)
		if !ok || l.X != want[0] || l.Z != want[1] {
			t.Errorf("%s: got %d %d (found %v), BDS says %d %d", name, l.X, l.Z, ok, want[0], want[1])
		}
	}
	if _, ok := o.Locate("minecraft:fortress", 0, 0, nil); ok {
		t.Error("found a fortress in the overworld")
	}
}

// TestLocateSkip checks that a skipped start makes Locate go on to another structure.
func TestLocateSkip(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(locateSeed, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	first, ok := o.Locate("minecraft:village", 0, 0, nil)
	if !ok {
		t.Fatal("no village")
	}
	next, ok := o.Locate("minecraft:village", 0, 0, func(cx, cz int32) bool { return cx == first.ChunkX && cz == first.ChunkZ })
	if !ok || next.ChunkX == first.ChunkX && next.ChunkZ == first.ChunkZ {
		t.Errorf("skipping village %d %d found %+v", first.X, first.Z, next)
	}
}
