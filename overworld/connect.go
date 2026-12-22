package overworld

import (
	"fmt"
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/worldgen/structure"
)

// Connection kinds of joinKind.
const (
	joinFence = 1 + iota
	joinPane
	joinWall
	joinStairs
	joinWire
)

// joinKindOf sorts a block name for connectBlocks.
func joinKindOf(name string) uint8 {
	switch {
	case strings.HasSuffix(name, "_fence"):
		return joinFence
	case strings.HasSuffix(name, "glass_pane"), name == blockname.IronBars:
		return joinPane
	case strings.HasSuffix(name, "_wall"):
		return joinWall
	case strings.HasSuffix(name, "_stairs"):
		return joinStairs
	case name == blockname.RedstoneWire:
		return joinWire
	}
	return 0
}

// connectBlocks sets the connections of every fence, pane, iron bar and wall,
// the corner of every stair and the sides of redstone wire in chunk (cx, cz). BDS sets them when a structure template is placed: it
// recomputes the connections in the template's box and the ring of blocks
// around it, so blocks from later pieces join earlier ones.
// Rule features never trigger it (village features do, see joinIn), so a fence does not join a tree or plant
// decorated next to it. connectBlocks reads every neighbour from near, the
// chunk's terrain with its structures and without features (nil: air).
// What a fence, pane or bar joins is helix-data's connection table: fences of
// its kind, gates along their wall and most full blocks, but no pumpkin,
// melon, chest or leaves.
// VERIFY: blocks code-built pieces (strongholds, mineshafts) set without a
// template are joined the same way here; their placement path was not read.
func (o *Overworld) connectBlocks(c *Chunk, cx, cz int32, near func(cx, cz int32) *PackedChunk) {
	n := neighbourChunks{cx: cx, cz: cz, near: near, air: o.ids.air}
	for i, b := range c.Blocks {
		if int(b) >= len(o.joinKind) || o.joinKind[b] == 0 {
			continue
		}
		id := uint32(b)
		kind := o.joinKind[b]
		x, y, z := cx*16+int32(i&15), int32(i>>8)+MinY, cz*16+int32(i>>4&15)
		switch kind {
		case joinWall:
			c.Blocks[i] = uint16(o.joinWall(n.at, id, x, y, z, false))
			continue
		case joinStairs:
			c.Blocks[i] = uint16(structure.WithCorner(o.reg, id, structure.StairCorner(o.reg, id, func(dx, dz int32) uint32 {
				return n.at(x+dx, y, z+dz)
			})))
			continue
		case joinWire:
			c.Blocks[i] = uint16(o.joinWire(n.at, id, x, y, z))
			continue
		}
		if n.at(x, y, z) != id {
			// A later village piece joined it to a village feature.
			continue
		}
		if nid := o.joinThin(n.at, id, x, y, z); nid != id {
			c.Blocks[i] = uint16(nid)
		}
	}
}

// joinThin is fence, pane or iron bar id at (x, y, z) joined to the blocks
// around it.
func (o *Overworld) joinThin(at func(x, y, z int32) uint32, id uint32, x, y, z int32) uint32 {
	group := uint8(thinGroup)
	if o.joinKind[id] == joinFence {
		group = woodFenceGroup
		if o.blockName(id) == blockname.NetherBrickFence {
			group = netherFenceGroup
		}
	}
	nid := id
	for _, side := range joinSides() {
		nb := at(x+side.dx, y, z+side.dz)
		nid = o.withProp(nid, "minecraft:connection_"+side.name, o.joinAccepts(nb, group, side.touch))
	}
	return nid
}

// joinIn joins the fences, panes and iron bars in box to the world as it is
// now. BDS does so in and around a village piece when it places it, so they
// join the features and foundations of the pieces before it, and around the
// blocks of a village feature.
func (o *Overworld) joinIn(w *featureWorld, box structure.Box) {
	at := func(x, y, z int32) uint32 {
		b, ok := w.block(x, y, z)
		if !ok {
			return o.ids.air
		}
		return b
	}
	for y := max(box.Y0, MinY); y <= min(box.Y1, MaxY-1); y++ {
		for z := box.Z0; z <= box.Z1; z++ {
			for x := box.X0; x <= box.X1; x++ {
				b := at(x, y, z)
				if int(b) >= len(o.joinKind) || o.joinKind[b] != joinFence && o.joinKind[b] != joinPane {
					continue
				}
				if nid := o.joinThin(at, b, x, y, z); nid != b {
					w.set(x, y, z, nid)
				}
			}
		}
	}
}

