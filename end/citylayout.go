package end

import (
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// cityPiece is one template of a city.
type cityPiece struct {
	name string
	pos  [3]int32
	rot  int
	// overwrite places the template's air too; otherwise it is skipped.
	overwrite bool
	box       structure.Box
	// branch is the draw that joined the piece's branch to the list it is
	// in, 0 for a piece of the running generator itself.
	branch uint32
}

// city is a laid-out End city: its pieces in placement order.
type city struct {
	pieces []cityPiece
	box    structure.Box
}

// cityGen is one of the four generators; the order is BDS's.
type cityGen int

const (
	genTower cityGen = iota
	genFatTower
	genBridge
	genHouseTower
)

// cityLayout lays out the pieces of a city: the start's house, then the
// generators, each drawing from r.
type cityLayout struct {
	e      *End
	r      *rand.MT
	pieces []cityPiece
	// first is the index in pieces of the running generator's first piece.
	first int
	// shipBuilt is the bridge generator's flag: one ship per city.
	shipBuilt bool
}

// bool is BDS's nextBoolean: bit 27 of a draw.
func (l *cityLayout) bool() bool { return l.r.Uint32()&nextBooleanBit != 0 }

// piece adds a template at pos.
func (l *cityLayout) piece(name string, pos [3]int32, rot int, overwrite bool) cityPiece {
	p := cityPiece{name: name, pos: pos, rot: rot, overwrite: overwrite}
	if jt := l.e.st.Template("endcity/" + name); jt != nil {
		s := jt.Template.Size
		a := structure.RotatePos([3]int32{s[0] - 1, s[1] - 1, s[2] - 1}, rot)
		p.box = structure.NewBox(pos[0]+min(0, a[0]), pos[1], pos[2]+min(0, a[2]),
			pos[0]+max(0, a[0]), pos[1]+a[1], pos[2]+max(0, a[2]))
	}
	l.pieces = append(l.pieces, p)
	return p
}

// add places a template joined to parent at offset, turned by the
// parent's turn (StructureTemplate's connected position).
func (l *cityLayout) add(parent cityPiece, offset [3]int32, name string, rot int, overwrite bool) cityPiece {
	o := structure.RotatePos(offset, parent.rot)
	return l.piece(name, [3]int32{parent.pos[0] + o[0], parent.pos[1] + o[1], parent.pos[2] + o[2]}, rot, overwrite)
}

// children runs a generator below the depth limit. When it fails, the pieces
// it added are dropped. When it succeeds, one more draw names the branch, and
// the branch is dropped too if one of its pieces runs into an earlier branch.
func (l *cityLayout) children(g cityGen, depth int32, parent cityPiece, offset [3]int32) bool {
	if depth >= cityMaxDepth {
		return false
	}
	n, first := len(l.pieces), l.first
	l.first = n
	var ok bool
	switch g {
	case genTower:
		ok = l.tower(depth, parent)
	case genFatTower:
		ok = l.fatTower(depth, parent)
	case genBridge:
		ok = l.bridge(depth, parent)
	default:
		ok = l.houseTower(depth, parent, offset)
	}
	l.first = first
	if !ok {
		l.pieces = l.pieces[:n]
		return false
	}
	branch := l.r.Uint32()
	for i := n; i < len(l.pieces); i++ {
		l.pieces[i].branch = branch
		if l.blocked(l.pieces[first:n], l.pieces[i].box) {
			l.pieces = l.pieces[:n]
			return false
		}
	}
	return true
}

// blocked reports whether the first of the generator's earlier pieces that
// box meets belongs to another branch.
func (l *cityLayout) blocked(earlier []cityPiece, box structure.Box) bool {
	for i := range earlier {
		if earlier[i].box.Intersects(box) {
			return earlier[i].branch != 0
		}
	}
	return false
}

// cityBridge is where a bridge leaves a tower, and its turn.
type cityBridge struct {
	rot int
	pos [3]int32
}

// towerBridges are a tower's.
func towerBridges() [4]cityBridge {
	return [4]cityBridge{{0, [3]int32{1, -1, 0}}, {1, [3]int32{6, -1, 1}}, {3, [3]int32{0, -1, 5}}, {2, [3]int32{5, -1, 6}}}
}

// fatTowerBridges are a fat tower's.
func fatTowerBridges() [4]cityBridge {
	return [4]cityBridge{{0, [3]int32{4, -1, 0}}, {1, [3]int32{12, -1, 4}}, {3, [3]int32{0, -1, 8}}, {2, [3]int32{8, -1, 12}}}
}

// The generators' limits and rolls (Java's EndCityPieces).
const (
	// cityMaxDepth is the depth no generator runs at.
	cityMaxDepth = 9
	// towerTopDepth is the depth at which an unbridged tower gets a top
	// instead of a fat tower.
	towerTopDepth = 7
	// towerBridgeOdds is one in how many towers bridge from their first
	// piece; towerExtraPieces bounds the pieces a tower adds on top.
	towerBridgeOdds  = 3
	towerExtraPieces = 3
	// fatMiddles is the most extra middles of a fat tower, each added
	// unless a one in fatMiddleOdds draw says stop.
	fatMiddles    = 2
	fatMiddleOdds = 3
	// bridgeParts is the most parts of a bridge.
	bridgeParts = 4
	// shipOdds less the depth is one in how many bridges carry the ship;
	// the ship is shifted by up to shipRangeX and shipRangeZ from shipX,
	// shipZ.
	shipOdds   = 10
	shipRangeX = 8
	shipRangeZ = 10
	shipX      = -8
	shipZ      = -70
	// houseKinds is the house tower's kinds: one, two or three floors.
	houseKinds = 3
	// startDraws are the draws that picked the start chunk.
	startDraws = 4
	// quarterTurns is a full turn; halfTurn turns a bridge end back.
	quarterTurns = 4
	halfTurn     = 2
	// nextBooleanBit is the bit of a draw BDS's nextBoolean reads.
	nextBooleanBit = 1 << 27
)

// Template joints of the city pieces: where each piece sits on its parent.
const (
	// floorRise is a floor or tower piece; tallRise a fat middle or a
	// tall floor; towerBaseRise the first tower piece on its base.
	floorRise     = 4
	tallRise      = 8
	towerBaseRise = 7
	// towerBaseInset places a tower base on its parent, up to one block
	// further in, towerBaseDrop below it.
	towerBaseInset = 3
	towerBaseDrop  = -3
	// fatBaseOutset centers a fat tower on the tower below, and
	// fatTopOutset its top on the last middle.
	fatBaseOutset = -3
	fatTopOutset  = -2
	// bridgeStep is a bridge piece or steep stairs, gentleStep gentle
	// stairs, stairsRise the height stairs climb.
	bridgeStep = 4
	gentleStep = 8
	stairsRise = 4
	// houseOffsetX and houseOffsetZ place a house tower off a bridge's end.
	houseOffsetX = -3
	houseOffsetZ = -11
)

// tower is the tower generator: a base, two to four pieces,
// then bridges from one of the pieces, or a fat tower on top.
func (l *cityLayout) tower(depth int32, parent cityPiece) bool {
	rot := parent.rot
	dx := l.r.IntN(2)
	dz := l.r.IntN(2)
	p := l.add(parent, [3]int32{towerBaseInset + dx, towerBaseDrop, towerBaseInset + dz}, "tower_base", rot, true)
	p = l.add(p, [3]int32{0, towerBaseRise, 0}, "tower_piece", rot, true)
	var from cityPiece
	bridged := l.r.IntN(towerBridgeOdds) == 0
	if bridged {
		from = p
	}
	n := l.r.IntN(towerExtraPieces)
	for i := int32(0); i <= n; i++ {
		p = l.add(p, [3]int32{0, floorRise, 0}, "tower_piece", rot, true)
		if i < n && l.bool() {
			from, bridged = p, true
		}
	}
	if !bridged {
		if depth != towerTopDepth {
			return l.children(genFatTower, depth+1, p, [3]int32{})
		}
		l.add(p, [3]int32{-1, floorRise, -1}, "tower_top", rot, true)
		return true
	}
	for _, b := range towerBridges() {
		if !l.bool() {
			continue
		}
		end := l.add(from, b.pos, "bridge_end", (rot+b.rot)%quarterTurns, true)
		l.children(genBridge, depth+1, end, [3]int32{})
	}
	l.add(p, [3]int32{-1, floorRise, -1}, "tower_top", rot, true)
	return true
}

// fatTower is the fat tower generator: a base, a middle, up
// to two more middles with bridges, and a top.
func (l *cityLayout) fatTower(depth int32, parent cityPiece) bool {
	rot := parent.rot
	p := l.add(parent, [3]int32{fatBaseOutset, floorRise, fatBaseOutset}, "fat_tower_base", rot, true)
	p = l.add(p, [3]int32{0, floorRise, 0}, "fat_tower_middle", rot, true)
	for i := 0; i < fatMiddles && l.r.IntN(fatMiddleOdds) != 0; i++ {
		p = l.add(p, [3]int32{0, tallRise, 0}, "fat_tower_middle", rot, true)
		for _, b := range fatTowerBridges() {
			if !l.bool() {
				continue
			}
			end := l.add(p, b.pos, "bridge_end", (rot+b.rot)%quarterTurns, true)
			l.children(genBridge, depth+1, end, [3]int32{})
		}
	}
	l.add(p, [3]int32{fatTopOutset, tallRise, fatTopOutset}, "fat_tower_top", rot, true)
	return true
}

// bridge is the bridge generator: one to four bridge parts,
// then the city's one ship or a house tower, and a bridge end facing back.
func (l *cityLayout) bridge(depth int32, parent cityPiece) bool {
	rot := parent.rot
	n := l.r.IntN(bridgeParts) + 1
	p := l.add(parent, [3]int32{0, 0, -bridgeStep}, "bridge_piece", rot, true)
	y := int32(0)
	for range n {
		// Each test draws: a flat piece, else steep stairs, else gentle.
		if l.bool() {
			p = l.add(p, [3]int32{0, y, -bridgeStep}, "bridge_piece", rot, true)
			y = 0
			continue
		}
		if l.bool() {
			p = l.add(p, [3]int32{0, y, -bridgeStep}, "bridge_steep_stairs", rot, true)
		} else {
			p = l.add(p, [3]int32{0, y, -gentleStep}, "bridge_gentle_stairs", rot, true)
		}
		y = stairsRise
	}
	if !l.shipBuilt && l.r.IntN(shipOdds-depth) == 0 {
		sx := l.r.IntN(shipRangeX)
		sz := l.r.IntN(shipRangeZ)
		l.add(p, [3]int32{sx + shipX, y, sz + shipZ}, "ship", rot, true)
		l.shipBuilt = true
	} else if !l.children(genHouseTower, depth+1, p, [3]int32{houseOffsetX, y + 1, houseOffsetZ}) {
		return false
	}
	l.add(p, [3]int32{bridgeStep, y, 0}, "bridge_end", (rot+halfTurn)%quarterTurns, true)
	return true
}

// houseTower is the house tower generator: a house of one to
// three floors, the taller ones with a tower on top.
func (l *cityLayout) houseTower(depth int32, parent cityPiece, offset [3]int32) bool {
	rot := parent.rot
	p := l.add(parent, offset, "base_floor", rot, true)
	switch l.r.IntN(houseKinds) {
	case 0:
		l.add(p, [3]int32{-1, floorRise, -1}, "base_roof", rot, true)
	case 1:
		p = l.add(p, [3]int32{-1, 0, -1}, "second_floor_2", rot, false)
		p = l.add(p, [3]int32{-1, tallRise, -1}, "second_roof", rot, false)
		l.children(genTower, depth+1, p, [3]int32{})
	default:
		p = l.add(p, [3]int32{-1, 0, -1}, "second_floor_2", rot, false)
		p = l.add(p, [3]int32{-1, floorRise, -1}, "third_floor_c", rot, false)
		p = l.add(p, [3]int32{-1, tallRise, -1}, "third_roof", rot, true)
		l.children(genTower, depth+1, p, [3]int32{})
	}
	return true
}

// layCity lays out the city starting in chunk (cx, cz) at height y. The
// generators draw from the placement random, after the four draws that
// picked the chunk (hands it on to the start).
func (e *End) layCity(cx, cz int32, rot int, y int32) *city {
	l := &cityLayout{e: e, r: e.cityRandom(structure.Region(cx, citySpacing), structure.Region(cz, citySpacing))}
	for range startDraws {
		l.r.IntN(citySpacing - citySeparation)
	}
	p := l.piece("base_floor", [3]int32{cx*16 | 8, y, cz*16 | 8}, rot, true)
	p = l.add(p, [3]int32{-1, 0, -1}, "second_floor", rot, false)
	p = l.add(p, [3]int32{-1, floorRise, -1}, "third_floor", rot, false)
	p = l.add(p, [3]int32{-1, tallRise, -1}, "third_roof", rot, true)
	l.children(genTower, 1, p, [3]int32{})
	c := &city{pieces: l.pieces, box: l.pieces[0].box}
	for _, p := range c.pieces {
		c.box = structure.NewBox(min(c.box.X0, p.box.X0), min(c.box.Y0, p.box.Y0), min(c.box.Z0, p.box.Z0),
			max(c.box.X1, p.box.X1), max(c.box.Y1, p.box.Y1), max(c.box.Z1, p.box.Z1))
	}
	return c
}
