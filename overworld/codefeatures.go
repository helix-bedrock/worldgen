package overworld

import (
	"github.com/helix-bedrock/worldgen/blocks"
	"github.com/helix-bedrock/worldgen/rand"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// Features BDS registers in code rather than in features/*.json (the
// built-in feature table): clay, sand and gravel discs under
// water, sugar cane and pumpkin patches. Written from BDS 1.26.52.

// builtinFeatures adds the code-registered features the rules name. A data
// file with the same identifier wins, as in BDS, which only registers a
// built-in when the name is still free.
func (o *Overworld) builtinFeatures(set *featureSet) {
	dirt := []uint32{o.ids.dirt, o.ids.coarseDirt}
	set.addBuiltin("minecraft:clay_feature", &clayFeature{clay: o.blockID(blockname.Clay), mud: o.blockID(blockname.Mud), replace: dirt, radius: 4})
	set.addBuiltin("minecraft:sand_feature", &discFeature{block: o.ids.sand, replace: dirt, radius: 7})
	set.addBuiltin("minecraft:gravel_feature", &discFeature{block: o.ids.gravel, replace: dirt, radius: 6})
	set.addBuiltin("minecraft:reeds_feature", &reedsFeature{reeds: o.blockID(blockname.Reeds), farmland: o.blockID(blockname.Farmland), frostedIce: o.blockID(blockname.FrostedIce)})
	set.addBuiltin("minecraft:pumpkin_feature", o.newPumpkinFeature())
	// Block piles of village streets.
	set.addBuiltin("minecraft:hay_pile_feature", &pileFeature{block: o.blockID(blockname.HayBlock), kind: pileHay})
	set.addBuiltin("minecraft:melon_pile_feature", &pileFeature{block: o.blockID(blockname.MelonBlock)})
	set.addBuiltin("minecraft:snow_pile_feature", &pileFeature{block: o.blockID(blockname.Snow)})
	set.addBuiltin("minecraft:ice_pile_feature", &pileFeature{block: o.blockID(blockname.PackedIce), kind: pileIce, other: o.blockID(blockname.BlueIce)})
	set.addBuiltin("minecraft:pumpkin_pile_feature", &pileFeature{block: o.blockID(blockname.Pumpkin), kind: pilePumpkin, other: o.blockID(blockname.CarvedPumpkin)})
	// Mushroom tries: 1, as BDS uses for worlds of base game version
	// 1.21.60 or newer (older or unversioned worlds get 64).
	soil := []uint32{o.blockID(blockname.Mycelium), o.blockID(blockname.Podzol)}
	// Plain logs hold a mushroom with no cover or support check, so the
	// mushrooms on fallen logs grow in the open, as in BDS. The list is
	// BDS's ten plain logs; stripped logs, wood and stems are not in it.
	logs := []string{
		blockname.OakLog, blockname.SpruceLog, blockname.BirchLog, blockname.JungleLog,
		blockname.AcaciaLog, blockname.DarkOakLog, blockname.MangroveLog, blockname.CherryLog,
		blockname.PaleOakLog, blockname.PoplarLog,
	}
	set.addBuiltin("minecraft:brown_mushroom_feature", &mushroomFeature{block: o.blockID(blockname.BrownMushroom), count: 1, soil: soil, logs: logs})
	set.addBuiltin("minecraft:red_mushroom_feature", &mushroomFeature{block: o.blockID(blockname.RedMushroom), count: 1, soil: soil, logs: logs})
	set.addBuiltin("minecraft:moss_vegetation_feature", o.newMossVegetation(o.blockID))
	set.addBuiltin("minecraft:pale_moss_vegetation_feature", o.newPaleMossVegetation(o.blockID))
	clusterStone := []uint32{o.ids.stone, o.ids.deepslate, o.blockID(blockname.Tuff)}
	drip := speleothemBlocks{base: o.blockID(blockname.DripstoneBlock), tip: o.blockID(blockname.PointedDripstone),
		replace: []uint32{o.ids.dirt, o.ids.coarseDirt, o.ids.stone, o.blockID(blockname.Tuff), o.ids.deepslate}}
	set.addBuiltin("minecraft:pointed_dripstone_feature", &pointedFeature{drip})
	dripCluster := newDripstoneCluster(drip, clusterStone, 3, 5)
	dripCluster.wetBase, dripCluster.wetScale, dripCluster.wetMin, dripCluster.wetMax = 0.1, 0.3, 0.1, 1
	set.addBuiltin("minecraft:dripstone_cluster_feature", dripCluster)
	// Sulfur caves use the same classes (sulfur, cinnabar list).
	sulfur := speleothemBlocks{base: o.blockID(blockname.Sulfur), tip: o.blockID(blockname.SulfurSpike),
		replace: []uint32{o.blockID(blockname.Sulfur), o.blockID(blockname.Cinnabar)}}
	set.addBuiltin("minecraft:sulfur_spike_feature", &pointedFeature{sulfur})
	set.addBuiltin("minecraft:sulfur_pool", &lakeFeature{liquid: o.ids.water, border: sulfur.base, avoid: []string{blockname.SulfurSpike}})
	set.addBuiltin("minecraft:sulfur_spike_cluster_feature", newDripstoneCluster(sulfur, clusterStone, 1, 4))
	set.addBuiltin("minecraft:large_dripstone_feature", &largeFeature{drip})
	// Ice caves (Drop 4 of 2026): icicles hang from packed ice in a radius 6
	// patch, ceilings only, in air only, with the top block attached; large
	// icicles are packed ice grown into calcite, stone, deepslate and packed
	// ice (lists).
	packedIce := o.blockID(blockname.PackedIce)
	icicle := speleothemBlocks{base: packedIce, tip: o.blockID(blockname.Icicle), replace: []uint32{packedIce},
		attach: func(b uint32) uint32 { return o.withProp(b, statename.AttachedBit, true) }}
	set.addBuiltin("minecraft:icicle_cluster_feature", &clusterFeature{speleothemBlocks: icicle, stone: clusterStone,
		minHeight: 3, maxHeight: 5, minRadius: 6, maxRadius: 6, minDensity: 0.3, maxDensity: 0.7, scan: 32,
		sides: clusterCeiling, airOnly: true})
	largeIce := speleothemBlocks{base: packedIce, tip: o.blockID(blockname.Icicle),
		replace: []uint32{o.blockID(blockname.Calcite), o.ids.stone, o.ids.deepslate, packedIce}}
	set.addBuiltin("minecraft:large_icicle_feature", &largeFeature{largeIce})
	set.addBuiltin("minecraft:dripleaf_feature", o.newDripleaf(o.blockID, set))
	singleVine := &vinesSingleFaceFeature{vine: o.blockID(blockname.Vine), invisibleBedrock: o.blockID(blockname.InvisibleBedrock)}
	set.addBuiltin("minecraft:vines_single_face_feature", singleVine)
	set.addBuiltin("minecraft:vines_feature", &vinesFeature{single: singleVine})
	set.addBuiltin("minecraft:wildflowers_feature", o.newFlowerBed(blockname.Wildflowers))
	set.addBuiltin("minecraft:leaf_litter_feature", o.newFlowerBed(blockname.LeafLitter))
	set.addBuiltin("minecraft:pink_petals_feature", o.newFlowerBed(blockname.PinkPetals))
	for name, kind := range map[string]flowerKind{"flower_forest": flowersFlowerForest, "forest": flowersForest,
		"overworld": flowersOverworld, "plains": flowersPlains, "swamp": flowersSwamp} {
		set.addBuiltin("minecraft:legacy:"+name+"_flower_feature", o.newLegacyFlower(kind, o.blockID))
	}
	set.addBuiltin("minecraft:meadow_flower_feature", &meadowFlowerFeature{blocks: [8]uint32{o.blockID(blockname.Allium), o.blockID(blockname.Poppy),
		o.blockID(blockname.Cornflower), o.blockID(blockname.OxeyeDaisy), o.blockID(blockname.AzureBluet), o.blockID(blockname.Dandelion),
		o.blockID(blockname.ShortGrass), o.blockID(blockname.TallGrass)}})
	set.addBuiltin("minecraft:sweet_berry_bush_feature", o.newSweetBerry())
	set.addBuiltin("minecraft:desert_well_feature", o.newDesertWell())
	set.addBuiltin("minecraft:huge_mushroom_feature", o.newHugeMushroom())
	set.addBuiltin("minecraft:forest_rock_feature", &blockBlobFeature{block: o.blockID(blockname.MossyCobblestone)})
	set.addBuiltin("minecraft:legacy:forest_rock_feature", &legacyForestRockFeature{rock: featureRef{"minecraft:forest_rock_feature", set}})
	spike := o.newIceSpike()
	set.addBuiltin("minecraft:ice_spike_feature", spike)
	set.addBuiltin("minecraft:ice_patch_feature", &icePatchFeature{spike: spike, radius: 4})
	set.addBuiltin("minecraft:grass_disc_feature", &grassDiscFeature{grass: o.ids.grass, dirt: o.ids.dirt, mud: o.blockID(blockname.Mud), radius: 5})
	set.addBuiltin("minecraft:waterlily_feature", &waterlilyFeature{lily: o.blockID(blockname.Waterlily)})
	set.addBuiltin("minecraft:melon_feature", &melonFeature{melon: o.blockID(blockname.MelonBlock)})
	set.addBuiltin("minecraft:cactus_feature", &cactusFeature{cactus: o.blockID(blockname.Cactus), flower: o.blockID(blockname.CactusFlower), flowers: true})
	set.addBuiltin("minecraft:bamboo_feature", o.newBamboo())
	set.addBuiltin("minecraft:podzol_area_feature", &podzolAreaFeature{podzol: o.blockID(blockname.Podzol), dirt: o.ids.dirt})
	// Registered only with the new-world check that also turns on cactus
	// flowers.
	set.addBuiltin("minecraft:firefly_bush_cluster_feature", &fireflyBushFeature{bush: o.blockID(blockname.FireflyBush)})
	set.addBuiltin("minecraft:firefly_bush_water_cluster_feature", &fireflyBushFeature{bush: o.blockID(blockname.FireflyBush), water: true})
	foliage := [3]uint32{o.blockID(blockname.Lilac), o.blockID(blockname.RoseBush), o.blockID(blockname.Peony)}
	set.addBuiltin("minecraft:legacy:flower_forest_foliage_feature", &forestFoliageFeature{fewer: 1, plants: foliage})
	set.addBuiltin("minecraft:legacy:forest_foliage_feature", &forestFoliageFeature{fewer: 3, plants: foliage})
	set.addBuiltin("minecraft:eyeblossom_feature", &eyeblossomFeature{flower: o.blockID(blockname.ClosedEyeblossom)})
	roots := &rootSystemFeature{tree: featureRef{"minecraft:azalea_tree_feature", set}, hanging: o.blockID(blockname.HangingRoots),
		roots: o.blockID(blockname.DirtWithRoots), replace: map[string]bool{}}
	// The root list.
	for _, n := range []string{blockname.Clay, blockname.MossBlock, blockname.Sand, blockname.Gravel, blockname.Dirt, blockname.Podzol, blockname.DirtWithRoots, blockname.GrassBlock, blockname.Mycelium,
		blockname.Stone, blockname.Deepslate, blockname.Tuff, blockname.CaveVines, blockname.CaveVinesHeadWithBerries, blockname.MossCarpet, blockname.ShortGrass, blockname.Fern} {
		roots.replace[n] = true
	}
	set.addBuiltin("minecraft:azalea_root_system_feature", roots)
	// The same class leads sulfur caves to a spring on the surface, the
	// trail of sulfur in the column below.
	sulfurTrail := &rootSystemFeature{tree: featureRef{"minecraft:random_sulfur_spring_with_tuff_feature", set},
		hanging: o.blockID(blockname.Sulfur), roots: o.blockID(blockname.Sulfur), replace: map[string]bool{}, space: sulfurSpringSpace}
	for _, n := range []string{blockname.PowderSnow, blockname.Snow, blockname.Sand, blockname.Gravel, blockname.Clay, blockname.RedSand, blockname.Dirt, blockname.Mud, blockname.MossBlock,
		blockname.GrassBlock, blockname.Stone, blockname.Granite, blockname.Diorite, blockname.Andesite, blockname.Tuff, blockname.Deepslate, blockname.WhiteTerracotta,
		blockname.OrangeTerracotta, blockname.MagentaTerracotta, blockname.LightBlueTerracotta, blockname.YellowTerracotta, blockname.LimeTerracotta,
		blockname.PinkTerracotta, blockname.GrayTerracotta, blockname.LightGrayTerracotta, blockname.CyanTerracotta, blockname.PurpleTerracotta,
		blockname.BlueTerracotta, blockname.BrownTerracotta, blockname.GreenTerracotta, blockname.RedTerracotta, blockname.BlackTerracotta} {
		sulfurTrail.replace[n] = true
	}
	set.addBuiltin("minecraft:sulfur_spring_trail_to_surface_feature", sulfurTrail)
	set.addBuiltin("minecraft:dead_bush_feature", &deadBushFeature{bush: o.blockID(blockname.Deadbush)})

	short, top, bottom := o.seagrass("default"), o.seagrass("double_top"), o.seagrass("double_bot")
	// BDS sets the seagrass and kelp counts to 1, or 10 in a mode this
	// world does not use (v147).
	for name, tall := range map[string]float32{"minecraft:seagrass_feature": 0.6, "minecraft:taller_seagrass_feature": 0.8,
		"minecraft:shorter_seagrass_feature": 0.4, "minecraft:shortest_seagrass_feature": 0.3} {
		set.addBuiltin(name, &seagrassFeature{short: short, top: top, bottom: bottom, count: 1, tall: tall})
	}
	var ages []uint32
	for a := 0; ; a++ {
		b, ok := o.reg.Lookup(blockname.Kelp, map[string]any{statename.KelpAge: int32(a)})
		if !ok {
			break
		}
		ages = append(ages, b)
	}
	set.addBuiltin("minecraft:kelp_feature", &kelpFeature{ages: ages, count: 1})
	var pf pickleFeature
	for i := range pf.pickles {
		pf.pickles[i], _ = o.reg.Lookup(blockname.SeaPickle, map[string]any{statename.ClusterCount: int32(i)})
	}
	set.addBuiltin("minecraft:pickle_feature", &pf)

	ib := &icebergFeature{air: o.ids.air, water: o.ids.water, snow: o.blockID(blockname.Snow), packedIce: o.ids.packedIce,
		blueIce: o.ids.blueIce, ice: o.ids.ice, flowingWater: o.ids.flowingWater, snowLayer: o.blockID(blockname.SnowLayer)}
	bi := &blueIceFeature{ice: ib}
	set.addBuiltin("minecraft:iceberg_feature", ib)
	set.addBuiltin("minecraft:blue_ice_feature", bi)
	set.addBuiltin("minecraft:legacy:ice_feature", &legacyIceFeature{iceberg: ib, blueIce: bi})

	cf := &coralFeature{stone: o.ids.stone}
	for i, c := range []string{"tube", "brain", "bubble", "fire", "horn"} {
		cf.blocks[i] = o.blockID("minecraft:" + c + "_coral_block")
		cf.blocks[i+5] = o.blockID("minecraft:dead_" + c + "_coral_block")
		for d := range 2 {
			cf.fans[i][d], _ = o.reg.Lookup("minecraft:"+c+"_coral_fan", map[string]any{statename.CoralFanDirection: int32(d)})
		}
		for d := range 4 {
			cf.wallFans[i][d], _ = o.reg.Lookup("minecraft:"+c+"_coral_wall_fan", map[string]any{statename.CoralDirection: int32(d)})
		}
	}
	set.addBuiltin("minecraft:coral_feature", cf)
	set.addBuiltin("minecraft:coral_hang_feature", &coralHangFeature{coral: cf})
	set.addBuiltin("minecraft:coral_crust_feature", newCoralCrust(cf))
	sa := &seaAnemoneFeature{coral: cf}
	for i, c := range []string{"tube", "brain", "bubble", "fire", "horn"} {
		sa.plants[i] = o.blockID("minecraft:" + c + "_coral")
	}
	set.addBuiltin("minecraft:sea_anemone_feature", sa)
	rock := map[string]bool{}
	for _, n := range []string{blockname.Stone, blockname.Deepslate, blockname.Tuff, blockname.Calcite, blockname.Snow, blockname.PowderSnow, blockname.PackedIce, blockname.Dirt, blockname.CoarseDirt} {
		rock[n] = true
	}
	waterSpring := &springFeature{liquid: o.ids.water, rock: rock}
	lavaSpring := &springFeature{liquid: o.ids.lava, rock: rock}
	set.addBuiltin("minecraft:water_spring_feature", waterSpring)
	set.addBuiltin("minecraft:lava_spring_feature", lavaSpring)
	set.addBuiltin("minecraft:legacy:springs_feature", &legacySpringsFeature{water: waterSpring, lava: lavaSpring})
}

// isWater reports whether a block is water.
func (o *Overworld) isWater(b uint32) bool {
	return b == o.ids.water || b == o.ids.flowingWater
}

// airOrWater reports whether a block is air or water.
func (o *Overworld) airOrWater(b uint32) bool { return b == o.ids.air || o.isWater(b) }

// waterMaterial reports whether a block's material is water. Kelp and
// seagrass stand in water but have the plant material.
func (o *Overworld) waterMaterial(b uint32) bool { return o.isWater(b) }

// clayFeature is BDS's ClayFeature: under water, a disc
// of clay three blocks thick replacing dirt, coarse dirt and mud.
type clayFeature struct {
	clay, mud uint32
	replace   []uint32
	radius    int32
}

func (f *clayFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	at, ok := w.block(x, y, z)
	if !ok || !w.o.isWater(at) && at != f.clay {
		return blockPos{}, false
	}
	n := r.IntN(f.radius-2) + 2
	for bx := x - n; bx <= x+n; bx++ {
		for bz := z - n; bz <= z+n; bz++ {
			if (bx-x)*(bx-x)+(bz-z)*(bz-z) > n*n {
				continue
			}
			for by := y - 1; by <= y+1; by++ {
				if b, ok := w.block(bx, by, bz); ok && (inList(f.replace, b) || b == f.mud) {
					w.set(bx, by, bz, f.clay)
				}
			}
		}
	}
	return blockPos{x, y, z}, true
}

// discFeature is BDS's SandFeature, used for both the
// sand and the gravel discs: under water, a disc five blocks thick
// replacing dirt, coarse dirt and grass.
type discFeature struct {
	block   uint32
	replace []uint32
	radius  int32
}

func (f *discFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	// VERIFY: BDS compares the material at the position with one entry of
	// its material table; taken to be water as for clay.
	at, ok := w.block(x, y, z)
	if !ok || !w.o.isWater(at) {
		return blockPos{}, false
	}
	n := r.IntN(f.radius-2) + 2
	for bx := x - n; bx <= x+n; bx++ {
		for bz := z - n; bz <= z+n; bz++ {
			if (bx-x)*(bx-x)+(bz-z)*(bz-z) > n*n {
				continue
			}
			for by := y - 2; by <= y+2; by++ {
				if b, ok := w.block(bx, by, bz); ok && (inList(f.replace, b) || b == w.o.ids.grass) {
					w.set(bx, by, bz, f.block)
				}
			}
		}
	}
	return blockPos{x, y, z}, true
}

func inList(l []uint32, b uint32) bool {
	for _, v := range l {
		if v == b {
			return true
		}
	}
	return false
}

// reedsFeature is BDS's ReedsFeature: 20 tries around
// the position for sugar cane 2 to 4 tall next to water.
type reedsFeature struct {
	reeds, farmland, frostedIce uint32
}

func (f *reedsFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	for range 20 {
		dx := drawDiff(r, 7)
		dz := drawDiff(r, 7)
		px, pz := x+dx, z+dz
		if b, ok := w.block(px, y, pz); !ok || b != w.o.ids.air {
			continue
		}
		wet := false
		for _, d := range [4][2]int32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			if b, ok := w.block(px+d[0], y-1, pz+d[1]); ok && w.o.isWater(b) {
				wet = true
				break
			}
		}
		if !wet {
			continue
		}
		h := r.IntN(r.IntN(3)+1) + 2
		for i := range h {
			py := y + i
			if b, ok := w.block(px, py, pz); !ok || b != w.o.ids.air || !f.mayPlace(w, px, py, pz) {
				break
			}
			w.set(px, py, pz, f.reeds)
		}
	}
	return blockPos{x, y, z}, true
}

