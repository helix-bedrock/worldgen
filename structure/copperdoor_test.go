package structure

import "testing"

// TestCopperFacing checks the sides BDS worlds show: a trapdoor's facing goes
// through the shared numbering, and an upper door half starts at south.
func TestCopperFacing(t *testing.T) {
	for _, c := range []struct{ name, half, in, out string }{
		{"minecraft:oxidized_copper_trapdoor", "top", "north", "south"},
		{"minecraft:oxidized_copper_trapdoor", "top", "east", "north"},
		{"minecraft:oxidized_copper_trapdoor", "top", "south", "east"},
		{"minecraft:oxidized_copper_trapdoor", "top", "west", "west"},
		{"minecraft:waxed_copper_door", "upper", "east", "south"},
		{"minecraft:waxed_copper_door", "lower", "east", "east"},
		{"minecraft:oak_door", "upper", "east", "east"},
		{"minecraft:oak_trapdoor", "top", "north", "north"},
	} {
		in := map[string]string{"facing": c.in, "half": c.half}
		if got := copperFacing(c.name, in)["facing"]; got != c.out {
			t.Errorf("%s %s facing %s: got %s, want %s", c.name, c.half, c.in, got, c.out)
		}
		if in["facing"] != c.in {
			t.Errorf("%s: the template's own properties changed", c.name)
		}
	}
}
