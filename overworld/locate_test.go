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

// TestLocateBiomeMatchesBDS checks LocateBiome against /locate biome run on BDS 1.26.70 in
// a world with locateSeed, from the origin given.
func TestLocateBiomeMatchesBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(locateSeed, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		biome string
		x, z  int32
		want  [3]int32
	}{
		{"plains", 0, 0, [3]int32{-32, 63, -32}}, {"desert", 0, 0, [3]int32{1632, 66, 1248}},
		{"deep_dark", 0, 0, [3]int32{-288, -59, -208}}, {"ocean", 0, 0, [3]int32{-96, 63, -32}},
		{"forest", 0, 0, [3]int32{32, 72, -96}}, {"river", 0, 0, [3]int32{-224, 63, 32}},
		{"lush_caves", 0, 0, [3]int32{-1008, 5, -1264}}, {"cherry_grove", 0, 0, [3]int32{-160, 103, -224}},
		{"mushroom_island", 0, 0, [3]int32{2464, 64, -3552}}, {"plains", 1000, 1000, [3]int32{712, 63, 392}},
		{"mushroom_island", 1952, -4000, [3]int32{1920, 63, -4032}}, {"mushroom_island", 2000, -3000, [3]int32{1968, 71, -3992}},
		{"cherry_grove", -500, 300, [3]int32{-916, 104, -436}}, {"swampland", 3000, 3000, [3]int32{408, 63, 3672}},
		{"jungle", -2000, 1000, [3]int32{-4144, 85, -1336}}, {"deep_ocean", 1984, -3968, [3]int32{992, 63, -4064}},
	} {
		x, y, z, ok := o.LocateBiome(ids[c.biome], c.x, c.z)
		if !ok || [3]int32{x, y, z} != c.want {
			t.Errorf("%s from %d %d: got %d %d %d (found %v), BDS says %v", c.biome, c.x, c.z, x, y, z, ok, c.want)
		}
	}
}

// TestLocateTaggedMatchesBDS checks the targets of a BDS world's explorer maps, searched
// from block 0, 0.
func TestLocateTaggedMatchesBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(3584570025660704405, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		name, tag    string
		radius, x, z int32
	}{
		{"minecraft:mansion", "", 100, -6040, -6920},
		{"minecraft:buried_treasure", "", 100, -56, 264},
		{"minecraft:temple", "jungle", 100, 200, 328},
		{"minecraft:temple", "desert", 100, 328, -312},
		{"minecraft:ruins", "temperate_ocean", 100, -488, -584},
		{"minecraft:trial_chambers", "", 100, 185, 233},
		{"minecraft:abandoned_camp_bamboo_jungle", "bamboo", 50, 5549, 804},
		{"minecraft:abandoned_camp_birch_forest", "birch", 50, 2195, -1628},
		{"minecraft:abandoned_camp_swampland", "swamp", 50, 5549, -812},
	} {
		l, ok := o.LocateTagged(w.name, w.tag, w.radius, 0, 0, nil)
		if !ok || l.X != w.x || l.Z != w.z {
			t.Errorf("%s %q: %d %d %v, want %d %d", w.name, w.tag, l.X, l.Z, ok, w.x, w.z)
		}
	}
}
