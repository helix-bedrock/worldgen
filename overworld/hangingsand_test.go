package overworld

import "testing"

// TestHangingSandNearVillage checks that red sand which overhangs the ground beside a village piece
// has red sandstone below it, and that sand further away hangs as it is, as BDS 1.26.70 leaves them.
func TestHangingSandNearVillage(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(-271828182845, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	const x, y, near, far = -2523, 70, 1843, 1842
	var c Chunk
	NewTerrainCache(o, 256).Generate(x>>4, near>>4, &c)
	for _, at := range []struct {
		z    int
		want uint32
	}{{near, o.ids.redSandstone}, {far, o.ids.air}} {
		if got := c.at(x&15, y-MinY, at.z&15); got != o.ids.redSand {
			t.Errorf("block %d at z %d, want red sand", got, at.z)
		}
		if got := c.at(x&15, y-1-MinY, at.z&15); got != at.want {
			t.Errorf("block %d under the sand at z %d, want %d", got, at.z, at.want)
		}
	}
}