// mayPlace is sugar cane's placement rule, as BDS's:
// on sugar cane, or on a dirt or sand block (or farmland)
// with water or frosted ice beside it.
func (f *reedsFeature) mayPlace(w *featureWorld, x, y, z int32) bool {
	below, ok := w.block(x, y-1, z)
	if !ok {
		return false
	}
	if below == f.reeds {
		return true
	}
	o := w.o
	if !o.hasBlockTag(below, blocks.TagDirt) && below != f.farmland && !o.hasBlockTag(below, blocks.TagSand) {
		return false
	}
	for _, d := range [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		if b, ok := w.block(x+d[0], y-1, z+d[1]); ok && (o.hasBlockTag(b, blocks.TagWater) || b == f.frostedIce) {
			return true
		}
	}
	return false
}

// pumpkinFeature matches BDS's pumpkin patch: tries at the position and
// around it for pumpkins on grass. Each placed pumpkin gets a random
// cardinal_direction (one draw, only when the try places).
type pumpkinFeature struct {
	// pumpkins are the pumpkin states by cardinal_direction, in the
	// state's value order (south, west, north, east).
	pumpkins [4]uint32
	// count is the number of tries.
	count int32
}

// newPumpkinFeature builds the pumpkin patch with BDS's 96 tries.
func (o *Overworld) newPumpkinFeature() *pumpkinFeature {
	f := &pumpkinFeature{count: 96}
	def := o.blockID(blockname.Pumpkin)
	for d := range 4 {
		id, ok := o.reg.Lookup(blockname.Pumpkin, map[string]any{statename.CardinalDirection: cardinalNames[d]})
		if !ok {
			id = def
		}
		f.pumpkins[d] = id
	}
	return f
}

