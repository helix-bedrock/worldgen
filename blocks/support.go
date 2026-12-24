package blocks

import (
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// Faces as the support table numbers them: down, up, north, south, west,
// east. The opposite of a face is face^1.
const (
	FaceDown = iota
	FaceUp
	FaceNorth
	FaceSouth
	FaceWest
	FaceEast
)

// AllFaces is the support of a block with six full faces.
const AllFaces = 1<<6 - 1

// Support takes helix-data's support rules (blocktable.SupportRules: each
// block's rule by block name) and returns, for every
// state, a bit set of the faces (1<<face) that hold a block attached to them
// at their centre, the check plants such as seagrass make of the block below
// and fences make of the block beside them. A block the table does not list
// holds nothing.
func (r *Registry) Support(rules map[string]string) []uint8 {
	return r.support(rules, func(_, _ string) bool { return true })
}

// FullSupport is Support for blocks that need a whole face to hold on to:
// lichen, sculk veins, a shrieker. Fences, walls, panes, chains, rods, heads
// and grindstones hold only what sits at the centre of a face, and so does
// the bottom of the blocks of centreBottoms.
func (r *Registry) FullSupport(rules map[string]string) []uint8 {
	return r.support(rules, func(name, rule string) bool {
		switch rule {
		case "ends", "chain", "rod", "skull", "grindstone":
			return false
		case "bottom":
			for _, kind := range centreBottoms() {
				if strings.HasSuffix(name, kind) {
					return false
				}
			}
		}
		return true
	})
}

// centreBottoms are the kinds of blocks, by the end of their name, whose
// bottom face holds only what sits at its centre. The other blocks that hold
// something below them (farmland, a sculk sensor, a lectern) hold anything.
func centreBottoms() [8]string {
	return [8]string{"candle", "hanging_sign", "chest", "anvil", blockname.ChorusFlower, blockname.HeavyCore,
		blockname.BrewingStand, blockname.TurtleEgg}
}

// support is, for every state, the bit set of the faces that hold something,
// for the blocks whose name and rule pass use.
func (r *Registry) support(rules map[string]string, use func(name, rule string) bool) []uint8 {
	out := make([]uint8, len(r.states))
	for i, s := range r.states {
		var m uint8
		for f := range 6 {
			if rule := rules[s.Name]; use(s.Name, rule) && supports(rule, s.Props, f) {
				m |= 1 << f
			}
		}
		out[i] = m
	}
	return out
}

// eastFirst is the side face of a direction numbered east, west, south,
// north (weirdo_direction, a trapdoor's direction).
var eastFirst = [4]int{FaceEast, FaceWest, FaceSouth, FaceNorth}

// cardinalFace is the side face a cardinal_direction value looks toward.
var cardinalFace = map[string]int{"north": FaceNorth, "south": FaceSouth, "west": FaceWest, "east": FaceEast}

// supports reports whether a state with rule holds something on face f.
func supports(rule string, p map[string]any, f int) bool {
	vertical := f == FaceDown || f == FaceUp
	switch rule {
	case "all":
		return true
	case "top":
		return f == FaceUp
	case "bottom":
		return f == FaceDown
	case "ends":
		return vertical
	case "not_top":
		return f != FaceUp
	case "stairs":
		if vertical {
			return (propInt(p, statename.UpsideDownBit) != 0) == (f == FaceUp)
		}
		d := propInt(p, statename.WeirdoDirection)
		return d >= 0 && d < 4 && eastFirst[d] == f
	case "slab":
		top := propString(p, statename.VerticalHalf) == statename.ValueTop
		return top && f == FaceUp || !top && f == FaceDown
	case "trapdoor":
		open := propInt(p, statename.OpenBit) != 0
		if vertical {
			return !open && (propInt(p, statename.UpsideDownBit) != 0) == (f == FaceUp)
		}
		d := propInt(p, statename.Direction)
		return open && d >= 0 && d < 4 && eastFirst[d]^1 == f
	case "shelf":
		side, ok := cardinalFace[propString(p, statename.CardinalDirection)]
		return ok && side^1 == f
	case "chain":
		return propString(p, statename.PillarAxis) == statename.ValueY && vertical
	case "rod":
		d := propInt(p, statename.FacingDirection)
		return (d == FaceDown || d == FaceUp) && vertical
	case "skull":
		return f == FaceDown && propInt(p, statename.FacingDirection) == FaceUp
	case "piston_arm":
		d := propInt(p, statename.FacingDirection)
		if d >= FaceNorth {
			d ^= 1
		}
		return d == f
	case "snow":
		return propInt(p, statename.Height) == 7
	case "grindstone":
		switch f {
		case FaceUp:
			return propString(p, statename.Attachment) == statename.ValueStanding
		case FaceDown:
			return propString(p, statename.Attachment) == statename.ValueHanging
		}
	}
	return false
}

func propString(p map[string]any, key string) string {
	s, _ := p[key].(string)
	return s
}

// propInt reads a number or bit property, -1 if the state has none.
func propInt(p map[string]any, key string) int {
	switch v := p[key].(type) {
	case int32:
		return int(v)
	case uint8:
		return int(v)
	}
	return -1
}