// joinWire is wire id at (x, y, z) with its sides worked out from the blocks
// around it. Wire joins wire next to it, up to wire a block higher unless a
// full block above it is in the way, down to wire a block lower unless a full
// block beside it is, and the pistons of a jungle temple, the only code-built
// piece with wire. With one side joined it runs on straight through,
// with none it points all ways. Wire that
// comes from a template has its sides already and stays as it is.
func (o *Overworld) joinWire(at func(x, y, z int32) uint32, id uint32, x, y, z int32) uint32 {
	st, _ := o.reg.State(id)
	sides := joinSides()
	for _, s := range sides {
		if st.Props[wireSideState(s.name)] != statename.ValueNone {
			return id
		}
	}
	wire := func(b uint32) bool { return o.blockName(b) == blockname.RedstoneWire }
	full := func(b uint32) bool { return b != o.ids.air && o.reg.LightDampening(b) >= fullLightDampening }
	open := !full(at(x, y+1, z))
	var joined [len(sides)]string
	for i, s := range sides {
		b := at(x+s.dx, y, z+s.dz)
		joined[i] = statename.ValueNone
		switch {
		case open && wire(at(x+s.dx, y+1, z+s.dz)):
			joined[i] = statename.ValueUp
		case wire(b), strings.HasSuffix(o.blockName(b), "piston"), !full(b) && wire(at(x+s.dx, y-1, z+s.dz)):
			joined[i] = statename.ValueSide
		}
	}
	straight := joined
	for i := range sides {
		if joined[i] == statename.ValueNone && joined[(i+1)%len(sides)] == statename.ValueNone && joined[(i+3)%len(sides)] == statename.ValueNone {
			straight[i] = statename.ValueSide
		}
	}
	for i, s := range sides {
		id = o.withProp(id, wireSideState(s.name), straight[i])
	}
	return id
}

// wireSideState is the name of redstone wire's state for a side.
func wireSideState(side string) string { return "redstone_" + side }

// joinWall is wall id at (x, y, z) with its arms and post worked out from
// the blocks around it. An arm reaches a wall, pane or bars, a gate along
// it and a full face; it is tall under a block that covers it. The post
// goes only from a straight wall, unless the block above holds it up. BDS
// joins the walls of a piece from the bottom up, so the wall above still
// has no arms when it looks: walls of one piece never make each other tall.
//
// placing is set while a piece is being placed (joinPieceWalls): then the
// arms of the wall above count, which it has when an earlier piece put it
// there. Afterwards an arm made tall that way stays tall.
func (o *Overworld) joinWall(at func(x, y, z int32) uint32, id uint32, x, y, z int32, placing bool) uint32 {
	above := at(x, y+1, z)
	armed := id
	if placing {
		armed = above
	}
	var arms [4]string
	nid := id
	for i, side := range joinSides() {
		nb := at(x+side.dx, y, z+side.dz)
		arms[i] = statename.ValueNone
		if o.joinAccepts(nb, wallGroup, side.touch) {
			arms[i] = statename.ValueShort
			if a := o.wallArm(armed, side.name); o.coversWall(above, side.facing) || a == statename.ValueTall || placing && a == statename.ValueShort {
				arms[i] = statename.ValueTall
			}
		}
		nid = o.withProp(nid, "wall_connection_type_"+side.name, arms[i])
	}
	north, east, south, west := arms[0], arms[1], arms[2], arms[3]
	none := statename.ValueNone
	straight := north != none && north == south && east == none && west == none ||
		east != none && east == west && north == none && south == none
	post := !straight
	if straight && o.coversWall(above, wallMiddle) {
		post = north == statename.ValueShort || east == statename.ValueShort
	}
	return o.withProp(nid, statename.WallPostBit, post)
}

// wallArm is the arm of wall id on a side, "" when id is not a wall.
func (o *Overworld) wallArm(id uint32, side string) string {
	if int(id) >= len(o.joinKind) || o.joinKind[id] != joinWall {
		return ""
	}
	st, _ := o.reg.State(id)
	arm, _ := st.Props["wall_connection_type_"+side].(string)
	return arm
}

// joinPieceWalls joins the walls a piece has just placed at the positions
// set, in the template's order, from the blocks of the chunk alone. The walls
// of earlier pieces beside or under those blocks then join again.
func (b *scBuild) joinPieceWalls(set [][3]int32) {
	own := map[[3]int32]bool{}
	for _, p := range set {
		own[p] = true
		b.joinPlacedWall(p)
	}
	for _, p := range set {
		for _, d := range [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
			if q := ([3]int32{p[0] + d[0], p[1] + d[1], p[2] + d[2]}); !own[q] {
				b.joinPlacedWall(q)
			}
		}
	}
}

// joinPlacedWall joins the wall at p, if there is one, as it is while pieces
// are being placed.
func (b *scBuild) joinPlacedWall(p [3]int32) {
	if id := b.get(p[0], p[1], p[2]); b.o.joinKind[id] == joinWall {
		b.setWorld(p[0], p[1], p[2], b.o.joinWall(b.get, id, p[0], p[1], p[2], true))
	}
}