func (f *pumpkinFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	px, py, pz := x, y, z
	for range f.count {
		if b, ok := w.block(px, py, pz); ok && b == w.o.ids.air {
			if below, ok := w.block(px, py-1, pz); ok && below == w.o.ids.grass {
				w.set(px, py, pz, f.pumpkins[r.IntN(4)])
			}
		}
		dx := drawDiff(r, 7)
		dz := drawDiff(r, 7)
		dy := drawDiff(r, 3)
		px, py, pz = x+dx, y+dy, z+dz
	}
	return blockPos{x, y, z}, true
}

// seaFloor walks down from y to the first solid block (BDS's
// isSolidBlockingBlock), stopping at the bottom of the world.
func (w *featureWorld) seaFloor(x, y, z int32) int32 {
	for ; y > MinY; y-- {
		if b, ok := w.block(x, y, z); ok && w.o.blockingBlock(b) {
			break
		}
	}
	return y
}

// Bits of Overworld.waterPlant: the plants a block may hold on its top, and
// whether it is solid blocking (see blockingBlock) or flagged solid (see
// solidFlagged) or blocks motion (see solidMaterial).
const (
	holdsSeagrass uint8 = 1 << iota
	holdsKelp
	holdsPickle
	solidBlocking
	solidFlag
	motionFlag
	holdsVine
)

