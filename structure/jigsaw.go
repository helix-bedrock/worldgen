package structure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/jigsawtable"
	"github.com/helix-bedrock/worldgen/internal/mathx"

	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/entityname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// ApplyRules runs a template's block rules on one block about to be placed
// at (x, y, z) over world: the first rule whose block matches, whose chance
// passes and whose spot is not protected decides the block. The random is
// fresh per block and drawn only for matching rules; a position test draws
// once more, measuring from pivot (the piece's position, VERIFY).
func (l *Lib) ApplyRules(rules []BlockRule, cs ConvertedState, x, y, z int32, world uint32, pivot [3]int32) ConvertedState {
	st, ok := l.reg.State(cs.ID)
	if !ok {
		return cs
	}
	var r rand.Java
	seeded := false
	for _, ru := range rules {
		if ru.Set == nil && ru.Block != st.Name || ru.Set != nil && !ru.Set[cs.ID] {
			continue
		}
		pass := ru.Chance >= 1
		if !pass && (ru.Set != nil || ru.Chance > 0) {
			if !seeded {
				r.Seed(rand.RuleSeed(x, y, z))
				seeded = true
			}
			f := r.Float()
			// A single block passes on chance > f, a set on chance >= f.
			pass = ru.Chance > f || ru.Set != nil && ru.Chance == f
		}
		if !pass {
			continue
		}
		// VERIFY: the location test's own chance is taken as 1.
		if ws, ok := l.reg.State(world); ok && (ru.NotIn[ws.Name] || ru.At != "" && ws.Name != ru.At) {
			continue
		}
		if ru.pos != nil {
			if !seeded {
				r.Seed(rand.RuleSeed(x, y, z))
				seeded = true
			}
			d := [3]int32{x - pivot[0], y - pivot[1], z - pivot[2]}[ru.pos.axis]
			if !ru.pos.passes(mathx.Abs(d), r.Float()) {
				continue
			}
		}
		return ConvertedState{ru.Output, false, true}
	}
	return cs
}

// applyLegacyRules runs built-in block rules on one block about to be
// placed at (x, y, z) over world, as BDS's template placement does:
// every rule is tested in turn on the block the earlier ones
// left, and r is drawn by a chance input whose block matches and by a
// position test whose input and location pass.
func (l *Lib) applyLegacyRules(rules []BlockRule, cs ConvertedState, x, y, z int32, world uint32, pivot [3]int32, r *rand.MT) ConvertedState {
	st, ok := l.reg.State(cs.ID)
	if !ok {
		return cs
	}
	name := st.Name
	ws, wok := l.reg.State(world)
	for _, ru := range rules {
		if ru.Set == nil && ru.Block != name || ru.Set != nil && !ru.Set[cs.ID] {
			continue
		}
		pass := ru.Chance >= 1
		if !pass && ru.Chance > 0 {
			f := r.Float()
			// A single block passes on chance > f, a set on chance >= f.
			pass = ru.Chance > f || ru.Set != nil && ru.Chance == f
		}
		if !pass {
			continue
		}
		if wok && (ru.NotIn[ws.Name] || ru.At != "" && ws.Name != ru.At) {
			continue
		}
		if ru.pos != nil {
			d := [3]int32{x - pivot[0], y - pivot[1], z - pivot[2]}[ru.pos.axis]
			if !ru.pos.passes(mathx.Abs(d), r.Float()) {
				continue
			}
		}
		cs = ConvertedState{ru.Output, false, true}
		name = l.names[ru.Output]
	}
	return cs
}

// CappedRule is a capped processor: up to limit blocks of the piece that
// are block after the rules turn into output, picked in a shuffled order.
type CappedRule struct {
	Limit  int
	Block  string
	Output uint32
	Loot   string
}

// Expanded is a pool's elements, each repeated weight times.
func (p *Pool) Expanded() []*Element { return p.AppendExpanded(nil) }

// AppendExpanded appends the pool's elements, each repeated weight times, to
// dst.
func (p *Pool) AppendExpanded(dst []*Element) []*Element {
	for _, e := range p.Entries {
		for range e.Weight {
			dst = append(dst, e.Element)
		}
	}
	return dst
}

// CappedPicks are the template blocks a piece's capped processors turn,
// by block index: computed once per piece from the whole template, in an
// order shuffled with a Java random of the world seed at the piece's
// position. Every processor shuffles the same way, so a second one goes on
// where the first stopped. A jigsaw block takes part as its final state
// (matches BDS).
func (l *Lib) CappedPicks(p *Piece) map[int]CappedRule {
	p.cappedOnce.Do(func() {
		t := p.Template.Template
		conv := l.TemplateStates(p.Template, p.Rotation)
		names := make([]string, len(t.Blocks))
		for i, b := range t.Blocks {
			cs := conv[b.State]
			if t.Palette[b.State].Name == blockname.Jigsaw {
				cs = l.jigsawFinal(t, b, p.Rotation)
			}
			if !cs.OK {
				continue
			}
			rp := RotatePos(b.Pos, p.Rotation)
			x, y, z := rp[0]+p.Pos[0], rp[1]+p.Pos[1], rp[2]+p.Pos[2]
			if len(p.Element.Rules) > 0 {
				cs = l.ApplyRules(p.Element.Rules, cs, x, y, z, l.air, p.Pos)
			}
			names[i] = l.BlockName(cs.ID)
		}
		picks := map[int]CappedRule{}
		for _, cr := range p.Element.Capped {
			var r rand.Java
			r.Seed(l.seed)
			r.Seed(r.Long() ^ rand.BlockSeed(p.Pos[0], p.Pos[1], p.Pos[2]))
			order := make([]int, len(t.Blocks))
			for i := range order {
				order[i] = i
			}
			for i := len(order); i > 1; i-- {
				j := r.IntN(int32(i))
				order[i-1], order[j] = order[j], order[i-1]
			}
			n := 0
			for _, i := range order {
				if n >= cr.Limit {
					break
				}
				if _, done := picks[i]; done || names[i] != cr.Block {
					continue
				}
				picks[i] = cr
				n++
			}
		}
		p.capped = picks
	})
	return p.capped
}

// JigsawData is the pools and elements of the jigsaw structures.
type JigsawData struct {
	Pools    map[string]*Pool
	Elements map[string]*Element
}

