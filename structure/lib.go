package structure

import (
	"fmt"
	"io/fs"
	"sync"

	worldgen "github.com/helix-bedrock/worldgen"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/world/itemupgrader"
	"github.com/helix-bedrock/world/nbtkey"
)

// BlockEntity is the Bedrock block entity data of one block, at a world
// position. Data holds "id" and the block's fields, as the game saves them.
type BlockEntity struct {
	X, Y, Z int32
	Data    map[string]any
	// LootTable is the loot table of a container the structure fills, as a
	// Bedrock path ("loot_tables/chests/village/village_plains_house.json"),
	// empty otherwise. It is also in Data, with a LootTableSeed, so the game
	// fills the chest when it is first opened; a server that wants other
	// loot can put its own Items in Data instead.
	LootTable string
	// Joins is set on a chest a template placed, which makes a double chest
	// with one beside it (see [Lib.JoinChests]). Chests of features and of
	// structures without templates stay single.
	Joins bool
}

// Lib holds what structure templates need for one world: the block list
// and seed, and the templates prepared so far.
type Lib struct {
	reg           *blocks.Registry
	seed          int64
	names         []string
	air, water    uint32
	bedrock, lava uint32
	holdsLiquid   map[string]bool
	// oldItems brings the items of old templates up to date.
	oldItems  *itemupgrader.Upgrader
	templates sync.Map
	// popA and popB are the population seed's chunk multipliers.
	popA, popB uint32
	// packs are behaviour packs whose structures folder replaces vanilla
	// templates of the same path, later packs first; alias maps a template
	// path to the one used instead.
	packs []fs.FS
	alias map[string]string
}

// SetPacks makes templates come from the packs' structures folders first
// (as "structures/village/plains/houses/plains_small_house_1.mcstructure"
// or .nbt), the last pack winning, and alias replace template paths by
// others. It must be called before any template is used.
func (l *Lib) SetPacks(packs []fs.FS, alias map[string]string) {
	l.packs, l.alias = packs, alias
}

// readStructure reads a template file, from the packs or the embedded
// vanilla data. ext is ".nbt" or ".mcstructure".
func (l *Lib) readStructure(path, ext string) ([]byte, error) {
	for i := len(l.packs) - 1; i >= 0; i-- {
		if b, err := fs.ReadFile(l.packs[i], "structures/"+path+ext); err == nil {
			return b, nil
		}
	}
	b, err := worldgen.Data.ReadFile("vanilla/structures/" + path + ext)
	if err != nil {
		return nil, fmt.Errorf("template %s%s: %w", path, ext, err)
	}
	return b, nil
}

// resolve is the template path used for path.
func (l *Lib) resolve(path string) string {
	if to, ok := l.alias[path]; ok {
		return to
	}
	return path
}

// NewLib prepares structure templates for a world seed and block list.
func NewLib(seed int64, reg *blocks.Registry) (*Lib, error) {
	l := &Lib{reg: reg, seed: seed, names: make([]string, reg.Len())}
	for i := range l.names {
		st, _ := reg.State(uint32(i))
		l.names[i] = st.Name
	}
	l.air, _ = reg.Default(blockname.Air)
	l.water, _ = reg.Default(blockname.Water)
	l.bedrock, _ = reg.Default(blockname.Bedrock)
	l.lava, _ = reg.Default(blockname.Lava)
	m := rand.NewMT(uint32(seed))
	l.popA = m.Uint32()>>1 | 1
	l.popB = m.Uint32()>>1 | 1
	var err error
	if l.holdsLiquid, err = LoadLiquidHolders(); err != nil {
		return nil, err
	}
	if l.oldItems, err = itemupgrader.New(); err != nil {
		return nil, fmt.Errorf("worldgen: read old item names: %w", err)
	}
	return l, nil
}

// populationSeed is BDS's decoration seed of chunk (cx, cz), the seed of
// the random every structure piece is post-processed with.
func (l *Lib) populationSeed(cx, cz int32) uint32 {
	return (l.popB*uint32(cz) + l.popA*uint32(cx)) ^ uint32(l.seed)
}

// BlockName returns the block name of a state, empty for an unknown one.
func (l *Lib) BlockName(id uint32) string {
	if int(id) < len(l.names) {
		return l.names[id]
	}
	return ""
}

// IsWater reports whether a block is water, still or flowing, of any depth.
func (l *Lib) IsWater(b uint32) bool {
	return b == l.water || l.isLiquid(b, blockname.Water, blockname.FlowingWater)
}