// holds reports whether block b may hold the water plant bit on its top
// (loadWaterPlantRules).
func (o *Overworld) holds(b uint32, bit uint8) bool {
	return int(b) < len(o.waterPlant) && o.waterPlant[b]&bit != 0
}

// temperatureAtBlock is the biome temperature at a block, as features see it
func (w *featureWorld) temperatureAtBlock(x, y, z int32) float32 {
	if w.live != nil {
		if b := w.biome(x, y, z); b != ^uint32(0) {
			return w.o.temperature(b, x, y, z)
		}
		return 1
	}
	c := w.chunk(x, z)
	if c == nil || y < MinY || y >= MaxY {
		return 1
	}
	return w.o.temperature(c.Biome(int(x&15), int(y), int(z&15)), x, y, z)
}

// seagrassFeature is BDS's SeagrassFeature. The four
// built-in seagrass features differ in count and in the chance of tall
// seagrass.
type seagrassFeature struct {
	short, top, bottom uint32
	count              int32
	tall               float32
}

func (f *seagrassFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	y = w.seaFloor(x, y, z)
	if b, ok := w.block(x, y, z); !ok || !w.o.blockingBlock(b) {
		return blockPos{}, false
	}
	cold := w.temperatureAtBlock(x, y, z) < 0.15
	px, pz := x, z
	for range f.count {
		py := y
		for {
			b, ok := w.block(px, py, pz)
			if !ok || w.o.waterMaterial(b) || b == w.o.ids.air {
				break
			}
			py++
		}
		// The climb passes plants, so the spot is water or air; seagrass
		// survives only in water on a block that holds it.
		below, _ := w.block(px, py-1, pz)
		if at, ok := w.block(px, py, pz); ok && w.o.isWater(at) && w.o.holds(below, holdsSeagrass) {
			if f.tall > r.Float() {
				if w.waterAt(px, py+1, pz) && (!cold || w.waterAt(px, py+2, pz)) {
					w.set(px, py, pz, f.bottom)
					w.set(px, py+1, pz, f.top)
				}
			} else if !cold || w.waterAt(px, py+1, pz) {
				w.set(px, py, pz, f.short)
			}
		}
		dz := drawDiff(r, 7)
		dx := drawDiff(r, 7)
		px, pz = x+dx, z+dz
	}
	return blockPos{x, y, z}, true
}