// BlockRule is one rule of a template's block rules: a block (or one of a
// set) turns into output with a chance, unless the world already holds a
// block of notIn there, or, with at set, only where the world holds at.
type BlockRule struct {
	Block string
	// Set, if not nil, is what the rule matches instead of Block: the default
	// state of every block of a set. A stair turned another way or a top slab
	// is no match and takes no draw.
	Set    map[uint32]bool
	Chance float32
	NotIn  map[string]bool
	At     string
	// pos is the rule's position test, nil when it always passes.
	pos    *axisPosTest
	Output uint32
}

// axisPosTest is an axis_aligned_linear position test: a chance growing
// from minChance to maxChance with the block's distance from the piece
// along the axis, between minDist and maxDist.
type axisPosTest struct {
	minChance, maxChance float32
	minDist, maxDist     int32
	axis                 int // 0 x, 1 y, 2 z
}

// passes is the test for a block d blocks from the pivot
// along the axis with draw f. BDS returns early before the interpolation
// when f is at most a chance and the distance range is at least the
// corresponding distance bound, so a test from 0 to 100 passes on f <=
// maxChance at any distance.
func (t *axisPosTest) passes(d int32, f float32) bool {
	span := t.maxDist - t.minDist
	if span == 0 {
		return false
	}
	if t.minChance >= f && float32(t.minDist) >= float32(span) {
		return true
	}
	if t.maxChance >= f && float32(span) >= float32(t.maxDist) {
		return true
	}
	c := float32(d-t.minDist)/float32(span)*(t.maxChance-t.minChance) + t.minChance
	if t.maxChance < c {
		c = t.maxChance
	} else {
		c = max(c, t.minChance)
	}
	return c >= f
}

// Pool is a template pool: weighted elements and the pool to fall back on.
type Pool struct {
	Name, Fallback string
	Entries        []PoolEntry
}

// PoolEntry is an element of a pool with its weight.
type PoolEntry struct {
	Element *Element
	Weight  int32
}

// Element is one element a pool can place.
type Element struct {
	ID, Template, Feature string
	TerrainMatching       bool
	// rules are the block rules applied as the element is placed.
	Rules []BlockRule
	// Legacy marks rules that are BDS's built-in block rules rather than
	// data-driven processors: they are tested in the template placement on
	// one random for the whole piece.
	Legacy bool
	// capped are capped processors run after the rules (data-driven
	// structures).
	Capped []CappedRule
	// Markers are the actor rules: what a data marker with that metadata is
	// read as instead; "" leaves it out.
	Markers []TextRule
	// Targets are the block tag rules: the pool a jigsaw of the element
	// draws from instead of the one its template names.
	Targets []TextRule
}

// JigsawTemplate is a template prepared for placement: its blocks converted
// per rotation lazily, and its jigsaw connectors.
type JigsawTemplate struct {
	Template *Template
	Jigsaws  []JigsawBlock
	// once and conv cache the converted palette per turn, then per turn
	// with each mirror (index rot+4*mirror).
	once [mirroredTurns]sync.Once
	conv [mirroredTurns][]ConvertedState

	// cornerOnce and corners cache StairCorners per turn: the corner of
	// each stair, by template block index.
	cornerOnce [quarterTurns]sync.Once
	corners    [quarterTurns]map[int]string

	// at indexes the blocks by position, built once.
	atOnce sync.Once
	at     map[[3]int32]int

	// chest is the spot WithHouseChests puts a chest in, computed once.
	chestOnce sync.Once
	chest     ChestSpot
}

// ChestSpot is where an extra chest goes in a house template, in template
// space; ok is false when the house has a chest or no room for one.
type ChestSpot struct {
	Pos    [3]int32
	Facing string
	OK     bool
}

// HouseChestSpot finds a floor spot for a chest inside a house template:
// air with air above, a solid floor below, walls somewhere in all four
// directions and a roof, not next to a door. When the house has a bed the
// spot must be beside the bed. The chest faces open air.
func (jt *JigsawTemplate) HouseChestSpot() ChestSpot {
	jt.chestOnce.Do(jt.findChestSpot)
	return jt.chest
}

// findChestSpot fills jt.chest; see HouseChestSpot.
func (jt *JigsawTemplate) findChestSpot() {
	t := jt.Template
	h := houseScan{names: map[[3]int32]string{}, size: t.Size}
	var beds [][3]int32
	for _, b := range t.Blocks {
		n := t.Palette[b.State].Name
		if strings.Contains(n, "chest") {
			return
		}
		h.names[b.Pos] = n
		if strings.HasSuffix(n, "_bed") {
			beds = append(beds, b.Pos)
		}
	}
	dirs := chestDirs()
	// Beside a bed first; then, or in a house without a bed, any floor
	// spot inside, those against a wall before the others.
	var besideBed, floor [][3]int32
	for _, b := range beds {
		for _, d := range dirs {
			besideBed = append(besideBed, [3]int32{b[0] + d.d[0], b[1], b[2] + d.d[1]})
		}
	}
	for y := int32(1); y < t.Size[1]-1; y++ {
		for z := int32(1); z < t.Size[2]-1; z++ {
			for x := int32(1); x < t.Size[0]-1; x++ {
				floor = append(floor, [3]int32{x, y, z})
			}
		}
	}
	passes := [...]chestPass{{besideBed, false, false}, {floor, true, false}, {floor, false, false}, {floor, false, true}}
	for _, pass := range passes {
		for _, p := range pass.cands {
			fits := h.ok(p)
			if pass.nearDoor {
				fits = h.okNearDoor(p)
			}
			if fits && (!pass.wall || h.againstWall(p)) {
				jt.chest = ChestSpot{Pos: p, Facing: h.face(p), OK: true}
				return
			}
		}
	}
}

// chestDir is a horizontal step and the chest facing that looks along it.
type chestDir struct {
	d      [2]int32
	facing string
}

// chestDirs returns the four horizontal directions in the order chests try
// them.
func chestDirs() [4]chestDir {
	return [4]chestDir{{[2]int32{0, -1}, "north"}, {[2]int32{0, 1}, "south"}, {[2]int32{-1, 0}, "west"}, {[2]int32{1, 0}, "east"}}
}

