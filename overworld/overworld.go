// Package overworld generates the vanilla Bedrock Overworld. It depends on
// nothing but the standard library and a block list exported from BDS, so
// any server can use it. See STATUS.md for what is generated.
package overworld

import (
	"fmt"
	"math"
	"strings"
	"sync"

	worldgen "github.com/helix-bedrock/worldgen"
	"github.com/helix-bedrock/worldgen/biome"
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/internal/lru"
	"github.com/helix-bedrock/worldgen/noise"
	"github.com/helix-bedrock/worldgen/overworld/terrain"
	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/blocktable"
	"github.com/helix-bedrock/helix-data/jigsawtable"
	"github.com/helix-bedrock/helix-data/statename"
)

// Overworld dimensions.
const (
	MinY     = -64
	MaxY     = 320
	Height   = MaxY - MinY
	SeaLevel = 63
)

// BlockEntity is the Bedrock block entity data of one block a structure
// placed.
type BlockEntity = structure.BlockEntity

// Chunk is the generator output for one 16x16 column. Blocks holds registry
// indices (16 bits, which halves the memory of cached chunks; NewOverworld
// refuses larger registries), index (y-MinY)<<8 | z<<4 | x. Biomes holds one biome ID per
// block, same index: BDS stores biomes per block (see fillBiomes).
type Chunk struct {
	Blocks [16 * 16 * Height]uint16
	Biomes [16 * 16 * Height]uint16
	// Water has one bit per block, same index as Blocks: set where the
	// block also holds source water (BDS's second block layer), as kelp,
	// seagrass and coral fans placed in the sea do.
	Water [16 * 16 * Height / 64]uint64
	// BlockEntities are the block entities of blocks structures placed
	// (beds, bells, chests...): the client draws these blocks from them.
	BlockEntities []structure.BlockEntity
	// Entities are the mobs structures placed in the chunk (villagers, iron
	// golems, pillagers...), for the server to spawn when the chunk is
	// generated.
	Entities []structure.EntitySpawn
	// Ticks are the block ticks generation left pending in the chunk, as BDS
	// saves them with it: the springs, and the aquifer water and lava the
	// terrain and the carvers place where BDS marks it as needing a tick
	// (near a cell edge, and the top layer of the lava sea), so they flow
	// once the world runs. A server runs them in its own block ticks.
	Ticks []Tick
	// ground is the height of the noise terrain, nil where it is still the
	// height of the chunk.
	ground *groundHeights
}

// Tick is a block tick generation left pending: the block at X, Y, Z, as
// placed, ticks Delay ticks after the chunk starts ticking. Like a pending
// tick in BDS, it only runs if that block is still there.
type Tick struct {
	X, Y, Z int32
	Block   uint32
	Delay   int32
}

// Waterlogged reports whether the block at local (x, z) and world y also
// holds source water.
func (c *Chunk) Waterlogged(x, y, z int) bool {
	i := (y-MinY)<<8 | z<<4 | x
	return c.Water[i>>6]&(1<<(i&63)) != 0
}

// Biome returns the biome ID at local (x, z) and world y.
func (c *Chunk) Biome(x, y, z int) uint32 {
	return uint32(c.Biomes[(y-MinY)<<8|z<<4|x])
}

// Block returns the state index at local (x, z) and world y.
func (c *Chunk) Block(x, y, z int) uint32 {
	return uint32(c.Blocks[(y-MinY)<<8|z<<4|x])
}

func (c *Chunk) set(x, y, z int, s uint32) {
	c.Blocks[(y-MinY)<<8|z<<4|x] = uint16(s)
}

// Option changes how an Overworld generates. Without options it matches BDS.
type Option func(*options)

type options struct {
	houseChests     bool
	houseChestsPick func(house string) bool
	cfg             *Config
}

// WithHouseChests gives village houses that have no chest in vanilla a
// chest, with its village's house loot table ("loot_tables/chests/village/
// village_<type>_house.json"). pick chooses the houses: it gets the house's
// template name ("village/plains/houses/plains_small_house_1") and returns
// true for those that get a chest; nil picks every house. Houses that have
// a chest in vanilla keep only that one, and farms, pens and other pieces
// with no inside get none. This departs from BDS, which leaves most houses
// without a chest. pick may be called from many goroutines at once.
func WithHouseChests(pick func(house string) bool) Option {
	return func(o *options) { o.houseChests, o.houseChestsPick = true, pick }
}