// kelpFeature is BDS's KelpFeature: kelp columns 3 or
// more blocks tall, ending a few blocks under the water surface.
type kelpFeature struct {
	ages  []uint32 // kelp by kelp_age
	count int32
}

func (f *kelpFeature) isKelp(b uint32) bool {
	return len(f.ages) > 0 && b >= f.ages[0] && b <= f.ages[len(f.ages)-1] && inList(f.ages, b)
}

func (f *kelpFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	o := w.o
	for y > MinY {
		if b, ok := w.block(x, y-1, z); ok && o.blockingBlock(b) {
			break
		}
		if b, _ := w.block(x, y, z); f.isKelp(b) {
			break
		}
		y--
	}
	if b, ok := w.block(x, y-1, z); !ok || !o.blockingBlock(b) {
		return blockPos{}, false
	}
	maxAge := int32(len(f.ages))
	// The checks below ask for water or kelp. Seagrass does not count: in
	// BDS worlds kelp never grows out of a seagrass block, the climb passes
	// it and the kelp then has no ground (checked against a lukewarm ocean).
	wet := func(b uint32) bool { return o.isWater(b) || f.isKelp(b) }
	px, pz := x, z
	for range f.count {
		py := y
		for {
			b, ok := w.block(px, py, pz)
			if !ok || wet(b) || b == o.ids.air {
				break
			}
			py++
		}
		if b, _ := w.block(px, py, pz); b == o.ids.air || f.isKelp(b) {
			continue
		}
		if b, _ := w.block(px, py-1, pz); wet(b) || maxAge == 0 {
			continue
		}
		depth := int32(0)
		for ; depth < maxAge; depth++ {
			if b, ok := w.block(px, py+depth, pz); !ok || !wet(b) {
				break
			}
		}
		if depth < 3 {
			continue
		}
		h := int32(3)
		if depth >= 4 {
			h = r.IntN(depth-3) + 3
		}
		age := maxAge - h - 1
		below, _ := w.block(px, py-1, pz)
		if !f.isKelp(below) && o.holds(below, holdsKelp) {
			w.set(px, py, pz, f.ages[max(age, 0)])
			for i := int32(1); i < h; i++ {
				if b, ok := w.block(px, py+i, pz); !ok || !o.isWater(b) {
					break
				}
				w.set(px, py+i, pz, f.ages[min(max(age+i, 0), maxAge-1)])
			}
		}
		dz := drawDiff(r, 7)
		dx := drawDiff(r, 7)
		px, pz = x+dx, z+dz
	}
	return blockPos{x, y, z}, true
}

