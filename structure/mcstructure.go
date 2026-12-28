package structure

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/helix-bedrock/worldgen/blocks"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// MCStructure is a Bedrock .mcstructure template (the format BDS's own
// structure templates use, such as the sulfur springs), resolved to
// registry states.
type MCStructure struct {
	Size [3]int32
	// blocks holds the layer 0 block of every cell, x outermost, then y,
	// then z (index z + sizeZ*(y + sizeY*x)); voidCell marks a cell the
	// template leaves alone.
	Blocks []uint32
	// wet has a bit per cell whose layer 1 is water: a block that holds
	// water (the sulfur springs' spikes) placed waterlogged.
	wet []uint64
	// Extras lists the cells with a block entity or pending block ticks
	// (the springs' potent sulfur), by cell index.
	Extras []CellExtra
}

// CellExtra is what a template cell carries besides its block: its block
// entity, if any, and the delays of its pending block ticks.
type CellExtra struct {
	X, Y, Z int32
	// Entity is the block_entity_data compound; its x, y, z are the
	// template's own and must be replaced by the placed position.
	Entity map[string]any
	Ticks  []int32
}

// VoidCell marks a template cell that places no block.
const VoidCell = ^uint32(0)

// Cell returns the block at a template position, or voidCell.
func (t *MCStructure) Cell(x, y, z int32) uint32 {
	if x < 0 || y < 0 || z < 0 || x >= t.Size[0] || y >= t.Size[1] || z >= t.Size[2] {
		return VoidCell
	}
	return t.Blocks[z+t.Size[2]*(y+t.Size[1]*x)]
}

// Wet reports whether a template cell's layer 1 is water.
func (t *MCStructure) Wet(x, y, z int32) bool {
	if x < 0 || y < 0 || z < 0 || x >= t.Size[0] || y >= t.Size[1] || z >= t.Size[2] || t.wet == nil {
		return false
	}
	i := z + t.Size[2]*(y+t.Size[1]*x)
	return t.wet[i>>6]&(1<<(i&63)) != 0
}

