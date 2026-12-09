package overworld

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/helix-bedrock/worldgen"
	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/rand"
)

// rawCrevasse is the JSON of a minecraft:crevasse_feature. Every field is
// optional; the defaults are BDS's.
type rawCrevasse struct {
	Width      *int32       `json:"max_width"`
	Length     *int32       `json:"max_length"`
	Footprint  *int32       `json:"min_footprint"`
	Twistiness *float32     `json:"twistiness"`
	Carve      *rawIntRange `json:"carve_depth"`
	Fill       *rawIntRange `json:"fill_depth"`
	Surface    *biome.Block `json:"surface_block"`
	FillBlock  *biome.Block `json:"fill_block"`
}

// crevasseFeature cuts a winding trench into the ground, fills its bottom
// with a liquid and caps its opening with a surface block (the ice caves'
// water crevasses under brittle ice). It matches BDS 1.26.70.
type crevasseFeature struct {
	width, length, footprint int32
	twist                    float32
	carve, fill              intRange
	surface, fillBlock       uint32
	hasSurface, hasFill      bool
	// groundLike is a buildable, motion-blocking, cube-shaped block type;
	// ground is a groundLike block BDS also lists as natural terrain.
	groundLike, ground []bool
	liquid             []bool
	notReplaceable     []bool
}

