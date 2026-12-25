package structure

import (
	"strconv"
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// Java to Bedrock block conversion for structure templates, as BDS does it
// when it loads a Java.nbt template.
//
// Names: strips "minecraft:" and maps the special cases in
// javaBlockNames (exact) and javaBlockContains (substring, in order); every
// other name is looked up as is, and an unknown one places nothing.
// Properties: applies each Java property to the Bedrock block.
// VERIFY: the property rules here are written per Bedrock state name and
// checked against BDS villages with bdsdiff, not ported line by line from

// javaBlockName is the Bedrock name of a Java block with a special case.
func javaBlockName(name string) (string, bool) {
	switch name {
	case "torch":
		return "torch", true
	case "wall_torch":
		return "torch", true
	case "bricks":
		return "brick_block", true
	case "stone_slab":
		// Java's plain stone slab, which BDS places as the smooth one: its old
		// stone_slab block was the smooth stone slab.
		return "smooth_stone_slab", true
	case "terracotta":
		return "hardened_clay", true
	case "oak_fence_gate":
		return "fence_gate", true
	case "light_gray_glazed_terracotta":
		return "silver_glazed_terracotta", true
	case "melon":
		return "melon_block", true
	case "oak_door":
		return "wooden_door", true
	case "dirt_path":
		return "grass_path", true
	case "chain":
		return "iron_chain", true
	case "tripwire":
		return "trip_wire", true
	case "magma_block":
		return "magma", true
	case "attached_melon_stem":
		return "melon_stem", true
	case "oak_pressure_plate":
		return "wooden_pressure_plate", true
	case "oak_trapdoor":
		return "trapdoor", true
	case "cobblestone_stairs":
		return "stone_stairs", true
	case "skeleton_skull":
		return "skeleton_skull", true
	case "grass":
		return "short_grass", true
	case "dead_bush":
		return "deadbush", true
	case "snow_block":
		return "snow", true
	case "snow":
		return "snow_layer", true
	case "stonecutter":
		return "stonecutter_block", true
	case "oak_sign":
		return "standing_sign", true
	case "blackstone_bricks":
		return "polished_blackstone_bricks", true
	case "spawner":
		return "mob_spawner", true
	case "note_block":
		return "noteblock", true
	case "repeater":
		return "unpowered_repeater", true
	case "comparator":
		return "unpowered_comparator", true
	case "redstone_torch":
		return "unlit_redstone_torch", true
	case "redstone_wall_torch":
		return "unlit_redstone_torch", true
	case "oak_button":
		return "wooden_button", true
	case "cobweb":
		return "web", true
	case "waxed_copper_block":
		return "waxed_copper", true
	case "cave_air":
		return "air", true
	case "piston_head":
		return "air", true
	case "water_cauldron":
		return "cauldron", true
	case "sugar_cane":
		return "reeds", true
	case "lily_pad":
		return "waterlily", true
	}
	return "", false
}

// javaBlockContains are checked after the exact names, in this order.
func javaBlockContains() [4][2]string {
	return [4][2]string{
		{"straw_bed", "straw_bed"},
		{"bed", "bed"},
		{"wall_banner", "wall_banner"},
		{"potted", "flower_pot"},
	}
}

// blockEntityID is the Bedrock block entity id of a block that has one, by
// Bedrock block name (suffix match for the families).
func blockEntityID(name string) (string, bool) {
	switch name {
	case blockname.Bed:
		return nbtkey.BlockEntityBed, true
	case blockname.Bell:
		return nbtkey.BlockEntityBell, true
	case blockname.Chest, blockname.TrappedChest:
		return nbtkey.BlockEntityChest, true
	case blockname.Barrel:
		return nbtkey.BlockEntityBarrel, true
	case blockname.Furnace, blockname.LitFurnace:
		return nbtkey.BlockEntityFurnace, true
	case blockname.BlastFurnace:
		return nbtkey.BlockEntityBlastFurnace, true
	case blockname.Smoker:
		return nbtkey.BlockEntitySmoker, true
	case blockname.FlowerPot:
		return nbtkey.BlockEntityFlowerPot, true
	case blockname.Lectern:
		return nbtkey.BlockEntityLectern, true
	case blockname.BrewingStand:
		return nbtkey.BlockEntityBrewingStand, true
	case blockname.Cauldron:
		return nbtkey.BlockEntityCauldron, true
	case blockname.Jukebox:
		return nbtkey.BlockEntityJukebox, true
	case blockname.Hopper:
		return nbtkey.BlockEntityHopper, true
	case blockname.Dispenser:
		return nbtkey.BlockEntityDispenser, true
	case blockname.Dropper:
		return nbtkey.BlockEntityDropper, true
	case blockname.Campfire, blockname.SoulCampfire:
		return nbtkey.BlockEntityCampfire, true
	case blockname.Beehive, blockname.BeeNest:
		return nbtkey.BlockEntityBeehive, true
	case blockname.MobSpawner:
		return nbtkey.BlockEntityMobSpawner, true
	case blockname.Noteblock:
		return nbtkey.BlockEntityMusic, true
	case blockname.EnchantingTable:
		return nbtkey.BlockEntityEnchantTable, true
	case blockname.StandingSign, blockname.WallSign:
		return nbtkey.BlockEntitySign, true
	case blockname.StandingBanner, blockname.WallBanner:
		return nbtkey.BlockEntityBanner, true
	case blockname.SkeletonSkull:
		return nbtkey.BlockEntitySkull, true
	case blockname.DecoratedPot:
		return nbtkey.BlockEntityDecoratedPot, true
	case blockname.ChiseledBookshelf:
		return nbtkey.BlockEntityChiseledBookshelf, true
	case blockname.UnpoweredComparator:
		return nbtkey.BlockEntityComparator, true
	case blockname.SuspiciousSand, blockname.SuspiciousGravel:
		return nbtkey.BlockEntityBrushableBlock, true
	case blockname.TrialSpawner:
		return nbtkey.BlockEntityTrialSpawner, true
	case blockname.Vault:
		return nbtkey.BlockEntityVault, true
	case blockname.EnderChest:
		return nbtkey.BlockEntityEnderChest, true
	}
	return "", false
}

// bedColor is Bedrock's colour index for a bed block entity; an unknown
// colour is white.
func bedColor(c string) uint8 {
	colors := [...]string{"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
		"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black"}
	for i, n := range colors {
		if n == c {
			return uint8(i)
		}
	}
	return 0
}

// lastColor is the last colour index, black in Java's order and white in
// Bedrock's dye order.
const lastColor = 15

// bannerBase is a Java banner's colour as Bedrock's banner Base, which counts
// in dye order (black 0 ... white 15), the reverse of Java's colour order.
// Without it a banner reads Base 0 and shows black. A name with no colour,
// such as the outpost's ominous banner, is white.
func bannerBase(javaName string) int32 {
	n := strings.TrimPrefix(javaName, "minecraft:")
	n = strings.TrimSuffix(strings.TrimSuffix(n, "_wall_banner"), "_banner")
	return lastColor - int32(bedColor(n))
}

// BlockEntityFor returns the block entity data of a converted block placed
// at (x, y, z), nil if it has none. javaName gives the bed colour.
func (l *Lib) BlockEntityFor(id uint32, javaName string, x, y, z int32) map[string]any {
	name := l.BlockName(id)
	beID, ok := blockEntityID(name)
	if !ok {
		switch {
		case strings.HasSuffix(name, "_sign") && strings.Contains(name, "hanging"):
			beID = nbtkey.BlockEntityHangingSign
		case strings.HasSuffix(name, "_sign"):
			beID = nbtkey.BlockEntitySign
		case strings.HasSuffix(name, "_banner"):
			beID = nbtkey.BlockEntityBanner
		case isHead(name):
			beID = nbtkey.BlockEntitySkull
		case strings.HasSuffix(name, "shulker_box"):
			beID = nbtkey.BlockEntityShulkerBox
		case strings.HasSuffix(name, "copper_chest"):
			// Every copper chest stage, waxed or not, keeps a chest's block
			// entity; without it the client draws no chest at all.
			beID = nbtkey.BlockEntityChest
		case strings.HasSuffix(name, "copper_golem_statue"):
			beID = nbtkey.BlockEntityCopperGolemStatue
		default:
			return nil
		}
	}
	d := map[string]any{nbtkey.ID: beID, nbtkey.X: x, nbtkey.Y: y, nbtkey.Z: z, nbtkey.IsMovable: uint8(1)}
	if beID == "Bed" {
		color := strings.TrimSuffix(strings.TrimPrefix(javaName, "minecraft:"), "_bed")
		d["color"] = bedColor(color)
	}
	if beID == nbtkey.BlockEntityCopperGolemStatue {
		// BDS stands every generated statue up, whatever pose its template has. It also saves a
		// golem without any data inside, which means the same as none.
		d["Pose"] = int32(0)
	}
	if beID == "Banner" {
		d["Base"] = bannerBase(javaName)
	}
	// Outpost templates name the ominous banner illager_captain_wall_banner;
	// Bedrock keeps it as a banner of type 1 (illager_captain).
	// VERIFY: against a BDS outpost's banner block entity.
	if beID == "Banner" && strings.Contains(javaName, "illager_captain") {
		d["Type"] = int32(1)
	}
	return d
}

// isHead reports whether a block is a mob or player head, by its name.
func isHead(name string) bool {
	return strings.HasSuffix(name, "_skull") || strings.HasSuffix(name, "_head")
}

// namesBack reports whether the facing_direction of block name names the side it points
// away from when it lies sideways.
func namesBack(name string) bool {
	switch name {
	case blockname.EndRod, blockname.Piston, blockname.StickyPiston:
		return true
	}
	return false
}

// facingUp is facing_direction for a block that stands on the floor.
const facingUp int32 = 1

// javaFacing maps a Java facing to Bedrock's facing_direction.
func javaFacing(f string) (int32, bool) {
	return dirIndex([]string{"down", "up", "north", "south", "west", "east"}, f)
}

// dirIndex is the index of f in order, and whether it is there.
func dirIndex(order []string, f string) (int32, bool) {
	for i, n := range order {
		if n == f {
			return int32(i), true
		}
	}
	return 0, false
}

// Bedrock's horizontal "direction" encodings differ per block; an unknown
// facing is 0.

// dirSWNE is the encoding of beds, fence gates and repeaters.
func dirSWNE(f string) int32 {
	d, _ := dirIndex([]string{"south", "west", "north", "east"}, f)
	return d
}

// dirESWN is the encoding of doors.
func dirESWN(f string) int32 {
	d, _ := dirIndex([]string{"east", "south", "west", "north"}, f)
	return d
}

// dirEWSN is the encoding of stairs and trapdoors.
func dirEWSN(f string) int32 {
	d, _ := dirIndex([]string{"east", "west", "south", "north"}, f)
	return d
}

// leverDirection is Bedrock's lever_direction for a Java lever: on a wall
// the side it faces, on the floor ("up") or ceiling ("down") the axis it
// lies along. Older templates name floor and ceiling levers up_x, down_z...
func leverDirection(p map[string]string) string {
	f := p[javaFacingProp]
	switch f {
	case "up_x":
		return "up_east_west"
	case "up_z":
		return "up_north_south"
	case "down_x":
		return "down_east_west"
	case "down_z":
		return "down_north_south"
	}
	axis := "north_south"
	if f == "east" || f == "west" {
		axis = "east_west"
	}
	switch p["face"] {
	case "floor":
		return "up_" + axis
	case "ceiling":
		return "down_" + axis
	}
	return f
}

// stairCorner is the Bedrock corner of a Java stair shape: the same names,
// with straight called none.
func stairCorner(shape string) string {
	if shape == "straight" {
		return "none"
	}
	return shape
}

// doubleSlab is the Bedrock block of a Java slab with type=double. Bedrock
// keeps a full slab as its own block (acacia_double_slab, and the copper
// slabs as double_cut_copper_slab); kept as the slab, it was half a block.
// A slab with no double block found stays a slab.
func (l *Lib) doubleSlab(slab string) string {
	for _, name := range [...]string{
		strings.TrimSuffix(slab, "_slab") + "_double_slab",
		strings.Replace(slab, "cut_copper_slab", "double_cut_copper_slab", 1),
	} {
		if _, ok := l.reg.Default("minecraft:" + name); ok && name != slab {
			return name
		}
	}
	return slab
}

// withJavaProp returns a copy of p with one property set.
func withJavaProp(p map[string]string, k, v string) map[string]string {
	out := make(map[string]string, len(p)+1)
	for pk, pv := range p {
		out[pk] = pv
	}
	out[k] = v
	return out
}

// fillPerJavaLevel is how many of Bedrock's six cauldron fill levels one of
// Java's three levels is.
const fillPerJavaLevel = 2

// ConvertJavaState returns the registry index of the Bedrock block for a
// Java template state and whether it is waterlogged.
func (l *Lib) ConvertJavaState(st TemplateState) (uint32, bool, bool) {
	name := strings.TrimPrefix(st.Name, "minecraft:")
	// Older templates (the shipwrecks, the mansion) still use Java's
	// pre-1.13 names, with the wood, colour or stone in a property.
	if v := st.Props["variant"]; v != "" {
		switch name {
		case "planks":
			name = v + "_planks"
		case "wooden_slab":
			name = v + "_slab"
		case "double_wooden_slab":
			name = v + "_double_slab"
		case "log", "log2":
			name = v + "_log"
		case "leaves", "leaves2":
			name = v + "_leaves"
			if st.Props["decayable"] == "false" {
				st.Props = withJavaProp(st.Props, "persistent", "true")
			}
		case "stone_slab", "double_stone_slab":
			stone := map[string]string{"smoothstone": "smooth_stone", "stone": "smooth_stone", "cobblestone": "cobblestone",
				"sandstone": "sandstone", "brick": "brick", "stone_brick": "stone_brick", "nether_brick": "nether_brick",
				"quartz": "quartz", "wood_old": "petrified_oak"}[v]
			if stone != "" {
				name = stone + "_slab"
				if st.Name == "minecraft:double_stone_slab" {
					name = stone + "_double_slab"
				}
			}
		case "stone":
			// BDS keeps these and leaves other variants plain stone
			switch v {
			case "granite", "diorite", "andesite":
				name = v
			case "smooth_andesite":
				name = "polished_andesite"
			}
		case "stonebrick":
			name = map[string]string{"stonebrick": "stone_bricks", "mossy_stonebrick": "mossy_stone_bricks",
				"cracked_stonebrick": "cracked_stone_bricks", "chiseled_stonebrick": "chiseled_stone_bricks"}[v]
		case "monster_egg":
			name = map[string]string{"stone": "infested_stone", "cobblestone": "infested_cobblestone",
				"stone_brick": "infested_stone_bricks", "mossy_brick": "infested_mossy_stone_bricks",
				"cracked_brick": "infested_cracked_stone_bricks", "chiseled_brick": "infested_chiseled_stone_bricks"}[v]
		}
	}
	if c := st.Props["color"]; c != "" && (name == "wool" || name == "carpet" || name == "stained_glass" ||
		name == "stained_glass_pane" || name == "stained_hardened_clay" || name == "concrete") {
		if c == "silver" {
			c = "light_gray"
		}
		if name == "stained_hardened_clay" {
			name = "terracotta"
		}
		name = c + "_" + name
	}
	if t := st.Props["type"]; name == "sapling" && t != "" {
		name = t + "_sapling"
	}
	if name == "fence" {
		name = "oak_fence"
	}
	target, ok := javaBlockName(name)
	if !ok {
		target = name
		for _, c := range javaBlockContains() {
			if strings.Contains(name, c[0]) {
				target = c[1]
				break
			}
		}
	}
	if st.Props["type"] == "double" && strings.HasSuffix(target, "_slab") {
		target = l.doubleSlab(target)
	}
	// Java's liquid level (0 source, 1-7 flowing, 8+ falling) is Bedrock's
	// liquid_depth, on the still block even when it is not a source (matches BDS).
	liquidDepth := int32(-1)
	if target == "water" || target == "lava" {
		if n, err := strconv.ParseInt(st.Props["level"], 10, 32); err == nil && n > 0 {
			liquidDepth = int32(n)
		}
	}
	full := "minecraft:" + target
	def, ok := l.reg.Default(full)
	if !ok {
		return 0, false, false
	}
	ds, _ := l.reg.State(def)
	props := make(map[string]any, len(ds.Props))
	for k, v := range ds.Props {
		props[k] = v
	}
	// The states a block has tell doors and trapdoors from other blocks.
	_, door := ds.Props[statename.DoorHingeBit]
	_, opens := ds.Props[statename.OpenBit]
	_, hangs := ds.Props[statename.UpsideDownBit]
	trapdoor := opens && hangs
	water := false
	for k, v := range st.Props {
		switch k {
		case "waterlogged":
			water = v == "true"
		case javaFacingProp:
			if door && !isCopperDoor(target) {
				// Wooden and iron doors: the legacy direction 0 was Java east and became
				// "south" (block upgrade schema 1.21.60), a quarter turn.
				setProp(props, statename.CardinalDirection, RotateFacing(v, 1))
			} else {
				setProp(props, statename.CardinalDirection, v)
			}
			setProp(props, statename.MinecraftFacingDirection, v)
			if f, ok := javaFacing(v); ok {
				// A sideways end rod or piston names the side it points away from.
				if namesBack(full) && f > facingUp {
					f, _ = javaFacing(Opposite(v))
				}
				setProp(props, statename.FacingDirection, f)
			}
			// A wall torch's Java facing points away from its wall; Bedrock
			// names the side it hangs on.
			setProp(props, statename.TorchFacingDirection, Opposite(v))
			setProp(props, statename.WeirdoDirection, dirEWSN(v))
			switch {
			case door:
				setProp(props, statename.Direction, dirESWN(v))
			case trapdoor:
				setProp(props, statename.Direction, dirEWSN(v))
			case full == blockname.Loom:
				// A loom's direction names its back.
				setProp(props, statename.Direction, dirSWNE(Opposite(v)))
			default:
				setProp(props, statename.Direction, dirSWNE(v))
			}
		case "half":
			top := v == "top" || v == "upper"
			setProp(props, statename.UpsideDownBit, top)
			setProp(props, statename.UpperBlockBit, top)
			if v == "top" || v == "bottom" {
				setProp(props, statename.VerticalHalf, v)
			}
		case "type":
			if v == "top" || v == "bottom" {
				setProp(props, statename.VerticalHalf, v)
			}
		case "north", "east", "south", "west":
			// Panes, bars and fences (1.26: minecraft:connection_*); walls
			// (low/tall -> short/tall).
			setProp(props, "minecraft:connection_"+k, v == "true")
			switch v {
			case "low":
				setProp(props, "wall_connection_type_"+k, "short")
			case "tall":
				setProp(props, "wall_connection_type_"+k, "tall")
			case "none":
				setProp(props, "wall_connection_type_"+k, "none")
			}
		case "up":
			// Walls: the raised centre post.
			setProp(props, statename.WallPostBit, v == "true")
		case "persistent":
			// BDS does not keep it: template leaves may decay.
			setProp(props, statename.PersistentBit, false)
		case "attachment":
			// Bells.
			switch v {
			case "floor":
				setProp(props, statename.Attachment, statename.ValueStanding)
			case "ceiling":
				setProp(props, statename.Attachment, statename.ValueHanging)
			case "single_wall":
				setProp(props, statename.Attachment, statename.ValueSide)
			case "double_wall":
				setProp(props, statename.Attachment, statename.ValueMultiple)
			}
		case "shape":
			// A stair's corner has been its own state since 1.26.50. BDS
			// 1.26.60 converts Java's shape by name, straight
			// becoming none; without it every template stair was straight.
			setProp(props, statename.Corner, stairCorner(v))
		case "axis":
			setProp(props, statename.PillarAxis, v)
		case "part":
			setProp(props, statename.HeadPieceBit, v == "head")
		case "open":
			setProp(props, statename.OpenBit, v == "true")
		case "hinge":
			setProp(props, statename.DoorHingeBit, v == "right")
		case "occupied":
			setProp(props, statename.OccupiedBit, v == "true")
		case "powered":
			setProp(props, statename.PoweredBit, v == "true")
		case "lit":
			setProp(props, statename.Lit, v == "true")
			// Campfires keep it the other way round: the abandoned camp's
			// unlit campfires are extinguished in BDS.
			setProp(props, statename.Extinguished, v != "true")
		case "ominous":
			// Trial chamber vaults and spawners: the ominous reward vault
			// keeps its ominous state, as in BDS.
			setProp(props, statename.Ominous, v == "true")
		case "hanging":
			// Lanterns and chains hung from a ceiling.
			setProp(props, statename.Hanging, v == "true")
		case "attached":
			// Hooks keep it; a template's wire is never attached in BDS, also
			// between two attached hooks (checked in trial chambers).
			setProp(props, statename.AttachedBit, v == "true" && full != blockname.TripWire)
		case "has_bottle_0":
			setProp(props, statename.BrewingStandSlotABit, v == "true")
		case "has_bottle_1":
			setProp(props, statename.BrewingStandSlotBBit, v == "true")
		case "has_bottle_2":
			setProp(props, statename.BrewingStandSlotCBit, v == "true")
		// A template's farmland moisture is left out: BDS places it dry and
		// lets random ticks wet it (checked in a village and a mansion made
		// with random ticks off).
		// Snow's layers are left out too: BDS places every template snow one
		// layer high, however deep the template has it (checked in the camps of
		// a snowy taiga).
		case "age", "level", "rotation", "pickles", "bites", "candles":
			if n64, err := strconv.ParseInt(v, 10, 32); err == nil {
				n := int32(n64)
				switch k {
				case "age":
					setProp(props, statename.Age, n)
					setProp(props, statename.Growth, n)
				case "level":
					setProp(props, statename.FillLevel, n*fillPerJavaLevel)
				case "rotation":
					setProp(props, statename.GroundSignDirection, n)
					// Only a head on the floor has a rotation. Bedrock keeps the
					// angle in the block entity and the block says "on the floor".
					if isHead(target) {
						setProp(props, statename.FacingDirection, facingUp)
					}
				case "pickles":
					setProp(props, statename.ClusterCount, n-1)
				case "bites":
					setProp(props, statename.BiteCounter, n)
				case "candles":
					setProp(props, statename.Candles, n-1)
				}
			}
		}
	}
	if f, ok := st.Props[javaFacingProp]; !ok || f == "up" {
		setProp(props, statename.TorchFacingDirection, statename.ValueTop)
	}
	// Floor and ceiling buttons point up and down; facing only turns them.
	if _, button := ds.Props[statename.ButtonPressedBit]; button {
		switch st.Props["face"] {
		case "floor":
			setProp(props, statename.FacingDirection, facingUp)
		case "ceiling":
			setProp(props, statename.FacingDirection, int32(0))
		}
	}
	if liquidDepth > 0 {
		setProp(props, statename.LiquidDepth, liquidDepth)
	}
	if target == "vine" {
		setProp(props, statename.VineDirectionBits, vineBits(st.Props))
	}
	if target == "lever" {
		setProp(props, statename.LeverDirection, leverDirection(st.Props))
		setProp(props, statename.OpenBit, st.Props["powered"] == "true")
	}
	// A door keeps its facing in the lower half and its hinge in the upper
	// half only; BDS leaves the other state of each half at its default
	// (upper halves face south, lower halves have hinge 0). A copper door's
	// upper half turns with its piece (see copperFacing).
	if door {
		if st.Props["half"] == "upper" && !isCopperDoor(target) {
			props[statename.CardinalDirection] = ds.Props[statename.CardinalDirection]
		} else if st.Props["half"] != "upper" {
			props[statename.DoorHingeBit] = ds.Props[statename.DoorHingeBit]
		}
	}
	id, ok := l.reg.Lookup(full, props)
	if !ok {
		id = def
	}
	if alwaysInWater(name) {
		water = true
	}
	return id, water, true
}

// vineBits turns a Java vine's side properties into Bedrock's
// vine_direction_bits: south 1, west 2, north 4, east 8 (Java's ceiling
// side "up" has no Bedrock bit and is dropped).
func vineBits(p map[string]string) int32 {
	bits := int32(0)
	for i, side := range [4]string{"south", "west", "north", "east"} {
		if p[side] == "true" {
			bits |= 1 << i
		}
	}
	return bits
}

// alwaysInWater reports whether a Java block always holds water without a
// waterlogged property. Bedrock keeps that water in the block's liquid
// layer, so without it the abandoned camps' seagrass pools had dry gaps.
func alwaysInWater(javaName string) bool {
	switch javaName {
	case "seagrass", "tall_seagrass", "kelp", "kelp_plant", "bubble_column":
		return true
	}
	return false
}

// setProp sets key in props to v, converted to the type key already has;
// a key the block does not have is left out.
func setProp(props map[string]any, key string, v any) {
	cur, ok := props[key]
	if !ok {
		return
	}
	switch cur.(type) {
	case int32:
		switch x := v.(type) {
		case int32:
			props[key] = x
		case bool:
			props[key] = b2i(x)
		}
	case uint8:
		switch x := v.(type) {
		case bool:
			props[key] = uint8(b2i(x))
		case int32:
			props[key] = uint8(x)
		}
	case string:
		if s, ok := v.(string); ok {
			props[key] = s
		}
	}
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}
