package structure

import (
	"fmt"
	"maps"
	"math"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/worldgen/blocks"
)

// Joins works out what fences, panes and walls join, from helix-data's connection table, and
// the arms and post of walls.
type Joins struct {
	reg    *blocks.Registry
	names  []string
	shapes []blocks.Shape
	rules  []joinRule
	full   func(uint32) bool
}

// NoBlock is what a block reader given to Joins returns where it cannot see: an arm toward it
// stays as it is.
const NoBlock = math.MaxUint32

// Wall is wall id at (x, y, z) with its arms and post worked out from
// the blocks around it. An arm reaches a wall, pane or bars, a gate along
// it and a full face; it is tall under a block that covers it. The post
// goes only from a straight wall, unless the block above holds it up. A corner
// or crossing whose arms are right already gets no post it does not have, as
// in BDS.
//
// placing is set while a piece is being placed (see PieceWalls): then the
// arms of the wall above count. Afterwards an arm made tall that way stays
// tall.
func (j *Joins) Wall(at func(x, y, z int32) uint32, id uint32, x, y, z int32, placing bool) uint32 {
	above := at(x, y+1, z)
	armed := id
	if placing {
		armed = above
	}
	var arms [4]string
	st, ok := j.reg.State(id)
	if !ok {
		return id
	}
	props := maps.Clone(st.Props)
	changed := false
	for i, side := range JoinSides() {
		nb := at(x+side.DX, y, z+side.DZ)
		arms[i] = statename.ValueNone
		if nb == NoBlock {
			arms[i] = j.arm(id, side.Name)
		} else if j.Accepts(nb, WallGroup, side.Touch) {
			arms[i] = statename.ValueShort
		}
		if arms[i] == statename.ValueShort {
			if a := j.arm(armed, side.Name); j.covers(above, side.facing) || a == statename.ValueTall || placing && a == statename.ValueShort {
				arms[i] = statename.ValueTall
			}
		}
		changed = changed || arms[i] != j.arm(id, side.Name)
		props[wallArmState+side.Name] = arms[i]
	}
	north, east, south, west := arms[0], arms[1], arms[2], arms[3]
	none := statename.ValueNone
	straight := north != none && north == south && east == none && west == none ||
		east != none && east == west && north == none && south == none
	had, _ := st.Props[statename.WallPostBit].(uint8)
	post := !straight && (changed || had != 0)
	if straight && j.covers(above, wallMiddle) {
		post = north == statename.ValueShort || east == statename.ValueShort
	}
	props[statename.WallPostBit] = post
	if nid, ok := j.reg.Lookup(st.Name, props); ok {
		return nid
	}
	return id
}

// wallArmState begins the name of a wall's state for a side.
const wallArmState = "wall_connection_type_"

// arm is the arm of wall id on a side, "" when id is not a wall.
func (j *Joins) arm(id uint32, side string) string {
	if !j.isWall(id) {
		return ""
	}
	st, _ := j.reg.State(id)
	arm, _ := st.Props[wallArmState+side].(string)
	return arm
}

// shape is the kind of block id, ShapeOther for an unknown one.
func (j *Joins) shape(id uint32) blocks.Shape {
	if int(id) < len(j.shapes) {
		return j.shapes[id]
	}
	return blocks.ShapeOther
}

// isWall reports whether id is a wall.
func (j *Joins) isWall(id uint32) bool { return j.shape(id) == blocks.ShapeWall }

// name is the name of block id, "" for an unknown one.
func (j *Joins) name(id uint32) string {
	if int(id) < len(j.names) {
		return j.names[id]
	}
	return ""
}

// PieceWalls joins the walls a piece has just placed at the positions
// placed, in the template's order, from the blocks at sees. The walls
// of earlier pieces beside or under those blocks then join again.
func (j *Joins) PieceWalls(at func(x, y, z int32) uint32, set func(x, y, z int32, id uint32), placed [][3]int32) {
	own := make(map[[3]int32]bool, len(placed))
	join := func(p [3]int32) {
		if id := at(p[0], p[1], p[2]); j.isWall(id) {
			set(p[0], p[1], p[2], j.Wall(at, id, p[0], p[1], p[2], true))
		}
	}
	for _, p := range placed {
		own[p] = true
		join(p)
	}
	for _, p := range placed {
		for _, d := range [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
			if q := ([3]int32{p[0] + d[0], p[1] + d[1], p[2] + d[2]}); !own[q] {
				join(q)
			}
		}
	}
}

// wallMiddle asks covers about a wall's middle instead of an arm.
const wallMiddle = -1

