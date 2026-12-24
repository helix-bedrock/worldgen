package nether

import (
	"fmt"
	"slices"

	"github.com/helix-bedrock/worldgen/blocks"

	"github.com/helix-bedrock/helix-data/blockname"
)

func errMissing(name string) error {
	return fmt.Errorf("worldgen: block %s missing from the block list", name)
}

// fenceSide is one side a fence joins on.
type fenceSide struct {
	name   string
	dx, dz int32
	face   int // the face of the block on this side that touches the fence
}

// fenceSides returns the four sides a fence joins on, in the bit order of
// fenceStates.
func fenceSides() [4]fenceSide {
	return [4]fenceSide{
		{"north", 0, -1, blocks.FaceSouth}, {"east", 1, 0, blocks.FaceWest},
		{"south", 0, 1, blocks.FaceNorth}, {"west", -1, 0, blocks.FaceEast},
	}
}

// loadFences reads the nether brick fence's connection states and sorts
// the blocks a fence joins.
func (n *Nether) loadFences() error {
	n.fenceJoin = make([]uint8, n.reg.Len())
	for i := range n.fenceJoin {
		s, ok := n.reg.State(uint32(i))
		if !ok {
			continue
		}
		if s.Name == blockname.NetherBrickFence {
			n.fenceJoin[i] = joinNetherFence
		}
	}
	for mask := range n.nb.fences {
		props := map[string]any{}
		for i, side := range fenceSides() {
			props["minecraft:connection_"+side.name] = mask>>i&1 == 1
		}
		id, ok := n.reg.Lookup(blockname.NetherBrickFence, props)
		if !ok {
			return errMissing(blockname.NetherBrickFence)
		}
		n.nb.fences[mask] = id
	}
	return nil
}

// What a block beside a nether brick fence is to it.
const (
	joinNone uint8 = iota
	joinNetherFence
)

// connectFences sets the connections of the nether brick fences in chunk
// (cx, cz) from the decorated chunk: BDS's fortress fences join glowstone
// the decoration grew beside them. near gives a decorated neighbour (nil:
// air). As in BDS a fence joins another nether brick fence (fences join
// only fences of their own material) and any block whose face toward it
// gives full support: the support table's face, such as a full block or
// the back of stairs. Only fences inside a fortress's box are joined: a blaze
// spawner room at the very top of its fortress has its highest fences one block
// above every piece, and those stay without arms.
func (n *Nether) connectFences(c *Chunk, cx, cz int32, near func(cx, cz int32) *Chunk) {
	v := fenceView{n: n, c: c, cx: cx, cz: cz, near: near}
	var boxes []box
	n.fortressesReach(cx, cz, box{cx * 16, 0, cz * 16, cx*16 + 15, Height - 1, cz*16 + 15}, func(f *fortress) { boxes = append(boxes, f.bb) })
	if len(boxes) == 0 {
		return
	}
	for i, b := range c.Blocks {
		if int(b) >= len(n.fenceJoin) || n.fenceJoin[b] != joinNetherFence {
			continue
		}
		x, y, z := cx*16+int32(i&15), int32(i>>8), cz*16+int32(i>>4&15)
		if !slices.ContainsFunc(boxes, func(b box) bool { return b.contains(x, y, z) }) {
			continue
		}
		mask := 0
		for s, side := range fenceSides() {
			nb := v.at(x+side.dx, y, z+side.dz)
			if int(nb) < len(n.fenceJoin) && n.fenceJoin[nb] == joinNetherFence ||
				int(nb) < len(n.support) && n.support[nb]&(1<<side.face) != 0 {
				mask |= 1 << s
			}
		}
		c.Blocks[i] = uint16(n.nb.fences[mask])
	}
}

// fenceView reads the blocks around a chunk being connected, asking for
// each decorated neighbour at most once.
type fenceView struct {
	n      *Nether
	c      *Chunk
	cx, cz int32
	near   func(cx, cz int32) *Chunk
	others [3][3]*Chunk
	asked  [3][3]bool
}

// at returns the block at world (x, y, z), air where no neighbour is given.
func (v *fenceView) at(x, y, z int32) uint32 {
	if x>>4 == v.cx && z>>4 == v.cz {
		return v.c.Block(int(x&15), int(y), int(z&15))
	}
	dx, dz := x>>4-v.cx+1, z>>4-v.cz+1
	if !v.asked[dx][dz] {
		v.asked[dx][dz] = true
		v.others[dx][dz] = v.near(x>>4, z>>4)
	}
	if o := v.others[dx][dz]; o != nil {
		return o.Block(int(x&15), int(y), int(z&15))
	}
	return v.n.ids.air
}
