package overworld

import "testing"

// TestNoWallAboveSurfaceCells checks a spot where the aquifer noise alone
// would leave a one block thick shelf over the water, which BDS does not have:
// the cell over the sea level is not filled there.
func TestNoWallAboveSurfaceCells(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(77001234567, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	var c Chunk
	o.bareTerrain(170, 46, &c)
	if b := o.blockName(c.Block(2734&15, 64, 741&15)); b != "minecraft:air" {
		t.Errorf("block over the water is %s, want air", b)
	}
	if b := o.blockName(c.Block(2734&15, 63, 743&15)); b == "minecraft:air" {
		t.Error("the wall below the cell border is gone")
	}
}
