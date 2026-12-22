package overworld

import (
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
)

// flatWorld is a live flat world: bedrock, two dirt and grass from the world's bottom, plains
// everywhere.
type flatWorld struct {
	air, plains, grass, dirt, bedrock uint32
}

func (f *flatWorld) Block(_, y, _ int32) (uint32, bool) {
	switch {
	case y < MinY || y >= MaxY:
		return 0, false
	case y == MinY:
		return f.bedrock, true
	case y < MinY+3:
		return f.dirt, true
	case y == MinY+3:
		return f.grass, true
	}
	return f.air, true
}

func (f *flatWorld) Biome(_, _, _ int32) (uint32, bool) { return f.plains, true }

func (f *flatWorld) Height(_, _ int32) int32 { return MinY + 4 }

// TestPlaceLive places features and rules on a flat world. Which of them succeed is as a
// running BDS 1.26.70 answers /place on the same ground.
func TestPlaceLive(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	block := func(name string) uint32 {
		b, ok := reg.Default("minecraft:" + name)
		if !ok {
			t.Fatal(name)
		}
		return b
	}
	w := &flatWorld{air: o.ids.air, plains: ids["plains"], grass: block("grass_block"), dirt: block("dirt"), bedrock: block("bedrock")}
	for name, want := range map[string]bool{
		"minecraft:oak_tree_feature": true, "oak_tree_feature": true, "scatter_plains_flower_feature": true,
		"nosuch_feature": false,
	} {
		placed := false
		for i := range 30 {
			p, ok := o.PlaceFeature(name, 10, MinY+4, 10, rand.NewMT(uint32(i)), w)
			placed = placed || ok && len(p.Blocks) > 0
		}
		if placed != want {
			t.Errorf("feature %s placed %v, want %v", name, placed, want)
		}
	}
	for name, want := range map[string]bool{
		"minecraft:plains_after_surface_tall_grass_feature_rules": true,
		"plains_first_double_plant_grass_feature":                 true,
		"minecraft:crimson_roots_feature":                         false,
		"minecraft:plains_surface_flowers_feature":                false,
		"minecraft:after_surface_silverfish_feature":              false,
		"minecraft:nosuch_feature":                                false,
	} {
		if !o.HasFeatureRule(name) && want {
			t.Errorf("rule %s is unknown", name)
		}
		p, ok := o.PlaceFeatureRule(name, 0, 0, w)
		if ok != want {
			t.Errorf("rule %s placed %v, want %v", name, ok, want)
		}
		again, _ := o.PlaceFeatureRule(name, 0, 0, w)
		if len(p.Blocks) != len(again.Blocks) {
			t.Errorf("rule %s placed %d blocks, then %d", name, len(p.Blocks), len(again.Blocks))
		}
	}
	if o.HasFeature("nosuch_feature") || !o.HasFeature("oak_tree_feature") {
		t.Error("HasFeature")
	}
}
