// Package blocks_test tests the block registry from outside.
package blocks_test

import (
	"testing"

	"github.com/helix-bedrock/worldgen/blocks"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/statename"
)

// TestShapesFromData checks the kind of one block of each kind, found by helix-data's
// flags, shape rules and state names.
func TestShapesFromData(t *testing.T) {
	flags, err := blocktable.AllTypeFlags()
	if err != nil {
		t.Fatal(err)
	}
	rules, err := blocks.ShapeRules()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		state blocks.State
		shape blocks.Shape
	}{
		{blocks.State{Name: blockname.Stone}, blocks.ShapeOther},
		{blocks.State{Name: blockname.StoneStairs}, blocks.ShapeStairs},
		{blocks.State{Name: blockname.OakFence}, blocks.ShapeFence},
		{blocks.State{Name: blockname.CobblestoneWall}, blocks.ShapeWall},
		{blocks.State{Name: blockname.FenceGate}, blocks.ShapeFenceGate},
		{blocks.State{Name: blockname.GlassPane}, blocks.ShapePane},
		{blocks.State{Name: blockname.IronBars}, blocks.ShapePane},
		{blocks.State{Name: blockname.CopperBars}, blocks.ShapePane},
		{blocks.State{Name: blockname.RedstoneWire}, blocks.ShapeWire},
		{blocks.State{Name: blockname.WhiteCarpet}, blocks.ShapeCarpet},
		{blocks.State{Name: blockname.PaleMossCarpet}, blocks.ShapeCarpet},
		{blocks.State{Name: blockname.Torch, Props: map[string]any{statename.TorchFacingDirection: statename.ValueTop}}, blocks.ShapeTorch},
		{blocks.State{Name: blockname.BrainCoralFan, Props: map[string]any{statename.CoralFanDirection: int32(0)}}, blocks.ShapeCoralFan},
		{blocks.State{Name: blockname.BrainCoralWallFan, Props: map[string]any{statename.CoralDirection: int32(0)}}, blocks.ShapeCoralFan},
	}
	var src blocks.Source
	for _, w := range want {
		src.States = append(src.States, w.state)
	}
	reg, err := blocks.New(src)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range reg.Shapes(flags, rules) {
		if s != want[i].shape {
			t.Errorf("%s: kind %d, want %d", want[i].state.Name, s, want[i].shape)
		}
	}
}
