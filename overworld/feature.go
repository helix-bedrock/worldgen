package overworld

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/feature"
	"github.com/helix-bedrock/worldgen/internal/packed"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// Feature rules (behavior pack feature_rules/*.json) decide where features
// are placed after the terrain is built. The rules and the features they
// place are Mojang's data; this file is the runtime that reads them, written
// from BDS 1.26.52's decorate step.
//
// Per chunk BDS seeds a population seed from the level seed and the chunk
// position. Every rule then gets its own Mersenne Twister seeded from that
// seed and the hash of the rule's name, so rules do not disturb each other's
// randomness: a missing feature type does not shift the others.

// passOrder is the order BDS runs placement passes in.
func passOrder() [passCount]string {
	return [passCount]string{
		"first_pass", "underground_pass", "after_underground_pass", "before_surface_pass",
		"surface_pass", "after_surface_pass", "before_sky_pass", "sky_pass", "after_sky_pass", "final_pass",
	}
}

// passCount is the number of placement passes.
const passCount = 10

// placer is a feature type the runtime can place.
type placer interface {
	// place puts the feature at a position and reports where it ended (for
	// sequence features) and whether anything was placed.
	place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool)
}

type blockPos [3]int32

type distKind uint8

const (
	distConstant distKind = iota
	distUniform
	distGaussian
	distInverseGaussian
	distFixedGrid
	distJitteredGrid
	distTriangle
	// distHeightmap is query.heightmap(variable.worldx, variable.worldz).
	distHeightmap
	// distAboveTopSolid is query.above_top_solid(variable.worldx,
	// variable.worldz).
	distAboveTopSolid
	// distMolang is any other Molang expression (axis.expr), such as the
	// mangrove swamp's math.max(query.above_top_solid(...),
	// query.heightmap(...) - 4) or the eyeblossoms' math.random(-8, 8). Its
	// value is an offset from the chunk's corner, and from 0 for y.
	distMolang
)

// molang reports whether BDS evaluates the axis as Molang. A rule with any
// Molang axis takes BDS's slow path, which also stores each coordinate in
// variable.worldx/y/z as it goes.
func (a axis) molang() bool {
	return a.kind == distHeightmap || a.kind == distAboveTopSolid || a.kind == distMolang
}

// axis is one coordinate of a feature rule's distribution.
type axis struct {
	// kind is how the coordinate is drawn or computed.
	kind distKind
	// min and max are the distribution's extent ([min, max) for uniform),
	// or the value of a constant axis.
	min, max int32
	// expr is the expression of a distMolang axis, src its source text.
	expr molang
	src  string
}

// featureRule is one feature_rules file resolved against the features.
type featureRule struct {
	id      string
	hash    uint32
	pass    int
	feature placer
	// iterations is fixed; rules whose iteration count is Molang the
	// runtime cannot evaluate yet are not loaded.
	iterations int32
	// iterMolang, when set, computes the iterations per chunk.
	iterMolang molang
	// drawOnly rules have a feature the runtime does not build yet, or are
	// disabled: they only evaluate iterMolang, for its math.random draws.
	drawOnly bool
	// forceN makes iterations replace the Molang count after it is
	// evaluated (Config SetIterations).
	forceN bool
	// off marks a rule Config disabled.
	off bool
	// scatter chance: either a fraction num/den, or a percent.
	num, den int32
	percent  float32
	order    [3]int // axis indices in evaluation order (0 x, 1 y, 2 z)
	axes     [3]scatterAxis
}

// coordinateOrders maps coordinate_eval_order to the axis order. BDS's enum
// is xyz, xzy, yxz, yzx, zxy, zyx.
func coordinateOrders(name string) ([3]int, bool) {
	switch name {
	case "xyz":
		return [3]int{0, 1, 2}, true
	case "xzy":
		return [3]int{0, 2, 1}, true
	case "yxz":
		return [3]int{1, 0, 2}, true
	case "yzx":
		return [3]int{1, 2, 0}, true
	case "zxy":
		return [3]int{2, 0, 1}, true
	case "zyx":
		return [3]int{2, 1, 0}, true
	}
	return [3]int{}, false
}

// defaultOrder is the order used when a rule gives no coordinate_eval_order:
// xzy, so y can depend on the x and z just drawn. Checked against BDS
// chunks: with xyz, plains grass and sand discs land elsewhere.
func defaultOrder() [3]int {
	return [3]int{0, 2, 1}
}

// featureRules are all loaded rules, attached to biomes.
type featureRules struct {
	// byBiome[id][pass] lists a biome's rules for a pass in load order.
	byBiome [][][]*featureRule
	// byID holds every loaded rule by identifier, and order their
	// identifiers in load order.
	byID  map[string]*featureRule
	order []string
	// read are the identifiers of every rule read, loaded or not.
	read []string
}

type rawRule struct {
	Rules struct {
		Description struct {
			Identifier    string `json:"identifier"`
			PlacesFeature string `json:"places_feature"`
		} `json:"description"`
		Conditions struct {
			Pass   string          `json:"placement_pass"`
			Filter json.RawMessage `json:"minecraft:biome_filter"`
		} `json:"conditions"`
		Distribution struct {
			Iterations json.RawMessage `json:"iterations"`
			Scatter    json.RawMessage `json:"scatter_chance"`
			Order      string          `json:"coordinate_eval_order"`
			X, Y, Z    json.RawMessage
		} `json:"distribution"`
	} `json:"minecraft:feature_rules"`
}

func ruleHash(s string) uint32 { return feature.RuleHash(s) }

func ruleSeed(pop, hash uint32) uint32 { return feature.RuleSeed(pop, hash) }

func filterAccepts(raw json.RawMessage, tags []string) (bool, error) {
	return feature.FilterAccepts(raw, tags)
}