// wallDirs returns the four horizontal steps used to look for walls.
func wallDirs() [4][2]int32 {
	return [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
}

// notSolidParts returns the name parts of blocks a chest may not stand on
// or against: glass, doors, beds, plants, crops and the like.
func notSolidParts() [23]string {
	return [23]string{"door", "pane", "glass", "torch", "bed", "carpet", "flower", "wheat", "carrots", "potatoes",
		"beetroots", "short_grass", "tall_grass", "fern", "sapling", "fence", "wall", "stairs", "slab", "trapdoor", "lantern", "bell", "path"}
}

// chestPass is one round of the chest search: the candidate spots, whether
// the spot must be against a wall, and whether it may be diagonal to a door.
type chestPass struct {
	cands    [][3]int32
	wall     bool
	nearDoor bool
}

// houseScan answers block questions about a house template while looking
// for a chest spot.
type houseScan struct {
	names map[[3]int32]string
	size  [3]int32
}

// name is the block at p, air outside the template's blocks.
func (h *houseScan) name(p [3]int32) string {
	if n, ok := h.names[p]; ok {
		return n
	}
	return blockname.Air
}

// air reports whether p is air, cave air or structure void.
func (h *houseScan) air(p [3]int32) bool {
	n := h.name(p)
	return n == blockname.Air || n == blockname.StructureVoid || n == "minecraft:cave_air"
}

// solid is a full block a chest may stand on or against: no glass,
// doors, beds, plants, crops or structure markers.
func (h *houseScan) solid(p [3]int32) bool {
	n := h.name(p)
	if h.air(p) || n == blockname.Jigsaw || n == blockname.StructureBlock || n == blockname.Farmland {
		return false
	}
	for _, s := range notSolidParts() {
		if strings.Contains(n, s) {
			return false
		}
	}
	return true
}

// inside reports whether p has a wall in all four directions and a roof.
func (h *houseScan) inside(p [3]int32) bool {
	for _, d := range wallDirs() {
		q, hit := p, false
		for {
			q = [3]int32{q[0] + d[0], q[1], q[2] + d[1]}
			if q[0] < 0 || q[2] < 0 || q[0] >= h.size[0] || q[2] >= h.size[2] {
				break
			}
			if h.solid(q) || strings.Contains(h.name(q), "glass") || strings.Contains(h.name(q), "door") {
				hit = true
				break
			}
			if !h.air(q) {
				// Crops, fences and the like are not walls.
				continue
			}
		}
		if !hit {
			return false
		}
	}
	for y := p[1] + 1; y < h.size[1]; y++ {
		if !h.air([3]int32{p[0], y, p[2]}) {
			return true
		}
	}
	return false
}

// doorNear reports whether a door is in the 3x3 ring around p.
func (h *houseScan) doorNear(p [3]int32) bool {
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			if strings.Contains(h.name([3]int32{p[0] + dx, p[1], p[2] + dz}), "door") {
				return true
			}
		}
	}
	return false
}

// ok reports whether a chest fits at p with no door around it.
func (h *houseScan) ok(p [3]int32) bool {
	return h.air(p) && h.air([3]int32{p[0], p[1] + 1, p[2]}) && h.solid([3]int32{p[0], p[1] - 1, p[2]}) &&
		!h.doorNear(p) && h.inside(p)
}

// face picks the side with open air, preferring the one away from
// a wall or the bed.
func (h *houseScan) face(p [3]int32) string {
	dirs := chestDirs()
	for _, d := range dirs {
		back := [3]int32{p[0] - d.d[0], p[1], p[2] - d.d[1]}
		if h.air([3]int32{p[0] + d.d[0], p[1], p[2] + d.d[1]}) && !h.air(back) {
			return d.facing
		}
	}
	for _, d := range dirs {
		if h.air([3]int32{p[0] + d.d[0], p[1], p[2] + d.d[1]}) {
			return d.facing
		}
	}
	return "north"
}

// againstWall reports whether p has a solid block beside it.
func (h *houseScan) againstWall(p [3]int32) bool {
	for _, d := range chestDirs() {
		if h.solid([3]int32{p[0] + d.d[0], p[1], p[2] + d.d[1]}) {
			return true
		}
	}
	return false
}

// beside reports whether p is right beside a door. Small houses may only
// have room diagonal to a door; a spot right beside a door is never used,
// so doorways stay clear.
func (h *houseScan) beside(p [3]int32) bool {
	for _, d := range chestDirs() {
		if strings.Contains(h.name([3]int32{p[0] + d.d[0], p[1], p[2] + d.d[1]}), "door") {
			return true
		}
	}
	return false
}

// okNearDoor is ok, but allows a door diagonal to p.
func (h *houseScan) okNearDoor(p [3]int32) bool {
	return h.air(p) && h.air([3]int32{p[0], p[1] + 1, p[2]}) && h.solid([3]int32{p[0], p[1] - 1, p[2]}) &&
		!h.beside(p) && h.inside(p)
}

// ConvertedState is a template state converted to a Bedrock block id.
type ConvertedState struct {
	ID    uint32
	Water bool
	OK    bool
}

// JigsawBlock is a jigsaw block of a template, with its joint settings.
type JigsawBlock struct {
	// Pos is the jigsaw's block position: template-local in a template,
	// world position once placed.
	Pos [3]int32
	// Facing is the direction the jigsaw's front points (north, up...).
	Facing  string
	Top     string // the front_top orientation's top, for aligned joints
	Aligned bool   // the joint must keep its top
	// Joint is the raw joint tag ("aligned", "rollable" or "" when the
	// template has none); classic villages read a missing joint as rollable.
	Joint     string
	SelPrio   int32 // selection_priority: tried first when higher
	PlacePrio int32 // placement_priority: its child is expanded first when higher
	// Attachment is the attachement_type tag, else the name tag.
	Attachment string
	// name and target are the jigsaw's own name and the name it joins.
	Name, Target string
	Pool         string
	FinalState   string
}

// jigsawDoc is a jigsaw data file in bds (helix-data).
type jigsawDoc struct {
	Pools      []jigsawDocPool
	Elements   []jigsawDocElement
	BlockRules map[string][]jigsawDocRule `json:"block_rules"`
	BlockSets  map[string][]string        `json:"block_sets"`
	ActorRules map[string][]TextRule      `json:"actor_rules"`
	TagRules   map[string][]TextRule      `json:"block_tag_rules"`
}

// tagTargetPool is the tag of a jigsaw block that names the pool it draws from.
const tagTargetPool = "target_pool"

// TextRule turns a text equal to Input into Output: a rule of an actor rule
// set, on a data marker's metadata, or of a block tag rule set, on the tag Tag
// of a jigsaw.
type TextRule struct{ Tag, Input, Output string }

// applyTextRules runs s through rules in order.
func applyTextRules(rules []TextRule, s string) string {
	for _, r := range rules {
		if s == r.Input {
			s = r.Output
		}
	}
	return s
}