// Overworld generates overworld chunks for one world seed. GenerateChunk may
// be called from many goroutines at once.
type Overworld struct {
	opts options
	// skip and gates are the Config's step and structure changes.
	skip    Steps
	terrain Terrain
	// seaLevel and seaFluid are the sea's height and block (Terrain).
	seaLevel int32
	seaFluid uint32
	gates    *structure.Gate
	// place is each structure kind's placement grid (see placementSlot).
	place [structKindCount]startGrid
	// forced are the PlaceAt starts by kind and placement region.
	forced    [structKindCount]map[[2]int32][2]int32
	anyForced bool
	// forcedStrongholds are the placed strongholds, sorted, so they are
	// visited in the same order on every run.
	forcedStrongholds [][2]int32
	// loot maps loot tables to the Config's replacements; swaps are each
	// kind's block swaps, by state; snapshots pools blockSnapshots.
	loot      map[string]string
	swaps     [structKindCount]map[uint32]uint32
	snapshots sync.Pool

	// overlays pools featureWorld overlay arrays (about 500 KB each).
	overlays sync.Pool
	// writeBufs holds *writeBuf of finished origins.
	writeBufs sync.Pool

	seed    int64
	reg     *blocks.Registry
	ids     blockIDs
	shape   *terrain.Shape
	climate climate
	// columns keeps what climate gives near the chunks at work.
	columns *columnCache
	// aquifers holds released *aquifer, for newAquifer.
	aquifers     sync.Pool
	blended      *noise.Blended
	deepRand     rand.Positional
	biomes       *biome.Tree
	caves        caveNoises
	ores         oreNoises
	aquiferNoise aquiferNoises
	carvers      []*caveCarver
	// canyonSquares and mineshaftSquares hold the canyons and the chunks with a mineshaft of the
	// squares last asked for; see startSquare.
	canyonSquares    lru.LRU[[]canyonStart]
	mineshaftSquares lru.LRU[*mineshaftSquare]
	surfaces         []*biomeSurface
	subsurfaces      []*biomeSurface
	surfNoise        surfaceNoises
	rules            *featureRules
	features         *featureSet
	// names is each block state's block name, for feature replace rules.
	names []string
	// kinds is the kind of each block state, for the blocks that join others.
	kinds []blocks.Shape
	// joins is what each block state lets join it.
	joins *structure.Joins
	// villageBiome marks the biomes with a minecraft:village_type;
	// villageType holds its type.
	villageBiome []bool
	// vanillaVillageBiome is villageBiome before the Config's SetBiomes.
	vanillaVillageBiome []bool
	villageType         []string
	// scatterKind is each biome's scattered feature kind (scattered.go).
	scatterKind []uint8
	// ruinBiome is each biome's ocean ruin settings; monumentDeep and
	// monumentWater the monument biome sets; holdsLiquid the blocks that
	// can be waterlogged (oceanruin.go).
	ruinBiome []ruinBiome
	// outsideBiome is the biome BDS finds above and below the world: ocean.
	outsideBiome uint32
	// ruinOcean is a plain ocean's ruin settings, for ruins the Config
	// places outside the ruin biomes.
	ruinOcean                   ruinBiome
	monumentDeep, monumentWater []bool
	holdsLiquid                 map[string]bool
	// waterPlant holds, by state, the holds* bits: which water plants may
	// stand on it.
	waterPlant []uint8
	// typeProperties holds, by state, the property bits of its block type
	// (blocks.Property...).
	typeProperties []uint32
	// support holds, by state, a bit per face (1<<face, faceDown first) that
	// holds a block at its centre.
	support []uint8
	// fullSupport is support for the blocks that need a whole face.
	fullSupport []uint8
	// ruins holds each ruin start's pieces by start chunk.
	ruins lru.Recent
	// shipBiome and shipBeach are the shipwreck biome sets; ships holds
	// each shipwreck start's layout by start chunk (shipwreck.go).
	shipBiome, shipBeach []bool
	ships                lru.Recent
	// treasureBiome is the buried treasure biome set.
	treasureBiome []bool
	// monuments holds each ocean monument start's layout by start chunk.
	monuments lru.Recent
	// outpostBiome is the pillager outpost biome set; outposts holds each
	// outpost start's pieces by start chunk.
	outpostBiome []bool
	outposts     lru.Recent
	// outpostTowers holds each outpost's watchtower box (structure.Box, its
	// ruinAreas holds the boxes StructuresIn gives the ocean ruins, by start chunk
	// (map[[2]int32]structure.Box).
	ruinAreas lru.Recent
	// height set) by start chunk, for its spawn areas; an absent tower is
	// stored as an empty box.
	outpostTowers lru.Recent
	// portals holds each built ruined portal by start chunk.
	portals lru.Recent
	// mansionBiome is the woodland mansion biome set; mansions holds each
	// mansion start's layout by start chunk.
	mansionBiome []bool
	mansions     lru.Recent
	// shFirst holds the first three strongholds' chunks, found once;
	// strongholds holds each assembled stronghold by its start chunk.
	// dataJigsaws are the data-driven jigsaw structures (trail ruins,
	// trial chambers).
	dataJigsaws []*djDef
	shFirstOnce sync.Once
	shFirst     [][2]int32
	strongholds lru.Recent
	// jigsaw is the village pools and elements; templates caches prepared
	// templates by path and villages assembled villages by start chunk.
	jigsaw *structure.JigsawData
	// st prepares the structure templates.
	st       *structure.Lib
	villages lru.Recent
	// city is the ancient city pools and elements; cities holds assembled
	// cities by start chunk.
	city   *structure.JigsawData
	cities lru.Recent
	// plainHeights caches surfaceNoStructures height maps by chunk.
	plainHeights lru.LRU[*[256]int16]
	// kernel is the beard kernel of terrain adjustments.
	kernel []float32
	// encTable is the falloff table of terrain encapsulation
	// (encapsulateTable).
	encTable []float32
	// mineshafts holds assembled mineshafts by start chunk.
	mineshafts lru.Recent
	// deepDark is the deep dark's biome ID; no mineshaft piece is built
	// there.
	deepDark uint32
	// cityBiome, when set by the Config, replaces the deep dark as the
	// ancient cities' biomes.
	cityBiome []bool
	// soilPlant is soilPlants by state, for applying placements.
	soilPlant []bool
	// plantHalf marks the halves of each two-block soil plant (sunflower,
	// tall grass, large fern...), for applying placements.
	plantHalf []uint8
	// blockTags are block tags by block name, without "minecraft:".
	blockTags map[string][]string
	// snowlogs are the plants snow settles into, by block name.
	snowlogs map[string]bool
	// placedOverTypes are the block types a placed block replaces (see
	// placedOver).
	placedOverTypes map[string]bool
	// biomeTags are biome tags by biome ID.
	biomeTags [][]string
}