// LoadMCStructure reads an .mcstructure file from the embedded data. Palette
// states the registry does not know become void.
func (l *Lib) LoadMCStructure(path string) (*MCStructure, error) {
	path = l.resolve(path)
	raw, err := l.readStructure(path, ".mcstructure")
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	root, err := blocks.ReadNBTLittle(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	size, ok := IntList(root[nbtkey.Size], 3)
	if !ok {
		return nil, fmt.Errorf("mcstructure %s: bad size", path)
	}
	t := &MCStructure{}
	copy(t.Size[:], size)
	st, err := mcStructureBody(root)
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	layers, _ := st[nbtkey.BlockIndices].([]any)
	if len(layers) == 0 {
		return nil, fmt.Errorf("mcstructure %s: no block indices", path)
	}
	idx, _ := layers[0].([]any)
	n := int(t.Size[0]) * int(t.Size[1]) * int(t.Size[2])
	if len(idx) != n {
		return nil, fmt.Errorf("mcstructure %s: %d block indices for %d cells", path, len(idx), n)
	}
	pal, _ := st[nbtkey.Palette].(map[string]any)
	def, _ := pal[nbtkey.DefaultPalette].(map[string]any)
	list, _ := def[nbtkey.BlockPalette].([]any)
	states := make([]uint32, len(list))
	for i, e := range list {
		states[i] = VoidCell
		m, _ := e.(map[string]any)
		name, _ := m[nbtkey.BlockName].(string)
		props, _ := m[nbtkey.States].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		if id, ok := l.reg.ByHash(blocks.Hash(blocks.State{Name: name, Props: props})); ok {
			states[i] = id
		}
	}
	t.Blocks = make([]uint32, n)
	for i, v := range idx {
		t.Blocks[i] = VoidCell
		if k, ok := v.(int32); ok && k >= 0 && int(k) < len(states) {
			t.Blocks[i] = states[k]
		}
	}
	if len(layers) > 1 {
		t.wet = wetCells(layers[1], list, n)
	}
	pos, _ := def[nbtkey.BlockPositionData].(map[string]any)
	t.Extras = cellExtras(pos, t.Size, n)
	return t, nil
}

// wetCells returns a bit per cell whose layer 1 index names water (still or
// flowing), or nil when none does. Bedrock keeps a waterlogged block's water
// there.
func wetCells(layer any, palette []any, n int) []uint64 {
	idx, _ := layer.([]any)
	if len(idx) != n {
		return nil
	}
	water := make([]bool, len(palette))
	for i, e := range palette {
		m, _ := e.(map[string]any)
		name, _ := m[nbtkey.BlockName].(string)
		water[i] = name == blockname.Water || name == blockname.FlowingWater
	}
	var wet []uint64
	for i, v := range idx {
		k, ok := v.(int32)
		if !ok || k < 0 || int(k) >= len(water) || !water[k] {
			continue
		}
		if wet == nil {
			wet = make([]uint64, (n+63)/64)
		}
		wet[i>>6] |= 1 << (i & 63)
	}
	return wet
}

// cellExtras reads block_position_data: each cell's block_entity_data and
// the tick_delay of each tick_queue_data entry.
func cellExtras(pos map[string]any, size [3]int32, n int) []CellExtra {
	var out []CellExtra
	for key, v := range pos {
		i64, err := strconv.ParseInt(key, 10, 32)
		d, ok := v.(map[string]any)
		if err != nil || !ok || i64 < 0 || i64 >= int64(n) {
			continue
		}
		i := int32(i64)
		e := CellExtra{X: i / (size[1] * size[2]), Y: i / size[2] % size[1], Z: i % size[2]}
		e.Entity, _ = d[nbtkey.BlockEntityData].(map[string]any)
		ticks, _ := d["tick_queue_data"].([]any)
		for _, tv := range ticks {
			if tm, ok := tv.(map[string]any); ok {
				e.Ticks = append(e.Ticks, NBTInt(tm["tick_delay"]))
			}
		}
		if e.Entity != nil || len(e.Ticks) > 0 {
			out = append(out, e)
		}
	}
	// Map order is random; keep placement reproducible.
	slices.SortFunc(out, func(a, b CellExtra) int {
		return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z))
	})
	return out
}

// maxMCStructure caps an inflated structure, so a small file cannot expand
// without bound.
const maxMCStructure = 64 << 20

// mcStructureBody returns the structure compound of an .mcstructure root.
// Since 1.26.60 a file may set compression to 1: structure is then a byte
// array holding the compound as zlib-compressed little-endian NBT (BDS);
// 0 or no compression tag is the plain compound.
func mcStructureBody(root map[string]any) (map[string]any, error) {
	comp := int32(0)
	if v, ok := root["compression"]; ok {
		if comp, ok = v.(int32); !ok {
			return nil, fmt.Errorf("compression must be an integer: 0 (none) or 1 (zlib)")
		}
	}
	switch comp {
	case 0:
		st, ok := root[nbtkey.Structure].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("no structure compound")
		}
		return st, nil
	case 1:
		raw, ok := root[nbtkey.Structure].([]byte)
		if !ok || len(raw) == 0 {
			return nil, fmt.Errorf("invalid zlib-compressed structure")
		}
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid zlib-compressed structure: %w", err)
		}
		data, err := io.ReadAll(io.LimitReader(zr, maxMCStructure+1))
		if cerr := zr.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, fmt.Errorf("invalid zlib-compressed structure: %w", err)
		}
		if len(data) > maxMCStructure {
			return nil, fmt.Errorf("zlib-compressed structure over %d bytes", maxMCStructure)
		}
		st, err := blocks.ReadNBTLittle(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("zlib-compressed structure does not hold an NBT compound: %w", err)
		}
		return st, nil
	}
	return nil, fmt.Errorf("compression must be 0 (none) or 1 (zlib), not %d", comp)
}

// mcJigsawFacing names a Bedrock jigsaw's facing_direction.
func mcJigsawFacing() [6]string { return [6]string{"down", "up", "north", "south", "west", "east"} }

