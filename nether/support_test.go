package nether

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/blocks"
)

// TestSupportRules checks the mushroom, fence and fossil rules against BDS.
func TestSupportRules(t *testing.T) {
	n := testNether(t, 1)
	look := func(name string, props map[string]any) uint32 {
		t.Helper()
		id, ok := n.reg.Lookup(name, props)
		if !ok {
			t.Fatalf("%s %v missing", name, props)
		}
		return id
	}
	def := func(name string) uint32 { return look(name, nil) }
	for name, want := range map[string]bool{
		"minecraft:netherrack": true, "minecraft:soul_sand": true, "minecraft:crimson_nylium": true,
		"minecraft:mycelium": true, "minecraft:glowstone": true, "minecraft:lava": false,
		"minecraft:nether_brick_fence": false, "minecraft:air": false,
	} {
		if g := n.holdsMushroom(def(name)); g != want {
			t.Errorf("%s holds a mushroom: %v, want %v", name, g, want)
		}
	}
	for name, want := range map[string]bool{
		"minecraft:soul_soil": true, "minecraft:netherrack": true, "minecraft:glowstone": true,
		"minecraft:nether_brick_fence": true, "minecraft:lava": false, "minecraft:air": false,
	} {
		if g := n.holdsOnTop(def(name)); g != want {
			t.Errorf("%s holds on top: %v, want %v", name, g, want)
		}
	}
	// A fence joins the face of stairs that is their back.
	stairs := look(blockname.NetherBrickStairs, map[string]any{"minecraft:corner": "none", "upside_down_bit": uint8(0), "weirdo_direction": int32(2)})
	if n.support[stairs]&(1<<blocks.FaceSouth) == 0 || n.support[stairs]&(1<<blocks.FaceNorth) != 0 {
		t.Errorf("stairs facing 2: faces %06b, want the south face", n.support[stairs])
	}
	for name, want := range map[string]bool{
		"minecraft:glowstone": true, "minecraft:nether_brick": true, "minecraft:oak_fence": false,
		"minecraft:chest": false, "minecraft:air": false,
	} {
		if g := n.support[def(name)]&(1<<blocks.FaceWest) != 0; g != want {
			t.Errorf("%s joins a fence: %v, want %v", name, g, want)
		}
	}
}
