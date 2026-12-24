package blocks

import (
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/statename"
)

// Shape is the kind of block a state belongs to, for the blocks that join
// their neighbours or fill only a part of their space.
type Shape uint8

const (
	// ShapeOther is every block without a kind of its own here.
	ShapeOther Shape = iota
	// ShapeStairs is stairs.
	ShapeStairs
	// ShapeHalfSlab is single slabs, not double ones.
	ShapeHalfSlab
	// ShapeFence is fences.
	ShapeFence
	// ShapeWall is walls.
	ShapeWall
	// ShapeFenceGate is fence gates.
	ShapeFenceGate
	// ShapePane is glass panes and iron bars.
	ShapePane
	// ShapeWire is redstone wire.
	ShapeWire
)

// paneSuffix ends the name of every glass pane: helix-data has no property that
// tells panes from other blocks.
const paneSuffix = "glass_pane"

// Shapes returns the kind of every state, from helix-data's type flags
// (blocktable.AllTypeFlags) by block name.
func (r *Registry) Shapes(flags map[string]blocktable.TypeFlags) []Shape {
	out := make([]Shape, len(r.states))
	for i, s := range r.states {
		out[i] = shapeOf(s, flags[s.Name].Properties)
	}
	return out
}

// shapeOf is the kind of state s, whose block type has the property bits
// properties.
func shapeOf(s State, properties uint64) Shape {
	switch {
	case properties&PropertyStairs != 0:
		return ShapeStairs
	case properties&PropertyHalfSlab != 0:
		return ShapeHalfSlab
	case properties&PropertyFenceGate != 0:
		return ShapeFenceGate
	case properties&PropertyFence != 0:
		// Fences and walls share the bit; only a wall has a post.
		if _, wall := s.Props[statename.WallPostBit]; wall {
			return ShapeWall
		}
		return ShapeFence
	case strings.HasSuffix(s.Name, paneSuffix), s.Name == blockname.IronBars:
		return ShapePane
	case s.Name == blockname.RedstoneWire:
		return ShapeWire
	}
	return ShapeOther
}
