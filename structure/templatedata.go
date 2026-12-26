package structure

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
)

// The block entity fields worldgen carries over from a template or works out from its block.
const (
	// bedColorTag is a bed's colour index (TAG_Byte).
	bedColorTag = "color"
	// bannerTypeTag is a banner's kind (TAG_Int): 0 plain, 1 the ominous banner.
	bannerTypeTag = "Type"
	// bannerPatternsTag is a banner's list of patterns (TAG_List).
	bannerPatternsTag = "Patterns"
	// rotationTag is the way a head on the floor looks, in degrees (TAG_Float).
	rotationTag = "Rotation"
	// potSherdsTag lists the four sides of a decorated pot (TAG_List).
	potSherdsTag = "sherds"
	// comparatorOutputTag is the signal a comparator puts out (TAG_Int).
	comparatorOutputTag = "OutputSignal"
	// spawnerMobTag is the mob a spawner makes (TAG_String).
	spawnerMobTag = "EntityIdentifier"
	// PlantTag is the block state in a flower pot (TAG_Compound).
	PlantTag = "PlantBlock"

	// javaSpawnDataTag holds the mob of a Java spawner, under "id" (TAG_Compound).
	javaSpawnDataTag = "SpawnData"
	// javaPlantItemTag and javaPlantDataTag are the plant of an old Java flower pot, as an item
	// name and its data value.
	javaPlantItemTag = "Item"
	javaPlantDataTag = "Data"
)

// ominousBannerType is the banner kind of the ominous banner.
const ominousBannerType int32 = 1

// javaPotItems are the plants the game knows as the item of an old Java flower pot. A pot with
// another one, such as the mansions' saplings, is empty.
var javaPotItems = [...]string{"minecraft:red_flower", "minecraft:yellow_flower", "minecraft:cactus"}

// javaOminousBanner is in the block name of the banners the outpost templates hang out, which
// name them after the captain that carries one.
const javaOminousBanner = "illager_captain"

// javaPotted is in the name of every Java flower pot with a plant.
const javaPotted = "potted"

// javaRotationProp is the property of a Java state that turns a head, sign or banner on the
// floor, in sixteenths of a turn.
const javaRotationProp = "rotation"

// copiedFields are the fields of a template's block entity the game reads under the same name,
// by block entity.
var copiedFields = map[string][]string{
	nbtkey.BlockEntityBanner:       {nbtkey.Base, bannerPatternsTag},
	nbtkey.BlockEntityDecoratedPot: {potSherdsTag},
	nbtkey.BlockEntityComparator:   {comparatorOutputTag},
}

// templateColor is the first of known that a Java block name contains, as a colour index. The
// game looks for few colours in a template's names, not for all sixteen, and in this order;
// ok is false for a name with none of them.
func templateColor(javaName string, known ...string) (color uint8, ok bool) {
	for _, c := range known {
		if strings.Contains(javaName, c) {
			return colorIndex(c), true
		}
	}
	return 0, false
}

// templateBedColor is the colour of a template's bed: red when the game does not know the
// colour, as it does not know the trial chambers' brown and magenta beds.
func templateBedColor(javaName string) uint8 {
	if c, ok := templateColor(javaName, "white", "yellow", "orange", "lime", "blue", "cyan", "green", "purple"); ok {
		return c
	}
	return colorIndex("red")
}

// templateBannerBase is the colour of a template's banner in the order of banners, black 0 to
// white 15, the reverse of the colour index: black when the game does not know the colour.
func templateBannerBase(javaName string) int32 {
	if c, ok := templateColor(javaName, "white", "yellow", "lime", "blue", "brown", "gray"); ok {
		return lastColor - int32(c)
	}
	return 0
}

// TemplateEntity returns the block entity data of a template's block, converted to id and placed
// at pos, and the block to place: st is the block as the template names it, nbt its data there.
// The data is nil for a block without any.
func (l *Lib) TemplateEntity(id uint32, st TemplateState, nbt map[string]any, pos [3]int32) (uint32, map[string]any) {
	d := l.BlockEntityFor(id, pos[0], pos[1], pos[2])
	if d == nil {
		return id, nil
	}
	kind, _ := d[nbtkey.ID].(string)
	switch kind {
	case nbtkey.BlockEntityBed:
		d[bedColorTag] = templateBedColor(st.Name)
	case nbtkey.BlockEntityBanner:
		d[nbtkey.Base], d[bannerTypeTag] = templateBannerBase(st.Name), int32(0)
		if strings.Contains(st.Name, javaOminousBanner) {
			d[bannerTypeTag] = ominousBannerType
		}
	case nbtkey.BlockEntitySkull:
		if r, ok := templateRotation(st); ok {
			d[rotationTag] = r
		}
	case nbtkey.BlockEntityFlowerPot:
		if p := l.templatePlant(st, nbt); p != nil {
			d[PlantTag] = p
		}
	case nbtkey.BlockEntityMobSpawner:
		if mob := templateSpawnerMob(nbt); mob != "" {
			d[spawnerMobTag] = mob
		}
	}
	for _, k := range copiedFields[kind] {
		if v, ok := nbt[k]; ok {
			d[k] = v
		}
	}
	return l.FillFromTemplate(id, d, nbt), d
}

