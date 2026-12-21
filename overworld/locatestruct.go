package overworld

import (
	"strings"

	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// locateRadius is how many placement cells out /locate searches, as BDS passes it.
const locateRadius = 100

// locateKind is how /locate finds one kind of overworld structure: its placement grid
// and the check and answer for a candidate start chunk.
type locateKind struct {
	// spacing is the placement cell size in chunks, 1 for structures that may start in
	// any chunk (mineshafts).
	spacing int32
	// pick is the candidate start chunk of placement cell (rx, rz).
	pick func(rx, rz int32) (cx, cz int32)
	// at reports the structure starting in chunk (cx, cz), false if none does.
	at func(cx, cz int32) (structure.Located, bool)
	// spiral marks a data-driven structure, which BDS searches for in a spiral rather
	// than ring by ring.
	spiral bool
}

// LocateNames are the structures Locate finds in the overworld, with their namespace.
func (o *Overworld) LocateNames() []string {
	names := []string{"minecraft:mineshaft", "minecraft:monument", "minecraft:stronghold",
		"minecraft:temple", "minecraft:village", "minecraft:mansion", "minecraft:shipwreck",
		"minecraft:buried_treasure", "minecraft:ruins", "minecraft:pillager_outpost",
		"minecraft:ruined_portal", "minecraft:ancient_city"}
	for _, d := range o.dataJigsaws {
		if len(d.variants) == 0 {
			names = append(names, d.id)
		}
		for _, v := range d.variants {
			names = append(names, v.d.id)
		}
	}
	return names
}

// Locate finds the structure named (with its namespace) as BDS's /locate does from block
// (x, z): placement cells in BDS's search order around the one the block is in, up to
// locateRadius cells out; the first cell whose candidate start holds the structure wins,
// even if a later one is nearer. skip, when not nil, passes over the start chunks it
// reports (/locate's useNewChunksOnly). The checks are the generator's own, so the
// structure is built where Locate says. It is safe for concurrent use.
func (o *Overworld) Locate(name string, x, z int32, skip func(cx, cz int32) bool) (structure.Located, bool) {
	return o.LocateTagged(name, "", locateRadius, x, z, skip)
}

// LocateTagged is Locate for an explorer map: of the built-in structures only those whose
// start chunk has a biome with the tag in its middle, at the surface, count (any with an
// empty tag), and the search ends radius placement cells out. BDS does not look at the tag
// for data-driven structures (abandoned camps). It is safe for concurrent use.
func (o *Overworld) LocateTagged(name, tag string, radius, x, z int32, skip func(cx, cz int32) bool) (structure.Located, bool) {
	if name == "minecraft:stronghold" {
		return o.locateStronghold(x, z, skip)
	}
	k, ok := o.locateKind(name)
	if !ok {
		return structure.Located{}, false
	}
	search := structure.LocateRings
	if k.spiral {
		search = structure.LocateSpiral
	}
	return search(structure.Region(x>>4, k.spacing), structure.Region(z>>4, k.spacing), radius,
		func(rx, rz int32) (structure.Located, bool) {
			cx, cz := k.pick(rx, rz)
			l, ok := k.at(cx, cz)
			if !ok || !k.spiral && tag != "" && !o.startHasTag(cx, cz, tag) || skip != nil && skip(cx, cz) {
				return structure.Located{}, false
			}
			l.Name, l.ChunkX, l.ChunkZ = name, cx, cz
			return l, true
		})
}

// startHasTag reports whether the biome in the middle of chunk (cx, cz) has the tag, at
// the preliminary surface (y 1 where there is none).
func (o *Overworld) startHasTag(cx, cz int32, tag string) bool {
	y := prelimSurface(o.column(cx*4, cz*4))
	if y == noSurface {
		y = 1
	}
	return o.biomeHas(o.BiomeAt(cx*16+8, y, cz*16+8), tag)
}

// centre is the middle block of chunk (cx, cz): where /locate reports most structures.
func centre(cx, cz int32) structure.Located {
	return structure.Located{X: cx*16 + 8, Z: cz*16 + 8}
}

// locateKind is the search of a structure name, false for a name the overworld does not
// place.
func (o *Overworld) locateKind(name string) (locateKind, bool) {
	raw := func() func(cx, cz int32) *PackedChunk { return newRawChunks(o).get }
	switch name {
	case "minecraft:village":
		return locateKind{o.place[skVillage].spacing, o.villagePick, func(cx, cz int32) (structure.Located, bool) {
			l := centre(cx, cz)
			l.Y = prelimSurface(o.column(cx*4, cz*4))
			return l, o.IsVillageChunk(cx, cz)
		}, false}, true
	case "minecraft:mansion":
		return locateKind{o.place[skMansion].spacing, o.mansionPick, func(cx, cz int32) (structure.Located, bool) {
			if !o.isMansionChunk(cx, cz) {
				return structure.Located{}, false
			}
			m := o.mansionAt(cx, cz, raw())
			if m == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = m.bb.Y1
			return l, true
		}, false}, true
	case "minecraft:monument":
		return locateKind{o.place[skMonument].spacing, o.monumentPick, func(cx, cz int32) (structure.Located, bool) {
			m := o.monumentAt(cx, cz)
			if m == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = m.pieces[0].bb.Y1
			return l, true
		}, false}, true
	case "minecraft:shipwreck":
		return locateKind{o.place[skShipwreck].spacing, o.shipPick, func(cx, cz int32) (structure.Located, bool) {
			s := o.shipAt(cx, cz)
			if s == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = o.shipY(s, raw())
			return l, true
		}, false}, true
	case "minecraft:ruins":
		return locateKind{o.place[skOceanRuin].spacing, o.ruinPick, func(cx, cz int32) (structure.Located, bool) {
			cfg := o.ruinAt(cx, cz)
			if !cfg.ok {
				return structure.Located{}, false
			}
			p := o.ruinPieces(cx, cz, cfg)[0]
			area, jt := o.ruinBox(p)
			if jt == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = o.ruinY(p, area, raw())
			return l, true
		}, false}, true
	case "minecraft:pillager_outpost":
		return locateKind{o.place[skOutpost].spacing, o.outpostPick, func(cx, cz int32) (structure.Located, bool) {
			pieces := o.outpostAt(cx, cz)
			if len(pieces) == 0 {
				return structure.Located{}, false
			}
			bb, jt := o.outpostBox(pieces[0])
			if jt == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y, _ = o.outpostY(pieces[0], bb, raw())
			return l, true
		}, false}, true
	case "minecraft:ruined_portal":
		return locateKind{o.place[skRuinedPortal].spacing, o.portalPick, func(cx, cz int32) (structure.Located, bool) {
			p := o.portalAt(cx, cz, raw())
			if p == nil {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = p.Box.Y1 + 1
			if p.Under {
				// A buried portal keeps its air: its middle is open.
				l.Inside = [3]int32{(p.Box.X0 + p.Box.X1) / 2, p.Box.Y0 + 1, (p.Box.Z0 + p.Box.Z1) / 2}
				l.HasInside, l.Underground = true, true
			}
			return l, true
		}, false}, true
	case "minecraft:buried_treasure":
		return locateKind{o.place[skBuriedTreasure].spacing, o.treasurePick, func(cx, cz int32) (structure.Located, bool) {
			return centre(cx, cz), o.isTreasureChunk(cx, cz)
		}, false}, true
	case "minecraft:temple":
		pick := func(rx, rz int32) (int32, int32) {
			cx, cz, _ := o.scatterPick(rx, rz)
			return cx, cz
		}
		return locateKind{o.place[skDesertPyramid].spacing, pick, func(cx, cz int32) (structure.Located, bool) {
			return centre(cx, cz), o.scatteredAt(cx, cz) != scatterNone
		}, false}, true
	case "minecraft:ancient_city":
		pick := func(rx, rz int32) (int32, int32) {
			var r rand.MT
			return o.cityPick(rx, rz, &r)
		}
		return locateKind{o.place[skAncientCity].spacing, pick, func(cx, cz int32) (structure.Located, bool) {
			if !o.IsAncientCityChunk(cx, cz) {
				return structure.Located{}, false
			}
			l := centre(cx, cz)
			l.Y = cityAnchorY + 1
			l.Inside, l.HasInside, l.Underground = [3]int32{cx * 16, cityAnchorY + 1, cz * 16}, true, true
			return l, true
		}, false}, true
	case "minecraft:mineshaft":
		pick := func(rx, rz int32) (int32, int32) { return rx, rz }
		return locateKind{1, pick, func(cx, cz int32) (structure.Located, bool) {
			var r rand.MT
			if !o.isMineshaftChunk(&r, cx, cz) {
				return structure.Located{}, false
			}
			ms := o.mineshaftAt(cx, cz)
			if ms == nil {
				return structure.Located{}, false
			}
			room := ms.pieces[0].bb
			// BDS reports a mineshaft at its start chunk's corner.
			l := structure.Located{X: cx * 16, Z: cz * 16, Y: room.Y0 + 1, HasInside: true, Underground: true}
			l.Inside = [3]int32{(room.X0 + room.X1) / 2, room.Y0 + 1, (room.Z0 + room.Z1) / 2}
			return l, true
		}, false}, true
	}
	return o.locateDataJigsaw(name)
}

// locateDataJigsaw is the search of a data-driven jigsaw structure (trail ruins, trial
// chambers, one abandoned camp variant): reported at its start piece's centre.
func (o *Overworld) locateDataJigsaw(name string) (locateKind, bool) {
	for _, d := range o.dataJigsaws {
		if d.id != name && !d.hasVariant(name) {
			continue
		}
		pick := func(rx, rz int32) (int32, int32) { return d.pick(o, rx, rz) }
		return locateKind{d.spacing, pick, func(cx, cz int32) (structure.Located, bool) {
			s := d.at(o, cx, cz)
			if s == nil || s.id != name {
				return structure.Located{}, false
			}
			l := structure.Located{X: s.start[0], Y: s.start[1], Z: s.start[2]}
			if !strings.Contains(name, "abandoned_camp") {
				// Trail ruins are buried and trial chambers deep underground.
				l.Inside, l.HasInside, l.Underground = s.start, true, true
			}
			return l, true
		}, true}, true
	}
	return locateKind{}, false
}

// hasVariant reports whether the structure set places the structure named.
func (d *djDef) hasVariant(name string) bool {
	for _, v := range d.variants {
		if v.d.id == name {
			return true
		}
	}
	return false
}

// locateStronghold finds a stronghold for Locate. Strongholds are not on a placement grid:
// the first ring's are fixed by the seed, the rest one per 200-chunk cell.
func (o *Overworld) locateStronghold(x, z int32, skip func(cx, cz int32) bool) (structure.Located, bool) {
	n := nearestChunk{x: x, z: z, best: -1}
	try := func(cx, cz int32) {
		if skip == nil || !skip(cx, cz) {
			n.try(cx, cz)
		}
	}
	for _, c := range o.strongholdFirst() {
		try(c[0], c[1])
	}
	for _, c := range o.forcedStrongholds {
		try(c[0], c[1])
	}
	gx0, gz0 := floorDiv(x>>4, 200), floorDiv(z>>4, 200)
	for gx := gx0 - 1; gx <= gx0+1; gx++ {
		for gz := gz0 - 1; gz <= gz0+1; gz++ {
			if cx, cz, ok := o.strongholdCell(gx*200, gz*200); ok && uint32(cx*cx+cz*cz) >= 100 { //nolint:gosec // squared chunk distance is not negative
				try(cx, cz)
			}
		}
	}
	if n.best < 0 {
		return structure.Located{}, false
	}
	s := o.strongholdAt(n.found[0], n.found[1])
	if s == nil {
		return structure.Located{}, false
	}
	p := s.portal
	if p == nil {
		p = s.pieces[0]
	}
	px, py, pz := p.worldPos(5, 1, 2)
	if p.kind != shPortalRoom {
		px, py, pz = p.worldPos(2, 1, 2)
	}
	// BDS reports a stronghold 2 blocks into its start chunk from the corner.
	l := structure.Located{X: n.found[0]*16 + 2, Z: n.found[1]*16 + 2}
	l.Name, l.ChunkX, l.ChunkZ, l.Y = "minecraft:stronghold", n.found[0], n.found[1], py
	l.Inside, l.HasInside, l.Underground = [3]int32{px, py, pz}, true, true
	return l, true
}

// floorDiv is a / b rounded down.
func floorDiv(a, b int32) int32 {
	q := a / b
	if (a%b != 0) && (a < 0) != (b < 0) {
		q--
	}
	return q
}