type blockIDs struct {
	air, stone, deepslate, water, bedrock, grass, dirt, sand, gravel uint32

	redSand, suspiciousSand, sandstone, redSandstone uint32
	flowingWater, lava, flowingLava                  uint32
	ice, packedIce, blueIce, snow                    uint32
	netherrack, coarseDirt, cobblestone              uint32
	// replaceable is the stone family surface builders paint over.
	replaceable []uint32
	// terracotta is indexed by dye colour (0 white ... 15 black).
	terracotta [16]uint32
	mycelium   uint32
	// magma and bubbleColumn (drag_down) are 0 when the block list lacks them.
	magma, bubbleColumn uint32
	// carvable is the set of blocks cave carvers may cut.
	carvable map[uint32]struct{}
	// canyonCarvable is the set canyons may cut (a different list).
	canyonCarvable map[uint32]struct{}
	// veins are the copper (0) and iron (1) ore vein rows.
	veins [2]oreVein
}

func terracottaColours() [16]string {
	return [16]string{
		"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
		"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
	}
}

// blockSet is a set of block states.
type blockSet = map[uint32]setMember

// setMember is the value of a set entry.
type setMember = struct{}

// caveCarverParams are the settings that differ between the overworld's
// two cave carvers: the feature's skip chance and its height limit.
type caveCarverParams struct {
	skip   uint32
	height int32
}

// overworldCaveCarvers are the underground_cave_carver_feature and
// underground_extra_cave_carver_feature settings, in order.
func overworldCaveCarvers() [2]caveCarverParams {
	return [2]caveCarverParams{{33, 236}, {66, 103}}
}

// resolveVein looks up the blocks of an ore vein row.
func resolveVein(reg *blocks.Registry, ore, raw, filler string, minY, maxY int32) (oreVein, error) {
	v := oreVein{minY: minY, maxY: maxY}
	err := reg.Resolve(
		blocks.Want{Dst: &v.ore, Name: ore},
		blocks.Want{Dst: &v.raw, Name: raw},
		blocks.Want{Dst: &v.filler, Name: filler},
	)
	return v, err
}