func (o *Overworld) parseCrevasse(raw json.RawMessage) (placer, error) {
	r := rawCrevasse{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	f := &crevasseFeature{width: 4, length: 16, footprint: 10, twist: 4, carve: intRange{6, 10}, fill: intRange{4, 6}}
	if r.Width != nil {
		f.width = *r.Width
	}
	if r.Length != nil {
		f.length = *r.Length
	}
	if r.Footprint != nil {
		f.footprint = *r.Footprint
	}
	if r.Twistiness != nil {
		f.twist = *r.Twistiness
	}
	if r.Carve != nil {
		f.carve = intRange{r.Carve.Min, r.Carve.Max}
	}
	if r.Fill != nil {
		f.fill = intRange{r.Fill.Min, r.Fill.Max}
	}
	if r.Surface != nil {
		id, ok := o.lookupBlock(*r.Surface)
		if !ok {
			return nil, nil
		}
		f.surface, f.hasSurface = id, id != o.ids.air
	}
	if r.FillBlock != nil {
		id, ok := o.lookupBlock(*r.FillBlock)
		if !ok {
			return nil, nil
		}
		f.fillBlock, f.hasFill = id, id != o.ids.air
	}
	flags, err := blockTypeFlags()
	if err != nil {
		return nil, err
	}
	n := o.reg.Len()
	f.groundLike, f.ground = make([]bool, n), make([]bool, n)
	f.liquid, f.notReplaceable = make([]bool, n), make([]bool, n)
	for i := range n {
		s, _ := o.reg.State(uint32(i))
		fl := flags[s.Name]
		f.liquid[i] = fl.MaterialFlags&materialLiquid != 0
		f.groundLike[i] = fl.MaterialFlags&(materialNeverBuildable|materialBlocksMotion) == materialBlocksMotion &&
			fl.Properties&propertyCubeShaped != 0
		f.ground[i] = f.groundLike[i] && crevasseGround[s.Name]
		for _, tag := range o.reg.Tags(s.Name) {
			// BDS's own tag has no namespace; some block lists add one.
			if strings.TrimPrefix(tag, "minecraft:") == "not_feature_replaceable" {
				f.notReplaceable[i] = true
			}
		}
	}
	return f, nil
}

// crevasseColumn is one column of the trench: its surface block and how
// many ground blocks under it are cut.
type crevasseColumn struct {
	x, z, y, depth int32
	top            uint32
	cliff, kept    bool
}

// crevasseTable holds the columns in BDS's order (x, then z), at most one
// per column, the first one added kept.
type crevasseTable struct {
	cols  []crevasseColumn
	index map[[2]int32]int
}

func (t *crevasseTable) find(x, z int32) (int, bool) {
	i, ok := t.index[[2]int32{x, z}]
	return i, ok
}

func (f *crevasseFeature) place(w *featureWorld, ox, oy, oz int32, r *rand.MT) (blockPos, bool) {
	carve := f.carve.min
	if f.carve.max > f.carve.min {
		carve += r.IntN(f.carve.max - f.carve.min + 1)
	}
	if oy <= MinY+carve {
		return blockPos{}, false
	}
	heading := r.Float()
	fill := f.fill.min
	if f.fill.max > f.fill.min {
		fill += r.IntN(f.fill.max - f.fill.min + 1)
	}
	t := crevasseTable{index: map[[2]int32]int{}}
	if f.length >= 2 {
		f.walk(w, &t, ox, oy, oz, heading, carve, r)
	}
	cols := f.validate(&t, ox, oz)
	if cols == nil {
		if f.footprint != 0 {
			return blockPos{}, false
		}
		return blockPos{ox, oy, oz}, true
	}
	if int32(len(cols)) < f.footprint {
		return blockPos{}, false
	}
	f.carveColumns(w, &t, cols, oy-fill)
	return blockPos{ox, oy, oz}, true
}

// walk runs the two halves of the path from the origin, one each way, and
// stamps a tapering disc of columns at each step.
func (f *crevasseFeature) walk(w *featureWorld, t *crevasseTable, ox, oy, oz int32, heading float32, carve int32, r *rand.MT) {
	half := f.length / 2
	base := heading * 6.2831855
	for pass := range 2 {
		angle := float32(pass)*3.1415927 + base
		px, pz := float32(ox), float32(oz)
		var turn float32
		refY := oy
		for i := range half {
			c, s := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
			r1, r2 := r.Uint32(), r.Uint32()
			v := r.Float()
			a := float64(r1) * (1.0 / 4294967296.0)
			b := float32(float64(r2) * (1.0 / 4294967296.0))
			turn = float32(v*float32(a-float64(b)))*f.twist + turn*0.5
			px += c
			pz += s
			cx, cz := int32(math.Floor(float64(px))), int32(math.Floor(float64(pz)))
			angle += turn * 0.05
			y, ok := f.findGround(w, cx, refY, cz)
			if !ok {
				continue
			}
			refY = y
			taper := float32(float32(i)/float32(half)*-0.6) + 1
			rad := max(float32(f.width)*0.5*taper, 0.5)
			reach := int32(math.Ceil(float64(rad)))
			cap := int32(taper * float32(carve))
			for gx := cx - reach; gx <= cx+reach; gx++ {
				for gz := cz - reach; gz <= cz+reach; gz++ {
					dx, dz := gx-cx, gz-cz
					if float32(dx*dx+dz*dz) > rad*rad {
						continue
					}
					if _, ok := t.find(gx, gz); ok {
						continue
					}
					gy, ok := f.findGround(w, gx, y, gz)
					if !ok {
						continue
					}
					top, _ := w.block(gx, gy, gz)
					t.index[[2]int32{gx, gz}] = len(t.cols)
					t.cols = append(t.cols, crevasseColumn{x: gx, z: gz, y: gy, depth: f.depth(w, gx, gy, gz, cap), top: top})
				}
			}
		}
	}
}

// findGround scans down from y+4 to y-4 for a ground block under air.
func (f *crevasseFeature) findGround(w *featureWorld, x, y, z int32) (int32, bool) {
	if y+4 < MinY {
		return 0, false
	}
	b, _ := w.block(x, y+5, z)
	prevAir := b == w.o.ids.air
	for yy := y + 4; yy >= max(y-4, MinY); yy-- {
		b, _ := w.block(x, yy, z)
		if f.ground[b] && prevAir {
			return yy, true
		}
		prevAir = b == w.o.ids.air
	}
	return 0, false
}

// depth counts the ground blocks right under the surface, up to cap-1.
func (f *crevasseFeature) depth(w *featureWorld, x, y, z, cap int32) int32 {
	if cap < 2 {
		return 0
	}
	k := int32(1)
	for ; k < cap; k++ {
		b, _ := w.block(x, y-k, z)
		if !f.ground[b] {
			break
		}
	}
	return k - 1
}

// validate keeps the columns joined to the origin column through columns
// that are not cliffs (a side neighbour more than one block higher or
// lower). It returns nil when the origin column is missing or a cliff.
func (f *crevasseFeature) validate(t *crevasseTable, ox, oz int32) []int {
	sides := [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	for i := range t.cols {
		c := &t.cols[i]
		for _, s := range sides {
			if j, ok := t.find(c.x+s[0], c.z+s[1]); ok {
				if d := t.cols[j].y - c.y; d > 1 || d < -1 {
					c.cliff = true
					break
				}
			}
		}
	}
	o, ok := t.find(ox, oz)
	if !ok || t.cols[o].cliff {
		return nil
	}
	stack := []int{o}
	t.cols[o].kept = true
	for len(stack) > 0 {
		c := t.cols[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		for _, s := range sides {
			if j, ok := t.find(c.x+s[0], c.z+s[1]); ok && !t.cols[j].kept && !t.cols[j].cliff {
				t.cols[j].kept = true
				stack = append(stack, j)
			}
		}
	}
	keep := make([]int, 0, len(t.cols))
	for i := range t.cols {
		if t.cols[i].kept {
			keep = append(keep, i)
		}
	}
	// The columns placed are those kept, in table order; drop the rest so
	// the wall seal sees only them.
	t.index = make(map[[2]int32]int, len(keep))
	for _, i := range keep {
		t.index[[2]int32{t.cols[i].x, t.cols[i].z}] = i
	}
	return keep
}

// carveColumns cuts the kept columns: fill block at and under the fill
// limit, air above, side walls sealed with the column's surface block, and
// the surface block over each carved column.
func (f *crevasseFeature) carveColumns(w *featureWorld, t *crevasseTable, cols []int, fillTop int32) {
	minSurf := t.cols[cols[0]].y
	for _, i := range cols {
		minSurf = min(minSurf, t.cols[i].y)
	}
	limit := min(minSurf-1, fillTop)
	air := w.o.ids.air
	for _, i := range cols {
		c := t.cols[i]
		bottom := c.y - c.depth
		carved := false
	cells:
		for y := c.y; y >= bottom; y-- {
			if f.hasFill && y <= limit {
				f.seal(w, t, c, y, f.fillBlock)
				f.put(w, c.x, y, c.z, f.fillBlock)
				carved = true
				if y == bottom {
					if b, _ := w.block(c.x, y-1, c.z); !f.groundLike[b] && w.o.blockName(b) != w.o.blockName(f.fillBlock) {
						f.put(w, c.x, y-1, c.z, c.top)
					}
				}
				continue
			}
			for _, s := range [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				if b, _ := w.block(c.x+s[0], y, c.z+s[1]); f.liquid[b] {
					break cells
				}
			}
			f.seal(w, t, c, y, air)
			f.put(w, c.x, y, c.z, air)
			carved = true
		}
		if f.hasSurface && carved {
			if b, _ := w.block(c.x, c.y, c.z); b != f.surface {
				f.put(w, c.x, c.y, c.z, f.surface)
			}
		}
	}
}

// seal puts the column's surface block on each side of a cut cell that is
// open (not ground-like) and not part of the trench.
func (f *crevasseFeature) seal(w *featureWorld, t *crevasseTable, c crevasseColumn, y int32, with uint32) {
	for _, s := range [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		nx, nz := c.x+s[0], c.z+s[1]
		b, ok := w.block(nx, y, nz)
		if !ok || f.groundLike[b] {
			continue
		}
		if j, in := t.find(nx, nz); in {
			if n := t.cols[j]; y >= n.y-n.depth && y <= n.y {
				continue
			}
		}
		if w.o.blockName(b) == w.o.blockName(with) {
			continue
		}
		f.put(w, nx, y, nz, c.top)
	}
}

// put sets a block unless the one there is tagged not_feature_replaceable.
func (f *crevasseFeature) put(w *featureWorld, x, y, z int32, b uint32) {
	if cur, ok := w.block(x, y, z); ok && !f.notReplaceable[cur] {
		w.set(x, y, z, b)
	}
}

// crevasseGround is the natural-terrain block list BDS's crevasse ground
// test also requires, read from BDS 1.26.70.3 at runtime.
var crevasseGround = map[string]bool{
	"minecraft:andesite":               true,
	"minecraft:black_terracotta":       true,
	"minecraft:blue_terracotta":        true,
	"minecraft:brown_terracotta":       true,
	"minecraft:calcite":                true,
	"minecraft:chiseled_red_sandstone": true,
	"minecraft:chiseled_sandstone":     true,
	"minecraft:cinnabar":               true,
	"minecraft:coarse_dirt":            true,
	"minecraft:copper_ore":             true,
	"minecraft:cut_red_sandstone":      true,
	"minecraft:cut_sandstone":          true,
	"minecraft:cyan_terracotta":        true,
	"minecraft:deepslate":              true,
	"minecraft:deepslate_copper_ore":   true,
	"minecraft:deepslate_iron_ore":     true,
	"minecraft:diorite":                true,
	"minecraft:dirt":                   true,
	"minecraft:dirt_with_roots":        true,
	"minecraft:granite":                true,
	"minecraft:grass_block":            true,
	"minecraft:gravel":                 true,
	"minecraft:gray_terracotta":        true,
	"minecraft:green_terracotta":       true,
	"minecraft:hardened_clay":          true,
	"minecraft:iron_ore":               true,
	"minecraft:light_blue_terracotta":  true,
	"minecraft:light_gray_terracotta":  true,
	"minecraft:lime_terracotta":        true,
	"minecraft:magenta_terracotta":     true,
	"minecraft:mud":                    true,
	"minecraft:mycelium":               true,
	"minecraft:orange_terracotta":      true,
	"minecraft:packed_ice":             true,
	"minecraft:pink_terracotta":        true,
	"minecraft:podzol":                 true,
	"minecraft:purple_terracotta":      true,
	"minecraft:raw_copper_block":       true,
	"minecraft:raw_iron_block":         true,
	"minecraft:red_sand":               true,
	"minecraft:red_sandstone":          true,
	"minecraft:red_terracotta":         true,
	"minecraft:sand":                   true,
	"minecraft:sandstone":              true,
	"minecraft:smooth_red_sandstone":   true,
	"minecraft:smooth_sandstone":       true,
	"minecraft:snow":                   true,
	"minecraft:snow_layer":             true,
	"minecraft:stone":                  true,
	"minecraft:sulfur":                 true,
	"minecraft:suspicious_sand":        true,
	"minecraft:tuff":                   true,
	"minecraft:white_terracotta":       true,
	"minecraft:yellow_terracotta":      true,
}

// blockTypeFlags reads helix-data's table of BDS block type flags: the
// block property bits and the material flag byte of each block type.
func blockTypeFlags() (map[string]blockFlags, error) {
	raw, err := worldgen.Data.ReadFile("bds/block_type_flags.json")
	if err != nil {
		return nil, fmt.Errorf("block type flags: %w", err)
	}
	var t struct {
		Blocks map[string]blockFlags `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("block type flags: %w", err)
	}
	return t.Blocks, nil
}

// blockFlags is one block type's entry in block_type_flags.json.
type blockFlags struct {
	Properties    uint64 `json:"properties"`
	MaterialFlags uint8  `json:"material_flags"`
}

// Bits of blockFlags, BDS's numbering (see block_type_flags.json).
const (
	propertyCubeShaped     = 1 << 18
	materialNeverBuildable = 1 << 0
	materialLiquid         = 1 << 1
	materialBlocksMotion   = 1 << 2
)
