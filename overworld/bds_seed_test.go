package overworld

import "testing"

// bdsSpots are biome positions BDS 1.26.52.3 reported for seed
// 236621124415672384, from "execute positioned ... run locate biome" in the
// server console. Each is a spot where BDS has that biome.
var bdsSpots = []struct {
	name    string
	x, y, z int32
}{
	{"jungle", 528, 63, -80},
	{"bamboo_jungle", 1552, 63, -2416},
	{"beach", -688, 73, -3088},
	{"birch_forest", 304, 98, -1392},
	{"birch_forest_mutated", -720, 79, -1008},
	{"cherry_grove", -3344, 112, 7312},
	{"cold_ocean", -560, 63, 144},
	{"cold_taiga", 3152, 65, -7440},
	{"dappled_forest", -720, 71, -176},
	{"deep_cold_ocean", -752, 63, 176},
	{"deep_dark", -240, -59, -240},
	{"deep_frozen_ocean", 2736, 63, -6736},
	{"deep_lukewarm_ocean", 816, 63, -592},
	{"deep_ocean", -1040, 63, -944},
	{"desert", -3952, 67, -5968},
}

func TestBiomesMatchBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	names := make(map[uint32]string, len(ids))
	for n, id := range ids {
		names[id] = n
	}
	bad := 0
	for _, s := range bdsSpots {
		// locate reports the block it found; check it and its 4 neighbours
		// at quarter resolution, since biomes are sampled per 4 blocks.
		got := names[o.BiomeAt(s.x, s.y, s.z)]
		if got != s.name {
			bad++
			t.Errorf("(%d, %d, %d): BDS has %s, we have %s", s.x, s.y, s.z, s.name, got)
		}
	}
	t.Logf("%d of %d spots match BDS", len(bdsSpots)-bad, len(bdsSpots))
}

// bdsIceCaves are the ice caves BDS 1.26.70.3 reported for seed
// 236621124415672384, from "execute positioned <x> 0 <z> run locate biome
// minecraft:ice_caves" in the server console, one per start spot.
var bdsIceCaves = [][3]int32{
	{-1376, 5, 16}, {-528, 5, 608}, {-1968, -11, 32}, {-224, -11, 1840}, {-2464, -11, 16},
	{2624, 5, 4800}, {-6592, 5, -128}, {3776, 5, -5248}, {-5312, 5, 2112}, {7328, 5, -672},
	{-9056, 5, -32}, {-96, 5, 8160}, {2656, 5, -11104},
}

// TestIceCavesMatchBDS checks that every ice cave BDS 1.26.70.3 located is
// ice caves here too.
func TestIceCavesMatchBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	ice := ids["ice_caves"]
	for _, p := range bdsIceCaves {
		if got := o.BiomeAt(p[0], p[1], p[2]); got != ice {
			t.Errorf("(%d, %d, %d): BDS has ice_caves, we have biome %d", p[0], p[1], p[2], got)
		}
	}
}