// covers reports whether the block above a wall reaches down onto the
// arm that touches facing (see joinSide), or onto its middle for
// wallMiddle.
func (j *Joins) covers(above uint32, facing int32) bool {
	switch j.shape(above) {
	case blocks.ShapeStairs:
		st, _ := j.reg.State(above)
		if up, _ := st.Props[statename.UpsideDownBit].(uint8); up == 0 {
			return true
		}
		return j.faceSturdy(above, facing^1) || !j.faceSturdy(above, facing)
	case blocks.ShapeHalfSlab:
		st, _ := j.reg.State(above)
		half, _ := st.Props[statename.VerticalHalf].(string)
		return half == statename.ValueBottom
	case blocks.ShapeWall, blocks.ShapeTorch:
		return facing == wallMiddle
	case blocks.ShapeCarpet:
		return true
	}
	return j.full(above)
}

// JoinSide is one of the four sides a block joins on, with the face of the
// neighbour that touches it (the stairs' weirdo_direction of a full back
// face on that side) and that face's bit number in the connection table (down,
// up, north, south, west, east).
type JoinSide struct {
	// Name is the side as block states name it, "north".
	Name string
	// DX and DZ are the step to the neighbour on that side.
	DX, DZ int32
	// facing is the weirdo_direction of stairs with their full back on that side.
	facing int32
	// Touch is the bit number of the neighbour's touching face.
	Touch uint8
}

// JoinSides returns the four sides, north, east, south and west.
func JoinSides() [4]JoinSide {
	return [4]JoinSide{{"north", 0, -1, 2, 3}, {"east", 1, 0, 1, 4}, {"south", 0, 1, 3, 2}, {"west", -1, 0, 0, 5}}
}

// faceSturdy reports whether the face of nb that touches a fence or pane is
// a full face. Stairs have one: their back, on the side weirdo_direction
// names (0 east, 1 west, 2 south, 3 north). A bell has none.
func (j *Joins) faceSturdy(nb uint32, facing int32) bool {
	switch {
	case j.shape(nb) == blocks.ShapeStairs:
		st, ok := j.reg.State(nb)
		if !ok {
			return false
		}
		switch d := st.Props[statename.WeirdoDirection].(type) {
		case int32:
			return d == facing
		case uint8:
			return int32(d) == facing
		}
		return false
	case j.name(nb) == blockname.Bell:
		return false
	}
	return j.full(nb)
}

// The groups of blocks that join others, as helix-data's connection table
// numbers them.
const (
	// WoodFenceGroup is the wooden fences.
	WoodFenceGroup = iota
	// NetherFenceGroup is the nether brick fence.
	NetherFenceGroup
	// WallGroup is the walls.
	WallGroup
	// ThinGroup is the panes and bars.
	ThinGroup
)

// joinRule is what a block lets join it: a bit per group and per face. A block
// without a rule lets everything join.
type joinRule struct {
	has           bool
	groups, faces uint8
}

// NewJoins reads the connection table for every state of reg; shapes holds their kinds (blocks.Registry.Shapes) and full reports whether a block is a
// full cube.
func NewJoins(reg *blocks.Registry, shapes []blocks.Shape, full func(uint32) bool) (*Joins, error) {
	j := &Joins{reg: reg, shapes: shapes, full: full, names: make([]string, reg.Len())}
	for i := range j.names {
		if st, ok := reg.State(uint32(i)); ok {
			j.names[i] = st.Name
		}
	}
	var doc struct {
		// Blocks are the rules by block name.
		Blocks map[string]struct {
			Groups int `json:"groups"`
			Faces  int `json:"faces"`
			// States are the rules of a block that has one per state; one
			// with groups -1 has none.
			States []struct {
				States map[string]any `json:"states"`
				Groups int            `json:"groups"`
				Faces  int            `json:"faces"`
			} `json:"states"`
		} `json:"blocks"`
	}
	if err := blocktable.Decode("connections", &doc); err != nil {
		return nil, fmt.Errorf("worldgen: connections: %w", err)
	}
	j.rules = make([]joinRule, j.reg.Len())
	for i := range j.rules {
		if c, ok := doc.Blocks[j.names[i]]; ok && len(c.States) == 0 {
			j.rules[i] = joinRule{has: true, groups: uint8(c.Groups), faces: uint8(c.Faces)}
		}
	}
	for name, c := range doc.Blocks {
		for _, s := range c.States {
			if id, ok := j.reg.Lookup(name, s.States); ok && s.Groups >= 0 {
				j.rules[id] = joinRule{has: true, groups: uint8(s.Groups), faces: uint8(s.Faces)}
			}
		}
	}
	return j, nil
}

// Accepts reports whether block nb lets a block of group join it on its
// face touch.
func (j *Joins) Accepts(nb uint32, group, touch uint8) bool {
	if int(nb) >= len(j.rules) {
		return false
	}
	r := j.rules[nb]
	return !r.has || r.groups&(1<<group) != 0 && r.faces&(1<<touch) != 0
}
