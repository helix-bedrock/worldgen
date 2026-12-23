package overworld

import (
	"testing"

	"github.com/helix-bedrock/worldgen/structure"
)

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

// TestSolidCells checks that the blocks of every cell filled from its corners alone are those
// each of its blocks gets when it is worked out by itself.
func TestSolidCells(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	solid, cells := 0, 0
	for n := range int32(12) {
		chunkX, chunkZ := n*131-700, n*57-300
		var cols [gridXZ * gridXZ]column
		for i := range gridXZ {
			for k := range gridXZ {
				cols[i*gridXZ+k] = o.column(chunkX*4+int32(i), chunkZ*4+int32(k))
			}
		}
		g, each := new(grids), new(Chunk)
		o.fillDensity(chunkX, chunkZ, &cols, g)
		// With a list of buried boxes, although an empty one, no cell is filled whole.
		o.fillBlocksAdj(chunkX, chunkZ, g, newAquifer(o, chunkX, chunkZ), each, []structure.Box{}, nil, nil)
		for i := range gridXZ - 1 {
			for k := range gridXZ - 1 {
				for j := range gridY - 1 {
					cells++
					if !o.solidCell(g, i, j, k) {
						continue
					}
					solid++
					whole := new(Chunk)
					o.fillSolidCell(whole, chunkX, chunkZ, i, j, k)
					for b := range cellXZ * cellXZ * cellY {
						x, y, z := i*cellXZ+b%cellXZ, MinY+j*cellY+b/(cellXZ*cellXZ), k*cellXZ+b/cellXZ%cellXZ
						if got, want := whole.Block(x, y, z), each.Block(x, y, z); got != want {
							t.Fatalf("chunk %d %d: %s at %d %d %d, want %s", chunkX, chunkZ, o.blockName(got), x, y, z, o.blockName(want))
						}
					}
				}
			}
		}
	}
	t.Logf("%d of %d cells are filled whole", solid, cells)
	if solid == 0 {
		t.Error("no cell is filled whole")
	}
}
