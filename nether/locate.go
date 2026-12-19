package nether

import (
	"github.com/helix-bedrock/worldgen/internal/mathx"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// locateRadius is how many placement cells out /locate searches, as BDS passes it.
const locateRadius = 100

// LocateNames are the structures Locate finds in the Nether, with their namespace.
func (n *Nether) LocateNames() []string {
	return []string{"minecraft:fortress", "minecraft:bastion_remnant", "minecraft:ruined_portal"}
}

// Locate finds the structure named (with its namespace) as BDS's /locate does from block
// (x, z): placement cells ring by ring around the one the block is in, up to
// locateRadius rings, the first cell whose candidate start holds the structure winning.
// It reports the start chunk's middle (a fortress: see locateFortress). skip, when not nil, passes over the start chunks it
// reports. It is safe for concurrent use.
func (n *Nether) Locate(name string, x, z int32, skip func(cx, cz int32) bool) (structure.Located, bool) {
	var spacing int32
	var at func(rx, rz int32) (cx, cz int32, l structure.Located, ok bool)
	switch name {
	case "minecraft:fortress":
		spacing = complexSpacing
		at = func(rx, rz int32) (int32, int32, structure.Located, bool) {
			var r rand.MT
			cx, cz := n.complexPick(rx, rz, &r)
			if skip != nil && skip(cx, cz) || !n.fortressChunk(cx, cz, &r) {
				return cx, cz, structure.Located{}, false
			}
			f := n.fortressAt(cx, cz)
			if f == nil {
				return cx, cz, structure.Located{}, false
			}
			s := f.pieces[0].bb
			l := structure.Located{Y: s.y0 + 5, HasInside: true, Inside: [3]int32{(s.x0 + s.x1) / 2, s.y0 + 5, (s.z0 + s.z1) / 2}}
			return cx, cz, l, true
		}
	case "minecraft:bastion_remnant":
		spacing = complexSpacing
		at = func(rx, rz int32) (int32, int32, structure.Located, bool) {
			var r rand.MT
			cx, cz := n.complexPick(rx, rz, &r)
			if skip != nil && skip(cx, cz) || !n.bastionChunk(cx, cz, &r) {
				return cx, cz, structure.Located{}, false
			}
			b := n.bastionAt(cx, cz)
			if b == nil {
				return cx, cz, structure.Located{}, false
			}
			s := b.pieces[0].BB
			l := structure.Located{Y: s.Y0 + 1, HasInside: true,
				Inside: [3]int32{s.X0 + (s.X1-s.X0+1)/2, s.Y0 + 1, s.Z0 + (s.Z1-s.Z0+1)/2}}
			return cx, cz, l, true
		}
	case "minecraft:ruined_portal":
		spacing = structure.NetherPortalSpacing
		at = func(rx, rz int32) (int32, int32, structure.Located, bool) {
			cx, cz := n.portalPick(rx, rz)
			if skip != nil && skip(cx, cz) {
				return cx, cz, structure.Located{}, false
			}
			p := n.portalAt(cx, cz)
			if p == nil {
				return cx, cz, structure.Located{}, false
			}
			l := structure.Located{Y: p.Box.Y0 + 1, HasInside: true,
				Inside: [3]int32{(p.Box.X0 + p.Box.X1) / 2, p.Box.Y0 + 1, (p.Box.Z0 + p.Box.Z1) / 2}}
			return cx, cz, l, true
		}
	default:
		return structure.Located{}, false
	}
	if name == "minecraft:fortress" {
		return n.locateFortress(x, z, at)
	}
	return structure.LocateRings(mathx.FloorDiv(x>>4, spacing), mathx.FloorDiv(z>>4, spacing), locateRadius,
		func(rx, rz int32) (structure.Located, bool) {
			cx, cz, l, ok := at(rx, rz)
			l.Name, l.ChunkX, l.ChunkZ, l.X, l.Z = name, cx, cz, cx*16+8, cz*16+8
			return l, ok
		})
}

// locateFortress is Locate's search for a fortress, which BDS does not stop at the first
// hit: the fortress whose start chunk's corner is nearest to block (x, z) wins, reported
// at that corner. A start one ring further out can still be nearer; two rings cannot.
func (n *Nether) locateFortress(x, z int32, at func(rx, rz int32) (int32, int32, structure.Located, bool)) (structure.Located, bool) {
	rx0, rz0 := mathx.FloorDiv(x>>4, complexSpacing), mathx.FloorDiv(z>>4, complexSpacing)
	var best structure.Located
	bestD, foundRing := int64(-1), int32(-1)
	for ring := int32(0); ring <= locateRadius; ring++ {
		for rx := rx0 - ring; rx <= rx0+ring; rx++ {
			for rz := rz0 - ring; rz <= rz0+ring; rz++ {
				if max(mathx.Abs(rx-rx0), mathx.Abs(rz-rz0)) != ring {
					continue
				}
				cx, cz, l, ok := at(rx, rz)
				if !ok {
					continue
				}
				dx, dz := int64(cx*16-x), int64(cz*16-z)
				if d := dx*dx + dz*dz; bestD < 0 || d < bestD {
					l.Name, l.ChunkX, l.ChunkZ, l.X, l.Z = "minecraft:fortress", cx, cz, cx*16, cz*16
					best, bestD = l, d
				}
			}
		}
		if bestD >= 0 && foundRing < 0 {
			foundRing = ring
		}
		if foundRing >= 0 && ring > foundRing {
			break
		}
	}
	return best, bestD >= 0
}
