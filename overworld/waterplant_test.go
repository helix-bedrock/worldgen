package overworld

import "testing"

// TestWaterPlantRules checks the blocks seagrass, kelp and sea pickles may
// stand on against BDS 1.26.70's rules.
func TestWaterPlantRules(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	look := func(name string, props map[string]any) uint32 {
		t.Helper()
		id, ok := reg.Lookup(name, props)
		if !ok {
			t.Fatalf("%s %v missing", name, props)
		}
		return id
	}
	def := func(name string) uint32 { return look(name, nil) }
	topTrapdoor := look("minecraft:trapdoor", map[string]any{"upside_down_bit": uint8(1), "open_bit": uint8(0), "direction": int32(0)})
	bottomTrapdoor := look("minecraft:trapdoor", map[string]any{"upside_down_bit": uint8(0), "open_bit": uint8(0), "direction": int32(0)})
	topSlab := look("minecraft:oak_slab", map[string]any{"minecraft:vertical_half": "top"})
	bottomSlab := look("minecraft:oak_slab", map[string]any{"minecraft:vertical_half": "bottom"})
	for _, c := range []struct {
		name                   string
		b                      uint32
		seagrass, kelp, pickle bool
	}{
		{"sand", def("minecraft:sand"), true, true, true},
		{"magma", def("minecraft:magma"), false, false, true},
		{"soul sand", def("minecraft:soul_sand"), false, false, true},
		{"oak fence", def("minecraft:oak_fence"), false, false, true},
		{"nether brick fence", def("minecraft:nether_brick_fence"), true, false, true},
		{"oak leaves", def("minecraft:oak_leaves"), false, false, false},
		{"shulker box", def("minecraft:undyed_shulker_box"), false, false, false},
		{"glass", def("minecraft:glass"), true, false, true},
		{"top trapdoor", topTrapdoor, true, false, true},
		{"bottom trapdoor", bottomTrapdoor, false, false, false},
		{"top slab", topSlab, true, true, true},
		{"bottom slab", bottomSlab, false, false, false},
		{"water", o.ids.water, false, false, false},
	} {
		if g := o.holds(c.b, holdsSeagrass); g != c.seagrass {
			t.Errorf("%s holds seagrass: %v, want %v", c.name, g, c.seagrass)
		}
		if g := o.holds(c.b, holdsKelp); g != c.kelp {
			t.Errorf("%s holds kelp: %v, want %v", c.name, g, c.kelp)
		}
		if g := o.holds(c.b, holdsPickle); g != c.pickle {
			t.Errorf("%s holds a sea pickle: %v, want %v", c.name, g, c.pickle)
		}
	}
}