// pickleFeature is BDS's SeaPickleFeature: four tries
// for a sea pickle cluster of 1 to 4 within 6 blocks east and south.
type pickleFeature struct {
	pickles [4]uint32 // by cluster_count
}

func (f *pickleFeature) isPickle(b uint32) bool { return inList(f.pickles[:], b) }

func (f *pickleFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	o := w.o
	for y > MinY {
		b, ok := w.block(x, y, z)
		if !ok || o.blockingBlock(b) || f.isPickle(b) {
			break
		}
		y--
	}
	if b, ok := w.block(x, y, z); !ok || !o.blockingBlock(b) {
		return blockPos{}, false
	}
	for range 4 {
		dz := r.IntN(6)
		dx := r.IntN(6)
		n := r.IntN(4)
		px, py, pz := x+dx, y, z+dz
		for {
			b, ok := w.block(px, py, pz)
			if !ok || o.waterMaterial(b) || b == o.ids.air {
				break
			}
			py++
		}
		b, _ := w.block(px, py, pz)
		if b == o.ids.air || f.isPickle(b) {
			continue
		}
		if below, ok := w.block(px, py-1, pz); !ok || !o.holds(below, holdsPickle) {
			continue
		}
		w.set(px, py, pz, f.pickles[n])
	}
	return blockPos{x, y, z}, true
}

