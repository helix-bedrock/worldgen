package structure

import (
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/worldgen/blocks"
)

// Stair corners of placed templates: BDS works a stair's corner out again
// once a piece is placed, rather than taking the template's own shape
// (shipwreck templates all say outer_right, village steps say straight
// where BDS builds outer corners). A jigsaw block's final state counts.
// BDS reads the neighbours from the world, so the stairs of another piece count
// too: Stairs.Join does that once the pieces stand. The template's own corners
// hold where the neighbour lies in a chunk that is not generated yet.

// The stair directions as weirdo_direction numbers them: east, west,
// south, north.
var (
	// stairOff is the step toward each direction.
	stairOff = [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	// stairOpp is each direction's opposite.
	stairOpp = [4]int32{1, 0, 3, 2}
	// stairCCW is the direction counter-clockwise of each.
	stairCCW = [4]int32{3, 2, 0, 1}
)

// The corner values.
const (
	cornerNone       = "none"
	cornerOuterLeft  = "outer_left"
	cornerOuterRight = "outer_right"
	cornerInnerLeft  = "inner_left"
	cornerInnerRight = "inner_right"
)

// templateStair is a stair of a turned template: the side its back faces
// (weirdo_direction) and whether it is upside down.
type templateStair struct {
	dir int32
	up  any
}

// stairOf reports the stair facts of state id, if it is a stair.
func stairOf(reg *blocks.Registry, id uint32) (templateStair, bool) {
	st, ok := reg.State(id)
	if !ok || !strings.HasSuffix(st.Name, "_stairs") {
		return templateStair{}, false
	}
	var d int32
	switch v := st.Props[statename.WeirdoDirection].(type) {
	case int32:
		d = v
	case uint8:
		d = int32(v)
	default:
		return templateStair{}, false
	}
	return templateStair{dir: d & 3, up: st.Props[statename.UpsideDownBit]}, true
}

// StairCorners gives every stair of a template turned rot its corner from
// the template's stairs beside it, by template block index: Java's stair
// shape rule. A stair in front of it (the side its back faces) at the same
// half and turned across makes an outer corner, unless the stair on that
// one's other side faces the same way; failing that, such a stair behind
// it makes an inner corner; else none. Left means the other stair faces
// the side counter-clockwise of this one. The result is cached per turn.
func (l *Lib) StairCorners(jt *JigsawTemplate, rot int) map[int]string {
	k := rot & 3
	jt.cornerOnce[k].Do(func() {
		jt.corners[k] = l.stairCorners(jt, rot)
	})
	return jt.corners[k]
}

// stairCorners computes StairCorners. A jigsaw block counts as the block it
// turns into (its final state), as the village house steps' middle stair.
func (l *Lib) stairCorners(jt *JigsawTemplate, rot int) map[int]string {
	conv := l.TemplateStates(jt, rot)
	stairs := map[[3]int32]templateStair{}
	at := map[int][3]int32{}
	for i, tb := range jt.Template.Blocks {
		cs := conv[tb.State]
		if jt.Template.Palette[tb.State].Name == blockname.Jigsaw {
			cs = l.jigsawFinal(jt.Template, tb, rot)
		}
		if !cs.OK {
			continue
		}
		if st, ok := stairOf(l.reg, cs.ID); ok {
			p := RotatePos(tb.Pos, rot)
			stairs[p] = st
			at[i] = p
		}
	}
	if len(at) == 0 {
		return nil
	}
	corners := make(map[int]string, len(at))
	for i, p := range at {
		corners[i] = cornerOf(stairs[p], func(d int32) (templateStair, bool) {
			n, ok := stairs[[3]int32{p[0] + stairOff[d][0], p[1], p[2] + stairOff[d][1]}]
			return n, ok
		})
	}
	return corners
}

// Stairs finds the stairs of a world, for their corners.
type Stairs struct {
	reg *blocks.Registry
	is  []bool
}

// NewStairs notes which states of reg are stairs.
func NewStairs(reg *blocks.Registry) *Stairs {
	s := &Stairs{reg: reg, is: make([]bool, reg.Len())}
	for i := range s.is {
		_, s.is[i] = stairOf(reg, uint32(i))
	}
	return s
}

// Join gives every stair in box the corner the blocks beside it make, as BDS does once
// the pieces of a structure stand: the stairs of every piece count, not
// only those of the stair's own template. at gives a block, NoBlock where it cannot see:
// a stair beside such a spot keeps its corner.
func (s *Stairs) Join(box Box, at func(x, y, z int32) uint32, set func(x, y, z int32, id uint32)) {
	for y := box.Y0; y <= box.Y1; y++ {
		for z := box.Z0; z <= box.Z1; z++ {
			for x := box.X0; x <= box.X1; x++ {
				id := at(x, y, z)
				if int(id) >= len(s.is) || !s.is[id] {
					continue
				}
				if nid, ok := s.joined(id, x, y, z, at); ok && nid != id {
					set(x, y, z, nid)
				}
			}
		}
	}
}

// joined is stair id at (x, y, z) with the corner of the blocks beside it; ok is false when
// one of them cannot be seen.
func (s *Stairs) joined(id uint32, x, y, z int32, at func(x, y, z int32) uint32) (nid uint32, ok bool) {
	for _, d := range stairOff {
		if at(x+d[0], y, z+d[1]) == NoBlock {
			return id, false
		}
	}
	return WithCorner(s.reg, id, StairCorner(s.reg, id, func(dx, dz int32) uint32 { return at(x+dx, y, z+dz) })), true
}

// StairCorner is the corner of stair id in the world, by the rule of
// StairCorners; at gives the block beside it. It is empty for a block that
// is no stair.
func StairCorner(reg *blocks.Registry, id uint32, at func(dx, dz int32) uint32) string {
	s, ok := stairOf(reg, id)
	if !ok {
		return ""
	}
	return cornerOf(s, func(d int32) (templateStair, bool) {
		return stairOf(reg, at(stairOff[d][0], stairOff[d][1]))
	})
}

// cornerOf is the corner rule of StairCorners for stair s; near gives the
// stair on a side of it.
func cornerOf(s templateStair, near func(d int32) (templateStair, bool)) string {
	// takes reports whether the stair on side d lets s turn.
	takes := func(d int32) bool {
		n, ok := near(d)
		return !ok || n.dir != s.dir || n.up != s.up
	}
	if f, ok := near(s.dir); ok && f.up == s.up && f.dir/2 != s.dir/2 && takes(stairOpp[f.dir]) {
		if f.dir == stairCCW[s.dir] {
			return cornerOuterLeft
		}
		return cornerOuterRight
	}
	if b, ok := near(stairOpp[s.dir]); ok && b.up == s.up && b.dir/2 != s.dir/2 && takes(b.dir) {
		if b.dir == stairCCW[s.dir] {
			return cornerInnerLeft
		}
		return cornerInnerRight
	}
	return cornerNone
}

// WithCorner is stair state id with its corner set to c; id itself when it
// has no such state.
func WithCorner(reg *blocks.Registry, id uint32, c string) uint32 {
	st, ok := reg.State(id)
	if !ok {
		return id
	}
	if cur, _ := st.Props[statename.Corner].(string); cur == c {
		return id
	}
	props := make(map[string]any, len(st.Props))
	for k, v := range st.Props {
		props[k] = v
	}
	props[statename.Corner] = c
	if nid, ok := reg.Lookup(st.Name, props); ok {
		return nid
	}
	return id
}
