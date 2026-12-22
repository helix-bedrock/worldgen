package overworld

import (
	"github.com/helix-bedrock/worldgen/structure"
)

// The boxes BDS keeps for the structures it only gives a height when it builds them: most do
// not follow the blocks. Each was measured on BDS 1.26.70 by asking which structure a player is
// told to be in, block by block.
const (
	// shipBoxSize is how many blocks past the start chunk's corner a shipwreck's box reaches.
	shipBoxSize = 19
	// shipBoxLow and shipBoxHigh are the box's lowest and highest y for a sunken ship.
	shipBoxLow, shipBoxHigh = SeaLevel - 33, SeaLevel - 3
	// beachedBoxLow and beachedBoxHigh are the same for a beached one.
	beachedBoxLow, beachedBoxHigh = SeaLevel - 1, SeaLevel + 18
	// portalBoxSide and portalBoxHeight are how far a ruined portal's box reaches from the
	// start chunk's corner at the preliminary surface, sideways and up or down.
	portalBoxSide, portalBoxHeight = 20, 50
	// treasureBoxNear and treasureBoxFar are the box's first and last block in the start chunk.
	treasureBoxNear, treasureBoxFar = 3, 13
	// treasureBoxTop is the buried treasure box's highest y; its lowest is 0.
	treasureBoxTop = 255
	// scatterBoxLow is the lowest y of every temple's box, wherever the temple is built.
	scatterBoxLow = 64
)

// StructuresIn appends to dst the box of every structure that reaches chunk (cx, cz), under the
// name (minecraft:shipwreck) BDS tells a player's client while it is in the box, the first box
// around the player winning: data-driven structures go before the others, those in BDS's order.
// A box is the whole structure's, so the gaps between its pieces count, and for structures that
// are only given a height when they are built it is BDS's, which may lie above or below the
// blocks. The first question about a start may generate terrain. It is safe for concurrent use.
func (o *Overworld) StructuresIn(cx, cz int32, dst []structure.Extent) []structure.Extent {
	if o.skip.Structures {
		return dst
	}
	a := &areas{cx: cx, cz: cz, list: dst}
	for _, d := range o.dataJigsaws {
		d.near(o, cx, cz, func(s *djStructure) { a.add(s.id, s.bb) })
	}
	raw := newRawChunks(o).get
	o.villageAreas(a)
	o.strongholdAreas(a)
	o.scatteredAreas(a)
	o.mineshaftAreas(a)
	o.mansionsReach(cx, cz, raw, func(m *mansion) { a.add("minecraft:mansion", m.bb) })
	if o.isTreasureChunk(cx, cz) {
		a.add("minecraft:buried_treasure", treasureBox(cx, cz))
	}
	o.outpostAreas(a)
	o.monumentsReach(cx, cz, func(m *monument) { a.add("minecraft:monument", m.pieces[0].bb) })
	o.ruinAreasNear(a)
	o.shipAreas(a)
	o.portalAreas(a)
	o.cityAreas(a)
	return a.list
}

// areas gathers the structure boxes that reach one chunk.
type areas struct {
	// cx and cz are the chunk.
	cx, cz int32
	// list is what was found, in order.
	list []structure.Extent
}

// add keeps the box bb of the structure named name if it reaches the chunk.
func (a *areas) add(name string, bb structure.Box) {
	if bb.X0 <= a.cx*16+15 && bb.X1 >= a.cx*16 && bb.Z0 <= a.cz*16+15 && bb.Z1 >= a.cz*16 {
		a.list = append(a.list, structure.Extent{Name: name, Box: bb})
	}
}

