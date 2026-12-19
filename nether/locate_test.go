package nether

import "testing"

// TestLocateMatchesBDS checks Locate against /locate structure run in the Nether of a BDS
// 1.26.70 world with seed 236621124415672384.
func TestLocateMatchesBDS(t *testing.T) {
	n := testNether(t, 236621124415672384)
	for _, c := range []struct {
		name         string
		x, z         int32
		wantX, wantZ int32
	}{
		{"fortress", 0, 0, 0, -304}, {"bastion_remnant", 0, 0, -136, -88},
		{"ruined_portal", 0, 0, 120, 136}, {"fortress", 500, -300, 320, 48},
	} {
		l, ok := n.Locate("minecraft:"+c.name, c.x, c.z, nil)
		if !ok || l.X != c.wantX || l.Z != c.wantZ {
			t.Errorf("%s from %d %d: got %d %d (found %v), BDS says %d %d", c.name, c.x, c.z, l.X, l.Z, ok, c.wantX, c.wantZ)
		}
	}
}

// TestLocateBiomeMatchesBDS checks LocateBiome against /locate biome run in the Nether of
// a BDS 1.26.70 world with seed 236621124415672384, from block (0, 0).
func TestLocateBiomeMatchesBDS(t *testing.T) {
	n := testNether(t, 236621124415672384)
	_, ids := testData(t)
	for name, want := range map[string][3]int32{"soulsand_valley": {-96, 89, 32}, "basalt_deltas": {-224, 80, -224}} {
		x, y, z, ok := n.LocateBiome(ids[name], 0, 0)
		if !ok || [3]int32{x, y, z} != want {
			t.Errorf("%s: got %d %d %d (found %v), BDS says %v", name, x, y, z, ok, want)
		}
	}
}