// wallMiddle asks coversWall about a wall's middle instead of an arm.
const wallMiddle = -1

// coversWall reports whether the block above a wall reaches down onto the
// arm that touches facing (see joinSide), or onto its middle for
// wallMiddle.
func (o *Overworld) coversWall(above uint32, facing int32) bool {
	name := o.blockName(above)
	switch {
	case strings.HasSuffix(name, "_stairs"):
		st, _ := o.reg.State(above)
		if up, _ := st.Props[statename.UpsideDownBit].(uint8); up == 0 {
			return true
		}
		return o.faceSturdy(above, facing^1) || !o.faceSturdy(above, facing)
	case strings.HasSuffix(name, "_slab"):
		st, _ := o.reg.State(above)
		half, _ := st.Props[statename.VerticalHalf].(string)
		return half == statename.ValueBottom
	case strings.HasSuffix(name, "_carpet"):
		return true
	case strings.HasSuffix(name, "_wall"), strings.HasSuffix(name, "torch"):
		return facing == wallMiddle
	}
	return o.fullBlock(above)
}

// neighbourChunks reads blocks of chunk (cx, cz) and the eight chunks
// around it, asking near for each chunk once.
type neighbourChunks struct {
	cx, cz int32
	near   func(cx, cz int32) *PackedChunk
	air    uint32
	others [3][3]*PackedChunk
	asked  [3][3]bool
}

// at is the block at (x, y, z), air where near has no chunk.
func (n *neighbourChunks) at(x, y, z int32) uint32 {
	dx, dz := x>>4-n.cx+1, z>>4-n.cz+1
	if !n.asked[dx][dz] {
		n.asked[dx][dz] = true
		n.others[dx][dz] = n.near(x>>4, z>>4)
	}
	if p := n.others[dx][dz]; p != nil {
		return p.at(int((y-MinY)<<8 | (z&15)<<4 | x&15))
	}
	return n.air
}

// joinSides are the four sides a block joins on, with the face of the
// neighbour that touches it (the stairs' weirdo_direction of a full back
// face on that side) and that face's bit number in the connection table (down,
// up, north, south, west, east).
type joinSide struct {
	name   string
	dx, dz int32
	facing int32
	touch  uint8
}

func joinSides() [4]joinSide {
	return [4]joinSide{{"north", 0, -1, 2, 3}, {"east", 1, 0, 1, 4}, {"south", 0, 1, 3, 2}, {"west", -1, 0, 0, 5}}
}

// faceSturdy reports whether the face of nb that touches a fence or pane is
// a full face. Stairs have one: their back, on the side weirdo_direction
// names (0 east, 1 west, 2 south, 3 north). A bell has none.
func (o *Overworld) faceSturdy(nb uint32, facing int32) bool {
	name := o.blockName(nb)
	switch {
	case strings.HasSuffix(name, "_stairs"):
		st, ok := o.reg.State(nb)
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
	case name == blockname.Bell:
		return false
	}
	return o.fullBlock(nb)
}

// isFence reports whether id is a fence of any kind.
func (o *Overworld) isFence(id uint32) bool {
	return strings.HasSuffix(o.blockName(id), "_fence")
}

// The groups of blocks that join others, as helix-data's connection table
// numbers them.
const (
	woodFenceGroup = iota
	netherFenceGroup
	wallGroup
	thinGroup
)

// joinRule is what a block lets join it: a bit per group and per face. A block
// without a rule lets everything join.
type joinRule struct {
	has           bool
	groups, faces uint8
}

// loadJoinRules reads the connection table for every state.
func (o *Overworld) loadJoinRules() error {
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
		return fmt.Errorf("worldgen: connections: %w", err)
	}
	o.joinRules = make([]joinRule, o.reg.Len())
	for i := range o.joinRules {
		if c, ok := doc.Blocks[o.names[i]]; ok && len(c.States) == 0 {
			o.joinRules[i] = joinRule{has: true, groups: uint8(c.Groups), faces: uint8(c.Faces)}
		}
	}
	for name, c := range doc.Blocks {
		for _, s := range c.States {
			if id, ok := o.reg.Lookup(name, s.States); ok && s.Groups >= 0 {
				o.joinRules[id] = joinRule{has: true, groups: uint8(s.Groups), faces: uint8(s.Faces)}
			}
		}
	}
	return nil
}

// joinAccepts reports whether block nb lets a block of group join it on its
// face touch.
func (o *Overworld) joinAccepts(nb uint32, group, touch uint8) bool {
	if int(nb) >= len(o.joinRules) {
		return false
	}
	r := o.joinRules[nb]
	return !r.has || r.groups&(1<<group) != 0 && r.faces&(1<<touch) != 0
}
