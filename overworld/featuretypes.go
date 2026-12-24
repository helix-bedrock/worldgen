package overworld

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/itemtable"
	"github.com/helix-bedrock/helix-data/statename"
)

// The data-driven feature types (behavior pack features/*.json) the runtime
// implements, and the hard-coded legacy tree features vanilla rules name.
// Features refer to each other by identifier; a reference to a type the
// runtime does not implement places nothing and draws no random numbers.

// featureSet holds the loadable features by identifier.
type featureSet struct {
	byID map[string]placer
}

func (s *featureSet) get(id string) (placer, bool) {
	p, ok := s.byID[id]
	return p, ok
}

// featureRef names another feature; it is resolved when placed so features
// may refer to each other in any order.
type featureRef struct {
	id  string
	set *featureSet
}

func (f featureRef) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	p, ok := f.set.byID[f.id]
	if !ok {
		return blockPos{}, false
	}
	return p.place(w, x, y, z, r)
}

// stripComments removes // comments outside strings; a few vanilla files
// have them.
func stripComments(b []byte) []byte {
	out := make([]byte, 0, len(b))
	inStr := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inStr {
			out = append(out, c)
			if c == '\\' && i+1 < len(b) {
				i++
				out = append(out, b[i])
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
		} else if c == '/' && i+1 < len(b) && b[i+1] == '/' {
			for i < len(b) && b[i] != '\n' {
				i++
			}
			out = append(out, '\n')
			continue
		}
		out = append(out, c)
	}
	return out
}

// rawFeatureHeader is the description every feature file has.
type rawFeatureHeader struct {
	Description struct {
		Identifier string `json:"identifier"`
	} `json:"description"`
}

// loadFeatures reads every feature under dir and keeps the types the runtime
// implements.
func (o *Overworld) loadFeatures(fsys fs.FS, dir string, packs []fs.FS) (*featureSet, error) {
	set := &featureSet{byID: map[string]placer{}}
	var err error
	if o.placedOverTypes, err = replaceableBlocks(); err != nil {
		return nil, err
	}
	if err := o.readFeatures(set, fsys, dir, false); err != nil {
		return nil, err
	}
	for id, lt := range legacyTrees() {
		set.byID[id] = &legacyTreeFeature{def: lt, set: set}
	}
	set.byID["minecraft:legacy:swamp_foliage_feature"] = &swampFoliageFeature{set: set}
	o.builtinFeatures(set)
	// Pack features come last, so they replace vanilla ones of the same
	// identifier.
	for _, p := range packs {
		if err := o.readFeatures(set, p, "features", true); err != nil {
			return nil, err
		}
	}
	return set, nil
}

// readFeatures reads the features under dir into set. Strict (for packs)
// makes a feature type the runtime does not build an error rather than
// leaving the feature out.
func (o *Overworld) readFeatures(set *featureSet, fsys fs.FS, dir string, strict bool) error {
	files, err := fs.Glob(fsys, path.Join(dir, "*.json"))
	if err != nil {
		return fmt.Errorf("worldgen: list features: %w", err)
	}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return fmt.Errorf("worldgen: read %s: %w", f, err)
		}
		data = stripComments(data)
		var top map[string]json.RawMessage
		if err := json.Unmarshal(data, &top); err != nil {
			return fmt.Errorf("worldgen: decode %s: %w", f, err)
		}
		for typ, raw := range top {
			if !strings.HasPrefix(typ, "minecraft:") {
				continue
			}
			var d rawFeatureHeader
			if err := json.Unmarshal(raw, &d); err != nil {
				return fmt.Errorf("worldgen: %s: %w", f, err)
			}
			p, err := o.parseFeature(typ, raw, set)
			if err != nil {
				return fmt.Errorf("worldgen: %s: %w", f, err)
			}
			if p != nil {
				set.byID[d.Description.Identifier] = p
			} else if strict {
				return fmt.Errorf("worldgen: %s: feature %s: type %s is not supported yet", f, d.Description.Identifier, typ)
			}
		}
	}
	return nil
}

// rawAggregateFeature is the JSON of a minecraft:aggregate_feature.
type rawAggregateFeature struct {
	Features []string `json:"features"`
	EarlyOut string   `json:"early_out"`
}

// rawSequenceFeature is the JSON of a minecraft:sequence_feature.
type rawSequenceFeature struct {
	Features []string `json:"features"`
}

// rawWeightedFeature is the JSON of a minecraft:weighted_random_feature.
type rawWeightedFeature struct {
	Features [][]json.RawMessage `json:"features"`
}

// rawSearchFeature is the JSON of a minecraft:search_feature.
type rawSearchFeature struct {
	Places string `json:"places_feature"`
	Volume struct {
		Min [3]int32 `json:"min"`
		Max [3]int32 `json:"max"`
	} `json:"search_volume"`
	Axis     string `json:"search_axis"`
	Required int32  `json:"required_successes"`
}

// rawSurfaceThresholdFeature is the JSON of a minecraft:surface_relative_threshold_feature.
type rawSurfaceThresholdFeature struct {
	Feature string `json:"feature_to_place"`
	Min     int32  `json:"minimum_distance_below_surface"`
}

