package overworld

import (
	"slices"

	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/structure"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// connectBlocks sets the connections of every fence, pane, iron bar and wall,
// the corner of every stair and the sides of redstone wire in chunk (cx, cz). BDS sets them when a structure template is placed: it
// recomputes the connections in the template's box and the ring of blocks
// around it, so blocks from later pieces join earlier ones.
// Rule features never trigger it (village features do, see joinIn), so a fence does not join a tree or plant
// decorated next to it. connectBlocks reads every neighbour from near, the
// chunk's terrain with its structures and without features (nil: air).
// What a fence, pane or bar joins is helix-data's connection table: fences of
// its kind, gates along their wall and most full blocks, but no pumpkin,
// melon, chest or leaves. Those of village pieces are left as they are:
// villagePieces joined them piece by piece, before the foundations of later
// pieces went under and beside them.
// VERIFY: blocks code-built pieces (strongholds, mineshafts) set without a
// template are joined the same way here; their placement path was not read.
func (o *Overworld) connectBlocks(c *Chunk, cx, cz int32, near func(cx, cz int32) *PackedChunk) {
	n := neighbourChunks{cx: cx, cz: cz, near: near, air: o.ids.air}
	var villages []structure.Box
	asked := false
	for i, b := range c.Blocks {
		kind := o.kindOf(uint32(b))
		switch kind {
		case blocks.ShapeOther, blocks.ShapeHalfSlab, blocks.ShapeFenceGate:
			continue
		}
		id := uint32(b)
		x, y, z := cx*16+int32(i&15), int32(i>>8)+MinY, cz*16+int32(i>>4&15)
		switch kind {
		case blocks.ShapeWall:
			if def, _ := o.reg.Default(o.blockName(id)); def == id && o.portalLeft(near, id, x, y, z) {
				// Without arms and post: a wall the ageing of a ruined portal put
				// there. BDS joined the portal's walls before that.
				continue
			}
			c.Blocks[i] = uint16(o.joins.Wall(n.at, id, x, y, z, false))
			continue
		case blocks.ShapeStairs:
			c.Blocks[i] = uint16(structure.WithCorner(o.reg, id, structure.StairCorner(o.reg, id, func(dx, dz int32) uint32 {
				return n.at(x+dx, y, z+dz)
			})))
			continue
		case blocks.ShapeWire:
			c.Blocks[i] = uint16(o.joinWire(n.at, id, x, y, z))
			continue
		}
		if !asked {
			villages, asked = o.villageBlocks(cx, cz), true
		}
		if slices.ContainsFunc(villages, func(b structure.Box) bool { return b.Contains([3]int32{x, y, z}) }) {
			continue
		}
		if nid := o.joinThin(n.at, id, x, y, z); nid != id {
			c.Blocks[i] = uint16(nid)
		}
	}
}

// villageBlocks returns the boxes of the village pieces with blocks in chunk
// (cx, cz).
func (o *Overworld) villageBlocks(cx, cz int32) []structure.Box {
	if o.skip.Structures {
		return nil
	}
	var out []structure.Box
	for p := range o.villagePiecesIn(cx, cz) {
		if p.Element.Feature == "" {
			out = append(out, p.BB)
		}
	}
	return out
}

// joinThin is fence, pane or iron bar id at (x, y, z) joined to the blocks
// around it.
func (o *Overworld) joinThin(at func(x, y, z int32) uint32, id uint32, x, y, z int32) uint32 {
	group := uint8(structure.ThinGroup)
	if o.isFence(id) {
		group = structure.WoodFenceGroup
		if o.blockName(id) == blockname.NetherBrickFence {
			group = structure.NetherFenceGroup
		}
	}
	nid := id
	for _, side := range structure.JoinSides() {
		nb := at(x+side.DX, y, z+side.DZ)
		nid = o.withProp(nid, "minecraft:connection_"+side.Name, o.joins.Accepts(nb, group, side.Touch))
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
				if !o.isFence(b) && !o.isPane(b) {
					continue
				}
				if nid := o.joinThin(at, b, x, y, z); nid != b {
					w.set(x, y, z, nid)
				}
			}
		}
	}
}

// piston reports whether id is a piston of either kind.
func (o *Overworld) piston(id uint32) bool {
	name := o.blockName(id)
	return name == blockname.Piston || name == blockname.StickyPiston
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
	sides := structure.JoinSides()
	for _, s := range sides {
		if st.Props[wireSideState(s.Name)] != statename.ValueNone {
			return id
		}
	}
	wire := func(b uint32) bool { return o.blockName(b) == blockname.RedstoneWire }
	full := func(b uint32) bool { return b != o.ids.air && o.reg.LightDampening(b) >= fullLightDampening }
	open := !full(at(x, y+1, z))
	var joined [len(sides)]string
	for i, s := range sides {
		b := at(x+s.DX, y, z+s.DZ)
		joined[i] = statename.ValueNone
		switch {
		case open && wire(at(x+s.DX, y+1, z+s.DZ)):
			joined[i] = statename.ValueUp
		case wire(b), o.piston(b), !full(b) && wire(at(x+s.DX, y-1, z+s.DZ)):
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
		id = o.withProp(id, wireSideState(s.Name), straight[i])
	}
	return id
}

// wireSideState is the name of redstone wire's state for a side.
func wireSideState(side string) string { return "redstone_" + side }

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

// kindOf is the kind of block state id, ShapeOther when it is out of range.
func (o *Overworld) kindOf(id uint32) blocks.Shape {
	if int(id) < len(o.kinds) {
		return o.kinds[id]
	}
	return blocks.ShapeOther
}

// isFence reports whether id is a fence of any kind.
func (o *Overworld) isFence(id uint32) bool {
	return o.kindOf(id) == blocks.ShapeFence
}
