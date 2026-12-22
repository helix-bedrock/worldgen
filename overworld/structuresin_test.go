package overworld

import (
	"slices"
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

// TestStartBoxes checks the whole box of ocean ruins, strongholds and outposts against the ones BDS 1.26.70
// keeps for this seed: the box shows which way a start is turned, its size, its pieces and its
// height.
func TestStartBoxes(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []structure.Extent{
		{Name: "minecraft:ruins", Box: structure.NewBox(-4034, 39, -2513, -3989, 55, -2471)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-3794, 39, -2561, -3749, 56, -2519)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-3728, 47, -2775, -3721, 54, -2769)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-3696, 53, -3200, -3690, 62, -3193)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-3155, 48, 1348, -3108, 68, 1387)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-3025, 47, 639, -3009, 64, 655)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-2744, 48, 3872, -2737, 54, 3878)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-2512, 47, 3888, -2506, 56, 3895)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-2176, 40, -887, -2169, 50, -881)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-2088, 39, -1104, -2081, 49, -1098)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-1824, 20, -2224, -1818, 59, -2217)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-1776, 46, -2464, -1770, 54, -2457)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-1768, 48, -1280, -1761, 59, -1274)},
		{Name: "minecraft:ruins", Box: structure.NewBox(-1520, 48, -1200, -1514, 60, -1193)},
		{Name: "minecraft:ruins", Box: structure.NewBox(424, 49, -160, 431, 60, -154)},
		{Name: "minecraft:ruins", Box: structure.NewBox(640, 33, -183, 647, 55, -177)},
		{Name: "minecraft:stronghold", Box: structure.NewBox(-306, -42, -883, -263, -24, -813)},
		{Name: "minecraft:stronghold", Box: structure.NewBox(-4459, 3, -2109, -4336, 35, -1980)},
		{Name: "minecraft:stronghold", Box: structure.NewBox(-1567, -12, 3979, -1455, 16, 4099)},
		{Name: "minecraft:stronghold", Box: structure.NewBox(5407, 17, 5170, 5418, 29, 5200)},
		{Name: "minecraft:pillager_outpost", Box: structure.NewBox(-3694, 63, 2929, -3653, 320, 2971)},
		{Name: "minecraft:pillager_outpost", Box: structure.NewBox(-649, 63, 1881, -608, 320, 1921)},
	} {
		got := o.StructuresIn((c.Box.X0+c.Box.X1)>>5, (c.Box.Z0+c.Box.Z1)>>5, nil)
		if !slices.Contains(got, c) {
			t.Errorf("want %v, got %v", c, got)
		}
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