func (o *Overworld) parseFeature(typ string, raw json.RawMessage, set *featureSet) (placer, error) {
	switch typ {
	case "minecraft:ore_feature":
		ore, _, err := o.parseOre(raw)
		if ore == nil {
			return nil, err
		}
		return ore, err
	case "minecraft:aggregate_feature":
		var r rawAggregateFeature
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		f := &aggregateFeature{firstFailure: r.EarlyOut == "first_failure", none: r.EarlyOut == "" || r.EarlyOut == "none"}
		for _, id := range r.Features {
			f.feats = append(f.feats, featureRef{id, set})
		}
		return f, nil
	case "minecraft:sequence_feature":
		var r rawSequenceFeature
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		f := &sequenceFeature{}
		for _, id := range r.Features {
			f.feats = append(f.feats, featureRef{id, set})
		}
		return f, nil
	case "minecraft:weighted_random_feature":
		var r rawWeightedFeature
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		f := &weightedFeature{}
		for _, e := range r.Features {
			if len(e) != 2 {
				return nil, fmt.Errorf("weighted entry %v", e)
			}
			var id string
			var wgt float64
			if json.Unmarshal(e[0], &id) != nil || json.Unmarshal(e[1], &wgt) != nil {
				return nil, fmt.Errorf("weighted entry %s", e)
			}
			f.feats = append(f.feats, featureRef{id, set})
			f.weights = append(f.weights, float32(wgt))
		}
		return f, nil
	case "minecraft:conditional_list":
		return parseConditional(raw, set)
	case "minecraft:scatter_feature":
		return o.parseScatter(raw, set)
	case "minecraft:single_block_feature":
		return o.parseSingleBlock(raw)
	case "minecraft:search_feature":
		var r rawSearchFeature
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return &searchFeature{feat: featureRef{r.Places, set}, min: r.Volume.Min, max: r.Volume.Max, axis: r.Axis, required: max(r.Required, 1)}, nil
	case "minecraft:tree_feature":
		return o.parseTree(raw, set)
	case "minecraft:horizontal_tree_decoration_feature":
		return o.parseHorizontalDecoration(raw)
	case "minecraft:snap_to_surface_feature":
		return o.parseSnapToSurface(raw, set)
	case "minecraft:vegetation_patch_feature":
		return o.parseVegetationPatch(raw, set)
	case "minecraft:growing_plant_feature":
		return o.parseGrowingPlant(raw)
	case "minecraft:sculk_patch_feature":
		return o.parseSculkPatch(raw)
	case "minecraft:crevasse_feature":
		return o.parseCrevasse(raw)
	case "minecraft:geode_feature":
		return o.parseGeode(raw)
	case "minecraft:multiface_feature":
		return o.parseMultiface(raw)
	case "minecraft:fossil_feature":
		return o.parseFossil(raw)
	case "minecraft:partially_exposed_blob_feature":
		return o.parsePartiallyExposedBlob(raw)
	case "minecraft:structure_template_feature":
		return o.parseStructureTemplate(raw)
	case "minecraft:surface_relative_threshold_feature":
		var r rawSurfaceThresholdFeature
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return &surfaceThresholdFeature{feat: featureRef{r.Feature, set}, min: r.Min}, nil
	}
	return nil, nil
}

// aggregateFeature places its features at the same position in order
// (AggregateFeature). It succeeds when any of them was placed,
// with the position the last placed one returned. first_success stops at
// the first one placed; first_failure stops at a failure only while none
// has been placed yet, so "tree, then optional extras" keeps going once
// the tree grew.
type aggregateFeature struct {
	feats        []featureRef
	firstFailure bool
	none         bool
}

func (f *aggregateFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	var last blockPos
	any := false
	for _, c := range f.feats {
		p, ok := c.place(w, x, y, z, r)
		if ok {
			last, any = p, true
			if !f.firstFailure && !f.none {
				return last, true
			}
		} else if f.firstFailure && !any {
			return blockPos{}, false
		}
	}
	return last, any
}

// sequenceFeature places each feature at the position the last successful
// one returned. As in BDS, it stops with a failure while nothing has
// succeeded yet (a failed first feature); after that a failed feature
// neither stops it nor clears its result, so it returns the last success.
type sequenceFeature struct {
	// feats are the features placed in order.
	feats []featureRef
}

func (f *sequenceFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	cur, any := blockPos{x, y, z}, false
	for _, c := range f.feats {
		if p, ok := c.place(w, cur[0], cur[1], cur[2], r); ok {
			cur, any = p, true
		} else if !any {
			return blockPos{}, false
		}
	}
	return cur, true
}

// rawConditionalFeature is the JSON of a minecraft:conditional_list.
type rawConditionalFeature struct {
	Features []struct {
		Places    string `json:"places_feature"`
		Condition string `json:"condition"`
	} `json:"conditional_features"`
	EarlyOut string `json:"early_out_scheme"`
}

// conditionalEarlyOut is when a conditional list stops.
type conditionalEarlyOut uint8

const (
	// earlyOutNone places every feature whose condition holds (the
	// default).
	earlyOutNone conditionalEarlyOut = iota
	// earlyOutCondition stops after the first condition that holds.
	earlyOutCondition
	// earlyOutPlacement stops after the first feature that places.
	earlyOutPlacement
)

// conditionalFeature is minecraft:conditional_list (BDS
// ConditionalListFeature, 1.26.60): each feature whose
// condition holds at the position is placed there, in order, sharing the
// random. variable.worldx/y/z and originx/y/z are the position. A missing
// condition holds.
type conditionalFeature struct {
	feats []featureRef
	conds []molang // nil holds
	early conditionalEarlyOut
}

func parseConditional(raw json.RawMessage, set *featureSet) (placer, error) {
	var r rawConditionalFeature
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	f := &conditionalFeature{early: earlyOutNone}
	switch r.EarlyOut {
	case "", "none":
	case "condition_success":
		f.early = earlyOutCondition
	case "placement_success":
		f.early = earlyOutPlacement
	default:
		return nil, fmt.Errorf("conditional_list early_out_scheme %q", r.EarlyOut)
	}
	for _, e := range r.Features {
		var c molang
		if e.Condition != "" {
			var err error
			if c, err = parseMolang(e.Condition); err != nil {
				return nil, fmt.Errorf("conditional_list condition %q: %w", e.Condition, err)
			}
		}
		f.feats = append(f.feats, featureRef{e.Places, set})
		f.conds = append(f.conds, c)
	}
	return f, nil
}

func (f *conditionalFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	fx, fy, fz := float32(x), float32(y), float32(z)
	env := &molangEnv{originX: fx, originY: fy, originZ: fz, worldX: fx, worldY: fy, worldZ: fz}
	var last blockPos
	placed := false
	for i, c := range f.feats {
		if cond := f.conds[i]; cond != nil && cond.eval(env) == 0 {
			continue
		}
		p, ok := c.place(w, x, y, z, r)
		if ok {
			last, placed = p, true
		}
		if f.early == earlyOutCondition || f.early == earlyOutPlacement && ok {
			break
		}
	}
	return last, placed
}

// weightedFeature places one feature picked by weight (BDS sums the weights
// as floats truncated to int after each addition).
type weightedFeature struct {
	feats   []featureRef
	weights []float32
}

func (f *weightedFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	total := int32(0)
	for _, wt := range f.weights {
		total = int32(float32(total) + wt)
	}
	if total <= 0 {
		return blockPos{}, false
	}
	n := int32(r.Uint32() % uint32(total))
	for i, wt := range f.weights {
		n -= int32(wt)
		if n < 0 {
			return f.feats[i].place(w, x, y, z, r)
		}
	}
	return blockPos{}, false
}