// drawDiff is two raw draws masked with mask, the first minus the second:
// the spread offsets BDS's code-defined features use.
func drawDiff(r *rand.MT, mask uint32) int32 {
	a := int32(r.Uint32() & mask)
	return a - int32(r.Uint32()&mask)
}

// grassDiscFeature is BDS's DiscFeature (place), registered as
// minecraft:grass_disc_feature: a disc of grass blocks, radius 2 to
// radius-1, through the dirt, grass and mud blocks two above to two below
// the origin (only these blocks, not the dirt tag: muddy mangrove roots stay);
// grass with something on top becomes dirt.
type grassDiscFeature struct {
	grass, dirt, mud uint32
	radius           int32
}

func (f *grassDiscFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	n := r.IntN(f.radius-2) + 2
	for bx := x - n; bx <= x+n; bx++ {
		for bz := z - n; bz <= z+n; bz++ {
			if (bx-x)*(bx-x)+(bz-z)*(bz-z) > n*n {
				continue
			}
			for by := y - 2; by <= y+2; by++ {
				b, ok := w.block(bx, by, bz)
				if !ok || !(b == f.grass || b == f.mud || b == f.dirt) {
					continue
				}
				put := f.grass
				if above, ok := w.block(bx, by+1, bz); !ok || above != w.o.ids.air {
					put = f.dirt
				}
				w.set(bx, by, bz, put)
			}
		}
	}
	return blockPos{x, y, z}, true
}

