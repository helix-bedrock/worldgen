package blocks

import (
	"fmt"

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
	// ShapePane is glass panes and bars.
	ShapePane
	// ShapeWire is redstone wire.
	ShapeWire
	// ShapeCarpet is carpets, those of moss too.
	ShapeCarpet
	// ShapeTorch is torches, on the floor and on a wall.
	ShapeTorch
	// ShapeCoralFan is coral fans, on the floor and on a wall.
	ShapeCoralFan
)

// Shape rules of helix-data's collision table that name a kind of block.
const (
	// ruleFence, ruleWall and rulePane are fences, walls, and panes and bars.
	ruleFence = "fence"
	ruleWall  = "wall"
	rulePane  = "pane"
	// ruleCarpet and ruleMossCarpet are the carpets.
	ruleCarpet     = "carpet"
	ruleMossCarpet = "pale_moss_carpet"
)

// ShapeRules returns the shape rule of every block that has one, by block
// name: blocks whose shape BDS works out with the same code share a rule.
func ShapeRules() (map[string]string, error) {
	var doc struct {
		Computed map[string]struct {
			Rule string `json:"rule"`
		} `json:"computed"`
	}
	if err := blocktable.Decode("collision", &doc); err != nil {
		return nil, fmt.Errorf("worldgen: read block shape rules: %w", err)
	}
	out := make(map[string]string, len(doc.Computed))
	for name, c := range doc.Computed {
		out[name] = c.Rule
	}
	return out, nil
}

// Shapes returns the kind of every state, from helix-data's type flags
// (blocktable.AllTypeFlags) and shape rules (ShapeRules), both by block name.
func (r *Registry) Shapes(flags map[string]blocktable.TypeFlags, rules map[string]string) []Shape {
	out := make([]Shape, len(r.states))
	for i, s := range r.states {
		out[i] = shapeOf(s, flags[s.Name].Properties, rules[s.Name])
	}
	return out
}

// shapeOf is the kind of state s, whose block type has the property bits
// properties and the shape rule rule.
func shapeOf(s State, properties uint64, rule string) Shape {
	switch {
	case properties&PropertyStairs != 0:
		return ShapeStairs
	case properties&PropertyHalfSlab != 0:
		return ShapeHalfSlab
	case properties&PropertyFenceGate != 0:
		return ShapeFenceGate
	case s.Name == blockname.RedstoneWire:
		return ShapeWire
	}
	switch rule {
	case ruleFence:
		return ShapeFence
	case ruleWall:
		return ShapeWall
	case rulePane:
		return ShapePane
	case ruleCarpet, ruleMossCarpet:
		return ShapeCarpet
	}
	switch {
	case s.has(statename.TorchFacingDirection):
		return ShapeTorch
	case s.has(statename.CoralFanDirection), s.has(statename.CoralDirection):
		return ShapeCoralFan
	}
	return ShapeOther
}

// has reports whether the state has the property name.
func (s State) has(name string) bool {
	_, ok := s.Props[name]
	return ok
}