// NewOverworld builds the noise for a seed. reg must contain the vanilla
// blocks the generator places; biomeIDs maps biome names (no "minecraft:"
// prefix) to numeric IDs, as from biome.LoadIDs.
func NewOverworld(seed int64, reg *blocks.Registry, biomeIDs map[string]uint32, opts ...Option) (*Overworld, error) {
	if reg.Len() > 1<<16 {
		return nil, fmt.Errorf("worldgen: %d block states do not fit the 16-bit chunk storage", reg.Len())
	}
	o := &Overworld{seed: seed, reg: reg, shape: terrain.NewShape(), plainHeights: lru.New[*[256]int16](1024),
		canyonSquares: lru.New[[]canyonStart](startSquares), mineshaftSquares: lru.New[*mineshaftSquare](startSquares)}
	for _, opt := range opts {
		opt(&o.opts)
	}
	if o.opts.cfg == nil {
		o.opts.cfg = Vanilla()
	}
	cfg := o.opts.cfg
	o.skip = cfg.Skip
	var err error
	if o.gates, err = newStructGates(&cfg.Structures, cfg.Skip.Structures, cfg.Logger); err != nil {
		return nil, err
	}
	o.place = vanillaPlacements()
	entries, err := cfg.biomeEntries(biome.Entries(), biomeIDs)
	if err != nil {
		return nil, err
	}
	for name, id := range biomeIDs {
		if id >= 1<<16 {
			return nil, fmt.Errorf("worldgen: biome %s has ID %d, over the 16 bits PackedChunk stores", name, id)
		}
	}
	if miss := biome.Missing(biome.Entries(), biomeIDs); len(miss) > 0 {
		return nil, fmt.Errorf("worldgen: biomes missing from the biome list: %v", miss)
	}
	o.biomes = biome.NewTree(entries, biomeIDs)
	o.deepDark = math.MaxUint32
	if id, ok := biomeIDs[biome.DeepDark]; ok {
		o.deepDark = id
	}
	names := []blocks.Want{
		{Dst: &o.ids.air, Name: blockname.Air},
		{Dst: &o.ids.stone, Name: blockname.Stone},
		{Dst: &o.ids.deepslate, Name: blockname.Deepslate},
		{Dst: &o.ids.water, Name: blockname.Water},
		{Dst: &o.ids.bedrock, Name: blockname.Bedrock},
		{Dst: &o.ids.grass, Name: blockname.GrassBlock},
		{Dst: &o.ids.dirt, Name: blockname.Dirt},
		{Dst: &o.ids.sand, Name: blockname.Sand},
		{Dst: &o.ids.gravel, Name: blockname.Gravel},
		{Dst: &o.ids.redSand, Name: blockname.RedSand},
		{Dst: &o.ids.suspiciousSand, Name: blockname.SuspiciousSand},
		{Dst: &o.ids.sandstone, Name: blockname.Sandstone},
		{Dst: &o.ids.redSandstone, Name: blockname.RedSandstone},
		{Dst: &o.ids.flowingWater, Name: blockname.FlowingWater},
		{Dst: &o.ids.lava, Name: blockname.Lava},
		{Dst: &o.ids.flowingLava, Name: blockname.FlowingLava},
		{Dst: &o.ids.ice, Name: blockname.Ice},
		{Dst: &o.ids.packedIce, Name: blockname.PackedIce},
		{Dst: &o.ids.blueIce, Name: blockname.BlueIce},
		{Dst: &o.ids.snow, Name: blockname.Snow},
		{Dst: &o.ids.netherrack, Name: blockname.Netherrack},
		{Dst: &o.ids.coarseDirt, Name: blockname.CoarseDirt},
		{Dst: &o.ids.cobblestone, Name: blockname.Cobblestone},
		{Dst: &o.ids.mycelium, Name: blockname.Mycelium},
	}
	for i, c := range terracottaColours() {
		names = append(names, blocks.Want{Dst: &o.ids.terracotta[i], Name: "minecraft:" + c + "_terracotta"})
	}
	if err := reg.Resolve(names...); err != nil {
		return nil, err
	}
	o.terrain, o.seaLevel, o.seaFluid = cfg.Terrain, SeaLevel, o.ids.water
	if cfg.Terrain.SeaLevel != 0 {
		if cfg.Terrain.SeaLevel <= MinY || cfg.Terrain.SeaLevel > MaxY {
			return nil, fmt.Errorf("worldgen: sea level %d is outside the world (%d to %d)", cfg.Terrain.SeaLevel, MinY+1, MaxY)
		}
		o.seaLevel = cfg.Terrain.SeaLevel
	}
	if cfg.Terrain.SeaBlock != "" {
		id, ok := reg.Default(fullID(cfg.Terrain.SeaBlock))
		if !ok {
			return nil, fmt.Errorf("worldgen: unknown sea block %q", cfg.Terrain.SeaBlock)
		}
		o.seaFluid = id
	}
	o.ids.magma, _ = reg.Default(blockname.Magma)
	o.ids.bubbleColumn, _ = reg.Lookup(blockname.BubbleColumn, map[string]any{statename.DragDown: true})
	for _, n := range []string{blockname.Stone, blockname.Granite, blockname.PolishedGranite, blockname.Diorite, blockname.PolishedDiorite, blockname.Andesite, blockname.PolishedAndesite} {
		id, ok := reg.Default(n)
		if !ok {
			return nil, fmt.Errorf("worldgen: block %s missing from the block list", n)
		}
		o.ids.replaceable = append(o.ids.replaceable, id)
	}

	// The named noises hang off a fork of the seeded generator (its next two
	// outputs), not off the seed state itself.
	lo, hi := rand.Seed128(seed)
	seeded := rand.NewXoroshiro(lo, hi)
	world := seeded.Fork()
	o.climate, o.columns = newClimate(world), new(columnCache)
	o.caves = newCaveNoises(world)
	o.ores = newOreNoises(world)
	o.aquiferNoise = newAquiferNoises(world)
	// BDS: the blocks cave carvers may cut.
	o.ids.carvable = blockSet{}
	for _, n := range carvableBlocks() {
		id, ok := reg.Default(n)
		if !ok {
			return nil, fmt.Errorf("worldgen: block %s missing from the block list", n)
		}
		o.ids.carvable[id] = setMember{}
	}
	o.ids.canyonCarvable = blockSet{}
	for _, n := range canyonCarvableBlocks() {
		id, ok := reg.Default(n)
		if !ok {
			return nil, fmt.Errorf("worldgen: block %s missing from the block list", n)
		}
		o.ids.canyonCarvable[id] = setMember{}
	}
	if o.ids.veins[0], err = resolveVein(reg, blockname.CopperOre, blockname.RawCopperBlock, blockname.Granite, 0, 50); err != nil {
		return nil, err
	}
	if o.ids.veins[1], err = resolveVein(reg, blockname.DeepslateIronOre, blockname.RawIronBlock, blockname.Tuff, -60, -8); err != nil {
		return nil, err
	}
	terrainRand := world.FromHash("minecraft:terrain")
	o.blended = noise.NewBlended(&terrainRand)
	deep := world.FromHash("minecraft:depth_based_layer")
	o.deepRand = deep.Fork()

	data := worldgen.WithExperiments(cfg.Experiments.names()...)
	defs, err := biome.LoadDefs(data, "vanilla/biomes")
	if err != nil {
		return nil, err
	}
	if err := cfg.biomeDefs(defs); err != nil {
		return nil, err
	}
	o.surfNoise = newSurfaceNoises(seed, world)
	// The overworld's cave carver features (vanilla features
	// underground_cave_carver_feature and underground_extra_cave_carver_feature).
	for _, c := range overworldCaveCarvers() {
		cv, err := newCaveCarver(o, c.skip, c.height, [2]float32{0.1, 0.9}, [2]float32{0.7, 1.4}, [2]float32{0.8, 1.3}, [2]float32{-1, -0.4}, blockname.Air)
		if err != nil {
			return nil, err
		}
		o.carvers = append(o.carvers, cv)
	}
	if err := o.loadSurfaces(defs, biomeIDs, world); err != nil {
		return nil, err
	}
	o.soilPlant = make([]bool, reg.Len())
	o.plantHalf = make([]uint8, reg.Len())
	o.names = make([]string, reg.Len())
	for i := range o.names {
		st, _ := reg.State(uint32(i))
		o.names[i] = st.Name
		o.soilPlant[i] = soilPlants[st.Name]
		if o.soilPlant[i] {
			o.plantHalf[i] = halfOf(st.Props)
		}
	}
	flags, err := blockTypeFlags()
	if err != nil {
		return nil, err
	}
	rules, err := blocks.ShapeRules()
	if err != nil {
		return nil, err
	}
	o.kinds = reg.Shapes(flags, rules)
	if o.joins, err = structure.NewJoins(reg, o.kinds, o.fullBlock); err != nil {
		return nil, err
	}
	var precipitation struct {
		Snowlogging []string `json:"snowlogging"`
	}
	if err := blocktable.Decode("precipitation", &precipitation); err != nil {
		return nil, err
	}
	o.snowlogs = map[string]bool{}
	for _, n := range precipitation.Snowlogging {
		o.snowlogs[n] = true
	}
	o.blockTags = map[string][]string{}
	for _, n := range o.names {
		if _, ok := o.blockTags[n]; ok {
			continue
		}
		var tags []string
		for _, t := range reg.Tags(n) {
			tags = append(tags, strings.TrimPrefix(t, "minecraft:"))
		}
		o.blockTags[n] = tags
	}
	var maxBiome uint32
	for _, id := range biomeIDs {
		maxBiome = max(maxBiome, id)
	}
	o.biomeTags = make([][]string, maxBiome+1)
	o.villageBiome = make([]bool, maxBiome+1)
	o.villageType = make([]string, maxBiome+1)
	o.scatterKind = make([]uint8, maxBiome+1)
	for name, kind := range scatterBiomes {
		if id, ok := biomeIDs[name]; ok {
			o.scatterKind[id] = kind
		}
	}
	if err := o.initOceanStructures(biomeIDs, maxBiome+1); err != nil {
		return nil, err
	}
	for name, id := range biomeIDs {
		if d, ok := defs[name]; ok {
			o.biomeTags[id] = d.Tags
			o.villageBiome[id] = d.Village != ""
			o.villageType[id] = d.Village
		}
	}
	if o.st, err = structure.NewLib(seed, reg); err != nil {
		return nil, err
	}
	o.st.SetPacks(cfg.packs, cfg.Structures.templates)
	if o.jigsaw, err = structure.LoadJigsawData(jigsawtable.TableVillages, reg); err != nil {
		return nil, err
	}
	if o.city, err = structure.LoadJigsawData(jigsawtable.TableAncientCity, reg); err != nil {
		return nil, err
	}
	o.kernel = beardKernel()
	o.encTable = encapsulateTable()
	for _, load := range []func() (*djDef, error){o.loadTrailRuins, o.loadTrialChambers, o.loadAbandonedCamps} {
		d, err := load()
		if err != nil {
			return nil, err
		}
		d.sk = djStructKind(d.kind)
		o.dataJigsaws = append(o.dataJigsaws, d)
	}
	if err := o.applyPlacements(&cfg.Structures); err != nil {
		return nil, err
	}
	features, err := o.loadFeatures(data, "vanilla/features", cfg.packs)
	if err != nil {
		return nil, err
	}
	if err := o.applyFeatures(cfg, features); err != nil {
		return nil, err
	}
	o.features = features
	if err := o.loadFeatureRules(data, "vanilla/feature_rules", cfg.packs, defs, biomeIDs, features); err != nil {
		return nil, err
	}
	if err := o.applyRules(cfg, defs, biomeIDs); err != nil {
		return nil, err
	}
	if err := o.applyStructureContents(&cfg.Structures); err != nil {
		return nil, err
	}
	o.vanillaVillageBiome = o.villageBiome
	if err := o.applyStructureBiomes(&cfg.Structures, biomeIDs); err != nil {
		return nil, err
	}
	return o, nil
}