// scatterAxis is one axis of a scatter: a distribution, or a fixed or
// jittered grid.
type scatterAxis struct {
	axis
	// grid is a grid axis; jitter adds up to a step to its position.
	grid, jitter bool
	// step is the distance between grid positions, offset where they start.
	step, offset int32
}

// draw is the axis's offset for a try. A grid counts its positions with idx,
// the try's number left over by the axes before it, and hands on what is
// left for the next axis. As in BDS the lower end of the extent goes into
// the remainder and is not added back: extent [-1, 1] gives 0 to 2 (or 0 to
// -2 while the sum is below 0).
func (a scatterAxis) draw(idx *uint32, r *rand.MT) int32 {
	if !a.grid {
		return a.sample(r)
	}
	span := uint32(a.max-a.min) + 1
	v := a.offset + a.step*int32(*idx)
	at := a.min + v
	if a.jitter && a.step > 1 {
		at += r.IntN(a.step)
	}
	*idx = uint32(v) / span
	return at % int32(span)
}

// scatterFeature places a feature at positions around its input, with the
// same chance/iteration/distribution machinery as feature rules, drawing
// from the feature random it is given.
type scatterFeature struct {
	// feat is the places_feature placed at each position.
	feat featureRef
	// iterations is how many positions are tried (Molang, rounded).
	iterations molang
	// num and den are a fraction scatter_chance (num in den); den is 0 when
	// the chance is a percent instead.
	num, den int32
	// percent is a percent scatter_chance (Molang, 100 = always).
	percent molang
	// order is the axis draw order (0 x, 1 y, 2 z): coordinate_eval_order,
	// xzy when the feature gives none, as for feature rules.
	order [3]int
	// axes are the x, y and z offset distributions.
	axes [3]scatterAxis
	// toFloor is project_input_to_floor: the input drops to the first
	// non-air block below first.
	toFloor bool
}

// rawScatterFeature is the JSON of a minecraft:scatter_feature.
type rawScatterFeature struct {
	Places     string          `json:"places_feature"`
	Iterations json.RawMessage `json:"iterations"`
	Scatter    json.RawMessage `json:"scatter_chance"`
	Order      string          `json:"coordinate_eval_order"`
	X, Y, Z    json.RawMessage
	ToFloor    bool `json:"project_input_to_floor"`
	// Newer files nest the distribution in its own object.
	Dist *struct {
		Iterations json.RawMessage `json:"iterations"`
		Scatter    json.RawMessage `json:"scatter_chance"`
		Order      string          `json:"coordinate_eval_order"`
		X, Y, Z    json.RawMessage
	} `json:"distribution"`
}

// rawScatterFraction is the fraction form of a scatter chance.
type rawScatterFraction struct{ Numerator, Denominator int32 }

// valid reports whether BDS loads the fraction: both parts are at least 1.
func (f rawScatterFraction) valid() bool { return f.Numerator >= 1 && f.Denominator >= 1 }

func (o *Overworld) parseScatter(raw json.RawMessage, set *featureSet) (placer, error) {
	var r rawScatterFeature
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if d := r.Dist; d != nil {
		r.Iterations, r.Scatter, r.Order, r.X, r.Y, r.Z = d.Iterations, d.Scatter, d.Order, d.X, d.Y, d.Z
	}
	f := &scatterFeature{feat: featureRef{r.Places, set}, order: defaultOrder(), toFloor: r.ToFloor, percent: molangNum(100)}
	var err error
	if f.iterations, err = molangValue(r.Iterations, 1); err != nil {
		return nil, nil //nolint:nilerr // a rule whose Molang is not supported yet is skipped
	}
	if len(r.Scatter) > 0 {
		var frac rawScatterFraction
		if bytes.HasPrefix(bytes.TrimSpace(r.Scatter), []byte("{")) {
			if err := json.Unmarshal(r.Scatter, &frac); err != nil {
				return nil, err
			}
			if !frac.valid() {
				return nil, nil
			}
			f.num, f.den = frac.Numerator, frac.Denominator
		} else if f.percent, err = molangValue(r.Scatter, 100); err != nil {
			return nil, nil //nolint:nilerr // a rule whose Molang is not supported yet is skipped
		}
	}
	if r.Order != "" {
		var ok bool
		if f.order, ok = coordinateOrders(r.Order); !ok {
			return nil, nil
		}
	}
	for i, a := range []json.RawMessage{r.X, r.Y, r.Z} {
		ax, ok := parseScatterAxis(a, false)
		if !ok {
			return nil, nil
		}
		f.axes[i] = ax
	}
	return f, nil
}