// jigsawDocPool is a template pool in a jigsaw data file.
type jigsawDocPool struct {
	Name, Fallback string
	Elements       []jigsawDocPoolEntry
}

// jigsawDocPoolEntry is one weighted element of a pool.
type jigsawDocPoolEntry struct {
	Element string
	Weight  int32
}

// jigsawDocElement is a pool element in a jigsaw data file.
type jigsawDocElement struct {
	ID         string `json:"id"`
	Template   string
	Feature    string
	Projection string
	BlockRules string `json:"block_rules"`
	ActorRules string `json:"actor_rules"`
	TagRules   string `json:"block_tag_rules"`
}

// jigsawDocRule is one block rule in a jigsaw data file.
type jigsawDocRule struct {
	Input    jigsawDocRuleInput
	Location jigsawDocRuleLocation
	Position *jigsawDocRulePosition
	Output   string
}

// jigsawDocRuleInput is the input test of a block rule.
type jigsawDocRuleInput struct {
	Type, Block, Blocks string
	Probability         float32
}

// jigsawDocRuleLocation is the location test of a block rule.
type jigsawDocRuleLocation struct{ Type, Block, Blocks string }

// jigsawDocRulePosition is the position test of a block rule.
type jigsawDocRulePosition struct {
	Type      string
	MinChance float32 `json:"min_chance"`
	MaxChance float32 `json:"max_chance"`
	MinDist   int32   `json:"min_dist"`
	MaxDist   int32   `json:"max_dist"`
	Axis      string
}

// LoadJigsawData loads one structure's table of helix-data's jigsaw.json
// ("villages", "ancient_city", "bastion"; see the jigsawtable package). Rule
// outputs are looked up in reg.
func LoadJigsawData(file string, reg BlockLookup) (*JigsawData, error) {
	raw, err := jigsawtable.Doc(file)
	if err != nil {
		return nil, fmt.Errorf("worldgen: read %s: %w", file, err)
	}
	var doc jigsawDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("worldgen: parse %s: %w", file, err)
	}
	sets := map[string]map[string]bool{}
	for name, blocks := range doc.BlockSets {
		m := map[string]bool{}
		for _, b := range blocks {
			m[b] = true
		}
		sets[name] = m
	}
	rules := map[string][]BlockRule{}
	for name, rs := range doc.BlockRules {
		for _, r := range rs {
			out, ok := LookupState(reg, r.Output)
			if !ok {
				return nil, fmt.Errorf("worldgen: %s: rule %s outputs unknown block %s", file, name, r.Output)
			}
			br := BlockRule{Chance: r.Input.Probability, Output: out}
			switch r.Input.Type {
			case "random_block_match":
				br.Block = r.Input.Block
			case "random_blockset_match":
				br.Set = map[uint32]bool{}
				for b := range sets[r.Input.Blocks] {
					if id, ok := reg.Default(b); ok {
						br.Set[id] = true
					}
				}
			case "block_match":
				br.Block, br.Chance = r.Input.Block, 1
			default:
				return nil, fmt.Errorf("worldgen: %s: rule %s has unknown input %s", file, name, r.Input.Type)
			}
			switch r.Location.Type {
			case "not_blocks":
				br.NotIn = sets[r.Location.Blocks]
			case "block_match":
				br.At = r.Location.Block
			}
			if ps := r.Position; ps != nil {
				if ps.Type != "axis_aligned_linear" {
					return nil, fmt.Errorf("worldgen: %s: rule %s has unknown position test %s", file, name, ps.Type)
				}
				axis := map[string]int{"x": 0, "y": 1, "z": 2}
				a, ok := axis[ps.Axis]
				if !ok {
					return nil, fmt.Errorf("worldgen: %s: rule %s has unknown axis %q", file, name, ps.Axis)
				}
				br.pos = &axisPosTest{ps.MinChance, ps.MaxChance, ps.MinDist, ps.MaxDist, a}
			}
			rules[name] = append(rules[name], br)
		}
	}
	for name, rs := range doc.TagRules {
		for _, r := range rs {
			if r.Tag != tagTargetPool {
				return nil, fmt.Errorf("worldgen: %s: rule %s reads unknown tag %s", file, name, r.Tag)
			}
		}
	}
	d := &JigsawData{Pools: map[string]*Pool{}, Elements: map[string]*Element{}}
	for _, e := range doc.Elements {
		d.Elements[e.ID] = &Element{ID: e.ID, Template: e.Template, Feature: e.Feature,
			TerrainMatching: e.Projection == "terrain_matching", Rules: rules[e.BlockRules], Legacy: true,
			Markers: doc.ActorRules[e.ActorRules], Targets: doc.TagRules[e.TagRules]}
	}
	for _, p := range doc.Pools {
		jp := &Pool{Name: p.Name, Fallback: p.Fallback}
		for _, e := range p.Elements {
			if el, ok := d.Elements[e.Element]; ok {
				jp.Entries = append(jp.Entries, PoolEntry{el, e.Weight})
			}
		}
		// The abandoned pools share names with nothing else; a name
		// registered twice keeps its first definition.
		if _, dup := d.Pools[p.Name]; !dup {
			d.Pools[p.Name] = jp
		}
	}
	return d, nil
}

// NBTInt reads an integer NBT value of any width, 0 if it is not one.
func NBTInt(v any) int32 {
	switch n := v.(type) {
	case int32:
		return n
	case int16:
		return int32(n)
	case int8:
		return int32(n)
	case uint8:
		return int32(n)
	case int64:
		return int32(n)
	}
	return 0
}

// BlockLookup finds a block's default state.
type BlockLookup interface {
	Default(name string) (uint32, bool)
	Lookup(name string, props map[string]any) (uint32, bool)
}

// LookupState finds a block written as name or name[key=value,...]: true
// and false are booleans, numbers numbers, anything else a string.
func LookupState(reg BlockLookup, s string) (uint32, bool) {
	name, rest, ok := strings.Cut(s, "[")
	if !ok {
		return reg.Default(s)
	}
	props := map[string]any{}
	for _, kv := range strings.Split(strings.TrimSuffix(rest, "]"), ",") {
		k, v, _ := strings.Cut(kv, "=")
		switch v {
		case "true":
			props[k] = true
		case "false":
			props[k] = false
		default:
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				props[k] = n
			} else {
				props[k] = v
			}
		}
	}
	return reg.Lookup(name, props)
}

