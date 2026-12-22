package nether

import "github.com/helix-bedrock/worldgen/structure"

// The box BDS keeps for a ruined portal: it does not follow the blocks.
const (
	// portalBoxSide is how far it reaches sideways from the start chunk's corner.
	portalBoxSide = 20
	// portalBoxHeight is how far it reaches up and down from y 1, as the Nether has no
	// preliminary surface.
	portalBoxHeight = 50
)

// StructuresIn appends to dst the box of every structure that may reach chunk (cx, cz), under the
// name (minecraft:fortress) BDS tells a player's client while it is in the box, the first box
// around the player winning. A box is the whole structure's, so the gaps between its pieces
// count. It is safe for concurrent use.
// VERIFY: the order of overlapping structures.
func (n *Nether) StructuresIn(cx, cz int32, dst []structure.Extent) []structure.Extent {
	for sx := cx - nbReach; sx <= cx+nbReach; sx++ {
		for sz := cz - nbReach; sz <= cz+nbReach; sz++ {
			if f := n.fortressAt(sx, sz); f != nil {
				b := f.bb
				dst = append(dst, structure.Extent{Name: "minecraft:fortress", Box: structure.NewBox(b.x0, b.y0, b.z0, b.x1, b.y1, b.z1)})
			}
		}
	}
	n.bastionsReach(cx, cz, func(b *bastion) {
		dst = append(dst, structure.Extent{Name: "minecraft:bastion_remnant", Box: b.bb})
	})
	n.portalsReach(cx, cz, func(sx, sz int32) {
		if n.portalAt(sx, sz) != nil {
			dst = append(dst, structure.Extent{Name: "minecraft:ruined_portal", Box: structure.NewBox(sx*16-portalBoxSide, 1-portalBoxHeight,
				sz*16-portalBoxSide, sx*16+portalBoxSide, 1+portalBoxHeight, sz*16+portalBoxSide)})
		}
	})
	return dst
}
