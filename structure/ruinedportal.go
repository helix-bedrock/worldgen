package structure

import (
	"github.com/helix-bedrock/worldgen/internal/mathx"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// Ruined portals, written from BDS 1.26.52:
// RuinedPortalFeature (constructor, chunk test,
// start) and RuinedPortalPiece (postProcess with
// its helpers and).
// Bedrock builds the whole portal from its start chunk, in
// this order, all from that chunk's random:
//   - the underground roll, the turn, the z mirror, then the template
//     (giant_portal_1..3 one time in 20, else portal_1..10);
//   - the height: buried in the ground on the underground roll (no lower
//     than 70 in extreme_hills and mountain biomes, else 15 above the
//     bottom), partly buried in deserts, else on the surface; then lowered
//     until three of the box's four bottom corners stand on something;
//   - a spread of netherrack (magma one time in 20) around the box, each
//     spot dripping a short netherrack column down;
//   - the template, keeping its air (an air pocket) on the underground roll
//     and half of the other times outside deserts, waterlogged when a box
//     corner is in water; its chest draws a loot seed;
//   - more drips under the netherrack of the template's bottom layer;
//   - an aging pass over every block in the box, the terrain included:
//     stone bricks (and plain stone) crack or turn to stairs, stairs to
//     slabs, slabs and walls go mossy (more so in jungles, swamps and under
//     water, never in deserts), netherrack turns to magma outside ice
//     biomes, obsidian cries, lava hardens and gold blocks vanish.
// Bedrock's box is one block larger than the template on each axis, so the
// aging pass also reaches a row of terrain past the template.
// Bedrock differs from Java: there is no biome filter or portal type; a
// desert portal can still be buried, and Bedrock adds no vines or leaves.
// In the Nether (the same code on its own grid) the portal sits 15 to 99
// above the bottom before it is lowered, keeps no air below sea level and
// gets no moss, and the aging pass turns stone bricks and stone into
// polished blackstone blocks, slabs, stairs and walls, and iron bars into
// chains.
// VERIFY: heights and corners in BDS read the live world of the start
// chunk and its neighbours; here the undecorated terrain. The underwater
// test of the box corners runs only for worlds of a recent base game
// version; it is assumed to run. A final pass that refreshes
// blocks with the minecraft:corner state is not done.

// PortalReach is how many chunks around its start chunk a ruined portal can
// read and write: BDS decorates a chunk with only its direct neighbours at
// hand. The netherrack spread of a large portal goes further, and what lies
// there is lost.
const PortalReach = 1

// Ruined portal placement: linear spread. The Nether uses
// the same salt on a smaller grid.
const (
	PortalSalt             = 40552231
	PortalSpacing          = 40
	PortalSeparation       = 15
	NetherPortalSpacing    = 25
	NetherPortalSeparation = 10
)

// PortalPick is the start chunk of the ruined portal of placement region
// (rx, rz) on a grid of the given spacing and separation, in chunks. Every
// region has one.
func PortalPick(seed int64, rx, rz, spacing, separation, salt int32) (cx, cz int32) {
	var r rand.MT
	r.Seed(RegionSeed(seed, uint32(salt), rx, rz))
	n := spacing - separation
	cx = rx*spacing + r.IntN(n)
	return cx, rz*spacing + r.IntN(n)
}

// The portal's rolls and heights, all from the start chunk's
// random.
const (
	// underChance is the underground roll, mirrorChance the z mirror and
	// smallChance the pick of a small template over a giant one.
	underChance  = 0.5
	mirrorChance = 0.5
	smallChance  = 0.05
	// portalMinY is how far above the bottom a buried portal (and the
	// lowering) stops; netherPortalYRange is the Nether's height spread
	// above it.
	portalMinY         = 15
	netherPortalYRange = 85
	// desertSinkRange is the random sink of a partly buried desert portal.
	desertSinkRange = 6
	// mountainAboveSea is the lowest a buried portal goes in mountains,
	// above sea level.
	mountainAboveSea = 7
	// standingCorners is how many bottom corners must stand on something.
	standingCorners = 3
	// The netherrack spread: its random start is drawn below
	// spreadBase - (box width + depth + 2) / spreadDiv, at least 1, and it
	// reaches spreadReach blocks out and spreadDrop blocks up or down.
	spreadBase  = 8
	spreadDiv   = 4
	spreadReach = 14
	spreadDrop  = 3
	// keepAirChance keeps the air of a surface portal outside deserts.
	keepAirChance = 0.5
	// Moss chances: wet or in a jungle, in a swamp, elsewhere.
	mossWet     = float32(0.8)
	mossJungle  = 0.8
	mossSwamp   = 0.5
	mossDefault = 0.2
	// bedrockLayers is the bottom layers whose bedrock is never replaced.
	bedrockLayers = 5
	// chunkMiddle is the middle block of a chunk, where the start biome is
	// read.
	chunkMiddle = 8
)

// The aging pass and netherrack chances (to).
const (
	// ageStoneChance is the chance a stone brick ages at all.
	ageStoneChance = 0.5
	// stairsAgeChance splits an aged stone brick stair between its two
	// outcomes.
	stairsAgeChance = 0.5
	magmaChance     = 0.1
	cryingChance    = 0.2
	lavaMagma       = 0.2
	goldVanish      = 0.3
	// netherrackMagma is the chance a spread block is magma.
	netherrackMagma = 0.05
	// dripMax is the longest drip below a spread block, each block of it
	// drawn with dripChance.
	dripMax    = 8
	dripChance = 0.5
	// stairsUpChance is the chance an aged stair is upside down.
	stairsUpChance = 0.5
)

// portalSmall and portalGiant are BDS's template tables.
func portalSmall() [10]string {
	return [10]string{"portal_1", "portal_2", "portal_3", "portal_4", "portal_5", "portal_6", "portal_7",
		"portal_8", "portal_9", "portal_10"}
}

func portalGiant() [3]string {
	return [3]string{"giant_portal_1", "giant_portal_2", "giant_portal_3"}
}

// portalSpread is the netherrack chance by distance.
func portalSpread() [14]float32 {
	return [14]float32{1, 1, 1, 1, 1, 1, 1, 0.9, 0.9, 0.8, 0.7, 0.6, 0.4, 0.2}
}

// Block families the aging pass looks at (plus the blocks it names one by one).

// portalFullStone reports the full stone blocks.
func portalFullStone(name string) bool {
	switch name {
	case blockname.StoneBricks, blockname.MossyStoneBricks, blockname.CrackedStoneBricks,
		blockname.ChiseledStoneBricks, blockname.SmoothStoneDoubleSlab,
		blockname.SandstoneDoubleSlab, blockname.PetrifiedOakDoubleSlab,
		blockname.CobblestoneDoubleSlab, blockname.BrickDoubleSlab,
		blockname.StoneBrickDoubleSlab, blockname.QuartzDoubleSlab,
		blockname.NetherBrickDoubleSlab, blockname.OakDoubleSlab, blockname.Stone:
		return true
	}
	return false
}

// portalSlabs reports the slabs.
func portalSlabs(name string) bool {
	switch name {
	case blockname.SmoothStoneSlab, blockname.SandstoneSlab, blockname.PetrifiedOakSlab,
		blockname.CobblestoneSlab, blockname.BrickSlab, blockname.StoneBrickSlab,
		blockname.QuartzSlab, blockname.NetherBrickSlab, blockname.OakSlab:
		return true
	}
	return false
}

// portalWalls reports the walls.
func portalWalls(name string) bool {
	switch name {
	case blockname.CobblestoneWall, blockname.MossyCobblestoneWall, blockname.GraniteWall,
		blockname.DioriteWall, blockname.AndesiteWall, blockname.SandstoneWall,
		blockname.BrickWall, blockname.StoneBrickWall, blockname.MossyStoneBrickWall,
		blockname.NetherBrickWall, blockname.EndStoneBrickWall, blockname.PrismarineWall,
		blockname.RedSandstoneWall, blockname.RedNetherBrickWall:
		return true
	}
	return false
}

// PortalWorld is the world a ruined portal is built into.
type PortalWorld struct {
	// Block reads the world as it is before the portal.
	Block           func(x, y, z int32) uint32
	MinY, MaxY, Sea int32
	Nether          bool
	// Solid is the solid material test of the height and corner checks;
	// Leaves the leaves tag, nil when no block has it.
	Solid, Leaves func(b uint32) bool
	// BiomeHas reports whether the biome at a position has a tag, and
	// StartY is the height the start chunk's biome is read at. BiomeHas is
	// nil in the Nether: no Nether biome has the tags the portal looks for.
	BiomeHas func(x, y, z int32, tag string) bool
	StartY   int32
}

// RuinedPortal is a built ruined portal.
type RuinedPortal struct {
	// Path is the template, under ruined_portal/.
	Path   string
	Rot    int
	Mirror bool
	// Under is the underground roll: a buried portal keeps its air.
	Under bool
	Box   Box
	// Blocks are the blocks it leaves, by chunk.
	Blocks map[[2]int32][]PortalBlock
}

// BlockAt is the block the portal leaves at (x, y, z), or other where it leaves none.
func (p *RuinedPortal) BlockAt(x, y, z int32, other uint32) uint32 {
	bs := p.Blocks[[2]int32{x >> 4, z >> 4}]
	for i := len(bs) - 1; i >= 0; i-- {
		if b := &bs[i]; b.X == x && b.Y == y && b.Z == z {
			return b.ID
		}
	}
	return other
}

// PortalBlock is one block a ruined portal leaves in the world.
type PortalBlock struct {
	X, Y, Z int32
	ID      uint32
	// Water is set when the block is waterlogged.
	Water bool
	// Data is the block entity, nil for none.
	Data map[string]any
}

// portalSim is the world a portal is built in: the world before it with
// the portal's own blocks on top.
type portalSim struct {
	l   *Lib
	w   *PortalWorld
	set map[[3]int32]PortalBlock
	// cx, cz is the start chunk.
	cx, cz int32
}

// inReach reports whether the chunk of column (x, z) is one the portal can
// read and write.
func (s *portalSim) inReach(x, z int32) bool {
	return mathx.Abs(x>>4-s.cx) <= PortalReach && mathx.Abs(z>>4-s.cz) <= PortalReach
}

func (s *portalSim) get(x, y, z int32) uint32 {
	if y < s.w.MinY || y >= s.w.MaxY || !s.inReach(x, z) {
		return s.l.air
	}
	if b, ok := s.set[[3]int32{x, y, z}]; ok {
		return b.ID
	}
	return s.w.Block(x, y, z)
}

// put is setBlock; the bottom bedrock is never replaced.
func (s *portalSim) put(x, y, z int32, id uint32, water bool, be map[string]any) {
	if y < s.w.MinY || y >= s.w.MaxY || !s.inReach(x, z) || (y < s.w.MinY+bedrockLayers && s.get(x, y, z) == s.l.bedrock) {
		return
	}
	s.set[[3]int32{x, y, z}] = PortalBlock{x, y, z, id, water, be}
}

func (s *portalSim) leaves(b uint32) bool { return s.w.Leaves != nil && s.w.Leaves(b) }

// height is one above the top solid block of a column, or of water when
// water is set, looking through leaves. A column out of reach counts
// as full to the top: a buried portal still spreads there, one on the ground
// does not.
func (s *portalSim) height(x, z int32, water bool) int32 {
	if !s.inReach(x, z) {
		return s.w.MaxY
	}
	y := s.w.MaxY - 1
	if s.w.Nether {
		// Under a roof (the Nether's dimension flag) BDS first
		// goes down through the solid roof, so it finds the floor under it.
		for ; y >= s.w.MinY; y-- {
			b := s.get(x, y, z)
			if b == s.l.air || !(water && s.l.IsWater(b)) && !s.w.Solid(b) {
				break
			}
		}
	}
	for ; y >= s.w.MinY; y-- {
		b := s.get(x, y, z)
		if b == s.l.air || s.leaves(b) {
			continue
		}
		if (water && s.l.IsWater(b)) || s.w.Solid(b) {
			return y + 1
		}
	}
	return s.w.MinY
}

// biomeHas reports whether the biome at a position has a tag.
func (s *portalSim) biomeHas(x, y, z int32, tag string) bool {
	return s.w.BiomeHas != nil && s.w.BiomeHas(x, y, z, tag)
}

// RuinedPortal builds the ruined portal starting in chunk (cx, cz) into w:
// RuinedPortalPiece's postProcess in the start chunk. It returns nil if the
// template is missing. It is safe for concurrent use.
func (l *Lib) RuinedPortal(cx, cz int32, w PortalWorld) *RuinedPortal {
	s := &portalSim{l: l, w: &w, set: map[[3]int32]PortalBlock{}, cx: cx, cz: cz}
	// No Nether biome has the tags the portal looks for.
	ocean := s.startHas(cx, cz, "ocean") || s.startHas(cx, cz, "swamp")
	desert := s.startHas(cx, cz, "desert")
	cold := s.startHas(cx, cz, "ice")

	var r rand.MT
	r.Seed(l.populationSeed(cx, cz))
	under := r.Float() < underChance
	rot := int(r.IntN(quarterTurns))
	mirror := r.Float() >= mirrorChance
	ox, oz := cx*16, cz*16
	h := s.height(ox, oz, !ocean)
	var path string
	if r.Float() >= smallChance {
		small := portalSmall()
		path = small[r.IntN(int32(len(small)))]
	} else {
		giant := portalGiant()
		path = giant[r.IntN(int32(len(giant)))]
	}
	jt := l.Template("ruined_portal/" + path)
	if jt == nil {
		return nil
	}

	// The box spans the template's size, not size-1, from the origin.
	sz := jt.Template.Size[2]
	if mirror {
		sz = -sz
	}
	e := RotatePos([3]int32{jt.Template.Size[0], 0, sz}, rot)
	y := h - 1
	bb := NewBox(min(ox, ox+e[0]), y, min(oz, oz+e[2]), max(ox, ox+e[0]), y+jt.Template.Size[1], max(oz, oz+e[2]))
	surface := s.height(midpoint(bb.X0, bb.X1), midpoint(bb.Z0, bb.Z1), !ocean)
	y = surface - 1
	switch {
	case w.Nether:
		y = w.MinY + portalMinY + r.IntN(netherPortalYRange)
	case !under:
		if desert {
			y = surface - (bb.Y1 - bb.Y0) + r.IntN(desertSinkRange)
		}
	default:
		bx, by, bz := midpoint(bb.X0, bb.X1), midpoint(bb.Y0, bb.Y1), midpoint(bb.Z0, bb.Z1)
		low := w.MinY + portalMinY
		if s.biomeHas(bx, by, bz, "extreme_hills") || s.biomeHas(bx, by, bz, "mountain") {
			low = w.Sea + mountainAboveSea
		}
		y += bb.Y0 - bb.Y1 - 1
		if y > low {
			y = low + r.IntN(y-low+1)
		}
	}
	bb = bb.Raise(y - bb.Y0)

	// Lower the box until three of its bottom corners stand on something.
	for bb.Y0 > w.MinY+portalMinY {
		n := 0
		for _, c := range [4][2]int32{{bb.X0, bb.Z0}, {bb.X0, bb.Z1}, {bb.X1, bb.Z0}, {bb.X1, bb.Z1}} {
			if s.standing(c[0], bb.Y0, c[1], ocean) {
				n++
			}
		}
		if n >= standingCorners {
			break
		}
		bb = bb.Raise(-1)
	}

	ids := l.portalIDs()
	buried := desert || under
	spread := r.IntN(max(spreadBase-((bb.X1-bb.X0)+(bb.Z1-bb.Z0)+2)/spreadDiv, 1))
	mx, mz := midpoint(bb.X0, bb.X1), midpoint(bb.Z0, bb.Z1)
	for x := mx - spreadReach; x <= mx+spreadReach; x++ {
		for dz := int32(-spreadReach); dz <= spreadReach; dz++ {
			d := spread + mathx.Abs(mx-x) + mathx.Abs(dz)
			if spreadChance := portalSpread(); d < 0 || d >= int32(len(spreadChance)) || float64(spreadChance[d]) <= r.Float64() {
				continue
			}
			z := mz + dz
			hy := s.height(x, z, !ocean) - 1
			if buried {
				hy = min(hy, bb.Y0)
			}
			if mathx.Abs(bb.Y0-hy) <= spreadDrop {
				s.netherrack(&r, ids, x, hy, z)
				s.drip(&r, ids, x, hy-1, z)
			}
		}
	}

	keepAir := under
	switch {
	case w.Nether && bb.Y0 < w.Sea:
		keepAir = false
	case !under && !desert:
		keepAir = r.Float() < keepAirChance
	}
	wet := false
	for _, c := range [8][3]int32{
		{bb.X0, bb.Y1, bb.Z0}, {bb.X0, bb.Y1, bb.Z1}, {bb.X1, bb.Y1, bb.Z0}, {bb.X1, bb.Y1, bb.Z1},
		{bb.X0, bb.Y0, bb.Z0}, {bb.X0, bb.Y0, bb.Z1}, {bb.X1, bb.Y0, bb.Z0}, {bb.X1, bb.Y0, bb.Z1},
	} {
		if s.get(c[0], c[1], c[2]) == l.water {
			wet = true
			break
		}
	}
	l.portalTemplate(s, &r, jt, ox, bb.Y0, oz, rot, mirror, keepAir, wet)

	for x := bb.X0 + 1; x < bb.X1; x++ {
		for z := bb.Z0 + 1; z < bb.Z1; z++ {
			if s.get(x, bb.Y0, z) == ids.netherrack {
				s.drip(&r, ids, x, bb.Y0-1, z)
			}
		}
	}

	moss := mossWet
	if w.Nether {
		moss = 0
	} else if !wet {
		switch {
		case desert:
			moss = 0
		case s.startHas(cx, cz, "jungle"):
			moss = mossJungle
		case s.startHas(cx, cz, "swamp"):
			moss = mossSwamp
		default:
			moss = mossDefault
		}
	}
	l.agePortal(s, &r, bb, ids, moss, ocean, cold)

	p := &RuinedPortal{Path: path, Rot: rot, Mirror: mirror, Under: under, Box: bb, Blocks: map[[2]int32][]PortalBlock{}}
	for _, b := range s.set {
		k := [2]int32{b.X >> 4, b.Z >> 4}
		p.Blocks[k] = append(p.Blocks[k], b)
	}
	return p
}

// portalTemplate places the template at the origin, mirrored along z then
// turned. Air is skipped unless keepAir; wet waterlogs below sea level.
// Like every legacy template placement, a chest keeps the loot table its
// template NBT names (every portal chest names chests/ruined_portal) and,
// without a loot seed, draws one from r.
func (l *Lib) portalTemplate(s *portalSim, r *rand.MT, jt *JigsawTemplate, ox, oy, oz int32, rot int, mirror, keepAir, wet bool) {
	m := MirrorNone
	if mirror {
		m = MirrorZ
	}
	conv := l.TemplateStatesMirror(jt, rot, m)
	for _, tb := range jt.Template.Blocks {
		st := jt.Template.Palette[tb.State]
		switch st.Name {
		case blockname.StructureBlock, blockname.Jigsaw, blockname.StructureVoid:
			continue
		}
		cs := conv[tb.State]
		if !cs.OK || (!keepAir && cs.ID == l.air) {
			continue
		}
		p := tb.Pos
		if mirror {
			p[2] = -p[2]
		}
		p = RotatePos(p, rot)
		x, y, z := ox+p[0], oy+p[1], oz+p[2]
		id, name := cs.ID, l.BlockName(cs.ID)
		below := wet && y < s.w.Sea
		if id == l.air && below {
			id, name = l.water, blockname.Water
		}
		water := l.holdsLiquid[name] && (below || cs.Water)
		id, be := l.TemplateEntity(id, st, tb.NBT, [3]int32{x, y, z})
		if be != nil && be[nbtkey.ID] == nbtkey.BlockEntityChest {
			if lt := TemplateLootTable(tb.NBT); lt != "" {
				be[nbtkey.LootTable] = lt
			}
			be[nbtkey.LootTableSeed] = int32(r.Uint32() >> 1)
		}
		s.put(x, y, z, id, water, be)
	}
}

// portalIDs are the blocks the portal places.
type portalIDs struct {
	netherrack, magma, cracked, mossyBricks, crying, lava, slabMossy, wallMossy, stoneSlab, brickSlab uint32
	// The Nether's aging blocks.
	blackstone, chiseledBlackstone, blackBricks, crackedBlackBricks, blackSlab, blackWall, chain uint32
}

func (l *Lib) portalIDs() portalIDs {
	return portalIDs{
		netherrack: l.vanillaDefault(blockname.Netherrack), magma: l.vanillaDefault(blockname.Magma), cracked: l.vanillaDefault(blockname.CrackedStoneBricks),
		mossyBricks: l.vanillaDefault(blockname.MossyStoneBricks), crying: l.vanillaDefault(blockname.CryingObsidian), lava: l.vanillaDefault(blockname.Lava),
		slabMossy: l.vanillaDefault(blockname.MossyStoneBrickSlab), wallMossy: l.vanillaDefault(blockname.MossyStoneBrickWall),
		stoneSlab: l.vanillaDefault(blockname.NormalStoneSlab), brickSlab: l.vanillaDefault(blockname.StoneBrickSlab),
		blackstone: l.vanillaDefault(blockname.PolishedBlackstone), chiseledBlackstone: l.vanillaDefault(blockname.ChiseledPolishedBlackstone),
		blackBricks: l.vanillaDefault(blockname.PolishedBlackstoneBricks), crackedBlackBricks: l.vanillaDefault(blockname.CrackedPolishedBlackstoneBricks),
		blackSlab: l.vanillaDefault(blockname.PolishedBlackstoneBrickSlab), blackWall: l.vanillaDefault(blockname.PolishedBlackstoneBrickWall),
		chain: l.vanillaDefault(blockname.IronChain),
	}
}

// agePortal is the aging pass over the box: x, then y, then z.
func (l *Lib) agePortal(s *portalSim, r *rand.MT, bb Box, ids portalIDs, moss float32, ocean, cold bool) {
	for x := bb.X0; x <= bb.X1; x++ {
		for y := bb.Y0; y <= bb.Y1; y++ {
			for z := bb.Z0; z <= bb.Z1; z++ {
				b := s.get(x, y, z)
				name := l.BlockName(b)
				switch {
				case s.w.Nether && portalFullStone(name):
					switch name {
					case blockname.Stone:
						st := l.portalStairs(r, blockname.PolishedBlackstoneStairs)
						s.place(x, y, z, [2]uint32{ids.blackstone, st}[r.IntN(2)])
					case blockname.ChiseledStoneBricks:
						s.place(x, y, z, ids.chiseledBlackstone)
					default:
						st := l.portalStairs(r, blockname.PolishedBlackstoneBrickStairs)
						bricks := [3]uint32{ids.blackBricks, ids.crackedBlackBricks, st}
						s.place(x, y, z, bricks[r.IntN(int32(len(bricks)))])
					}
				case portalFullStone(name):
					if r.Float() >= ageStoneChance {
						normal := [2]uint32{ids.cracked, l.portalStairs(r, blockname.StoneBrickStairs)}
						mossy := [2]uint32{ids.mossyBricks, l.portalStairs(r, blockname.MossyStoneBrickStairs)}
						s.place(x, y, z, portalPick(r, moss, normal, mossy))
					}
				case name == blockname.StoneBrickStairs:
					st, _ := l.reg.State(b)
					f := r.Float()
					switch {
					case s.w.Nether && f < stairsAgeChance:
						s.place(x, y, z, l.state(blockname.PolishedBlackstoneBrickStairs, map[string]any{
							statename.WeirdoDirection: st.Props[statename.WeirdoDirection], statename.UpsideDownBit: st.Props[statename.UpsideDownBit]}))
					case s.w.Nether:
						s.place(x, y, z, ids.blackSlab)
					case f >= stairsAgeChance:
						ms := l.state(blockname.MossyStoneBrickStairs, map[string]any{
							statename.WeirdoDirection: st.Props[statename.WeirdoDirection], statename.UpsideDownBit: st.Props[statename.UpsideDownBit]})
						s.place(x, y, z, portalPick(r, moss, [2]uint32{ids.stoneSlab, ids.brickSlab}, [2]uint32{ms, ids.slabMossy}))
					}
				case portalSlabs(name):
					switch {
					case s.w.Nether:
						s.place(x, y, z, ids.blackSlab)
					case moss > r.Float():
						s.place(x, y, z, ids.slabMossy)
					}
				case portalWalls(name):
					switch {
					case s.w.Nether:
						s.place(x, y, z, ids.blackWall)
					case moss > r.Float():
						s.place(x, y, z, ids.wallMossy)
					}
				case name == blockname.IronBars:
					if s.w.Nether {
						s.place(x, y, z, ids.chain)
					}
				case b == ids.netherrack:
					if !cold && r.Float() < magmaChance {
						s.place(x, y, z, ids.magma)
					}
				case name == blockname.Obsidian:
					if r.Float() < cryingChance {
						s.place(x, y, z, ids.crying)
					}
				case s.l.IsLava(b):
					switch {
					case ocean:
						s.place(x, y, z, ids.magma)
					case cold:
						s.place(x, y, z, ids.netherrack)
					case r.Float() < lavaMagma:
						s.place(x, y, z, ids.magma)
					}
				case name == blockname.GoldBlock:
					if r.Float() < goldVanish {
						id := l.air
						for _, n := range [5][3]int32{{x - 1, y, z}, {x + 1, y, z}, {x, y, z - 1}, {x, y, z + 1}, {x, y + 1, z}} {
							if s.l.IsLava(s.get(n[0], n[1], n[2])) {
								id = ids.lava
								break
							}
						}
						s.place(x, y, z, id)
					}
				}
			}
		}
	}
}

// midpoint is the middle of a0..a1, rounded up.
func midpoint(a0, a1 int32) int32 { return a0 + (a1-a0+1)/2 }

// startHas reports whether the biome at the middle of the start chunk
// (cx, cz) has tag.
func (s *portalSim) startHas(cx, cz int32, tag string) bool {
	return s.biomeHas(cx*16+chunkMiddle, s.w.StartY, cz*16+chunkMiddle, tag)
}

// standing reports whether the block below (x, y, z) holds the portal up:
// solid, or water when not in an ocean, but never leaves.
func (s *portalSim) standing(x, y, z int32, ocean bool) bool {
	b := s.get(x, y-1, z)
	if s.leaves(b) {
		return false
	}
	return (!ocean && s.l.IsWater(b)) || s.w.Solid(b)
}

// netherrack places netherrack, or now and then magma, at (x, y, z).
func (s *portalSim) netherrack(r *rand.MT, ids portalIDs, x, y, z int32) {
	id := ids.netherrack
	if r.Float() < netherrackMagma {
		id = ids.magma
	}
	s.put(x, y, z, id, false, nil)
}

// drip places netherrack at (x, y, z) and a random run below it.
func (s *portalSim) drip(r *rand.MT, ids portalIDs, x, y, z int32) {
	s.netherrack(r, ids, x, y, z)
	for i := int32(1); i <= dripMax && r.Float() < dripChance; i++ {
		s.netherrack(r, ids, x, y-i, z)
	}
}

// place puts id at (x, y, z), dry and with no block entity.
func (s *portalSim) place(x, y, z int32, id uint32) { s.put(x, y, z, id, false, nil) }

// vanillaDefault is the default state of the block name, 0 if unknown.
func (l *Lib) vanillaDefault(name string) uint32 {
	s, _ := l.reg.Default(name)
	return s
}

// portalStairs draws a facing and a half.
func (l *Lib) portalStairs(r *rand.MT, name string) uint32 {
	d := r.IntN(quarterTurns)
	up := r.Float() < stairsUpChance
	return l.state(name, map[string]any{statename.WeirdoDirection: d, statename.UpsideDownBit: up})
}

// portalPick draws one of normal or, with chance moss, one of mossy.
func portalPick(r *rand.MT, moss float32, normal, mossy [2]uint32) uint32 {
	f := r.Float()
	i := r.IntN(2)
	if moss <= f {
		return normal[i]
	}
	return mossy[i]
}