// Seed returns the world seed.
func (o *Overworld) Seed() int64 { return o.seed }

// Registry returns the block list the generator places from.
func (o *Overworld) Registry() *blocks.Registry { return o.reg }

// GenerateChunk fills c with the chunk at (chunkX, chunkZ).
func (o *Overworld) GenerateChunk(chunkX, chunkZ int32, c *Chunk) {
	o.generateChunk(chunkX, chunkZ, c, nil)
}

// generateChunk is GenerateChunk; trace, when not nil, is called after
// each step with its name (Explain).
func (o *Overworld) generateChunk(chunkX, chunkZ int32, c *Chunk, trace func(step string)) {
	aq := o.bareTerrain(chunkX, chunkZ, c)
	defer aq.release()
	traceStep(trace, "terrain (noise, aquifers, ore veins)")
	ground := o.groundHeights(c)
	mt := rand.NewMT(rand.ChunkSeed(chunkX, chunkZ))
	if !o.skip.BedrockFloor {
		o.bedrockFloor(mt, c)
	} else {
		// The floor's draws come before the surface's from the same random.
		for range 16 * 16 {
			mt.IntN(bedrockFloorRange)
		}
	}
	traceStep(trace, "bedrock floor")
	o.fillBiomes(chunkX, chunkZ, c)
	if !o.skip.Surface {
		o.surface(chunkX, chunkZ, c, &ground, mt)
	}
	traceStep(trace, "biome surface")
	if !o.skip.Caves {
		for _, cv := range o.carvers {
			cv.carve(o, c, aq, chunkX, chunkZ)
		}
	}
	traceStep(trace, "cave carvers")
	if !o.skip.Canyons {
		o.canyons(c, aq, chunkX, chunkZ)
	}
	if o.groundHeights(c) != ground {
		c.ground = new(groundHeights)
		*c.ground = ground
	}
	traceStep(trace, "canyons")
}

