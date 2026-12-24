package overworld

import (
	"fmt"
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// TestSnowCanStand checks which blocks a snow layer lies on: only leaves and
// blocks with a full top face.
func TestSnowCanStand(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string // the block
		prop  string // the state that decides, "" for none
		value string // its value, as printed
		want  bool
	}{
		{blockname.Dirt, "", "", true},
		{blockname.PackedIce, "", "", true},
		{blockname.OakLeaves, "", "", true},
		{blockname.Ice, "", "", false},
		{blockname.Composter, "", "", false},
		{blockname.PowderSnow, "", "", false},
		{blockname.GrassPath, "", "", false},
		{blockname.Campfire, "", "", false},
		{blockname.FenceGate, "", "", false},
		{blockname.SpruceTrapdoor, statename.OpenBit, "1", false},
		{blockname.SpruceStairs, statename.UpsideDownBit, "0", false},
		{blockname.SpruceStairs, statename.UpsideDownBit, "1", true},
		{blockname.SpruceSlab, statename.VerticalHalf, statename.ValueBottom, false},
		{blockname.SpruceSlab, statename.VerticalHalf, statename.ValueTop, true},
	} {
		found := false
		for id := range uint32(reg.Len()) { //nolint:gosec // a registry holds far fewer states
			st, _ := reg.State(id)
			if st.Name != c.name || c.prop != "" && fmt.Sprint(st.Props[c.prop]) != c.value {
				continue
			}
			found = true
			var chunk Chunk
			chunk.set(0, 0, 0, id)
			if got := o.snowCanStand(&chunk, 0, 1, 0); got != c.want {
				t.Errorf("snow on %s %v: %v, want %v", st.Name, st.Props, got, c.want)
			}
		}
		if !found {
			t.Errorf("no state %s %s=%s", c.name, c.prop, c.value)
		}
	}
}
