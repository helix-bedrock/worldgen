package blocks

import (
	"encoding/json"
	"fmt"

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

// Support reads helix-data's bds/support.json (raw) and returns, for every
// state, a bit set of the faces (1<<face) that hold a block attached to them
// at their centre, the check plants such as seagrass make of the block below
// and fences make of the block beside them. A block the table does not list
// holds nothing.
func (r *Registry) Support(raw []byte) ([]uint8, error) {
	var t struct {
		Rules map[string]string `json:"rules"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("blocks: parse support: %w", err)
	}
	out := make([]uint8, len(r.states))
	for i, s := range r.states {
		var m uint8
		for f := range 6 {
			if supports(t.Rules[s.Name], s.Props, f) {
				m |= 1 << f
			}
		}
		out[i] = m
	}
	return out, nil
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