// bareTerrain fills c with the noise terrain of the chunk at (chunkX, chunkZ), before the bedrock
// floor, the biome surface and the carvers, and returns the chunk's aquifers for those, to be released.
func (o *Overworld) bareTerrain(chunkX, chunkZ int32, c *Chunk) *aquifer {
	var cols [gridXZ * gridXZ]column
	for i := range gridXZ {
		for k := range gridXZ {
			cols[i*gridXZ+k] = o.column(chunkX*4+int32(i), chunkZ*4+int32(k))
		}
	}
	clear(c.Water[:])
	c.BlockEntities = c.BlockEntities[:0]
	c.Entities = c.Entities[:0]
	c.Ticks = c.Ticks[:0]
	c.ground = nil
	g := new(grids)
	o.fillDensity(chunkX, chunkZ, &cols, g)
	aq := newAquifer(o, chunkX, chunkZ)
	o.fillBlocks(chunkX, chunkZ, g, aq, c)
	return aq
}

// bedrockFloorRange is the number of bedrock floor heights (2 to 5).
const bedrockFloorRange = 4

// traceStep reports a finished step to an Explain trace.
func traceStep(trace func(step string), name string) {
	if trace != nil {
		trace(name)
	}
}

// floorBedrock reports whether b at height y is part of the bedrock floor.
// Hard rule: once the floor is drawn, no later step (structures, features,
// carvers) replaces it, so the border to the void is always whole.
func (o *Overworld) floorBedrock(b uint32, y int32) bool {
	return y < MinY+5 && b == o.ids.bedrock
}

