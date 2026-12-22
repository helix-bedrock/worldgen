package nether

import (
	"testing"

	"github.com/helix-bedrock/worldgen/structure"
)

// TestStructuresIn checks what BDS 1.26.70 told a player at these spots for this seed.
func TestStructuresIn(t *testing.T) {
	n := testNether(t, 236621124415672384)
	for _, c := range []struct {
		at   [3]int32
		want string
	}{
		{[3]int32{0, 40, -300}, "minecraft:ruined_portal"},
		{[3]int32{0, 76, -300}, "minecraft:fortress"},
		{[3]int32{0, 82, -300}, ""},
		{[3]int32{-132, 28, -84}, ""},
		{[3]int32{-132, 82, -84}, "minecraft:bastion_remnant"},
		{[3]int32{-132, 88, -84}, ""},
		{[3]int32{120, 46, 136}, "minecraft:ruined_portal"},
		{[3]int32{120, 52, 136}, ""},
	} {
		if got := structure.ExtentAt(n.StructuresIn(c.at[0]>>4, c.at[2]>>4, nil), c.at); got != c.want {
			t.Errorf("%v: %q, want %q", c.at, got, c.want)
		}
	}
}
