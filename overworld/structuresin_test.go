package overworld

import (
	"testing"

	"github.com/helix-bedrock/worldgen/structure"
)

// TestStructuresIn checks the edges of structure boxes that BDS 1.26.70 gave for this seed: the
// first and last block along one axis (0 x, 1 y, 2 z) through at that is in the structure.
func TestStructuresIn(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y, z int32) string {
		return structure.ExtentAt(o.StructuresIn(x>>4, z>>4, nil), [3]int32{x, y, z})
	}
	for _, c := range []struct {
		name     string
		at       [3]int32
		axis     int
		from, to int32
	}{
		{"minecraft:ruined_portal", [3]int32{354, 60, 284}, 0, 332, 372},
		{"minecraft:ruined_portal", [3]int32{354, 60, 284}, 1, 6, 106},
		{"minecraft:ruined_portal", [3]int32{354, 60, 284}, 2, 268, 308},
		{"minecraft:ruins", [3]int32{2636, 50, 2012}, 0, 2633, 2639},
		{"minecraft:ruins", [3]int32{2636, 50, 2012}, 1, 47, 55},
		{"minecraft:ruins", [3]int32{2636, 50, 2012}, 2, 2008, 2015},
		{"minecraft:shipwreck", [3]int32{2987, 50, 2167}, 0, 2976, 2995},
		{"minecraft:shipwreck", [3]int32{2987, 50, 2167}, 1, 30, 60},
		{"minecraft:shipwreck", [3]int32{2987, 50, 2167}, 2, 2160, 2179},
		{"minecraft:temple", [3]int32{581, 68, 519}, 0, 576, 587},
		{"minecraft:temple", [3]int32{581, 68, 519}, 1, 64, 73},
		{"minecraft:temple", [3]int32{581, 68, 519}, 2, 512, 526},
		{"minecraft:temple", [3]int32{4899, 66, 99}, 1, 64, 68},
		{"minecraft:temple", [3]int32{4899, 66, 99}, 2, 96, 103},
		{"minecraft:buried_treasure", [3]int32{71, 60, 7}, 0, 67, 77},
		{"minecraft:buried_treasure", [3]int32{71, 60, 7}, 1, 0, 255},
		{"minecraft:buried_treasure", [3]int32{71, 60, 7}, 2, 3, 13},
		{"minecraft:mansion", [3]int32{4316, 110, -9805}, 1, 101, 131},
		{"minecraft:monument", [3]int32{2759, 50, 2359}, 1, 39, 61},
	} {
		for _, e := range []struct {
			v  int32
			in bool
		}{{c.from - 1, false}, {c.from, true}, {c.to, true}, {c.to + 1, false}} {
			p := c.at
			p[c.axis] = e.v
			if got := at(p[0], p[1], p[2]); (got == c.name) != e.in {
				t.Errorf("%v: %q, want in %s %v", p, got, c.name, e.in)
			}
		}
	}
	if got := at(285, 0, 141); got != "minecraft:trial_chambers" {
		t.Errorf("trial chambers: %q", got)
	}
	if got := at(-845, 74, 2226); got != "minecraft:abandoned_camp_taiga" {
		t.Errorf("abandoned camp: %q", got)
	}
	if got := at(-229, 70, 90); got != "minecraft:village" {
		t.Errorf("village: %q", got)
	}
}

// BenchmarkStructuresIn asks again and again in one spot, as for a player standing still.
func BenchmarkStructuresIn(b *testing.B) {
	reg, ids := testRegistry(b)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		o.StructuresIn(2636>>4, 2012>>4, nil)
	}
}