// bedrockFloor draws 2-5 bedrock blocks per column from the chunk's
// Mersenne Twister, x outer and z inner.
func (o *Overworld) bedrockFloor(mt *rand.MT, c *Chunk) {
	for x := range 16 {
		for z := range 16 {
			n := int(mt.IntN(bedrockFloorRange)) + 2
			for y := MinY; y < MinY+n; y++ {
				c.set(x, y, z, o.ids.bedrock)
			}
		}
	}
}

// carvableBlocks are the blocks BDS's cave carvers may cut.
func carvableBlocks() []string {
	return []string{
		blockname.Stone, blockname.Dirt, blockname.CoarseDirt, blockname.Podzol, blockname.GrassBlock,
		blockname.WhiteGlazedTerracotta, blockname.OrangeGlazedTerracotta, blockname.MagentaGlazedTerracotta, blockname.LightBlueGlazedTerracotta,
		blockname.YellowGlazedTerracotta, blockname.LimeGlazedTerracotta, blockname.PinkGlazedTerracotta, blockname.GrayGlazedTerracotta,
		blockname.SilverGlazedTerracotta, blockname.CyanGlazedTerracotta, blockname.PurpleGlazedTerracotta, blockname.BlueGlazedTerracotta,
		blockname.BrownGlazedTerracotta, blockname.GreenGlazedTerracotta, blockname.RedGlazedTerracotta, blockname.BlackGlazedTerracotta,
		blockname.Sandstone, blockname.ChiseledSandstone, blockname.CutSandstone, blockname.SmoothSandstone,
		blockname.RedSandstone, blockname.ChiseledRedSandstone, blockname.CutRedSandstone, blockname.SmoothRedSandstone,
		blockname.Mycelium, blockname.SnowLayer, blockname.PackedIce, blockname.Deepslate, blockname.Calcite,
		blockname.Sand, blockname.RedSand, blockname.SuspiciousSand,
		blockname.Gravel, blockname.DirtWithRoots, blockname.Tuff, blockname.IronOre, blockname.DeepslateIronOre, blockname.RawIronBlock,
		blockname.CopperOre, blockname.DeepslateCopperOre, blockname.RawCopperBlock,
	}
}