// templateRotation is the way a template's head looks, in whole degrees. The game takes it from
// the template as it is: it does not turn with the piece.
func templateRotation(st TemplateState) (float32, bool) {
	n, err := strconv.Atoi(st.Props[javaRotationProp])
	if err != nil {
		return 0, false
	}
	return float32(math.Floor(float64(n)*quarterTurnDegrees/stepsPerQuarter + 0.5)), true
}

// templatePlant is the block in a template's flower pot as a saved block state, nil for an empty
// pot. Old templates keep the plant as an item in the pot's data, newer ones in the block's name,
// where the game knows five plants; of the old items it knows three.
func (l *Lib) templatePlant(st TemplateState, nbt map[string]any) map[string]any {
	name := ""
	if item, _ := nbt[javaPlantItemTag].(string); slices.Contains(javaPotItems[:], item) {
		name, _ = l.oldItems.Upgrade(item, int16(NBTInt(nbt[javaPlantDataTag]))) //nolint:gosec // an item's data value
	} else if _, plant, ok := strings.Cut(st.Name, javaPotted); ok {
		for _, p := range [...]struct{ java, block string }{
			{"dandelion", blockname.Dandelion}, {"cactus", blockname.Cactus}, {"dead_bush", blockname.Deadbush},
			{"spruce_sapling", blockname.SpruceSapling}, {"poppy", blockname.Poppy},
		} {
			if strings.Contains(plant, p.java) {
				name = p.block
				break
			}
		}
	}
	id, ok := l.reg.Default(name)
	if !ok {
		return nil
	}
	plant, _ := l.reg.State(id)
	return map[string]any{nbtkey.BlockName: plant.Name, nbtkey.States: plant.Props}
}

// templateSpawnerMob is the mob a template's spawner makes, empty for none. Old templates name it
// without a namespace and with a capital ("Spider").
func templateSpawnerMob(nbt map[string]any) string {
	data, _ := nbt[javaSpawnDataTag].(map[string]any)
	mob, _ := data["id"].(string)
	if mob == "" || strings.Contains(mob, ":") {
		return mob
	}
	return "minecraft:" + strings.ToLower(mob)
}

// JoinChests makes double chests of the chests templates placed in a chunk (those of entities with
// Joins set, in the order they were placed): a chest joins an equal one beside it that is still
// single, and the one that stood there first leads. block returns the block at a world position of
// the chunk. A chest whose other half is in the next chunk stays single, as in the game, where the
// half that was there first loses its partner again.
func (l *Lib) JoinChests(entities []BlockEntity, block func(x, y, z int32) uint32) {
	for i := range entities {
		c := &entities[i]
		if !c.Joins {
			continue
		}
		id := block(c.X, c.Y, c.Z)
		st, _ := l.reg.State(id)
		facing, _ := st.Props[statename.CardinalDirection].(string)
		for _, side := range besideChest(facing) {
			lead := singleChest(entities[:i], c.X+side[0], c.Y, c.Z+side[1])
			if lead == nil || block(lead.X, lead.Y, lead.Z) != id {
				continue
			}
			c.pair(lead, false)
			lead.pair(c, true)
			break
		}
	}
}

// besideChest are the steps in x and z to the two places beside a chest that faces facing, in the
// order the game looks at them.
func besideChest(facing string) [2][2]int32 {
	if facing == "north" || facing == "south" {
		return [2][2]int32{{1, 0}, {-1, 0}}
	}
	return [2][2]int32{{0, -1}, {0, 1}}
}

// singleChest is the chest of entities at x, y, z that joins others and has no partner yet, nil if
// there is none.
func singleChest(entities []BlockEntity, x, y, z int32) *BlockEntity {
	for i := range entities {
		if e := &entities[i]; e.Joins && e.X == x && e.Y == y && e.Z == z {
			if _, paired := e.Data[nbtkey.PairLead]; !paired {
				return e
			}
		}
	}
	return nil
}

// pair makes other the second half of chest e, which leads the pair or follows.
func (e *BlockEntity) pair(other *BlockEntity, lead bool) {
	e.Data[nbtkey.PairX], e.Data[nbtkey.PairZ] = other.X, other.Z
	e.Data[nbtkey.PairLead] = uint8(b2i(lead)) //nolint:gosec // 0 or 1
}

// TemplateBlockEntity is the block entity a template places at pos with the data of
// [Lib.TemplateEntity].
func TemplateBlockEntity(pos [3]int32, data map[string]any) BlockEntity {
	return BlockEntity{X: pos[0], Y: pos[1], Z: pos[2], Data: data, Joins: data[nbtkey.ID] == nbtkey.BlockEntityChest}
}