// Block pile kinds: the block a pile places varies for hay (its axis),
// packed ice (sometimes blue ice) and pumpkins (sometimes carved).
const (
	pilePlain = iota
	pileHay
	pileIce
	pilePumpkin
)

// pileFeature is BDS's block pile feature (block choice):
// two layers around the position, each spot within a ragged
// radius (nextFloat*10 - nextFloat*6 against its squared distance), or
// else 3.1% of the time, takes the block where it is air and stands on a
// sturdy top face or a grass path. Nothing is placed within 5 blocks of
// the world bottom.
type pileFeature struct {
	block, other uint32
	kind         int
}

func (f *pileFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	if y < MinY+5 {
		return blockPos{}, false
	}
	a := r.IntN(2)
	b := r.IntN(2)
	for bx := x - a - 2; bx != x+a+3; bx++ {
		for by := y; by <= y+1; by++ {
			for bz := z - b - 2; bz != z+b+3; bz++ {
				dx, dz := x-bx, z-bz
				far := r.Float()*10 - r.Float()*6
				if far < float32(dx*dx+dz*dz) && r.Float() >= 0.031 {
					continue
				}
				f.tryPlace(w, bx, by, bz, r)
			}
		}
	}
	return blockPos{x, y, z}, true
}

// tryPlace puts the pile's block at a spot that is air with a sturdy top
// face or a grass path under it.
func (f *pileFeature) tryPlace(w *featureWorld, x, y, z int32, r *rand.MT) {
	below, ok := w.block(x, y-1, z)
	if !ok || !w.o.fullBlock(below) && w.o.blockName(below) != blockname.GrassPath {
		return
	}
	if at, ok := w.block(x, y, z); !ok || at != w.o.ids.air {
		return
	}
	w.set(x, y, z, f.pick(w.o, r))
}

// pick is the block for one spot.
// VERIFY: hay's nextInt(2) indexes pillar_axis taken as y, x, z.
func (f *pileFeature) pick(o *Overworld, r *rand.MT) uint32 {
	switch f.kind {
	case pileHay:
		return o.withProp(f.block, statename.PillarAxis, [2]string{statename.ValueY, statename.ValueX}[r.IntN(2)])
	case pileIce:
		if r.IntN(7) == 0 {
			return f.other
		}
	case pilePumpkin:
		if r.Float() >= 0.95 {
			return f.other
		}
	}
	return f.block
}

// addBuiltin registers a code-defined feature unless a data file already
// took its identifier.
func (s *featureSet) addBuiltin(name string, p placer) {
	if _, ok := s.byID[name]; !ok {
		s.byID[name] = p
	}
}

// seagrass is the seagrass state of the given sea_grass_type.
func (o *Overworld) seagrass(typ string) uint32 {
	b, _ := o.reg.Lookup(blockname.Seagrass, map[string]any{statename.SeaGrassType: typ})
	return b
}

// waterAt reports whether the block at (x, y, z) has water material.
func (w *featureWorld) waterAt(x, y, z int32) bool {
	b, ok := w.block(x, y, z)
	return ok && w.o.waterMaterial(b)
}