// Template returns the prepared template of an element, nil if it has none
// or the file does not exist (BDS references two missing village files).
func (l *Lib) Template(path string) *JigsawTemplate {
	if path == "" {
		return nil
	}
	if v, ok := l.templates.Load(path); ok {
		jt, _ := v.(*JigsawTemplate)
		return jt
	}
	var jt *JigsawTemplate
	tpl, err := l.loadAnyTemplate(l.resolve(path))
	if err == nil {
		jt = &JigsawTemplate{Template: tpl}
		for _, b := range tpl.Blocks {
			st := tpl.Palette[b.State]
			if st.Name != blockname.Jigsaw {
				continue
			}
			jb := JigsawBlock{Pos: b.Pos, Facing: st.Props[javaFacingProp]}
			// Newer templates give the jigsaw's front and top as
			// orientation (front_top).
			if or := st.Props["orientation"]; jb.Facing == "" && or != "" {
				jb.Facing, jb.Top, _ = strings.Cut(or, "_")
			}
			// Joints are rollable unless named aligned; vertical ones
			// default to aligned.
			jb.Joint, _ = b.NBT["joint"].(string)
			switch b.NBT["joint"] {
			case "aligned":
				jb.Aligned = true
			case "rollable":
			default:
				jb.Aligned = jb.Facing == "up" || jb.Facing == "down"
			}
			jb.SelPrio = NBTInt(b.NBT["selection_priority"])
			jb.PlacePrio = NBTInt(b.NBT["placement_priority"])
			jb.Name, _ = b.NBT["name"].(string)
			jb.Target, _ = b.NBT["target"].(string)
			jb.Attachment, _ = b.NBT["attachement_type"].(string)
			if n, ok := b.NBT["name"].(string); ok && jb.Attachment == "" {
				jb.Attachment = n
			}
			jb.Pool, _ = b.NBT[tagTargetPool].(string)
			if p, ok := b.NBT["pool"].(string); ok && jb.Pool == "" {
				jb.Pool = p
			}
			jb.FinalState, _ = b.NBT["final_state"].(string)
			jt.Jigsaws = append(jt.Jigsaws, jb)
		}
	}
	v, _ := l.templates.LoadOrStore(path, jt)
	jt, _ = v.(*JigsawTemplate)
	return jt
}

// LoadAnyTemplate reads a template from its .nbt file, or else from its
// .mcstructure file.
func LoadAnyTemplate(path string) (*Template, error) { return (&Lib{}).loadAnyTemplate(path) }

// loadAnyTemplate is LoadAnyTemplate reading from the Lib's packs first.
func (l *Lib) loadAnyTemplate(path string) (*Template, error) {
	raw, err := l.readStructure(path, ".nbt")
	if err != nil {
		return l.loadMCTemplate(path)
	}
	return LoadTemplate(bytes.NewReader(raw))
}

// Piece is one placed element.
type Piece struct {
	Element  *Element
	Template *JigsawTemplate
	Pos      [3]int32
	Rotation int
	BB       Box
	Depth    int
	// ground is the piece's ground level above its bottom, for terrain
	// adjustments.
	Ground int32

	cappedOnce sync.Once
	capped     map[int]CappedRule
}

// PlacedJigsaws returns a piece's jigsaw blocks in world space, each with the
// pool its element's rules give it.
func (p *Piece) PlacedJigsaws() []JigsawBlock {
	out := make([]JigsawBlock, len(p.Template.Jigsaws))
	for i := range out {
		out[i] = p.Template.PlacedJigsaw(i, p.Pos, p.Rotation)
		out[i].Pool = applyTextRules(p.Element.Targets, out[i].Pool)
	}
	return out
}

// PlacedJigsaw is the template's jigsaw i in world space, for a piece at pos
// turned by rot.
func (t *JigsawTemplate) PlacedJigsaw(i int, pos [3]int32, rot int) JigsawBlock {
	j := t.Jigsaws[i]
	rp := RotatePos(j.Pos, rot)
	j.Pos = [3]int32{rp[0] + pos[0], rp[1] + pos[1], rp[2] + pos[2]}
	j.Facing = RotateFacing(j.Facing, rot)
	j.Top = RotateFacing(j.Top, rot)
	return j
}

// AppendJigsawOrder appends the indices of the template's jigsaws to dst, in
// their own order. An assembly shuffles these instead of the jigsaws, so a
// candidate that does not fit costs no copy of them.
func (t *JigsawTemplate) AppendJigsawOrder(dst []int32) []int32 {
	for i := range t.Jigsaws {
		dst = append(dst, int32(i))
	}
	return dst
}

// Shuffle shuffles s in place the way BDS does, drawing from r.
func Shuffle[T any](s []T, r *rand.MT) {
	for i := 1; i < len(s); i++ {
		j := int(r.Uint32() % uint32(i+1))
		if j != i {
			s[i], s[j] = s[j], s[i]
		}
	}
}

// WeightedShuffle is a pool's elements, each repeated weight times, shuffled.
func (p *Pool) WeightedShuffle(r *rand.MT) []*Element {
	out := p.Expanded()
	Shuffle(out, r)
	return out
}

// World is what a piece is placed into: an overworld chunk, or a
// Nether chunk for the structures the two dimensions share.
type World interface {
	// bounds is the world's lowest y and the y above its highest.
	Bounds() (minY, maxY int32)
	Block(x, y, z int32) uint32
	// set places a block, holding water or not, and reports whether it
	// did (the bottom bedrock is never replaced).
	Set(x, y, z int32, id uint32, water bool) bool
	Entity(be BlockEntity)
	// Mob records a mob the piece places, for the engine to spawn with the
	// chunk.
	Mob(m EntitySpawn)
}

// PlacePiece writes the blocks of a piece that fall in chunkBox into w.
func (l *Lib) PlacePiece(p *Piece, w World, chunkBox Box, height func(x, z int32) int32) {
	l.PlacePieceLoot(p, w, chunkBox, height, nil)
}