// startsNear calls f with the start chunk that pick gives each placement cell of structure kind
// sk, if it is within reach chunks of the chunk of a.
func (o *Overworld) startsNear(sk structKind, a *areas, reach int32, pick func(rx, rz int32) (int32, int32), f func(sx, sz int32)) {
	cx, cz, spacing := a.cx, a.cz, o.place[sk].spacing
	for rx := structure.Region(cx-reach, spacing); rx <= structure.Region(cx+reach, spacing); rx++ {
		for rz := structure.Region(cz-reach, spacing); rz <= structure.Region(cz+reach, spacing); rz++ {
			sx, sz := pick(rx, rz)
			if sx >= cx-reach && sx <= cx+reach && sz >= cz-reach && sz <= cz+reach {
				f(sx, sz)
			}
		}
	}
}

// villageBoxReach is how many chunks a village reaches from its start chunk.
const villageBoxReach = 6

// villageAreas adds the villages.
func (o *Overworld) villageAreas(a *areas) {
	if o.jigsaw == nil {
		return
	}
	o.startsNear(skVillage, a, villageBoxReach, o.villagePick, func(sx, sz int32) {
		if v := o.villageAt(sx, sz); v != nil {
			a.add("minecraft:village", v.bb)
		}
	})
}

// strongholdAreas adds the strongholds.
func (o *Overworld) strongholdAreas(a *areas) {
	o.strongholdsNear(a.cx, a.cz, shReach, func(sx, sz int32) {
		if s := o.strongholdAt(sx, sz); s != nil {
			a.add("minecraft:stronghold", s.bb)
		}
	})
}

// scatteredAreas adds the desert and jungle temples, swamp huts and igloos.
func (o *Overworld) scatteredAreas(a *areas) {
	o.scatteredReach(a.cx, a.cz, func(sx, sz int32, kind uint8) {
		s := scatterSize[kind]
		a.add("minecraft:temple", structure.NewBox(sx*16, scatterBoxLow, sz*16, sx*16+s[0]-1, scatterBoxLow+s[1]-1, sz*16+s[2]-1))
	})
}

// mineshaftAreas adds the mineshafts.
func (o *Overworld) mineshaftAreas(a *areas) {
	for sx := a.cx - msReach; sx <= a.cx+msReach; sx++ {
		for sz := a.cz - msReach; sz <= a.cz+msReach; sz++ {
			if ms := o.mineshaftAt(sx, sz); ms != nil {
				a.add("minecraft:mineshaft", ms.bb)
			}
		}
	}
}

// treasureBox is the box of the buried treasure starting in chunk (cx, cz).
func treasureBox(cx, cz int32) structure.Box {
	return structure.NewBox(cx*16+treasureBoxNear, 0, cz*16+treasureBoxNear, cx*16+treasureBoxFar, treasureBoxTop, cz*16+treasureBoxFar)
}

// outpostAreas adds the pillager outposts: the box around all pieces, from sea level to the top
// of the world.
func (o *Overworld) outpostAreas(a *areas) {
	o.startsNear(skOutpost, a, outpostReachChunks, o.outpostPick, func(sx, sz int32) {
		var bb structure.Box
		for i, pc := range o.outpostAt(sx, sz) {
			jt := o.st.Template(pc.path)
			if jt == nil {
				continue
			}
			b := turnedBox(jt.Template.Size, pc.x, pc.z, pc.rot, SeaLevel, MaxY)
			if i == 0 {
				bb = b
			}
			bb = joinBoxes(bb, b)
		}
		if bb.Y1 > bb.Y0 {
			a.add("minecraft:pillager_outpost", bb)
		}
	})
}

// turnedBox is the box BDS keeps for a template of the given size turned rot at (x, z), from y0
// to y1: a block larger sideways than the template.
func turnedBox(size [3]int32, x, z int32, rot int, y0, y1 int32) structure.Box {
	e := structure.RotatePos(size, rot)
	return structure.NewBox(min(x, x+e[0]), y0, min(z, z+e[2]), max(x, x+e[0]), y1, max(z, z+e[2]))
}

// joinBoxes is the smallest box around a and b.
func joinBoxes(a, b structure.Box) structure.Box {
	return structure.NewBox(min(a.X0, b.X0), min(a.Y0, b.Y0), min(a.Z0, b.Z0), max(a.X1, b.X1), max(a.Y1, b.Y1), max(a.Z1, b.Z1))
}

