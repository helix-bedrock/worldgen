package overworld

import (
	"slices"
	"testing"
)

// TestStrongholdBury checks that a stronghold's pieces fill the caves around them.
func TestStrongholdBury(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	s := o.strongholdAt(-18, -53)
	if s == nil {
		t.Fatal("no stronghold")
	}
	bs := o.buryBoxes(-18, -53)
	if !slices.ContainsFunc(s.pieces, func(p *shPiece) bool { return slices.Contains(bs, p.bb) }) {
		t.Error("no piece of the stronghold is buried")
	}
	var c Chunk
	o.GenerateChunk(-18, -53, &c)
	// BDS has deepslate here, in a cave without the stronghold.
	for _, p := range [][3]int32{{-279, -22, -840}, {-286, -19, -842}} {
		i := int(p[1]-MinY)<<8 | int(p[2]&15)<<4 | int(p[0]&15)
		if uint32(c.Blocks[i]) == o.ids.air {
			t.Errorf("%v is air", p)
		}
	}
	if len(o.buryBoxes(300, 300)) != 0 {
		t.Errorf("boxes far from every structure: %v", o.buryBoxes(300, 300))
	}
}