// molangValue reads a number or a Molang string; a missing value is def.
func molangValue(raw json.RawMessage, def float32) (molang, error) {
	if len(raw) == 0 {
		return molangNum(def), nil
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return molangNum(f), nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return parseMolang(s)
}

// rawScatterGrid is a fixed_grid or jittered_grid scatter axis.
type rawScatterGrid struct {
	Distribution string  `json:"distribution"`
	Extent       []int32 `json:"extent"`
	Step         *int32  `json:"step_size"`
	Offset       int32   `json:"grid_offset"`
}

// parseScatterAxis reads one axis of a scatter feature or a feature rule; expr
// allows any Molang expression (see parseAxis). As in BDS an axis must be
// given, step_size is at least 1 and grid_offset not below 0.
func parseScatterAxis(raw json.RawMessage, expr bool) (scatterAxis, bool) {
	if a, ok := parseAxis(raw, expr); ok {
		return scatterAxis{axis: a}, true
	}
	var g rawScatterGrid
	if json.Unmarshal(raw, &g) != nil || len(g.Extent) != 2 || g.Extent[0] > g.Extent[1] {
		return scatterAxis{}, false
	}
	// The whole int32 range has no size an int32 can hold: draw would divide by 0.
	if uint32(g.Extent[1]-g.Extent[0]) == math.MaxUint32 {
		return scatterAxis{}, false
	}
	step := int32(1)
	if g.Step != nil {
		step = *g.Step
	}
	if step < 1 || g.Offset < 0 {
		return scatterAxis{}, false
	}
	jitter := g.Distribution == "jittered_grid"
	if !jitter && g.Distribution != "fixed_grid" {
		return scatterAxis{}, false
	}
	return scatterAxis{axis: axis{min: g.Extent[0], max: g.Extent[1]}, grid: true, jitter: jitter, step: step, offset: g.Offset}, true
}

func (f *scatterFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	if f.toFloor {
		for y > MinY {
			b, ok := w.block(x, y-1, z)
			if !ok || b != w.o.ids.air {
				break
			}
			y--
		}
	}
	// BDS writes the scatter's position into the rule Molang's origin
	// variables and leaves it there: later rules of the same biome and pass
	// read it as variable.originx/y/z.
	w.origin = [3]int32{x, y, z}
	// Math.random in the scatter's own Molang (iterations, chance) draws
	// from the feature random, before the positions, as BDS does; only the
	// rule-level Molang uses the population random.
	fx, fy, fz := float32(x), float32(y), float32(z)
	env := &molangEnv{originX: fx, originY: fy, originZ: fz, random: r.Float}
	// The first scatter of a biome and pass evaluates its Molang without
	// biome tags; it then gives later scatters the biome lookup (see
	// featureWorld.biomeSource).
	if w.biomeSource {
		env.biomeTags = w.biomeTags(x, y, z)
	}
	w.biomeSource = true
	if f.den > 0 {
		if f.num != f.den && r.IntN(f.den) >= f.num {
			return blockPos{}, false
		}
	} else if c := f.percent.eval(env); c < 100 {
		if c <= 0 || c <= r.Float()*100 {
			return blockPos{}, false
		}
	}
	n := int32(math.Round(float64(f.iterations.eval(env))))
	base := [3]int32{x, y, z}
	// As in BDS the scatter returns the position the last successful
	// placement returned, and fails when none succeeded.
	var last blockPos
	placed := false
	for i := n - 1; i >= 0; i-- {
		pos := base
		idx := uint32(i)
		for _, a := range f.order {
			ax := f.axes[a]
			// A height query is an offset like any other axis: BDS adds
			// it to the input position, so a scatter at a rule's
			// heightmap y with a heightmap y axis starts twice as high.
			switch ax.kind {
			case distHeightmap:
				pos[a] = base[a] + w.heightmap(pos[0], pos[2])
				continue
			case distAboveTopSolid:
				pos[a] = base[a] + w.aboveTopSolid(pos[0], pos[2])
				continue
			}
			pos[a] = base[a] + ax.draw(&idx, r)
		}
		if p, ok := f.feat.place(w, pos[0], pos[1], pos[2], r); ok {
			last, placed = p, true
		}
	}
	return last, placed
}

// searchFeature tries its feature at each position of a volume along an
// axis until it has been placed the required number of times. Its result is
// the position the last placement returned.
type searchFeature struct {
	feat     featureRef
	min, max [3]int32
	axis     string
	required int32
}

// searchOrder is the loop order of each search axis (and its
// helpers): outer, middle and inner axis, each with
// its step. The outer axis is the search axis.
func searchOrder(axis string) ([3][2]int32, bool) {
	switch axis {
	case "-x":
		return [3][2]int32{{0, -1}, {1, 1}, {2, -1}}, true
	case "+x":
		return [3][2]int32{{0, 1}, {1, 1}, {2, 1}}, true
	case "-y":
		return [3][2]int32{{1, -1}, {2, 1}, {0, -1}}, true
	case "+y":
		return [3][2]int32{{1, 1}, {2, 1}, {0, 1}}, true
	case "-z":
		return [3][2]int32{{2, -1}, {1, 1}, {0, 1}}, true
	case "+z":
		return [3][2]int32{{2, 1}, {1, 1}, {0, -1}}, true
	}
	return [3][2]int32{}, false
}

// span is the first and last offset of the search along loop axis a (an
// {axis, step} pair), in the order of the step.
func (f *searchFeature) span(a [2]int32) (int32, int32) {
	if a[1] < 0 {
		return f.max[a[0]], f.min[a[0]]
	}
	return f.min[a[0]], f.max[a[0]]
}

func (f *searchFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	order, ok := searchOrder(f.axis)
	if !ok {
		order, _ = searchOrder("+y")
	}
	// As in BDS the placements are kept only once the required count is
	// reached; a search that fails leaves nothing behind.
	start := w.stage()
	origin := [3]int32{x, y, z}
	got := int32(0)
	var pos [3]int32
	o0, o1 := f.span(order[0])
	for v0 := o0; ; v0 += order[0][1] {
		m0, m1 := f.span(order[1])
		for v1 := m0; ; v1 += order[1][1] {
			i0, i1 := f.span(order[2])
			for v2 := i0; ; v2 += order[2][1] {
				pos[order[0][0]] = origin[order[0][0]] + v0
				pos[order[1][0]] = origin[order[1][0]] + v1
				pos[order[2][0]] = origin[order[2][0]] + v2
				if p, ok := f.feat.place(w, pos[0], pos[1], pos[2], r); ok {
					if got++; got >= f.required {
						w.commit()
						return p, true
					}
				}
				if v2 == i1 {
					break
				}
			}
			if v1 == m1 {
				break
			}
		}
		if v0 == o1 {
			break
		}
	}
	w.undo(start)
	return blockPos{}, false
}

// blockMatcher matches blocks by name or by block tag.
type blockMatcher struct {
	names map[string]bool
	tags  []string
}

// quotedArgs returns the non-empty single-quoted strings of a query such as
// query.any_tag('dirt', 'sand'), in order.
func quotedArgs(s string) []string {
	var out []string
	for {
		i := strings.IndexByte(s, '\'')
		if i < 0 {
			return out
		}
		j := strings.IndexByte(s[i+1:], '\'')
		if j < 0 {
			return out
		}
		if j == 0 {
			// An empty pair: the second quote may open the next string.
			s = s[i+1:]
			continue
		}
		out = append(out, s[i+1:i+1+j])
		s = s[i+1+j+1:]
	}
}

// rawBlockDescriptor is the object form of a block descriptor.
type rawBlockDescriptor struct {
	// Name is the block name; empty for a tag query.
	Name string `json:"name"`
	// Tags is a Molang tag query such as query.any_tag('dirt').
	Tags string `json:"tags"`
	// States are the block states the descriptor requires; a descriptor
	// with states matches its own block only, never a legacy family.
	States json.RawMessage `json:"states"`
}

// legacyFamily lists the blocks a name-only descriptor of an old umbrella
// name also matches: every block that was one data value of that block
// before the split, as BDS registers them. A descriptor with states, or
// any other name, matches only its own block. Only families checked
// against BDS are listed. Ore replace rules do not use it: BDS's ores
// replace only the plain block.
func legacyFamily(name string) []string {
	if name == blockname.Stone {
		return []string{blockname.Stone, blockname.Granite, blockname.PolishedGranite, blockname.Diorite,
			blockname.PolishedDiorite, blockname.Andesite, blockname.PolishedAndesite}
	}
	return nil
}

// addName adds a name-only descriptor to the matcher, with its legacy
// family when it has one.
func (m blockMatcher) addName(name string) {
	m.names[name] = true
	for _, n := range legacyFamily(name) {
		m.names[n] = true
	}
}

// parseMatcher reads a list of block descriptors: names, {"name": ...} or
// {"tags": "query.any_tag('dirt', ...)"}.
func parseMatcher(raw []json.RawMessage) blockMatcher {
	m := blockMatcher{names: map[string]bool{}}
	for _, e := range raw {
		var s string
		if json.Unmarshal(e, &s) == nil {
			m.addName(s)
			continue
		}
		var d rawBlockDescriptor
		if json.Unmarshal(e, &d) != nil {
			continue
		}
		switch {
		case d.Name != "" && len(d.States) == 0:
			m.addName(d.Name)
		case d.Name != "":
			m.names[d.Name] = true
		}
		for _, t := range quotedArgs(d.Tags) {
			m.tags = append(m.tags, strings.TrimPrefix(t, "minecraft:"))
		}
	}
	return m
}

func (m blockMatcher) empty() bool { return len(m.names) == 0 && len(m.tags) == 0 }

func (m blockMatcher) match(o *Overworld, id uint32) bool {
	name := o.blockName(id)
	if m.names[name] {
		return true
	}
	if len(m.tags) == 0 {
		return false
	}
	for _, t := range o.blockTags[name] {
		for _, want := range m.tags {
			if t == want {
				return true
			}
		}
	}
	return false
}

func (m blockMatcher) union(n blockMatcher) blockMatcher {
	out := blockMatcher{names: map[string]bool{}}
	for k := range m.names {
		out.names[k] = true
	}
	for k := range n.names {
		out.names[k] = true
	}
	out.tags = append(append(out.tags, m.tags...), n.tags...)
	return out
}

// singleBlockFeature places one block if its attachment rules allow it.
type singleBlockFeature struct {
	// choices are the blocks of places_block, one of them for a single name.
	choices []blockChoice
	// mayReplace is what the placed block may take the place of; empty is
	// any block.
	mayReplace blockMatcher
	// overOnly is set with enforce_placement_rules: the block there must
	// also be one a placed block replaces (see Overworld.placedOver).
	overOnly bool
	// minAttach is min_sides_must_attach: how many of the four horizontal
	// neighbours must match their list. All four must when the feature does not
	// say: a creaking heart only goes in a log with logs on every side.
	minAttach int
	// hasAttach is set when the feature has may_attach_to.
	hasAttach bool
	// attach is may_attach_to per neighbour, in the order of deny. A
	// neighbour without a list matches; one above, below or diagonal that
	// does not match fails the placement.
	attach [10]blockMatcher
	// deny is may_not_attach_to per neighbour, in the order BDS tests them:
	// above, below, the four same-y diagonals, then north, east, south and
	// west. Each holds the neighbour's own list joined with "all" (and
	// "sides" for the four horizontal ones); an empty matcher never fails.
	deny [10]blockMatcher
	// hasDeny is set when the feature has may_not_attach_to.
	hasDeny bool
}

// blockChoice is one block of a single_block_feature with its weight and the
// rules it is placed by.
type blockChoice struct {
	block uint32
	// weight is its share of the draw.
	weight float32
	// soil is set when the block must stand on soil: a plant with
	// enforce_placement_rules or enforce_survivability_rules.
	soil bool
	sand bool
	// nether is set for a plant of the Nether, which stands on nylium and soul soil as well as
	// on soil. No overworld rule has one; the live commands place them.
	nether bool
	// tall is set for a two-block plant placed with
	// enforce_placement_rules: BDS also wants air or water right above it.
	tall bool
	// hangs is set for blocks that need a sturdy block above (spore
	// blossom).
	hangs bool
	// rotated holds the block turned to each direction 0-3 when it auto
	// rotates toward the side it attaches to (cocoa).
	rotated []uint32
}

// rawSingleBlock is the JSON of a minecraft:single_block_feature.
type rawSingleBlock struct {
	Places     json.RawMessage   `json:"places_block"`
	Placement  bool              `json:"enforce_placement_rules"`
	Survive    bool              `json:"enforce_survivability_rules"`
	MayReplace []json.RawMessage `json:"may_replace"`
	Attach     *struct {
		Min    *int  `json:"min_sides_must_attach"`
		Rotate *bool `json:"auto_rotate"`
		rawAttach
	} `json:"may_attach_to"`
	Deny *rawAttach `json:"may_not_attach_to"`
}

// rawAttach is the block lists of may_attach_to and may_not_attach_to, per
// side.
type rawAttach struct {
	// All applies to every neighbour.
	All json.RawMessage `json:"all"`
	// Sides applies to the four horizontal neighbours.
	Sides json.RawMessage `json:"sides"`
	// Diagonal applies to the four same-y diagonal neighbours.
	Diagonal json.RawMessage `json:"diagonal"`
	// Top is the list for the block above.
	Top json.RawMessage `json:"top"`
	// Bottom is the list for the block below.
	Bottom json.RawMessage `json:"bottom"`
	// North is the list for the block at z-1.
	North json.RawMessage `json:"north"`
	// South is the list for the block at z+1.
	South json.RawMessage `json:"south"`
	// West is the list for the block at x-1.
	West json.RawMessage `json:"west"`
	// East is the list for the block at x+1.
	East json.RawMessage `json:"east"`
}

// firstSide is the first of the four horizontal neighbours in
// attachOffsets.
const firstSide = 6

// attachOffsets are the neighbours the attach lists test, in BDS's order:
// above, below, the four same-y diagonals, north, east, south, west.
func attachOffsets() [10][3]int32 {
	return [10][3]int32{{0, 1, 0}, {0, -1, 0}, {-1, 0, -1}, {1, 0, -1}, {-1, 0, 1}, {1, 0, 1},
		{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
}

// lists returns the blocks that match at each neighbour of attachOffsets:
// its own list joined with "all", and with "diagonal" or "sides" where they
// apply.
func (r *rawAttach) lists() [10]blockMatcher {
	all, sides, diag := parseAttachSide(r.All), parseAttachSide(r.Sides), parseAttachSide(r.Diagonal)
	var out [10]blockMatcher
	own := [10]json.RawMessage{r.Top, r.Bottom, nil, nil, nil, nil, r.North, r.East, r.South, r.West}
	for i, raw := range own {
		m := parseAttachSide(raw).union(all)
		switch {
		case i >= 2 && i < firstSide:
			m = m.union(diag)
		case i >= firstSide:
			m = m.union(sides)
		}
		out[i] = m
	}
	return out
}

// denied reports whether a neighbour of (x, y, z) matches its
// may_not_attach_to list.
func (f *singleBlockFeature) denied(w *featureWorld, x, y, z int32) bool {
	for i, d := range attachOffsets() {
		if f.deny[i].empty() {
			continue
		}
		if b, ok := w.block(x+d[0], y+d[1], z+d[2]); ok && f.deny[i].match(w.o, b) {
			return true
		}
	}
	return false
}

// rawWeightedBlock is one entry of a weighted places_block list.
type rawWeightedBlock struct {
	Block  biome.Block `json:"block"`
	Weight float32     `json:"weight"`
}

// parseAttachSide reads one side of may_attach_to: a block descriptor or a
// list of them; empty when the side is not given.
func parseAttachSide(raw json.RawMessage) blockMatcher {
	if len(raw) == 0 {
		return blockMatcher{}
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) != nil {
		arr = []json.RawMessage{raw}
	}
	return parseMatcher(arr)
}

func (o *Overworld) parseSingleBlock(raw json.RawMessage) (placer, error) {
	var r rawSingleBlock
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	var b biome.Block
	list := make([]rawWeightedBlock, 1)
	if err := json.Unmarshal(r.Places, &b); err == nil {
		list[0] = rawWeightedBlock{Block: b, Weight: 1}
	} else if json.Unmarshal(r.Places, &list) != nil || len(list) == 0 {
		return nil, nil //nolint:nilerr // skipped, not an error
	}
	f := &singleBlockFeature{mayReplace: parseMatcher(r.MayReplace), overOnly: r.Placement}
	rotate := r.Attach != nil && (r.Attach.Rotate == nil || *r.Attach.Rotate)
	for _, e := range list {
		c, ok := o.resolveChoice(e, r.Placement, r.Survive, rotate)
		if !ok {
			return nil, nil
		}
		f.choices = append(f.choices, c)
	}
	if r.Deny != nil {
		f.hasDeny, f.deny = true, r.Deny.lists()
	}
	if r.Attach != nil {
		f.hasAttach = true
		f.minAttach = 4
		if r.Attach.Min != nil {
			f.minAttach = *r.Attach.Min
		}
		f.attach = r.Attach.lists()
	}
	return f, nil
}

// resolveChoice resolves one block of a places_block list: the rules it is
// placed by with enforce_placement_rules (placement) or
// enforce_survivability_rules (survive), and its turned states with
// auto_rotate (rotate). It reports false for an unknown block.
func (o *Overworld) resolveChoice(e rawWeightedBlock, placement, survive, rotate bool) (blockChoice, bool) {
	id, ok := o.lookupBlock(e.Block)
	if !ok {
		return blockChoice{}, false
	}
	c := blockChoice{block: id, weight: e.Weight}
	if placement || survive {
		// Use the resolved name: data files may use old names (tallgrass).
		switch name := o.blockName(id); {
		case name == blockname.Deadbush, name == blockname.ShortDryGrass, name == blockname.TallDryGrass:
			// Dry grass takes the dead bush's ground (ShortDryGrassBlock's
			// mayPlaceOn).
			c.sand = true
		case soilPlants[name]:
			c.soil = true
			c.tall = placement && doublePlants[name]
		case name == blockname.SporeBlossom:
			c.hangs = true
		case name == blockname.CrimsonRoots, name == blockname.WarpedRoots, name == blockname.NetherSprouts,
			name == blockname.CrimsonFungus, name == blockname.WarpedFungus:
			c.nether = true
		}
	}
	if _, ok := e.Block.States[statename.Direction]; !rotate || !ok && !o.hasState(e.Block.Name, statename.Direction) {
		return c, true
	}
	for d := range 4 {
		st := map[string]any{}
		for k, v := range e.Block.States {
			st[k] = v
		}
		st[statename.Direction] = float64(d)
		id, ok := o.reg.Lookup(e.Block.Name, st)
		if !ok {
			c.rotated = nil
			break
		}
		c.rotated = append(c.rotated, id)
	}
	return c, true
}

// netherSoil reports whether the plants of the Nether stand on block b.
func (o *Overworld) netherSoil(b uint32) bool {
	switch o.blockName(b) {
	case blockname.CrimsonNylium, blockname.WarpedNylium, blockname.SoulSoil:
		return true
	}
	return o.hasBlockTag(b, blocks.TagDirt)
}

// doublePlants are the two-block plants: their placement rule also needs
// air or water above the lower half.
var doublePlants = map[string]bool{
	blockname.LargeFern: true, blockname.TallGrass: true, blockname.Sunflower: true,
	blockname.Lilac: true, blockname.RoseBush: true, blockname.Peony: true,
}

// soilPlants are the plants whose placement rule wants a dirt-tagged block
// below (grass, dirt, podzol, moss...).
// VERIFY: taken from the blocks' vanilla behaviour, not read from BDS.
// It stays a variable because scattered.go indexes it; it is built once and
// never written after.
var soilPlants = soilPlantSet()

// soilPlantSet builds soilPlants.
func soilPlantSet() map[string]bool {
	set := map[string]bool{}
	for _, n := range []string{
		blockname.LargeFern, blockname.TallGrass, blockname.ShortGrass, blockname.Fern, blockname.Sunflower,
		blockname.Lilac, blockname.RoseBush, blockname.Peony, blockname.Poppy, blockname.Dandelion,
		blockname.BlueOrchid, blockname.Allium, blockname.AzureBluet, blockname.RedTulip, blockname.OrangeTulip,
		blockname.WhiteTulip, blockname.PinkTulip, blockname.OxeyeDaisy, blockname.Cornflower, blockname.LilyOfTheValley,
		blockname.Torchflower, blockname.SweetBerryBush, blockname.Bush, blockname.FireflyBush, blockname.Wildflowers,
		blockname.PinkPetals, blockname.LeafLitter, blockname.OpenEyeblossom, blockname.ClosedEyeblossom, blockname.CactusFlower,
		blockname.ShortDryGrass, blockname.TallDryGrass, blockname.RedShrub,
	} {
		set[n] = true
	}
	return set
}

// fullSnowHeight is the height state of a snow layer as high as a block.
const fullSnowHeight = 7

// placedOver reports whether a placed block takes the place of block b (air,
// short grass, vines, snow below its full height...).
func (o *Overworld) placedOver(b uint32) bool {
	name := o.blockName(b)
	if !o.placedOverTypes[name] {
		return b == o.ids.air
	}
	if name != blockname.SnowLayer {
		return true
	}
	st, ok := o.reg.State(b)
	h, _ := st.Props[statename.Height].(int32)
	return ok && h < fullSnowHeight
}

// replaceableBlocks reads helix-data's list of the block types a placed block
// replaces.
func replaceableBlocks() (map[string]bool, error) {
	var doc struct {
		// Replaceable are the names of those block types.
		Replaceable []string `json:"replaceable"`
	}
	if err := itemtable.Decode("break_place", &doc); err != nil {
		return nil, fmt.Errorf("worldgen: replaceable blocks: %w", err)
	}
	set := make(map[string]bool, len(doc.Replaceable))
	for _, n := range doc.Replaceable {
		set[n] = true
	}
	return set, nil
}

func (f *singleBlockFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	// A neighbour on a may_not_attach_to list fails before the draw (matches
	// BDS: jungle grass and ferns next to podzol take no draw).
	if f.hasDeny && f.denied(w, x, y, z) {
		return blockPos{}, false
	}
	// BDS picks the block from its places_block list with one draw, even
	// when the list has a single entry, before the attach and replace checks.
	c := pickWeighted(r, f.choices, func(c blockChoice) float32 { return c.weight })
	block := c.block
	cur, ok := w.block(x, y, z)
	if !ok {
		return blockPos{}, false
	}
	if !f.mayReplace.empty() && !f.mayReplace.match(w.o, cur) || f.overOnly && !w.o.placedOver(cur) {
		return blockPos{}, false
	}
	if f.overOnly && c.soil && (w.o.isWater(cur) || w.o.isLava(cur)) {
		// A plant takes the place of air or grass, never of a liquid.
		return blockPos{}, false
	}
	if c.soil || c.sand || c.nether {
		below, ok := w.block(x, y-1, z)
		if !ok {
			return blockPos{}, false
		}
		if c.soil && !w.o.hasBlockTag(below, blocks.TagDirt) {
			return blockPos{}, false
		}
		if c.sand && !w.o.deadBushSoil(below) {
			return blockPos{}, false
		}
		if c.nether && !w.o.netherSoil(below) {
			return blockPos{}, false
		}
	}
	if c.tall {
		above, ok := w.block(x, y+1, z)
		if !ok || (above != w.o.ids.air && above != w.o.ids.water && above != w.o.ids.flowingWater) {
			return blockPos{}, false
		}
	}
	if c.hangs {
		if above, ok := w.block(x, y+1, z); !ok || !w.o.sturdyFace(above, faceDown) {
			return blockPos{}, false
		}
	}
	if f.hasAttach {
		n := 0
		for i, d := range attachOffsets() {
			if !f.attach[i].empty() {
				if b, ok := w.block(x+d[0], y+d[1], z+d[2]); !ok || !f.attach[i].match(w.o, b) {
					if i < firstSide {
						return blockPos{}, false
					}
					continue
				}
			}
			if i < firstSide {
				continue
			}
			n++
			// Each attached side turns the block to it, so the last one stays.
			// Direction 0 has the support at z+1 (south), 1 at x-1, 2 at z-1.
			if len(c.rotated) == 4 {
				block = c.rotated[(i-firstSide+2)&3]
			}
		}
		if n < f.minAttach {
			return blockPos{}, false
		}
	}
	w.set(x, y, z, block)
	return blockPos{x, y, z}, true
}

// legacyTree is one of BDS's hard-coded legacy:*_tree_feature: a tree count
// per chunk and a selector over a list of data-driven trees
// (LegacyTreeFeature).
type legacyTree struct {
	count  float32
	trees  []string
	choose func(r *rand.MT) int
}

func nextBool(r *rand.MT) bool { return r.Uint32()>>27&1 != 0 }

// legacyTrees are the legacy tree features from BDS's constructor.
// Forest and mesa plateau use the leaf-litter variants, as
// BDS does in new worlds (its constructor flag; BDS forests have leaf
// litter in the bdsdiff test world).
func legacyTrees() map[string]legacyTree {
	return map[string]legacyTree{
		"minecraft:legacy:bamboo_jungle_tree_feature": {30, []string{"fancy_oak_tree_feature", "jungle_bush_feature", "mega_jungle_tree_feature", "scatter_tall_grass_around_tree_feature"}, func(r *rand.MT) int {
			switch {
			case r.IntN(20) == 0:
				return 0
			case r.IntN(20) <= 2:
				return 1
			case r.IntN(10) > 6:
				return 3
			}
			return 2
		}},
		"minecraft:legacy:birch_forest_tree_feature": {10, []string{"select_birch_tree_feature", "birch_tree_with_beehive_feature"}, func(*rand.MT) int { return 0 }},
		"minecraft:legacy:birch_forest_mutated_tree_feature": {10, []string{"select_birch_tree_feature", "select_super_birch_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(5) == 0 {
				return 0
			}
			if nextBool(r) {
				return 1
			}
			return 0
		}},
		"minecraft:legacy:extreme_hills_plus_trees_tree_feature": {3, []string{"select_spruce_tree_feature", "fancy_oak_tree_feature", "select_oak_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(3) > 0 {
				return 0
			}
			if r.IntN(10) != 0 {
				return 2
			}
			return 1
		}},
		"minecraft:legacy:flower_forest_tree_feature": {6, []string{"select_birch_tree_feature", "fancy_oak_tree_with_optional_beehive_feature", "oak_tree_with_optional_beehive_feature"}, forestChoice},
		"minecraft:legacy:meadow_trees_feature": {0.01, []string{"fancy_oak_tree_with_beehive_feature", "super_birch_tree_with_beehive_feature"}, func(r *rand.MT) int {
			if nextBool(r) {
				return 0
			}
			return 1
		}},
		"minecraft:legacy:forest_tree_feature": {10, []string{"select_birch_tree_with_leaf_litter_feature", "fancy_oak_tree_with_leaf_litter_and_optional_beehive", "select_oak_tree_with_leaf_litter_feature"}, forestChoice},
		"minecraft:legacy:ice_tree_feature":    {0.1, []string{"select_spruce_tree_feature"}, func(*rand.MT) int { return 0 }},
		"minecraft:legacy:jungle_tree_feature": {50, []string{"fancy_oak_tree_feature", "jungle_bush_feature", "mega_jungle_tree_feature", "select_jungle_tree_feature"}, func(r *rand.MT) int {
			switch {
			case r.IntN(10) == 0:
				return 0
			case r.IntN(2) == 0:
				return 1
			case r.IntN(3) == 0:
				return 2
			}
			return 3
		}},
		"minecraft:legacy:jungle_edge_tree_feature": {2, []string{"fancy_oak_tree_with_optional_beehive_feature", "jungle_bush_feature", "select_jungle_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(10) == 0 {
				return 0
			}
			if r.IntN(2) != 0 {
				return 2
			}
			return 1
		}},
		"minecraft:legacy:mesa_plateau_stone_tree_feature": {5, []string{"select_oak_tree_with_leaf_litter_feature"}, func(*rand.MT) int { return 0 }},
		"minecraft:legacy:plains_tree_feature": {0.05, []string{"fancy_oak_tree_with_optional_beehive_feature", "select_oak_tree_feature", "oak_tree_with_beehive_feature"}, func(r *rand.MT) int {
			if r.IntN(3) == 0 {
				return 0
			}
			return 1
		}},
		"minecraft:legacy:savanna_tree_feature":         {1, []string{"savanna_tree_feature", "select_oak_tree_feature"}, savannaChoice},
		"minecraft:legacy:savanna_mutated_tree_feature": {2, []string{"savanna_tree_feature", "select_oak_tree_feature"}, savannaChoice},
		"minecraft:legacy:taiga_tree_feature": {10, []string{"pine_tree_feature", "select_spruce_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(3) == 0 {
				return 0
			}
			return 1
		}},
		"minecraft:legacy:mega_taiga_tree_feature": {10, []string{"mega_spruce_tree_feature", "mega_pine_tree_feature", "pine_tree_feature", "select_spruce_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(3) != 0 {
				if r.IntN(3) != 0 {
					return 3
				}
				return 2
			}
			if r.IntN(13) != 0 {
				return 1
			}
			return 0
		}},
		"minecraft:legacy:redwood_taiga_mutated_tree_feature": {10, []string{"mega_spruce_tree_feature", "pine_tree_feature", "select_spruce_tree_feature"}, func(r *rand.MT) int {
			if r.IntN(3) != 0 {
				if r.IntN(3) != 0 {
					return 2
				}
				return 1
			}
			return 0
		}},
	}
}

