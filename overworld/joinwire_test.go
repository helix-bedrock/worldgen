package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// TestJoinWire checks the sides of redstone wire as BDS keeps them in a jungle temple.
func TestJoinWire(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	wire, stone := o.blockID(blockname.RedstoneWire), o.blockID(blockname.Stone)
	for _, c := range []struct {
		name   string
		blocks map[[3]int32]uint32
		// want is the north, east, south and west side.
		want [4]string
	}{
		{"corner", map[[3]int32]uint32{{0, 0, 1}: wire, {-1, 0, 0}: wire}, [4]string{"none", "none", "side", "side"}},
		{"end runs on", map[[3]int32]uint32{{0, 0, 1}: wire}, [4]string{"side", "none", "side", "none"}},
		{"up a block", map[[3]int32]uint32{{0, 0, -1}: stone, {0, 1, -1}: wire, {0, 0, 1}: wire}, [4]string{"up", "none", "side", "none"}},
		{"covered", map[[3]int32]uint32{{0, 1, 0}: stone, {0, 0, -1}: stone, {0, 1, -1}: wire, {1, 0, 0}: wire}, [4]string{"none", "side", "none", "side"}},
		{"down a block", map[[3]int32]uint32{{0, -1, 1}: wire}, [4]string{"side", "none", "side", "none"}},
	} {
		id := o.joinWire(func(x, y, z int32) uint32 {
			if b, ok := c.blocks[[3]int32{x, y, z}]; ok {
				return b
			}
			return o.ids.air
		}, wire, 0, 0, 0)
		st, _ := o.reg.State(id)
		got := [4]string{}
		for i, s := range [...]string{statename.RedstoneNorth, statename.RedstoneEast, statename.RedstoneSouth, statename.RedstoneWest} {
			got[i], _ = st.Props[s].(string)
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