// ruinAreasNear adds the ocean ruins.
func (o *Overworld) ruinAreasNear(a *areas) {
	o.startsNear(skOceanRuin, a, ruinReachChunks, o.ruinPick, func(sx, sz int32) {
		if len(o.ruinStart(sx, sz)) > 0 {
			a.add("minecraft:ruins", o.ruinArea(sx, sz))
		}
	})
}

// ruinArea is the box around all pieces of the ocean ruin starting in chunk (sx, sz). BDS lays
// the pieces on the lowest floor of the start chunk's corners and middle, as it is before caves
// and canyons cut into it, and raises the box's
// top by how much higher the highest of those is.
func (o *Overworld) ruinArea(sx, sz int32) structure.Box {
	k := [2]int32{sx, sz}
	if v, ok := o.ruinAreas.Load(k); ok {
		bb, _ := v.(structure.Box)
		return bb
	}
	ch := new(Chunk)
	o.bareTerrain(sx, sz, ch)
	bare := Pack(ch)
	low, high := int32(MaxY), int32(MinY)
	for _, c := range [...][2]int32{{0, 0}, {8, 8}, {0, 15}, {15, 0}, {15, 15}} {
		h := o.topSolid(bare, sx*16+c[0], sz*16+c[1], false)
		low, high = min(low, h), max(high, h)
	}
	var bb structure.Box
	for i, pc := range o.ruinStart(sx, sz) {
		jt := o.st.Template(pc.path)
		if jt == nil {
			continue
		}
		b := turnedBox(jt.Template.Size, pc.x, pc.z, pc.rot, low, low+jt.Template.Size[1]-1)
		if i == 0 {
			bb = b
		}
		bb = joinBoxes(bb, b)
	}
	bb.Y1 += high - low
	o.ruinAreas.Store(k, bb)
	return bb
}

// shipAreas adds the shipwrecks.
func (o *Overworld) shipAreas(a *areas) {
	o.startsNear(skShipwreck, a, shipReachChunks, o.shipPick, func(sx, sz int32) {
		s := o.shipAt(sx, sz)
		if s == nil {
			return
		}
		low, high := int32(shipBoxLow), int32(shipBoxHigh)
		if s.beached {
			low, high = beachedBoxLow, beachedBoxHigh
		}
		a.add("minecraft:shipwreck", structure.NewBox(sx*16, low, sz*16, sx*16+shipBoxSize, high, sz*16+shipBoxSize))
	})
}

// portalBoxReach is how many chunks a ruined portal's box reaches from its start chunk.
const portalBoxReach = 2

// portalAreas adds the ruined portals.
func (o *Overworld) portalAreas(a *areas) {
	o.startsNear(skRuinedPortal, a, portalBoxReach, o.portalPick, func(sx, sz int32) {
		if !o.isPortalChunk(sx, sz) {
			return
		}
		x, y, z := sx*16, o.structureY(sx, sz, noSurfaceY), sz*16
		a.add("minecraft:ruined_portal", structure.NewBox(x-portalBoxSide, y-portalBoxHeight, z-portalBoxSide, x+portalBoxSide, y+portalBoxHeight, z+portalBoxSide))
	})
}

// cityAreas adds the ancient cities.
func (o *Overworld) cityAreas(a *areas) {
	if o.city == nil {
		return
	}
	spacing := o.place[skAncientCity].spacing
	for rx := structure.Region(a.cx-cityReach, spacing); rx <= structure.Region(a.cx+cityReach, spacing); rx++ {
		for rz := structure.Region(a.cz-cityReach, spacing); rz <= structure.Region(a.cz+cityReach, spacing); rz++ {
			if c := o.cityAt(rx, rz); c != nil {
				a.add("minecraft:ancient_city", c.bb)
			}
		}
	}
}