// PlacePieceLoot is PlacePiece with the random the piece draws each
// container's loot seed from, in the order the template lists its blocks and
// then its jigsaws, as BDS does. Without one (nil) a container gets the seed
// PositionSeed gives.
func (l *Lib) PlacePieceLoot(p *Piece, w World, chunkBox Box, height func(x, z int32) int32, loot *LootRandom) {
	t := p.Template.Template
	// top is the highest template layer placed. A built-in element leaves out the
	// last layer of a Bedrock template: the block at the height of a bastion mob's
	// third air block stays.
	// VERIFY: measured on the bastions' mob pieces only, the one use of it.
	top := t.Size[1] - 1
	if t.Bedrock && p.Element.Legacy {
		top--
	}
	rot := p.Rotation
	conv := l.TemplateStates(p.Template, rot)
	corners := l.StairCorners(p.Template, rot)
	var picks map[int]CappedRule
	if len(p.Element.Capped) > 0 {
		picks = l.CappedPicks(p)
	}
	// Built-in block rules draw from a random of their own, made afresh for
	// every placement from the seed of the random the piece is placed with:
	// the population seed of the chunk being decorated.
	var rr *rand.MT
	ruleSeed := l.populationSeed(chunkBox.X0>>4, chunkBox.Z0>>4)
	if p.Element.Legacy && len(p.Element.Rules) > 0 {
		rr = rand.NewMT(ruleSeed)
	}
	minY, maxY := w.Bounds()
	for bi, b := range t.jigsawsLast() {
		if b.Pos[1] > top {
			continue
		}
		rp := RotatePos(b.Pos, rot)
		x, z := rp[0]+p.Pos[0], rp[2]+p.Pos[2]
		y := rp[1] + p.Pos[1]
		if p.Element.TerrainMatching {
			y = height(x, z) - 1 + b.Pos[1]
		}
		if !chunkBox.Contains([3]int32{x, y, z}) || y < minY || y >= maxY {
			continue
		}
		st := t.Palette[b.State]
		cs := conv[b.State]
		switch st.Name {
		case blockname.Jigsaw:
			cs = l.jigsawFinal(t, b, rot)
		case blockname.StructureBlock, blockname.StructureVoid:
			// Data markers are handled by the element, not placed.
			if st.Name == blockname.StructureVoid {
				continue
			}
			// A data marker names the mob placed there (the village
			// pieces' "minecraft:villager_v2:minecraft:spawn_from_village").
			if md, _ := b.NBT["metadata"].(string); md != "" {
				if id, ev, ok := MarkerMob(applyTextRules(p.Element.Markers, md)); ok {
					w.Mob(MobAt(x, y, z, id, ev, SourceJigsaw))
				}
			}
			cs = ConvertedState{l.air, false, true}
		}
		if !cs.OK {
			continue
		}
		if c, ok := corners[bi]; ok {
			cs.ID = WithCorner(l.reg, cs.ID, c)
		}
		world := w.Block(x, y, z)
		switch {
		case len(p.Element.Rules) == 0:
		case p.Element.Legacy && st.Name == blockname.Jigsaw:
			// A jigsaw's final state is placed apart from the template's
			// blocks, its rules tested on a random of its own made from the
			// same seed.
			cs = l.applyLegacyRules(p.Element.Rules, cs, x, y, z, world, p.Pos, rand.NewMT(ruleSeed))
		case p.Element.Legacy:
			cs = l.applyLegacyRules(p.Element.Rules, cs, x, y, z, world, p.Pos, rr)
		default:
			cs = l.ApplyRules(p.Element.Rules, cs, x, y, z, world, p.Pos)
		}
		table := ""
		if cr, ok := picks[bi]; ok {
			cs, table = ConvertedState{cr.Output, false, true}, cr.Loot
		}
		// A block that can hold water keeps the water it replaces, as in
		// BDS's template placement.
		wet := cs.Water || l.IsWater(world) && l.HoldsWater(cs.ID)
		var d map[string]any
		cs.ID, d = l.TemplateEntity(cs.ID, st, b.NBT, [3]int32{x, y, z})
		if !w.Set(x, y, z, cs.ID, wet) {
			continue
		}
		if d != nil {
			be := TemplateBlockEntity([3]int32{x, y, z}, d)
			lt := table
			if lt == "" {
				lt = TemplateLootTable(b.NBT)
			}
			switch {
			case lt != "":
				be.LootTable = lt
				d[nbtkey.LootTable] = lt
				d[nbtkey.LootTableSeed] = l.containerLootSeed(p, loot, x, y, z)
			case loot != nil && drawsLootSeed(d, p.Element.Legacy):
				// A container without a table draws a seed all the same.
				l.containerLootSeed(p, loot, x, y, z)
			}
			TemplateSpawnerConfigs(b.NBT, d)
			TemplateVaultConfig(b.NBT, d)
			w.Entity(be)
		}
	}
	for _, e := range t.Entities {
		if m, ok := templateEntity(e, p, rot); ok && chunkBox.Contains([3]int32{int32(math.Floor(m.X)), int32(math.Floor(m.Y)), int32(math.Floor(m.Z))}) {
			w.Mob(m)
		}
	}
}

// templateEntity is what a template entity places: a cushion or, from a Bedrock template (the
// bastions' piglins and hoglins), the saved mob with all it was saved with. ok is false for any
// other entity: BDS's placement of those is not checked.
func templateEntity(e TemplateEntity, p *Piece, rot int) (EntitySpawn, bool) {
	at := p.turned(e.Pos, rot)
	out := EntitySpawn{
		X: at[0], Y: at[1], Z: at[2], Persistent: true, Source: SourceJigsaw,
	}
	turn, ok := floatList(e.NBT[nbtkey.Rotation], 2)
	if ok {
		out.Yaw, out.Pitch = turnYaw(float32(turn[0]), rot), float32(turn[1])
	}
	if id, _ := e.NBT["id"].(string); id == entityname.Cushion {
		color, _ := e.NBT["color"].(string)
		out.Identifier, out.Variant = id, lastColor-int32(colorIndex(color))
		return out, true
	}
	out.Identifier, _ = e.NBT[nbtkey.Identifier].(string)
	if out.Identifier == "" {
		return EntitySpawn{}, false
	}
	out.NBT = maps.Clone(e.NBT)
	out.NBT[nbtkey.Pos] = saveFloats(at[:]...)
	out.NBT[nbtkey.Rotation] = saveFloats(float64(out.Yaw), float64(out.Pitch))
	if home, ok := floatList(e.NBT[nbtkey.HomePos], len(at)); ok {
		// The home turns as a position and is only then floored, as BDS.
		for i := range home {
			home[i] -= e.Origin[i]
		}
		h := p.turned([3]float64(home), rot)
		for i := range h {
			h[i] = math.Floor(h[i])
		}
		out.NBT[nbtkey.HomePos] = saveFloats(h[:]...)
	}
	return out, true
}