// readRules reads the rules under dir, in file name order, and then each
// pack's feature_rules folder: a pack rule with a rule's identifier takes
// its place, other pack rules go at the end.
func readRules(fsys fs.FS, dir string, packs []fs.FS) ([]rawRule, error) {
	var out []rawRule
	index := map[string]int{}
	read := func(src fs.FS, dir string) error {
		files, err := fs.Glob(src, path.Join(dir, "*.json"))
		if err != nil {
			return fmt.Errorf("worldgen: list feature rules: %w", err)
		}
		slices.Sort(files)
		for _, f := range files {
			data, err := fs.ReadFile(src, f)
			if err != nil {
				return fmt.Errorf("worldgen: read %s: %w", f, err)
			}
			var raw rawRule
			if err := json.Unmarshal(stripComments(data), &raw); err != nil {
				return fmt.Errorf("worldgen: decode %s: %w", f, err)
			}
			id := raw.Rules.Description.Identifier
			if i, ok := index[id]; ok {
				out[i] = raw
				continue
			}
			index[id] = len(out)
			out = append(out, raw)
		}
		return nil
	}
	if err := read(fsys, dir); err != nil {
		return nil, err
	}
	for _, p := range packs {
		if err := read(p, "feature_rules"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// loadFeatureRules reads every rule under dir and in the packs, and
// attaches it to the biomes its filter accepts. Rules whose feature type is
// not implemented are left out.
func (o *Overworld) loadFeatureRules(fsys fs.FS, dir string, packs []fs.FS, defs map[string]*biome.Def, biomeIDs map[string]uint32, features *featureSet) error {
	raws, err := readRules(fsys, dir, packs)
	if err != nil {
		return err
	}
	var maxID uint32
	for _, id := range biomeIDs {
		maxID = max(maxID, id)
	}
	fr := &featureRules{byBiome: make([][][]*featureRule, maxID+1), byID: map[string]*featureRule{}}
	passNames := passOrder()
	for _, raw := range raws {
		r := raw.Rules
		pass := slices.Index(passNames[:], r.Conditions.Pass)
		if pass < 0 {
			continue
		}
		feat, known := features.get(r.Description.PlacesFeature)
		rule := &featureRule{id: r.Description.Identifier, hash: ruleHash(r.Description.Identifier), pass: pass, feature: feat, order: defaultOrder()}
		if it, ok := constInt(r.Distribution.Iterations); ok {
			if it <= 0 || !known {
				continue
			}
			rule.iterations = it
		} else {
			var src string
			if json.Unmarshal(r.Distribution.Iterations, &src) != nil {
				continue
			}
			m, err := parseMolang(src)
			if err != nil {
				continue
			}
			rule.iterMolang = m
			// A rule whose feature is not built yet still evaluates its
			// iterations in BDS, and math.random there draws from the
			// population random the later rules share; keep it to draw.
			rule.drawOnly = !known
		}
		if len(r.Distribution.Scatter) > 0 {
			var frac rawScatterFraction
			if json.Unmarshal(r.Distribution.Scatter, &frac) == nil {
				if !frac.valid() {
					continue
				}
				rule.num, rule.den = frac.Numerator, frac.Denominator
			} else if v, ok := constFloat(r.Distribution.Scatter); ok {
				rule.percent = v
			} else {
				var src string
				if json.Unmarshal(r.Distribution.Scatter, &src) != nil {
					continue
				}
				m, err := parseMolang(src)
				if err != nil {
					continue
				}
				// Only the world's legacy flag and constants appear here.
				rule.percent = m.eval(&molangEnv{})
			}
		} else {
			rule.percent = 100
		}
		if r.Distribution.Order != "" {
			var ok bool
			rule.order, ok = coordinateOrders(r.Distribution.Order)
			if !ok {
				continue
			}
		}
		good := true
		for i, a := range []json.RawMessage{r.Distribution.X, r.Distribution.Y, r.Distribution.Z} {
			var ok bool
			if rule.axes[i], ok = parseScatterAxis(a, true); !ok {
				good = false
			}
		}
		if !good {
			continue
		}
		for name, id := range biomeIDs {
			d, ok := defs[name]
			if !ok {
				continue
			}
			// A rule without a biome filter runs in every biome: BDS puts
			// overworld_underwater_magma_feature's magma in plains caves
			// and warm oceans alike.
			ok = len(r.Conditions.Filter) == 0
			if !ok {
				var err error
				if ok, err = filterAccepts(r.Conditions.Filter, d.Tags); err != nil {
					return fmt.Errorf("worldgen: rule %s: %w", rule.id, err)
				}
			}
			if ok {
				if fr.byBiome[id] == nil {
					fr.byBiome[id] = make([][]*featureRule, passCount)
				}
				fr.byBiome[id][pass] = append(fr.byBiome[id][pass], rule)
			}
		}
		fr.byID[rule.id] = rule
		fr.order = append(fr.order, rule.id)
	}
	for _, raw := range raws {
		fr.read = append(fr.read, raw.Rules.Description.Identifier)
	}
	// Within a pass, rules run in BDS's order (helix-data's worldgen.json):
	// where two ore blobs overlap, the later rule's block wins. Rules the
	// file does not list (add-on packs) keep file name order after them.
	if err := sortRules(fr); err != nil {
		return err
	}
	o.rules = fr
	return nil
}

// sortRules orders every biome's rules in each pass in BDS's order.
func sortRules(fr *featureRules) error {
	order, err := feature.LoadRuleOrder()
	if err != nil {
		return err
	}
	for _, passes := range fr.byBiome {
		for _, rules := range passes {
			slices.SortStableFunc(rules, func(a, b *featureRule) int { return order.Rank(a.id) - order.Rank(b.id) })
		}
	}
	return nil
}

func constFloat(raw json.RawMessage) (float32, bool) {
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return float32(f), true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 32); err == nil {
			return float32(f), true
		}
	}
	return 0, false
}

// constInt reads a number or a numeric Molang string, rounded as BDS does.
func constInt(raw json.RawMessage) (int32, bool) {
	f, ok := constFloat(raw)
	if !ok {
		return 0, false
	}
	return int32(math.Round(float64(f))), true
}

// rawAxisDistribution is the object form of a distribution axis.
type rawAxisDistribution struct {
	Distribution string            `json:"distribution"`
	Extent       []json.RawMessage `json:"extent"`
}

// parseAxis reads one distribution axis. expr allows any other Molang
// expression (distMolang), as the axes of a feature rule do (the eyeblossoms
// have x and z of math.random(-8, 8)).
func parseAxis(raw json.RawMessage, expr bool) (axis, bool) {
	if v, ok := constInt(raw); ok {
		return axis{kind: distConstant, min: v, max: v}, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch strings.ReplaceAll(s, " ", "") {
		case "query.heightmap(variable.worldx,variable.worldz)":
			return axis{kind: distHeightmap}, true
		case "query.above_top_solid(variable.worldx,variable.worldz)":
			return axis{kind: distAboveTopSolid}, true
		}
		if expr {
			if m, err := parseMolang(s); err == nil {
				return axis{kind: distMolang, expr: m, src: s}, true
			}
		}
	}
	var a rawAxisDistribution
	if json.Unmarshal(raw, &a) != nil || len(a.Extent) != 2 {
		return axis{}, false
	}
	lo, ok1 := constInt(a.Extent[0])
	hi, ok2 := constInt(a.Extent[1])
	if !ok1 || !ok2 {
		return axis{}, false
	}
	k := map[string]distKind{
		"uniform": distUniform, "gaussian": distGaussian, "inverse_gaussian": distInverseGaussian,
		"triangle": distTriangle,
	}
	kind, ok := k[a.Distribution]
	if !ok {
		// Grids count the tries: parseScatterAxis reads them.
		return axis{}, false
	}
	return axis{kind: kind, min: lo, max: hi}, true
}

// populationSeed is BDS's per-chunk feature seed: a Mersenne
// Twister seeded with the level seed gives two odd multipliers, combined
// with the chunk position and XORed with the seed again. nextInt() is the
// raw output shifted right by one.
func populationSeed(levelSeed int64, chunkX, chunkZ int32) uint32 {
	s := uint32(levelSeed)
	m := rand.NewMT(s)
	a := m.Uint32()>>1 | 1
	b := m.Uint32()>>1 | 1
	return (b*uint32(chunkZ) + a*uint32(chunkX)) ^ s
}

// sample draws one axis value.
func (a axis) sample(r *rand.MT) int32 {
	switch a.kind {
	case distUniform:
		if a.max <= a.min {
			return a.min
		}
		return a.min + r.IntN(a.max-a.min)
	case distTriangle:
		d := a.max - a.min
		return a.min + r.IntN(d/2+1) + r.IntN(d-d/2+1)
	case distGaussian:
		h := uint32((a.max - a.min) / 2)
		mid := a.min + int32(h)
		if a.max-a.min+1 < 3 || h == 0 {
			return mid
		}
		return mid + int32(r.Uint32()%h) - int32(r.Uint32()%h)
	case distInverseGaussian:
		h := uint32((a.max - a.min) / 2)
		d := int32(0)
		if h > 0 {
			d = int32(r.Uint32() % h)
			d -= int32(r.Uint32() % h)
		}
		switch {
		case d < 0:
			return a.min - d
		case d > 0:
			return a.max - d
		}
		if r.Uint32()&1 != 0 {
			return a.max
		}
		return a.min
	}
	return a.min
}

// featureWorld is the block view one origin chunk's features place into.
// They see the terrain, what the origins of earlier phases placed (see
// originPhase) and their own placements (overlay). As in BDS a feature finds
// what its neighbours placed first, but the order is fixed: BDS's follows the
// players, which would make a seed's world depend on how it was explored. A
// feature reaching over a chunk border still makes the same decisions
// whichever chunk is being built, and an origin's placements can be computed
// once and applied to each chunk they reach.
type featureWorld struct {
	o         *Overworld
	ox, oz    int32 // the origin chunk
	slots     [16]writeList
	entities  [16][]structure.BlockEntity // block entities placed, by slot as slots
	ticks     [16][]Tick                  // pending block ticks, by slot as slots
	wet       [16][]uint32                // Chunk indices made waterlogged, by slot as slots
	neighbour func(cx, cz int32) *PackedChunk
	lastX     int32
	lastZ     int32
	lastChunk *PackedChunk
	// pop is the current origin's rule random: a population random
	// seeded fresh for the rule loop, which math.random in the rules'
	// Molang draws from (see decorateFrom).
	pop *rand.MT
	// origin is variable.originx/y/z of the rule Molang: the chunk origin
	// (y 0) at the start of each biome and pass, then the position of the
	// last scatter feature placed, which BDS writes into the same Molang
	// variables and never restores (see scatterFeature.place).
	origin [3]int32
	// biomeSource reports whether a scatter feature has been placed in the
	// current biome and pass. BDS's rule Molang environment starts without
	// the block source its biome-tag queries read; a scatter's place sets it
	// only after copying the environment for its own expressions, so the
	// first scatter of each biome and pass sees every query.has_biome_tag
	// as false (and a chance built from them as 0, drawing nothing).
	biomeSource bool
	// shuffle stands for the thread-local random BDS seeds from the OS for
	// multiface direction shuffles; it is seeded per origin so output stays
	// reproducible (see shuffleRandom).
	shuffle   rand.MT
	shuffleOK bool
	// featSeed is the seed of the current rule's feature random; template
	// features seed their integrity random with it.
	featSeed uint32

	// overlay holds the current origin's placements, one array per chunk
	// column they touch (a map lookup per block read was most of the
	// decoration time).
	overlay  map[[2]int32]*overlayChunk
	lastOvX  int32
	lastOvZ  int32
	lastOv   *overlayChunk
	lastOvOK bool
	// stages counts the open stages (see stage), staged what their writes
	// replaced.
	stages int
	staged []stagedWrite
	// trace, for Explain, records the writes to one position.
	trace *featureTrace
	// live, set by PlaceFeature, is the running world read in place of the
	// generated chunks; placed collects what is written into it.
	live   LiveWorld
	placed Placed
}

// featureTrace records what an origin's features write to one position.
type featureTrace struct {
	pos    [3]int32
	step   string
	writes []Explanation
}

// overlayChunk holds one origin's placements in one chunk column: set has a
// bit per block that was placed, blocks the placed states.
type overlayChunk struct {
	// set has a bit per Chunk index this origin wrote.
	set [16 * 16 * Height / 64]uint64
	// water has a bit per written Chunk index whose block also holds source
	// water in its second layer (waterlogged).
	water [16 * 16 * Height / 64]uint64
	// blocks holds the state written at each set index.
	blocks [16 * 16 * Height]uint32
}

// overlayAt returns the overlay of a chunk column, creating it if create is
// set; otherwise it is nil when this origin placed nothing there.
func (w *featureWorld) overlayAt(cx, cz int32, create bool) *overlayChunk {
	if w.lastOvOK && cx == w.lastOvX && cz == w.lastOvZ && (w.lastOv != nil || !create) {
		return w.lastOv
	}
	oc := w.overlay[[2]int32{cx, cz}]
	if oc == nil && create {
		oc, _ = w.o.overlays.Get().(*overlayChunk)
		if oc == nil {
			oc = new(overlayChunk)
		}
		w.overlay[[2]int32{cx, cz}] = oc
	}
	w.lastOvX, w.lastOvZ, w.lastOv, w.lastOvOK = cx, cz, oc, true
	return oc
}

// release returns the overlay arrays to the pool.
func (w *featureWorld) release() {
	for k, oc := range w.overlay {
		clear(oc.set[:])
		clear(oc.water[:])
		w.o.overlays.Put(oc)
		delete(w.overlay, k)
	}
	w.lastOv, w.lastOvOK = nil, false
}

// chunk returns the undecorated chunk holding a column, nil outside the view
// (see inView): height maps, biomes and light end there just as blocks do.
func (w *featureWorld) chunk(x, z int32) *PackedChunk {
	cx, cz := x>>4, z>>4
	if w.lastChunk != nil && cx == w.lastX && cz == w.lastZ {
		return w.lastChunk
	}
	if w.neighbour == nil || !w.inView(x, z) {
		return nil
	}
	c := w.neighbour(cx, cz)
	w.lastX, w.lastZ, w.lastChunk = cx, cz, c
	return c
}

// inView reports whether column (x, z) is in the 3x3 chunks around the
// origin: BDS decorates a chunk through a view of only those, so reads past
// them find nothing and writes are dropped. A live world has no such limit.
func (w *featureWorld) inView(x, z int32) bool {
	if w.live != nil {
		return true
	}
	return uint32(x>>4-w.ox+1) < 3 && uint32(z>>4-w.oz+1) < 3
}

// block returns the block at a world position; ok is false outside the
// world height or when the chunk is not available.
func (w *featureWorld) block(x, y, z int32) (uint32, bool) {
	if y < MinY || y >= MaxY {
		return 0, false
	}
	if !w.inView(x, z) {
		return 0, false
	}
	i := int(y-MinY)<<8 | int(z&15)<<4 | int(x&15)
	if oc := w.overlayAt(x>>4, z>>4, false); oc != nil && oc.set[i>>6]&(1<<(i&63)) != 0 {
		return oc.blocks[i], true
	}
	if w.live != nil {
		return w.live.Block(x, y, z)
	}
	c := w.chunk(x, z)
	if c == nil {
		return 0, false
	}
	return c.at(i), true
}

// wetAt reports whether the block at a world position also holds source water
// in its second layer. A live world reports none.
func (w *featureWorld) wetAt(x, y, z int32) bool {
	if y < MinY || y >= MaxY || !w.inView(x, z) {
		return false
	}
	i := int(y-MinY)<<8 | int(z&15)<<4 | int(x&15)
	if oc := w.overlayAt(x>>4, z>>4, false); oc != nil && oc.set[i>>6]&(1<<(i&63)) != 0 {
		return oc.water[i>>6]&(1<<(i&63)) != 0
	}
	if w.live != nil {
		return false
	}
	c := w.chunk(x, z)
	return c != nil && c.water.has(i)
}

// emptyOrWaterAt reports whether the block at a world position is air or
// water in either block layer: a water-material block, or one holding water
// in its second layer, as BDS's speleothem features test.
func (w *featureWorld) emptyOrWaterAt(x, y, z int32) bool {
	b, _ := w.block(x, y, z)
	return b == w.o.ids.air || w.o.waterMaterial(b) || w.wetAt(x, y, z)
}

// shuffleRandom returns the current origin's stand-in for BDS's
// thread-local random.
func (w *featureWorld) shuffleRandom() *rand.MT {
	if !w.shuffleOK {
		w.shuffle.Seed(populationSeed(w.o.seed, w.ox, w.oz) ^ 0x9E3779B9)
		w.shuffleOK = true
	}
	return &w.shuffle
}

// set places a block for the current origin, and into the target chunk if
// it is inside it.
func (w *featureWorld) set(x, y, z int32, b uint32) {
	if y < MinY || y >= MaxY {
		return
	}
	if !w.inView(x, z) {
		return
	}
	cur, ok := w.block(x, y, z)
	if ok && w.o.floorBedrock(cur, y) {
		return
	}
	// Like BDS, a block that can hold water keeps the water it replaces
	// (a source block, or the second layer of a waterlogged block) in its
	// second layer.
	wet := ok && w.o.holdsWater(b) && (cur == w.o.ids.water || w.wetAt(x, y, z))
	if w.trace != nil && w.trace.pos == [3]int32{x, y, z} {
		w.trace.writes = append(w.trace.writes, Explanation{Step: w.trace.step, Block: w.o.blockName(b)})
	}
	if w.live != nil {
		w.placed.Blocks = append(w.placed.Blocks, PlacedBlock{X: x, Y: y, Z: z, Block: b})
	}
	oi := int(y-MinY)<<8 | int(z&15)<<4 | int(x&15)
	oc := w.overlayAt(x>>4, z>>4, true)
	w.keep(oc, x, z, int32(oi))
	oc.set[oi>>6] |= 1 << (oi & 63)
	oc.blocks[oi] = b
	oc.water[oi>>6] &^= 1 << (oi & 63)
	if wet {
		w.setWet(x, y, z)
	}
	if sx, sz := x>>4-w.ox+1, z>>4-w.oz+1; uint32(sx) < 4 && uint32(sz) < 4 {
		l := &w.slots[sx*4+sz]
		l.pos = append(l.pos, uint32(oi))
		l.blk = append(l.blk, uint16(b))
	}
}

// setWet makes the block just placed at (x, y, z) waterlogged: it keeps
// source water in its liquid layer, as a template's layer 1 does. It must
// follow the set of that block.
func (w *featureWorld) setWet(x, y, z int32) {
	if y < MinY || y >= MaxY {
		return
	}
	oi := int(y-MinY)<<8 | int(z&15)<<4 | int(x&15)
	if oc := w.overlayAt(x>>4, z>>4, false); oc != nil && oc.set[oi>>6]&(1<<(oi&63)) != 0 {
		w.keep(oc, x, z, int32(oi))
		oc.water[oi>>6] |= 1 << (oi & 63)
	}
	if w.live != nil {
		if n := len(w.placed.Blocks); n > 0 {
			if p := &w.placed.Blocks[n-1]; p.X == x && p.Y == y && p.Z == z {
				p.Waterlogged = true
			}
		}
		return
	}
	if sx, sz := x>>4-w.ox+1, z>>4-w.oz+1; uint32(sx) < 4 && uint32(sz) < 4 {
		w.wet[sx*4+sz] = append(w.wet[sx*4+sz], uint32(int(y-MinY)<<8|int(z&15)<<4|int(x&15)))
	}
}

// setEntity records the block entity of a block the current origin placed
// at (x, y, z), for the chunk it is in.
func (w *featureWorld) setEntity(be structure.BlockEntity) {
	if w.live != nil {
		w.placed.Entities = append(w.placed.Entities, be)
		return
	}
	if sx, sz := be.X>>4-w.ox+1, be.Z>>4-w.oz+1; uint32(sx) < 4 && uint32(sz) < 4 {
		w.entities[sx*4+sz] = append(w.entities[sx*4+sz], be)
	}
}

// scheduleTick leaves a block tick pending at x, y, z for the chunk it is in,
// as BDS's feature code adds one to the chunk's tick queue.
func (w *featureWorld) scheduleTick(x, y, z int32, b uint32, delay int32) {
	if w.live != nil {
		w.placed.Ticks = append(w.placed.Ticks, Tick{X: x, Y: y, Z: z, Block: b, Delay: delay})
		return
	}
	if sx, sz := x>>4-w.ox+1, z>>4-w.oz+1; uint32(sx) < 4 && uint32(sz) < 4 {
		w.ticks[sx*4+sz] = append(w.ticks[sx*4+sz], Tick{X: x, Y: y, Z: z, Block: b, Delay: delay})
	}
}

// writeList is an origin's placements in one chunk, in placement order: the
// Chunk index and the state of each.
type writeList struct {
	pos []uint32
	blk []uint16
}

// writeBuf is the memory an origin's placements are gathered in, used again for the next one.
type writeBuf struct {
	// slots are featureWorld's, empty.
	slots [16]writeList
	// packed is where they are packed as featureWrites.blocks, before that is cut to size.
	packed []byte
}

// featureWrites is everything one origin chunk's features place, for the
// chunks around it, kept as 4x4 slots from one chunk west/north of the
// origin to two east/south; only the 3x3 view (inView) is ever written.
// It is immutable once made.
type featureWrites struct {
	off    [17]int32      // slot i holds blocks[off[i]:off[i+1]]
	count  [16]int32      // blocks placed, by slot
	subs   [16]packed.Set // the sub-chunks with a block placed, by slot
	blocks []byte         // column index and block of each, in their order (see appendDelta)
	extras *featureExtras // nil for most origins
}

// featureExtras is what an origin's features place besides blocks, by slot as in featureWrites.
type featureExtras struct {
	entities [16][]structure.BlockEntity
	ticks    [16][]Tick
	wet      [16][]uint32 // Chunk indices made waterlogged
}

// empty reports whether there is nothing in e.
func (e *featureExtras) empty() bool {
	for i := range e.wet {
		if len(e.entities[i]) > 0 || len(e.ticks[i]) > 0 || len(e.wet[i]) > 0 {
			return false
		}
	}
	return true
}

// columnShift is how many bits a height in a chunk takes.
const columnShift = 9

// columnIndex is Chunk index i with the height in the lowest bits and x in the highest. The
// blocks of a vein, x outer and y inner, are then one step apart in a list (appendDelta).
func columnIndex(i uint32) uint32 {
	return (i&15)<<4<<columnShift | (i>>4&15)<<columnShift | i>>8
}

// fromColumnIndex is the Chunk index of column index i.
func fromColumnIndex(i uint32) uint32 {
	return i&(1<<columnShift-1)<<8 | (i>>columnShift&15)<<4 | i>>4>>columnShift
}

// originPhases is how many phases origin chunks are decorated in.
const originPhases = 4

// originPhase is the phase origin chunk (ox, oz) is decorated in: the chunks
// of a phase form a grid two chunks apart. Features of one phase start at
// least 17 blocks apart along an axis, so they rarely reach each other, and
// every origin sees all that earlier phases placed. Few phases keep the chain
// of chunks one chunk depends on short.
func originPhase(ox, oz int32) int {
	// Phase order (even x, even z), (odd, even), (odd, odd), (even, odd):
	// where blobs of two origins overlap, this is the order that matches BDS
	// worlds (seed 236621124415672384: 850 differing blocks with x-then-z
	// order, 211 with this one, the best of all 24 orders).
	x, z := int(ox&1), int(oz&1)
	return z<<1 | (x ^ z)
}

// originFeatures runs the rules of origin chunk (ox, oz). neighbour must give
// the chunks as the origin's phase finds them (see stageChunk). It returns nil
// when neighbour cannot provide the origin.
func (o *Overworld) originFeatures(ox, oz int32, neighbour func(cx, cz int32) *PackedChunk) *featureWrites {
	return o.originFeaturesTraced(ox, oz, neighbour, nil)
}

// originFeaturesTraced is originFeatures, recording the writes to one
// position in tr when it is not nil.
func (o *Overworld) originFeaturesTraced(ox, oz int32, neighbour func(cx, cz int32) *PackedChunk, tr *featureTrace) *featureWrites {
	return o.runOrigin(ox, oz, neighbour, tr, func(w *featureWorld, origin *PackedChunk) { o.decorateFrom(w, ox, oz, origin) })
}

// runOrigin returns what run places in and around origin chunk (ox, oz), whose
// chunk run gets along with the world. neighbour gives the chunks as run finds
// them; without the origin's the result is nil. Writes to one position are
// recorded in tr when it is not nil.
func (o *Overworld) runOrigin(ox, oz int32, neighbour func(cx, cz int32) *PackedChunk, tr *featureTrace, run func(w *featureWorld, origin *PackedChunk)) *featureWrites {
	origin := neighbour(ox, oz)
	if origin == nil || o.rules == nil || o.skip.Decoration {
		return nil
	}
	w := &featureWorld{o: o, ox: ox, oz: oz, neighbour: neighbour, lastX: math.MaxInt32,
		overlay: map[[2]int32]*overlayChunk{}, trace: tr}
	defer w.release()
	buf, _ := o.writeBufs.Get().(*writeBuf)
	if buf == nil {
		buf = new(writeBuf)
	}
	defer o.writeBufs.Put(buf)
	w.slots = buf.slots
	run(w, origin)
	fw, list := &featureWrites{}, buf.packed[:0]
	for i := range w.slots {
		s := &w.slots[i]
		fw.count[i] = int32(len(s.pos))
		var at, last uint32
		for k, p := range s.pos {
			list = appendDelta(list, columnIndex(p), uint32(s.blk[k]), &at, &last)
			fw.subs[i].Add(int(p))
		}
		fw.off[i+1] = int32(len(list))
		buf.slots[i] = writeList{pos: s.pos[:0], blk: s.blk[:0]}
	}
	buf.packed = list
	fw.blocks = append([]byte(nil), list...)
	if e := (featureExtras{entities: w.entities, ticks: w.ticks, wet: w.wet}); !e.empty() {
		fw.extras = &e
	}
	return fw
}

// hasEntities reports whether the origin leaves block entities in the chunk of
// slot.
func (fw *featureWrites) hasEntities(slot int) bool {
	return fw.extras != nil && len(fw.extras.entities[slot]) > 0
}

// applyWrites applies the placements an origin made in chunk slot to c,
// whose undecorated terrain is base.
func (o *Overworld) applyWrites(c *Chunk, base *PackedChunk, fw *featureWrites, slot int) {
	if fw == nil {
		return
	}
	n, writes := fw.count[slot], deltaReader{b: fw.blocks[fw.off[slot]:fw.off[slot+1]]}
	// Two-block plants are decided first, from what earlier origins left,
	// because this origin may write a plant's top half before its bottom
	// half, or put short grass where its own tall grass then goes.
	var dropBuf [16]uint32
	dropped := dropBuf[:0]
	first := writes
	for range n {
		at, v := first.next()
		i := fromColumnIndex(at)
		b := uint16(v)
		if bottom, ok := o.plantBottom(i, b); ok && o.pairTaken(c, base, bottom, b) {
			dropped = append(dropped, bottom, bottom+chunkLayer)
		}
	}
	for range n {
		at, v := writes.next()
		i := fromColumnIndex(at)
		b := uint16(v)
		if _, ok := o.plantBottom(i, b); ok {
			// A two-block plant is kept or dropped whole: dropping only its
			// bottom half left its top floating over short grass.
			if slices.Contains(dropped, i) {
				continue
			}
		} else if o.soilPlant[b] && o.takenByEarlierOrigin(c, base, i) {
			// A block another origin of this phase placed here stays when this
			// origin puts a plant on it: this origin cannot see it, but in BDS
			// the plant feature would have found the spot taken. Without this,
			// a flower could take the bottom log of a tree.
			continue
		}
		c.Blocks[i] = b
		if c.Water[i>>6]&(1<<(i&63)) != 0 && !o.holdsWater(uint32(b)) {
			// A block that cannot hold water drops the water a
			// template left in the cell.
			c.Water[i>>6] &^= 1 << (i & 63)
		}
	}
	if fw.extras == nil {
		return
	}
	for _, i := range fw.extras.wet[slot] {
		if o.holdsWater(uint32(c.Blocks[i])) {
			c.Water[i>>6] |= 1 << (i & 63)
		}
	}
	// A later origin may replace the block; dropOverwrittenBlockEntities
	// then removes its entity.
	for _, be := range fw.extras.entities[slot] {
		at := slices.IndexFunc(c.BlockEntities, func(b structure.BlockEntity) bool { return b.X == be.X && b.Y == be.Y && b.Z == be.Z })
		if at >= 0 {
			c.BlockEntities[at] = be
			continue
		}
		c.BlockEntities = append(c.BlockEntities, be)
	}
	c.Ticks = append(c.Ticks, fw.extras.ticks[slot]...)
}

// chunkLayer is the Chunk.Blocks index step from one y to the next.
const chunkLayer = 256

// plantBottom reports whether b is a half of a two-block soil plant placed
// at index i, and the index of the plant's bottom half.
func (o *Overworld) plantBottom(i uint32, b uint16) (uint32, bool) {
	switch o.plantHalf[b] {
	case lowerHalf:
		return i, true
	case upperHalf:
		if i >= chunkLayer {
			return i - chunkLayer, true
		}
	}
	return 0, false
}

// pairTaken reports whether an earlier origin took either cell of the
// two-block plant of half b whose bottom half is at index bottom, or the top
// half would be above the chunk. Tall grass grows out of short grass, so
// short grass does not take its cell.
func (o *Overworld) pairTaken(c *Chunk, base *PackedChunk, bottom uint32, b uint16) bool {
	top := bottom + chunkLayer
	if int(top) >= len(c.Blocks) || o.takenByEarlierOrigin(c, base, top) {
		return true
	}
	return o.takenByEarlierOrigin(c, base, bottom) &&
		(o.names[b] != blockname.TallGrass || o.names[c.Blocks[bottom]] != blockname.ShortGrass)
}

// takenByEarlierOrigin reports whether an earlier origin placed a block other
// than air at index i of c, whose undecorated terrain is base.
func (o *Overworld) takenByEarlierOrigin(c *Chunk, base *PackedChunk, i uint32) bool {
	cur := uint32(c.Blocks[i])
	return cur != o.ids.air && base != nil && base.at(int(i)) != cur
}

// heightmap is the y above the highest block of a column that dims light, as
// BDS's height map: air, plants and snow layers do not count, but powder snow
// and a lake or river surface do (BDS's rules over water start on top of it).
// It is the undecorated
// terrain's, without structures (villages) as well:
// BDS updates a chunk's height map on block changes only once the chunk is
// fully loaded, so blocks placed while decorating (tree trunks, fallen
// logs, seagrass in the water) never raise or lower it, including those
// earlier origins placed in this chunk.
func (w *featureWorld) heightmap(x, z int32) int32 {
	h := int32(MinY)
	if w.live != nil {
		h = w.live.Height(x, z)
	} else {
		c := w.chunk(x, z)
		if c == nil {
			return MinY
		}
		if c.base != nil {
			c = c.base
		}
		if c.terrain != nil {
			c = c.terrain
		}
		lx, lz := int(x&15), int(z&15)
		for y := MaxY - 1; y >= MinY; y-- {
			if w.o.topsHeightMap(c.at((y-MinY)<<8 | lz<<4 | lx)) {
				h = int32(y + 1)
				break
			}
		}
	}
	return h
}

// sunlitHeight is the lowest y in full sunlight, where BDS starts its legacy
// trees: above the highest block that dims light at all or is a half slab,
// so water counts but leaves do not. A swamp tree therefore starts at the
// water's surface and can only sink as deep as its trunk allows, and a forest
// tree under a neighbour's canopy starts on the ground and grows through it.
func (w *featureWorld) sunlitHeight(x, z int32) int32 {
	c := w.chunk(x, z)
	for y := int32(MaxY - 1); y >= MinY; y-- {
		var b uint32
		switch {
		case w.live != nil:
			var ok bool
			if b, ok = w.live.Block(x, y, z); !ok {
				return MinY
			}
		case c == nil || !w.inView(x, z):
			return MinY
		default:
			// The chunk as this origin found it: blocks its own features
			// placed do not count, as BDS does not update a generating
			// chunk's height map (gdb: an old
			// growth birch tree starts on the ground beside the fallen log
			// the same pass laid, not on top of it).
			b = c.at(int(y-MinY)<<8 | int(z&15)<<4 | int(x&15))
		}
		if (w.o.reg.LightDampening(b) != 0 && !w.o.hasProperty(b, blocks.PropertyLeaves)) || w.o.hasProperty(b, blocks.PropertyHalfSlab) {
			return y + 1
		}
	}
	return MinY
}

// hasProperty reports whether a state's block type has one of the property bits
// (blocks.Property...).
func (o *Overworld) hasProperty(b uint32, bits uint32) bool {
	return int(b) < len(o.typeProperties) && o.typeProperties[b]&bits != 0
}

// aboveTopSolid is query.above_top_solid: the y above the highest block of
// a column whose material is solid, looking through leaves (BDS's above-top-solid
// height, as the query calls it).
func (w *featureWorld) aboveTopSolid(x, z int32) int32 {
	for y := int32(MaxY - 1); y >= MinY; y-- {
		b, ok := w.block(x, y, z)
		if !ok {
			return MinY
		}
		if w.o.solidMaterial(b) {
			return y + 1
		}
	}
	return MinY
}

// biome returns the biome at a position, or ^0 outside the chunks and the
// world height (BDS's block target gives no biome there).
func (w *featureWorld) biome(x, y, z int32) uint32 {
	if w.live != nil {
		if id, ok := w.live.Biome(x, y, z); ok && y >= MinY && y < MaxY {
			return id
		}
		return ^uint32(0)
	}
	c := w.chunk(x, z)
	if c == nil || y < MinY || y >= MaxY {
		return ^uint32(0)
	}
	return c.Biome(int(x&15), int(y), int(z&15))
}

// biomeTags returns the tags of the biome at a position.
func (w *featureWorld) biomeTags(x, y, z int32) []string {
	if w.live != nil {
		if b := w.biome(x, y, z); int(b) < len(w.o.biomeTags) {
			return w.o.biomeTags[b]
		}
		return nil
	}
	c := w.chunk(x, z)
	if c == nil || y < MinY || y >= MaxY {
		return nil
	}
	b := c.Biome(int(x&15), int(y), int(z&15))
	if int(b) < len(w.o.biomeTags) {
		return w.o.biomeTags[b]
	}
	return nil
}

// Decorate runs the feature rules on c, a copy of the terrain of chunk
// (chunkX, chunkZ) from GenerateChunk. Features started in nearby chunks
// reach into c, and they depend on the features of earlier phases around
// them, so neighbour must return the unchanged GenerateChunk output of any
// chunk within 16 chunks, the target's own included (it may return nil for a
// chunk it cannot provide; features then skip it). Each call works out those
// chunks' features again: use a TerrainCache to generate many chunks. It is
// safe to call from many goroutines if neighbour is.
func (o *Overworld) Decorate(chunkX, chunkZ int32, c *Chunk, neighbour func(cx, cz int32) *PackedChunk) {
	structured := o.structuredView(neighbour)
	base := structured(chunkX, chunkZ)
	if base != nil && base != neighbour(chunkX, chunkZ) {
		// Structures reach this chunk: start from the terrain with them.
		base.Unpack(c)
	}
	o.decorate(chunkX, chunkZ, c, base, newOriginMemo(o, structured).writes)
	o.connectBlocks(c, chunkX, chunkZ, structured)
	o.finishChunk(c)
}

const (
	// originsBefore is how many chunks west and north of a chunk the first
	// origin stands whose features reach it.
	originsBefore = 2
	// originsAfter is how many chunks east and south of a chunk the last
	// origin stands whose features reach it.
	originsAfter = 1
)

// originSlot is the index in an origin's placements of the chunk dx, dz chunks
// east and south of it.
func originSlot(dx, dz int32) int {
	return int(dx+originsAfter)*(originsBefore+originsAfter+1) + int(dz+originsAfter)
}

// decorate applies the placements of the origins that reach chunk
// (chunkX, chunkZ), then freezes it. An ore can start up to 35 blocks
// east/south of its chunk's corner and 5 blocks west/north of it, so the
// origins run from two chunks west/north to one east/south.
func (o *Overworld) decorate(chunkX, chunkZ int32, c *Chunk, base *PackedChunk, writes func(ox, oz int32) *featureWrites) {
	if o.rules == nil {
		return
	}
	o.applyOrigins(chunkX, chunkZ, c, base, originPhases, writes)
	o.bubbleColumns(c)
	o.keepWater(c, base)
	o.dropOverwrittenBlockEntities(c)
}

// applyOrigins applies to c the placements of the origins that reach chunk
// (chunkX, chunkZ), phase by phase, for the first phases phases. All other sub-chunks than those
// in changed are as they were.
func (o *Overworld) applyOrigins(chunkX, chunkZ int32, c *Chunk, base *PackedChunk, phases int, writes func(ox, oz int32) *featureWrites) (changed packed.Set) {
	for phase := range phases {
		for ox := chunkX - originsBefore; ox <= chunkX+originsAfter; ox++ {
			for oz := chunkZ - originsBefore; oz <= chunkZ+originsAfter; oz++ {
				if originPhase(ox, oz) == phase {
					fw, slot := writes(ox, oz), originSlot(chunkX-ox, chunkZ-oz)
					o.applyWrites(c, base, fw, slot)
					if fw != nil {
						changed |= fw.subs[slot]
					}
				}
			}
		}
		// The freeze is the last step of the chunk's own decoration, so the
		// origins of later phases find ice and snow here: an iceberg that
		// reaches into a frozen neighbour draws other random numbers for ice
		// than for water (gdb: the iceberg at -1296 31 on the comparison seed).
		if phase == originPhase(chunkX, chunkZ) && !o.skip.Freeze {
			if base != nil {
				changed |= o.freeze(chunkX, chunkZ, c, base)
			} else {
				changed |= o.freeze(chunkX, chunkZ, c, c)
			}
		}
	}
	return changed
}

// stageChunk returns chunk (chunkX, chunkZ) as the origins of a phase find it:
// base with the placements of all earlier phases. Only its blocks differ from
// base, and only features read it. scratch is overwritten.
func (o *Overworld) stageChunk(chunkX, chunkZ int32, phase int, base *PackedChunk, scratch *Chunk, writes func(ox, oz int32) *featureWrites) *PackedChunk {
	if base == nil {
		return nil
	}
	packed.Unpack(base.subs[:], scratch.Blocks[:])
	base.water.unpack(&scratch.Water)
	changed := o.applyOrigins(chunkX, chunkZ, scratch, base, phase, writes)
	clear(scratch.BlockEntities)
	clear(scratch.Ticks)
	scratch.BlockEntities, scratch.Ticks = scratch.BlockEntities[:0], scratch.Ticks[:0]
	// The second block layer goes along: features read waterlogged blocks.
	p := &PackedChunk{biomes: base.biomes, biomeList: base.biomeList, base: base, water: packWater(&scratch.Water, base.water)}
	packed.PackChanged(p.subs[:], scratch.Blocks[:], base.subs[:], changed)
	return p
}

// originMemo remembers the placements and stages one Decorate call works out.
type originMemo struct {
	o       *Overworld
	base    func(cx, cz int32) *PackedChunk
	origins map[[2]int32]*featureWrites
	stages  [originPhases]map[[2]int32]*PackedChunk
	// scratch has a chunk per phase: making a stage makes earlier ones.
	scratch [originPhases]*Chunk
}

// newOriginMemo returns an empty memo over the chunks of base.
func newOriginMemo(o *Overworld, base func(cx, cz int32) *PackedChunk) *originMemo {
	m := &originMemo{o: o, base: base, origins: map[[2]int32]*featureWrites{}}
	for i := range m.stages {
		m.stages[i] = map[[2]int32]*PackedChunk{}
	}
	return m
}

// writes returns the placements of origin chunk (ox, oz).
func (m *originMemo) writes(ox, oz int32) *featureWrites {
	pos := [2]int32{ox, oz}
	fw, ok := m.origins[pos]
	if !ok {
		phase := originPhase(ox, oz)
		fw = m.o.originFeatures(ox, oz, func(cx, cz int32) *PackedChunk { return m.stage(cx, cz, phase) })
		m.origins[pos] = fw
	}
	return fw
}

// stage returns chunk (cx, cz) as the origins of a phase find it.
func (m *originMemo) stage(cx, cz int32, phase int) *PackedChunk {
	if phase == 0 {
		return m.base(cx, cz)
	}
	pos := [2]int32{cx, cz}
	p, ok := m.stages[phase][pos]
	if !ok {
		if m.scratch[phase] == nil {
			m.scratch[phase] = new(Chunk)
		}
		p = m.o.stageChunk(cx, cz, phase, m.base(cx, cz), m.scratch[phase], m.writes)
		m.stages[phase][pos] = p
	}
	return p
}

// keepWater marks the blocks that features put where the terrain had source
// water and that can hold water. BDS keeps the water as the block's second
// layer; without it the client draws an air pocket around the plant.
func (o *Overworld) keepWater(c *Chunk, base *PackedChunk) {
	if base == nil {
		return
	}
	for s := range base.subs {
		if sub := &base.subs[s]; sub.IsOne() && !sub.IsOnly(o.ids.water) {
			continue
		}
		for i := s << 12; i < (s+1)<<12; i++ {
			if b := uint32(c.Blocks[i]); base.at(i) == o.ids.water && b != o.ids.water && o.holdsWater(b) {
				c.Water[i>>6] |= 1 << (i & 63)
			}
		}
	}
}

// holdsWater reports whether a block keeps the water it is placed in: BDS's
// can-contain-liquid flag (Block bit 0), from blocks.json (liquid_holders)
// (exported with the script API's BlockPermutation.canContainLiquid; every
// state of a block agrees in 1.26.52).
func (o *Overworld) holdsWater(b uint32) bool {
	return b != o.ids.air && o.holdsLiquid[o.blockName(b)]
}

// chunkBiomes lists the distinct biomes of a chunk in BDS's order: sub-chunk
// by sub-chunk from the bottom, in order of first appearance in each
// sub-chunk's palette, which BDS builds in x, z, y order.
func chunkBiomes(c *Chunk) []uint32 {
	var out []uint32
	for s := 0; s < Height/16; s++ {
		sub := c.Biomes[s<<12 : (s+1)<<12]
		last := ^uint32(0)
		for x := range 16 {
			for z := range 16 {
				for y := range 16 {
					b := uint32(sub[y<<8|z<<4|x])
					if b != last && !slices.Contains(out, b) {
						out = append(out, b)
					}
					last = b
				}
			}
		}
	}
	return out
}

// decorateFrom runs the rules of the chunk at (ox, oz) whose biomes origin
// holds.
func (o *Overworld) decorateFrom(w *featureWorld, ox, oz int32, origin *PackedChunk) {
	pop := populationSeed(o.seed, ox, oz)
	// The lakes and dungeons draw from their own population random. The
	// rule loop gets a second random freshly seeded with the same
	// population seed: math.random in the rules' Molang draws from it, one
	// draw per call, starting at its first output in every chunk (matches
	// BDS).
	popMT := rand.NewMT(pop)
	w.pop = rand.NewMT(pop)
	w.shuffleOK = false
	w.traceStep("lakes and dungeons")
	o.lakesAndDungeons(w, ox, oz, popMT)
	w.traceStep("structure features")
	o.dataJigsawFeatures(w, ox, oz)
	// Rule features may write into an abandoned camp's cells, its air
	// included, like BDS (a bamboo stalk in a camp's air stays).
	bs := origin.biomeList
	single := len(bs) == 1
	var rule, feat rand.MT
	for pass := range passCount {
		for _, b := range bs {
			if int(b) >= len(o.rules.byBiome) || o.rules.byBiome[b] == nil {
				continue
			}
			// variable.worldx/y/z live in the Molang environment BDS makes
			// once per pass and biome: unset (0) at first,
			// then the last coordinates a slow-path rule evaluated. An axis
			// evaluated before another reads that axis' previous value, as
			// the y of rules in xyz order does for z.
			var world [3]int32
			w.origin = [3]int32{ox * 16, 0, oz * 16}
			w.biomeSource = false
			for _, r := range o.rules.byBiome[b][pass] {
				w.traceStep(r.id)
				seed := ruleSeed(pop, r.hash)
				rule.Seed(seed)
				w.featSeed = seed
				o.runRule(w, r, &rule, &feat, &world, single, b)
			}
		}
	}
}

// runRule runs one rule for the chunk (w.ox, w.oz): its scatter chance, its iterations
// and the feature at each position they give. rule is the rule's random, already seeded with
// w.featSeed; feat is seeded with the same for the feature. world holds the coordinates the
// last slow-path rule evaluated. Without anyBiome, positions that do not lie in the biome b are
// passed over. It reports whether any feature was placed.
func (o *Overworld) runRule(w *featureWorld, r *featureRule, rule, feat *rand.MT, world *[3]int32, anyBiome bool, b uint32) (placed bool) {
	n := r.iterations
	if r.den > 0 {
		if r.num != r.den && rule.IntN(r.den) >= r.num {
			return false
		}
	} else if r.percent < 100 {
		if r.percent <= 0 || r.percent <= rule.Float()*100 {
			return false
		}
	}
	if r.iterMolang != nil {
		env := &molangEnv{originX: float32(w.origin[0]), originY: float32(w.origin[1]), originZ: float32(w.origin[2]), noise: o.queryNoise, random: w.pop.Float}
		n = int32(math.Round(float64(r.iterMolang.eval(env))))
		if r.forceN {
			n = r.iterations
		}
	}
	if r.drawOnly {
		return false
	}
	// The feature random is a second generator with the same seed.
	feat.Seed(w.featSeed)
	base := [3]int32{w.ox * 16, 0, w.oz * 16}
	slow := r.axes[0].molang() || r.axes[1].molang() || r.axes[2].molang()
	// env is the Molang environment of distMolang axes, nil without one.
	var env *molangEnv
	if slow {
		env = &molangEnv{originX: float32(base[0]), originY: float32(base[1]), originZ: float32(base[2]),
			heightmap: w.heightmap, aboveTopSolid: w.aboveTopSolid, random: w.pop.Float}
	}
	for i := n - 1; i >= 0; i-- {
		var pos [3]int32
		idx := uint32(i)
		for _, a := range r.order {
			switch r.axes[a].kind {
			case distHeightmap:
				pos[a] = w.heightmap(world[0], world[2])
			case distAboveTopSolid:
				pos[a] = w.aboveTopSolid(world[0], world[2])
			case distMolang:
				env.worldX, env.worldY, env.worldZ = float32(world[0]), float32(world[1]), float32(world[2])
				pos[a] = base[a] + int32(math.Round(float64(r.axes[a].expr.eval(env))))
			default:
				pos[a] = base[a] + r.axes[a].draw(&idx, rule)
			}
			if slow {
				world[a] = pos[a]
			}
		}
		if !anyBiome {
			// A try can lie outside the chunk (eyeblossoms); as in BDS the biome there
			// counts, not the chunk's own. Above and below the world it is the plain
			// ocean, so there an ocean chunk's tries run and draw.
			at := o.outsideBiome
			if pos[1] >= MinY && pos[1] < MaxY {
				at = w.biome(pos[0], pos[1], pos[2])
			}
			if at != b {
				continue
			}
		}
		if _, ok := r.feature.place(w, pos[0], pos[1], pos[2], feat); ok {
			placed = true
		}
	}
	return placed
}

// queryNoise is Molang's query.noise(x, z) in feature rules.
// VERIFY: assumed to be the biome-info simplex noise (one octave, Mersenne
// Twister seeded 2345) that the frozen-ocean temperature also uses, as in
// Java; the plains grass and flower rules use it like Java does.
func (o *Overworld) queryNoise(x, z float32) float32 {
	return o.surfNoise.frozenB.Sum2(x, z)
}

// dropOverwrittenBlockEntities removes the block entities of structure
// blocks a later feature replaced (a tree's leaves over a village bed).
func (o *Overworld) dropOverwrittenBlockEntities(c *Chunk) {
	kept := c.BlockEntities[:0]
	for _, be := range c.BlockEntities {
		b := c.Block(int(be.X&15), int(be.Y), int(be.Z&15))
		if o.st.BlockEntityFor(b, be.X, be.Y, be.Z) != nil {
			kept = append(kept, be)
		}
	}
	clear(c.BlockEntities[len(kept):])
	c.BlockEntities = kept
}

// traceStep names the step that writes next, for Explain.
func (w *featureWorld) traceStep(step string) {
	if w.trace != nil {
		w.trace.step = step
	}
}
