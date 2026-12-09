package overworld

import "testing"

// bdsBrittleIce is every brittle ice block BDS 1.26.70.3 placed in chunk
// (456, -40) for seed 236621124415672384: the caps of ice crevasses.
var bdsBrittleIce = [][3]int32{
	{7307, 0, -635}, {7307, 0, -634}, {7308, 0, -634}, {7308, 0, -633}, {7308, 0, -632}, {7309, 0, -630}, {7309, 0, -629}, {7310, 0, -629}, {7310, 0, -628}, {7302, 1, -640}, {7303, 1, -640}, {7304, 1, -640}, {7303, 1, -639}, {7304, 1, -639}, {7305, 1, -639}, {7303, 1, -638}, {7304, 1, -638}, {7305, 1, -638}, {7303, 1, -637}, {7304, 1, -637}, {7305, 1, -637}, {7306, 1, -637}, {7303, 1, -636}, {7304, 1, -636}, {7305, 1, -636}, {7306, 1, -636}, {7303, 1, -635}, {7304, 1, -635}, {7305, 1, -635}, {7306, 1, -635}, {7304, 1, -634}, {7305, 1, -634}, {7306, 1, -634}, {7305, 1, -633}, {7306, 1, -633}, {7307, 1, -633}, {7306, 1, -632}, {7307, 1, -632}, {7306, 1, -631}, {7307, 1, -631}, {7308, 1, -631}, {7306, 1, -630}, {7307, 1, -630}, {7308, 1, -630}, {7308, 1, -629}, {7309, 1, -628}, {7300, 1, -626}, {7300, 1, -625}, {7301, 1, -625}, {7302, 1, -625}, {7298, 2, -626}, {7299, 2, -626}, {7297, 2, -625}, {7298, 2, -625}, {7299, 2, -625}, {7296, 3, -628}, {7297, 3, -628}, {7296, 3, -627}, {7297, 3, -627}, {7298, 3, -627}, {7296, 3, -626}, {7297, 3, -626}, {7296, 3, -625}, {7296, 4, -629},
}

// TestCrevasseMatchesBDS checks that the ice crevasses put brittle ice in
// chunk (456, -40) exactly where BDS 1.26.70.3 did, and nowhere else.
func TestCrevasseMatchesBDS(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	brittle, ok := reg.Default("minecraft:brittle_ice")
	if !ok {
		t.Fatal("no brittle ice in the block list")
	}
	var c Chunk
	NewTerrainCache(o, 1024).Generate(456, -40, &c)
	want := map[[3]int32]bool{}
	for _, p := range bdsBrittleIce {
		want[p] = true
	}
	got := 0
	for i, b := range c.Blocks {
		if uint32(b) != brittle {
			continue
		}
		p := [3]int32{456*16 + int32(i&15), int32(i>>8) + MinY, -40*16 + int32(i>>4&15)}
		if !want[p] {
			t.Errorf("brittle ice at %v, BDS has none", p)
		}
		got++
	}
	if got != len(want) {
		t.Errorf("%d brittle ice blocks, BDS has %d", got, len(want))
	}
}