// turned is the place in the world of a spot of the piece's template, turned with the piece:
// in the block that spot's block turns to, at the same spot inside it.
func (p *Piece) turned(at [3]float64, rot int) [3]float64 {
	var b [3]int32
	for i := range b {
		b[i] = int32(math.Floor(at[i]))
	}
	fx, fy, fz := at[0]-float64(b[0]), at[1]-float64(b[1]), at[2]-float64(b[2])
	switch rot & 3 {
	case 1:
		fx, fz = 1-fz, fx
	case 2:
		fx, fz = 1-fx, 1-fz
	case 3:
		fx, fz = fz, 1-fx
	}
	b = RotatePos(b, rot)
	return [3]float64{float64(b[0]+p.Pos[0]) + fx, float64(b[1]+p.Pos[1]) + fy, float64(b[2]+p.Pos[2]) + fz}
}

// turnYaw is a yaw turned a quarter turn per quarter turn of the piece, in [-180, 180).
func turnYaw(yaw float32, rot int) float32 {
	yaw += float32(rot&3) * quarterTurnDegrees
	for yaw >= halfTurnDegrees {
		yaw -= 2 * halfTurnDegrees
	}
	return yaw
}

// saveFloats is an NBT list of floats.
func saveFloats(v ...float64) []any {
	out := make([]any, len(v))
	for i, f := range v {
		out[i] = float32(f)
	}
	return out
}

// quarterTurnDegrees and halfTurnDegrees are a quarter and half turn of an
// entity's yaw, in degrees.
const (
	quarterTurnDegrees = 90
	halfTurnDegrees    = 180
)

// The keys of a template trial spawner's config names.
const (
	// trialNormalConfig names the config a trial spawner runs normally.
	trialNormalConfig = "normal_config"
	// trialOminousConfig names the config it runs while ominous.
	trialOminousConfig = "ominous_config"
)

// TemplateSpawnerConfigs copies the config names a template trial spawner's NBT
// gives ("minecraft:trial_chamber/melee/zombie/normal") into the placed block
// entity's data d, as strings: the engine turns a name into the config it
// stands for when it loads the spawner. Other blocks' NBT has no such names.
func TemplateSpawnerConfigs(nbt, d map[string]any) {
	for _, k := range [...]string{trialNormalConfig, trialOminousConfig} {
		if v, ok := nbt[k].(string); ok && v != "" {
			d[k] = v
		}
	}
}

// The keys of a template vault's config.
const (
	// vaultConfig is the compound holding a vault's key item and loot table.
	vaultConfig = "config"
	// vaultKeyItem is the config's key item: {id, count} in a template.
	vaultKeyItem = "key_item"
	// vaultLootTable is the config's loot table, a template names it as
	// "minecraft:chests/trial_chambers/reward".
	vaultLootTable = "loot_table"
	// templateItemID and templateItemCount are a template item's name and count.
	templateItemID    = "id"
	templateItemCount = "count"
)

// TemplateVaultConfig copies the config a template vault's NBT gives (its key
// item and reward loot table) into the placed block entity's data d, the key
// item as a saved Bedrock item ({Name, Count, Damage}) and the loot table as a
// Bedrock path ("loot_tables/chests/trial_chambers/reward.json"). Other
// blocks' NBT has no config compound.
func TemplateVaultConfig(nbt, d map[string]any) {
	c, ok := nbt[vaultConfig].(map[string]any)
	if !ok {
		return
	}
	out := map[string]any{}
	if k, ok := c[vaultKeyItem].(map[string]any); ok {
		if id, ok := k[templateItemID].(string); ok && id != "" {
			count := uint8(1)
			switch n := k[templateItemCount].(type) {
			case int32:
				count = uint8(min(max(n, 1), 255)) //nolint:gosec // clamped to a stack count
			case uint8:
				count = max(n, 1)
			}
			out[vaultKeyItem] = map[string]any{nbtkey.Name: id, nbtkey.Count: count, nbtkey.Damage: int16(0)}
		}
	}
	if lt := TemplateLootTable(map[string]any{nbtkey.LootTable: c[vaultLootTable]}); lt != "" {
		out[vaultLootTable] = lt
	}
	if len(out) > 0 {
		d[vaultConfig] = out
	}
}

// TemplateLootTable is the loot table a template block's NBT names, as a
// Bedrock path: Java's "minecraft:chests/ruined_portal" is
// "loot_tables/chests/ruined_portal.json". Empty when it names none.
func TemplateLootTable(nbt map[string]any) string {
	lt, _ := nbt[nbtkey.LootTable].(string)
	if lt == "" {
		return ""
	}
	return "loot_tables/" + strings.TrimPrefix(lt, "minecraft:") + ".json"
}

// TemplateStates returns a template's palette turned rot quarter turns and
// converted to Bedrock states, converting it once.
func (l *Lib) TemplateStates(jt *JigsawTemplate, rot int) []ConvertedState {
	return l.TemplateStatesMirror(jt, rot, MirrorNone)
}

// TemplateStatesMirror is templateStates with the palette first mirrored
// (mirrorZ or mirrorX).
func (l *Lib) TemplateStatesMirror(jt *JigsawTemplate, rot int, mirror uint8) []ConvertedState {
	k := rot&3 + quarterTurns*int(min(mirror, MirrorX))
	jt.once[k].Do(func() {
		conv := make([]ConvertedState, len(jt.Template.Palette))
		for i, st := range jt.Template.Palette {
			st.Props = l.ownFacing(st, copperFacing(st.Name, st.Props))
			switch mirror {
			case MirrorZ:
				st.Props = mirrorPropsZ(st.Props)
			case MirrorX:
				st.Props = mirrorPropsX(st.Props)
			}
			st.Props = RotateProps(st.Props, rot)
			id, w, ok := l.ConvertJavaState(st)
			conv[i] = ConvertedState{id, w, ok}
		}
		jt.conv[k] = conv
	})
	return jt.conv[k]
}

// copperFacing returns the properties a template's copper door or trapdoor is
// converted with, before the piece turns; p for every other block. BDS has no
// rule of its own for the two, so their facing goes through the numbering most
// blocks share (south, west, north, east), and the converted block turns with
// the piece. A trapdoor numbers its sides east, west, south, north, so most
// of them hang on another side than the template says. An upper door half has
// no facing of its own: it starts at the default, south, and turns too.
func copperFacing(name string, p map[string]string) map[string]string {
	var facing string
	switch {
	case strings.HasSuffix(name, "copper_trapdoor"):
		facing = map[string]string{"south": "east", "west": "west", "north": "south", "east": "north"}[p[javaFacingProp]]
	case isCopperDoor(name) && p["half"] == "upper":
		facing = "south"
	}
	if facing == "" {
		return p
	}
	p = maps.Clone(p)
	p[javaFacingProp] = facing
	return p
}