// LoadMCTemplate reads an .mcstructure file as a jigsaw template, with its
// block names and its jigsaws' block entity data, for pool elements BDS
// keeps in that format (the bastion's mobs), and the mobs saved in it.
func LoadMCTemplate(path string) (*Template, error) { return (&Lib{}).loadMCTemplate(path) }

// loadMCTemplate is LoadMCTemplate reading from the Lib's packs first.
func (l *Lib) loadMCTemplate(path string) (*Template, error) {
	raw, err := l.readStructure(path, ".mcstructure")
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	root, err := blocks.ReadNBTLittle(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	size, ok := IntList(root[nbtkey.Size], 3)
	if !ok {
		return nil, fmt.Errorf("mcstructure %s: bad size", path)
	}
	t := &Template{Bedrock: true}
	copy(t.Size[:], size)
	st, err := mcStructureBody(root)
	if err != nil {
		return nil, fmt.Errorf("mcstructure %s: %w", path, err)
	}
	layers, _ := st[nbtkey.BlockIndices].([]any)
	if len(layers) == 0 {
		return nil, fmt.Errorf("mcstructure %s: no block indices", path)
	}
	idx, _ := layers[0].([]any)
	if len(idx) != int(t.Size[0]*t.Size[1]*t.Size[2]) {
		return nil, fmt.Errorf("mcstructure %s: %d block indices for size %v", path, len(idx), t.Size)
	}
	pal, _ := st[nbtkey.Palette].(map[string]any)
	def, _ := pal[nbtkey.DefaultPalette].(map[string]any)
	list, _ := def[nbtkey.BlockPalette].([]any)
	for _, e := range list {
		m, _ := e.(map[string]any)
		name, _ := m[nbtkey.BlockName].(string)
		props, _ := m[nbtkey.States].(map[string]any)
		ts := TemplateState{Name: name, Props: map[string]string{}}
		if name == blockname.Jigsaw {
			// The rotation state is the top, south first, clockwise: it turns the
			// bastion's mobs whose spot is an aligned jigsaw, measured on BDS
			// 1.26.70 for the one value they have.
			f, r := NBTInt(props[statename.FacingDirection]), NBTInt(props[statename.Rotation])
			if facings := mcJigsawFacing(); f >= 0 && f < int32(len(facings)) {
				ts.Props["orientation"] = facings[f] + "_" + Opposite(Horizontal()[r&3])
			}
		}
		t.Palette = append(t.Palette, ts)
	}
	pos, _ := def[nbtkey.BlockPositionData].(map[string]any)
	for i, v := range idx {
		k, ok := v.(int32)
		if !ok || k < 0 || int(k) >= len(t.Palette) {
			continue
		}
		x := int32(i) / (t.Size[1] * t.Size[2])
		y := int32(i) / t.Size[2] % t.Size[1]
		z := int32(i) % t.Size[2]
		b := TemplateBlock{Pos: [3]int32{x, y, z}, State: k}
		if d, ok := pos[strconv.Itoa(i)].(map[string]any); ok {
			b.NBT, _ = d[nbtkey.BlockEntityData].(map[string]any)
		}
		t.Blocks = append(t.Blocks, b)
	}
	origin, _ := floatList(root[nbtkey.StructureWorldOrigin], len(t.Size))
	ents, _ := st[nbtkey.Entities].([]any)
	for i, e := range ents {
		saved, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("mcstructure %s: entity %d is not a compound", path, i)
		}
		pos, ok := floatList(saved[nbtkey.Pos], len(t.Size))
		if !ok || origin == nil {
			return nil, fmt.Errorf("mcstructure %s: entity %d has no place", path, i)
		}
		te := TemplateEntity{NBT: saved}
		for k := range te.Pos {
			te.Pos[k] = pos[k] - origin[k]
			te.BlockPos[k] = int32(math.Floor(te.Pos[k]))
			te.Origin[k] = origin[k]
		}
		t.Entities = append(t.Entities, te)
	}
	return t, nil
}