// canyonCarvableBlocks are the blocks BDS's canyons may cut.
func canyonCarvableBlocks() []string {
	return []string{
		blockname.Stone, blockname.Granite, blockname.Diorite, blockname.Andesite, blockname.Tuff, blockname.Deepslate, blockname.Calcite, blockname.Dirt, blockname.CoarseDirt, blockname.Mud,
		blockname.Podzol, blockname.Mycelium, blockname.GrassBlock, blockname.DirtWithRoots, blockname.HardenedClay,
		blockname.WhiteTerracotta, blockname.OrangeTerracotta, blockname.MagentaTerracotta, blockname.LightBlueTerracotta, blockname.YellowTerracotta,
		blockname.LimeTerracotta, blockname.PinkTerracotta, blockname.GrayTerracotta, blockname.LightGrayTerracotta, blockname.CyanTerracotta,
		blockname.PurpleTerracotta, blockname.BlueTerracotta, blockname.BrownTerracotta, blockname.GreenTerracotta, blockname.RedTerracotta, blockname.BlackTerracotta,
		blockname.Sandstone, blockname.ChiseledSandstone, blockname.CutSandstone, blockname.SmoothSandstone,
		blockname.RedSandstone, blockname.ChiseledRedSandstone, blockname.CutRedSandstone, blockname.SmoothRedSandstone,
		blockname.Sand, blockname.RedSand, blockname.SuspiciousSand, blockname.IronOre, blockname.DeepslateIronOre, blockname.RawIronBlock,
		blockname.CopperOre, blockname.DeepslateCopperOre, blockname.RawCopperBlock, blockname.Snow, blockname.SnowLayer, blockname.PackedIce, blockname.Gravel,
		blockname.Sulfur, blockname.Cinnabar,
	}
}

// blockName returns the block name of a state.
func (o *Overworld) blockName(id uint32) string {
	if int(id) < len(o.names) {
		return o.names[id]
	}
	return ""
}

// solidMaterial reports whether the material of block b blocks motion, leaves
// aside: BDS's scan for query.above_top_solid looks through them, and through
// liquids and plants, but a lily pad stops it.
func (o *Overworld) solidMaterial(b uint32) bool {
	return int(b) < len(o.waterPlant) && o.waterPlant[b]&motionFlag != 0
}

// solidFlagged reports whether the material of block b has BDS's solid flag.
func (o *Overworld) solidFlagged(b uint32) bool {
	return int(b) < len(o.waterPlant) && o.waterPlant[b]&solidFlag != 0
}

// blockingBlock is BDS's solid blocking test: a full cube whose material blocks
// motion and is buildable (loadWaterPlantRules). Ice, glass and leaves do
// not count, nor do coral plants and fans: sea plants look for the sea floor
// through the ice of a frozen neighbour.
func (o *Overworld) blockingBlock(b uint32) bool {
	return int(b) < len(o.waterPlant) && o.waterPlant[b]&solidBlocking != 0
}

// coralSuffix ends the name of every coral that stands on the ground, alive or
// dead: helix-data has no property that tells them from other plants.
const coralSuffix = "_coral"

// coralPlant reports whether b is a coral or a coral fan, alive or dead, but
// not a coral block.
func (o *Overworld) coralPlant(b uint32) bool {
	return o.kindOf(b) == blocks.ShapeCoralFan || strings.HasSuffix(o.blockName(b), coralSuffix)
}

// hasBlockTag reports whether a state's block has a tag (without the
// "minecraft:" prefix).
func (o *Overworld) hasBlockTag(id uint32, tag string) bool {
	for _, t := range o.blockTags[o.blockName(id)] {
		if t == tag {
			return true
		}
	}
	return false
}

// hasState reports whether a block's default state has a property.
func (o *Overworld) hasState(name, prop string) bool {
	id, ok := o.reg.Default(name)
	if !ok {
		return false
	}
	st, ok := o.reg.State(id)
	if !ok {
		return false
	}
	_, ok = st.Props[prop]
	return ok
}

// The halves of a two-block plant, for Overworld.plantHalf.
const (
	notHalf uint8 = iota
	lowerHalf
	upperHalf
)

// halfOf reads a state's upper_block_bit: notHalf when it has none.
func halfOf(props map[string]any) uint8 {
	v, ok := props[statename.UpperBlockBit]
	if !ok {
		return notHalf
	}
	up := false
	switch t := v.(type) {
	case bool:
		up = t
	case uint8:
		up = t != 0
	case int32:
		up = t != 0
	}
	if up {
		return upperHalf
	}
	return lowerHalf
}