// ownFacing returns the properties a template's block is converted with, given
// the ones it has so far. A block the template names no facing for, such as a
// pumpkin or a campfire, starts at the default of the converted block and
// turns with the piece (matches BDS).
func (l *Lib) ownFacing(st TemplateState, p map[string]string) map[string]string {
	if p[javaFacingProp] != "" {
		return p
	}
	id, _, ok := l.ConvertJavaState(st)
	if !ok {
		return p
	}
	def, _ := l.reg.State(id)
	facing, ok := def.Props[statename.CardinalDirection].(string)
	if !ok {
		return p
	}
	return withJavaProp(p, javaFacingProp, facing)
}

// javaFacingProp is the property of a Java state that names the side a block
// faces.
const javaFacingProp = "facing"

// isCopperDoor reports whether a block is a copper door, waxed or not.
func isCopperDoor(name string) bool { return strings.HasSuffix(name, "copper_door") }

// jigsawsLast yields the template's blocks with their index in the order BDS
// places them: the jigsaws' final states after all other blocks.
func (t *Template) jigsawsLast() iter.Seq2[int, TemplateBlock] {
	return func(yield func(int, TemplateBlock) bool) {
		for _, jigsaws := range [...]bool{false, true} {
			for i, b := range t.Blocks {
				if (t.Palette[b.State].Name == blockname.Jigsaw) == jigsaws && !yield(i, b) {
					return
				}
			}
		}
	}
}

// jigsawFinal is the block jigsaw block b of template t turned rot places:
// its final state.
func (l *Lib) jigsawFinal(t *Template, b TemplateBlock, rot int) ConvertedState {
	fs, _ := b.NBT["final_state"].(string)
	if !t.Bedrock {
		return l.ParseFinalState(fs, rot)
	}
	// A name that is no Bedrock block places air, as the bastion's mob
	// jigsaws' "minecraft:blackstone_bricks" does.
	id, ok := LookupState(l.reg, fs)
	if !ok {
		id = l.air
	}
	return ConvertedState{id, false, true}
}

// ParseFinalState converts a jigsaw block's final_state ("minecraft:x[a=b]"),
// turned rot with its piece.
func (l *Lib) ParseFinalState(s string, rot int) ConvertedState {
	if s == "" {
		return ConvertedState{l.air, false, true}
	}
	st := TemplateState{Name: s}
	if i := strings.IndexByte(s, '['); i >= 0 && strings.HasSuffix(s, "]") {
		st.Name = s[:i]
		st.Props = map[string]string{}
		for _, kv := range strings.Split(s[i+1:len(s)-1], ",") {
			if k, v, ok := strings.Cut(kv, "="); ok {
				st.Props[k] = v
			}
		}
	}
	st.Props = RotateProps(l.ownFacing(st, st.Props), rot)
	id, w, ok := l.ConvertJavaState(st)
	return ConvertedState{id, w, ok}
}

// RotateProps rotates the direction properties of a Java state.
func RotateProps(p map[string]string, rot int) map[string]string {
	if rot == 0 || len(p) == 0 {
		return p
	}
	out := make(map[string]string, len(p))
	for k, v := range p {
		out[k] = v
	}
	if f, ok := p[javaFacingProp]; ok {
		out[javaFacingProp] = RotateFacing(f, rot)
		// Older floor and ceiling levers name their axis.
		switch f {
		case "up_x", "up_z", "down_x", "down_z":
			if rot&1 == 1 {
				out[javaFacingProp] = map[string]string{"up_x": "up_z", "up_z": "up_x", "down_x": "down_z", "down_z": "down_x"}[f]
			}
		}
	}
	if a, ok := p["axis"]; ok && rot&1 == 1 {
		switch a {
		case "x":
			out["axis"] = "z"
		case "z":
			out["axis"] = "x"
		}
	}
	if r, ok := p["rotation"]; ok {
		var n int
		if _, err := fmt.Sscan(r, &n); err == nil {
			out["rotation"] = fmt.Sprint((n + rot*stepsPerQuarter) & rotationMask)
		}
	}
	// Fence and pane connections.
	if rot != 0 {
		sides := [4]string{p["north"], p["east"], p["south"], p["west"]}
		if sides != [4]string{} {
			for i, h := range Horizontal() {
				if v := sides[(i-rot+quarterTurns)&3]; v != "" {
					out[h] = v
				}
			}
		}
	}
	return out
}

// PositionSeed mixes the world seed and a block position into a seed for a
// container's loot (the game rolls the table with it when it is opened).
func PositionSeed(seed int64, x, y, z int32) uint32 {
	h := uint64(seed) ^ uint64(uint32(x))*seedMulX ^ uint64(uint32(y))*seedMulY ^ uint64(uint32(z))*seedMulZ
	h ^= h >> seedShiftA
	h *= seedMix
	h ^= h >> seedShiftB
	return uint32(h)
}

// The PositionSeed hash: odd 64-bit multipliers per axis (the golden ratio
// and xxHash64's primes), then a SplitMix64-style finish, so neighbouring
// containers get unrelated seeds.
const (
	seedMulX   = 0x9E3779B97F4A7C15
	seedMulY   = 0xC2B2AE3D27D4EB4F
	seedMulZ   = 0x165667B19E3779F9
	seedMix    = 0xBF58476D1CE4E5B9
	seedShiftA = 31
	seedShiftB = 29
)

// LoadLiquidHolders reads the blocks that can hold a liquid source
// (helix-data's liquid_holders table, read from BDS).
func LoadLiquidHolders() (map[string]bool, error) {
	names, err := blocktable.LiquidHolders()
	if err != nil {
		return nil, fmt.Errorf("worldgen: read liquid holders: %w", err)
	}
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m, nil
}

// StateAt returns the palette index of the template's block at a template
// position, indexing the blocks once.
func (jt *JigsawTemplate) StateAt(pos [3]int32) (int, bool) {
	jt.atOnce.Do(func() {
		jt.at = make(map[[3]int32]int, len(jt.Template.Blocks))
		for _, tb := range jt.Template.Blocks {
			jt.at[tb.Pos] = int(tb.State)
		}
	})
	st, ok := jt.at[pos]
	return st, ok
}