func forestChoice(r *rand.MT) int {
	if r.IntN(5) == 0 {
		return 0
	}
	if r.IntN(10) != 0 {
		return 2
	}
	return 1
}

func savannaChoice(r *rand.MT) int {
	if r.IntN(5) > 0 {
		return 0
	}
	return 1
}

type legacyTreeFeature struct {
	def legacyTree
	set *featureSet
}

// place draws the tree count, then per tree: the tree, z, x, and places it
// on the height map.
func (f *legacyTreeFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	c := f.def.count
	var n int32
	if r.IntN(10) != 0 {
		if c >= 1 {
			n = int32(c) + max(r.IntN(10), 7) - 7
		} else if c > r.Float() {
			n = 1
		}
	} else {
		n = int32(c * r.Float())
	}
	return blockPos{x, y, z}, placeLegacyTrees(w, x, z, n, r, f.set, func(r *rand.MT) string { return f.def.trees[f.def.choose(r)] })
}

// placeLegacyTrees is BDS's per-tree loop: n times, choose
// the tree, draw z then x, place it on the height map, then place
// scatter_tall_grass_around_tree_feature at the same spot (skipped by BDS
// only for the old "legacy" world generator).
func placeLegacyTrees(w *featureWorld, x, z, n int32, r *rand.MT, set *featureSet, choose func(*rand.MT) string) bool {
	grass := featureRef{"minecraft:scatter_tall_grass_around_tree_feature", set}
	placed := false
	for ; n > 0; n-- {
		tree := featureRef{"minecraft:" + choose(r), set}
		tz := z + r.IntN(14) + 1
		tx := x + r.IntN(14) + 1
		ty := w.sunlitHeight(tx, tz)
		if _, ok := tree.place(w, tx, ty, tz, r); ok {
			placed = true
		}
		grass.place(w, tx, ty, tz, r)
	}
	return placed
}

// swampFoliageFeature is minecraft:legacy:swamp_foliage_feature
// (LegacySwampFoliageFeature, place, constructor):
// ten seagrass tries 54 blocks above the origin (they find no water but
// draw), then two to four swamp trees, one in twenty a huge mushroom.
type swampFoliageFeature struct {
	set *featureSet
}

func (f *swampFoliageFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	var n int32
	if r.IntN(10) != 0 {
		n = max(r.IntN(10), 7) - 5
	} else {
		n = int32(r.Float() * 2)
	}
	seagrass := featureRef{"minecraft:seagrass_feature", f.set}
	for range 10 {
		sx := x + r.IntN(16)
		sz := z + r.IntN(16)
		seagrass.place(w, sx, y+54, sz, r)
	}
	placeLegacyTrees(w, x, z, n, r, f.set, func(r *rand.MT) string {
		if r.IntN(20) == 0 {
			return "huge_mushroom_feature"
		}
		return "swamp_tree_feature"
	})
	return blockPos{x, y, z}, true
}