// IsLava reports whether a block is lava, still or flowing, of any depth.
func (l *Lib) IsLava(b uint32) bool {
	return b == l.lava || l.isLiquid(b, blockname.Lava, blockname.FlowingLava)
}

// isLiquid reports whether a block is a liquid's still or flowing block.
func (l *Lib) isLiquid(b uint32, still, flowing string) bool {
	if b == l.air {
		return false
	}
	name := l.BlockName(b)
	return name == still || name == flowing
}

// HoldsWater reports whether a block keeps the water it is placed in: BDS's
// can-contain-liquid flag (Block bit 0), from blocks.json (liquid_holders).
func (l *Lib) HoldsWater(b uint32) bool {
	return b != l.air && l.holdsLiquid[l.BlockName(b)]
}

// state is a block with properties. A property the block does not have is
// left at its default, as BDS's setState does.
func (l *Lib) state(name string, props map[string]any) uint32 {
	id, ok := l.reg.Default(name)
	if !ok {
		return id
	}
	def, _ := l.reg.State(id)
	for k := range props {
		if _, ok := def.Props[k]; !ok {
			delete(props, k)
		}
	}
	if s, ok := l.reg.Lookup(name, props); ok {
		return s
	}
	return id
}

// LootTableOf is the loot table a block entity's data names, empty when it
// names none.
func LootTableOf(d map[string]any) string {
	lt, _ := d[nbtkey.LootTable].(string)
	return lt
}

// ChunkLootRandom is the random BDS draws the loot seeds of the containers
// that template pieces place in chunk (cx, cz) from, made once per chunk and
// shared by every structure placed there: a Xoroshiro seeded with the world
// seed gives two odd multipliers, and the random is reseeded with the world
// seed XOR the chunk position times them.
func (l *Lib) ChunkLootRandom(cx, cz int32) rand.Xoroshiro {
	r := rand.NewXoroshiro(rand.Seed128(l.seed))
	a := r.Uint64() | 1
	b := r.Uint64() | 1
	return rand.NewXoroshiro(rand.Seed128(l.seed ^ int64(a*uint64(int64(cx))+b*uint64(int64(cz))))) //nolint:gosec // wrapping 64-bit seed arithmetic, as BDS
}

// LootRandom is where the template pieces of one structure type draw the loot
// seeds of their containers from while a chunk is built.
type LootRandom struct {
	// Chunk is the chunk's loot random (ChunkLootRandom), shared by every
	// structure type of the chunk. Pieces that are not legacy ones use it.
	Chunk *rand.Xoroshiro
	// Legacy is the random the structure type is placed with, seeded with the
	// chunk's population seed for each type. Legacy pieces use it.
	Legacy *rand.MT
}

// LootRandom is the loot random of one structure type in chunk (cx, cz);
// chunk is the chunk's own loot random.
func (l *Lib) LootRandom(cx, cz int32, chunk *rand.Xoroshiro) *LootRandom {
	return &LootRandom{Chunk: chunk, Legacy: rand.NewMT(l.populationSeed(cx, cz))}
}

// LegacyLootSeed draws the LootTableSeed of a container that a legacy
// template places.
func LegacyLootSeed(r *rand.MT) int32 { return int32(r.Uint32() >> 1) }

// drawsLootSeed reports whether a piece draws a loot seed for a container it
// places without a loot table: chests always, and the other containers that
// can have one in pieces that are not legacy ones. Hoppers never do.
// VERIFY: seen for barrels, chests and pots, assumed for dispensers and droppers.
func drawsLootSeed(d map[string]any, legacy bool) bool {
	switch d[nbtkey.ID] {
	case nbtkey.BlockEntityChest:
		return true
	case nbtkey.BlockEntityBarrel, nbtkey.BlockEntityDispenser, nbtkey.BlockEntityDropper, nbtkey.BlockEntityDecoratedPot:
		return !legacy
	}
	return false
}

// containerLootSeed is the LootTableSeed of a container piece p places at
// (x, y, z): the next number of the random its kind of piece uses, or
// PositionSeed without one.
func (l *Lib) containerLootSeed(p *Piece, loot *LootRandom, x, y, z int32) int32 {
	switch {
	case loot == nil:
		return int32(PositionSeed(l.seed, x, y, z)) //nolint:gosec // the hash's bits as saved
	case p.Element.Legacy:
		return LegacyLootSeed(loot.Legacy)
	}
	return int32(uint32(loot.Chunk.Uint64())) //nolint:gosec // the low 32 bits, as BDS keeps them
}
