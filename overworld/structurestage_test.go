package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
)

// TestStructureStage checks that the undecorated chunks decoration finds hold
// the berry bushes of a village, which its pieces alone do not, and that a
// chunk far from any structure is the raw terrain itself.
func TestStructureStage(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(5550123987654, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	// A taiga village of this seed: its berry bushes stand in the chunks
	// around this one.
	const villageX, villageZ, around = -328, -127, 5
	tc := NewTerrainCache(o, 1024)
	bushes := func(p *PackedChunk) (n int) {
		c := new(Chunk)
		p.Unpack(c)
		for _, b := range c.Blocks {
			if o.blockName(uint32(b)) == blockname.SweetBerryBush {
				n++
			}
		}
		return n
	}
	pieces, stage := 0, 0
	for cx := int32(villageX - around); cx <= villageX+around; cx++ {
		for cz := int32(villageZ - around); cz <= villageZ+around; cz++ {
			if tc.withPieces(cx, cz) == tc.Raw(cx, cz) && tc.Get(cx, cz) == tc.Raw(cx, cz) {
				continue
			}
			pieces += bushes(tc.withPieces(cx, cz))
			stage += bushes(tc.Get(cx, cz))
		}
	}
	if stage <= pieces {
		t.Errorf("bushes after the stage: %d, with the pieces alone %d", stage, pieces)
	}
	if o.structuresReach(0, 0, tc.Raw) {
		t.Fatal("a structure reaches chunk 0 0 of this seed")
	}
	if tc.Get(0, 0) != tc.Raw(0, 0) {
		t.Error("a chunk without structures is not the raw terrain itself")
	}
}
