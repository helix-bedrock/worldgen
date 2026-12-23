package biome

// The vanilla biomes by name, as the biome list and the generation data spell
// them, without the "minecraft:" prefix. TestNamesAreVanilla checks them
// against the game's biome files.
const (
	// BambooJungle is the biome minecraft:bamboo_jungle.
	BambooJungle = "bamboo_jungle"
	// BambooJungleHills is the biome minecraft:bamboo_jungle_hills.
	BambooJungleHills = "bamboo_jungle_hills"
	// BasaltDeltas is the biome minecraft:basalt_deltas.
	BasaltDeltas = "basalt_deltas"
	// Beach is the biome minecraft:beach.
	Beach = "beach"
	// BirchForest is the biome minecraft:birch_forest.
	BirchForest = "birch_forest"
	// BirchForestHills is the biome minecraft:birch_forest_hills.
	BirchForestHills = "birch_forest_hills"
	// BirchForestHillsMutated is the biome minecraft:birch_forest_hills_mutated.
	BirchForestHillsMutated = "birch_forest_hills_mutated"
	// BirchForestMutated is the biome minecraft:birch_forest_mutated.
	BirchForestMutated = "birch_forest_mutated"
	// CherryGrove is the biome minecraft:cherry_grove.
	CherryGrove = "cherry_grove"
	// ColdBeach is the biome minecraft:cold_beach.
	ColdBeach = "cold_beach"
	// ColdOcean is the biome minecraft:cold_ocean.
	ColdOcean = "cold_ocean"
	// ColdTaiga is the biome minecraft:cold_taiga.
	ColdTaiga = "cold_taiga"
	// ColdTaigaHills is the biome minecraft:cold_taiga_hills.
	ColdTaigaHills = "cold_taiga_hills"
	// ColdTaigaMutated is the biome minecraft:cold_taiga_mutated.
	ColdTaigaMutated = "cold_taiga_mutated"
	// CrimsonForest is the biome minecraft:crimson_forest.
	CrimsonForest = "crimson_forest"
	// DappledForest is the biome minecraft:dappled_forest.
	DappledForest = "dappled_forest"
	// DeepColdOcean is the biome minecraft:deep_cold_ocean.
	DeepColdOcean = "deep_cold_ocean"
	// DeepDark is the biome minecraft:deep_dark.
	DeepDark = "deep_dark"
	// DeepFrozenOcean is the biome minecraft:deep_frozen_ocean.
	DeepFrozenOcean = "deep_frozen_ocean"
	// DeepLukewarmOcean is the biome minecraft:deep_lukewarm_ocean.
	DeepLukewarmOcean = "deep_lukewarm_ocean"
	// DeepOcean is the biome minecraft:deep_ocean.
	DeepOcean = "deep_ocean"
	// DeepWarmOcean is the biome minecraft:deep_warm_ocean.
	DeepWarmOcean = "deep_warm_ocean"
	// Desert is the biome minecraft:desert.
	Desert = "desert"
	// DesertHills is the biome minecraft:desert_hills.
	DesertHills = "desert_hills"
	// DesertMutated is the biome minecraft:desert_mutated.
	DesertMutated = "desert_mutated"
	// DripstoneCaves is the biome minecraft:dripstone_caves.
	DripstoneCaves = "dripstone_caves"
	// ExtremeHills is the biome minecraft:extreme_hills.
	ExtremeHills = "extreme_hills"
	// ExtremeHillsEdge is the biome minecraft:extreme_hills_edge.
	ExtremeHillsEdge = "extreme_hills_edge"
	// ExtremeHillsMutated is the biome minecraft:extreme_hills_mutated.
	ExtremeHillsMutated = "extreme_hills_mutated"
	// ExtremeHillsPlusTrees is the biome minecraft:extreme_hills_plus_trees.
	ExtremeHillsPlusTrees = "extreme_hills_plus_trees"
	// ExtremeHillsPlusTreesMutated is the biome minecraft:extreme_hills_plus_trees_mutated.
	ExtremeHillsPlusTreesMutated = "extreme_hills_plus_trees_mutated"
	// FlowerForest is the biome minecraft:flower_forest.
	FlowerForest = "flower_forest"
	// Forest is the biome minecraft:forest.
	Forest = "forest"
	// ForestHills is the biome minecraft:forest_hills.
	ForestHills = "forest_hills"
	// FrozenOcean is the biome minecraft:frozen_ocean.
	FrozenOcean = "frozen_ocean"
	// FrozenPeaks is the biome minecraft:frozen_peaks.
	FrozenPeaks = "frozen_peaks"
	// FrozenRiver is the biome minecraft:frozen_river.
	FrozenRiver = "frozen_river"
	// Grove is the biome minecraft:grove.
	Grove = "grove"
	// Hell is the biome minecraft:hell.
	Hell = "hell"
	// IceCaves is the biome minecraft:ice_caves.
	IceCaves = "ice_caves"
	// IceMountains is the biome minecraft:ice_mountains.
	IceMountains = "ice_mountains"
	// IcePlains is the biome minecraft:ice_plains.
	IcePlains = "ice_plains"
	// IcePlainsSpikes is the biome minecraft:ice_plains_spikes.
	IcePlainsSpikes = "ice_plains_spikes"
	// JaggedPeaks is the biome minecraft:jagged_peaks.
	JaggedPeaks = "jagged_peaks"
	// Jungle is the biome minecraft:jungle.
	Jungle = "jungle"
	// JungleEdge is the biome minecraft:jungle_edge.
	JungleEdge = "jungle_edge"
	// JungleEdgeMutated is the biome minecraft:jungle_edge_mutated.
	JungleEdgeMutated = "jungle_edge_mutated"
	// JungleHills is the biome minecraft:jungle_hills.
	JungleHills = "jungle_hills"
	// JungleMutated is the biome minecraft:jungle_mutated.
	JungleMutated = "jungle_mutated"
	// LegacyFrozenOcean is the biome minecraft:legacy_frozen_ocean.
	LegacyFrozenOcean = "legacy_frozen_ocean"
	// LukewarmOcean is the biome minecraft:lukewarm_ocean.
	LukewarmOcean = "lukewarm_ocean"
	// LushCaves is the biome minecraft:lush_caves.
	LushCaves = "lush_caves"
	// MangroveSwamp is the biome minecraft:mangrove_swamp.
	MangroveSwamp = "mangrove_swamp"
	// Meadow is the biome minecraft:meadow.
	Meadow = "meadow"
	// MegaTaiga is the biome minecraft:mega_taiga.
	MegaTaiga = "mega_taiga"
	// MegaTaigaHills is the biome minecraft:mega_taiga_hills.
	MegaTaigaHills = "mega_taiga_hills"
	// Mesa is the biome minecraft:mesa.
	Mesa = "mesa"
	// MesaBryce is the biome minecraft:mesa_bryce.
	MesaBryce = "mesa_bryce"
	// MesaPlateau is the biome minecraft:mesa_plateau.
	MesaPlateau = "mesa_plateau"
	// MesaPlateauMutated is the biome minecraft:mesa_plateau_mutated.
	MesaPlateauMutated = "mesa_plateau_mutated"
	// MesaPlateauStone is the biome minecraft:mesa_plateau_stone.
	MesaPlateauStone = "mesa_plateau_stone"
	// MesaPlateauStoneMutated is the biome minecraft:mesa_plateau_stone_mutated.
	MesaPlateauStoneMutated = "mesa_plateau_stone_mutated"
	// MushroomIsland is the biome minecraft:mushroom_island.
	MushroomIsland = "mushroom_island"
	// MushroomIslandShore is the biome minecraft:mushroom_island_shore.
	MushroomIslandShore = "mushroom_island_shore"
	// Ocean is the biome minecraft:ocean.
	Ocean = "ocean"
	// PaleGarden is the biome minecraft:pale_garden.
	PaleGarden = "pale_garden"
	// Plains is the biome minecraft:plains.
	Plains = "plains"
	// RedwoodTaigaHillsMutated is the biome minecraft:redwood_taiga_hills_mutated.
	RedwoodTaigaHillsMutated = "redwood_taiga_hills_mutated"
	// RedwoodTaigaMutated is the biome minecraft:redwood_taiga_mutated.
	RedwoodTaigaMutated = "redwood_taiga_mutated"
	// River is the biome minecraft:river.
	River = "river"
	// RoofedForest is the biome minecraft:roofed_forest.
	RoofedForest = "roofed_forest"
	// RoofedForestMutated is the biome minecraft:roofed_forest_mutated.
	RoofedForestMutated = "roofed_forest_mutated"
	// Savanna is the biome minecraft:savanna.
	Savanna = "savanna"
	// SavannaMutated is the biome minecraft:savanna_mutated.
	SavannaMutated = "savanna_mutated"
	// SavannaPlateau is the biome minecraft:savanna_plateau.
	SavannaPlateau = "savanna_plateau"
	// SavannaPlateauMutated is the biome minecraft:savanna_plateau_mutated.
	SavannaPlateauMutated = "savanna_plateau_mutated"
	// SnowySlopes is the biome minecraft:snowy_slopes.
	SnowySlopes = "snowy_slopes"
	// SoulsandValley is the biome minecraft:soulsand_valley.
	SoulsandValley = "soulsand_valley"
	// StoneBeach is the biome minecraft:stone_beach.
	StoneBeach = "stone_beach"
	// StonyPeaks is the biome minecraft:stony_peaks.
	StonyPeaks = "stony_peaks"
	// SulfurCaves is the biome minecraft:sulfur_caves.
	SulfurCaves = "sulfur_caves"
	// SunflowerPlains is the biome minecraft:sunflower_plains.
	SunflowerPlains = "sunflower_plains"
	// Swampland is the biome minecraft:swampland.
	Swampland = "swampland"
	// SwamplandMutated is the biome minecraft:swampland_mutated.
	SwamplandMutated = "swampland_mutated"
	// Taiga is the biome minecraft:taiga.
	Taiga = "taiga"
	// TaigaHills is the biome minecraft:taiga_hills.
	TaigaHills = "taiga_hills"
	// TaigaMutated is the biome minecraft:taiga_mutated.
	TaigaMutated = "taiga_mutated"
	// TheEnd is the biome minecraft:the_end.
	TheEnd = "the_end"
	// WarmOcean is the biome minecraft:warm_ocean.
	WarmOcean = "warm_ocean"
	// WarpedForest is the biome minecraft:warped_forest.
	WarpedForest = "warped_forest"
)
