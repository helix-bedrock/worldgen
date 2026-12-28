package structure

import "strings"

// What placed an entity (EntitySpawn.Source).
const (
	// SourceStructure is a code-built structure's own mob, such as a monument's
	// guardians, a swamp hut's witch or an End city's shulkers.
	SourceStructure = "structure"
	// SourceJigsaw is a jigsaw structure's mob or cushion, placed by a marker or
	// a template of one of its pieces.
	SourceJigsaw = "jigsaw"
	// SourceMineshaft is a mineshaft's chest cart.
	SourceMineshaft = "mineshaft"
	// SourceEndPillar is the End crystal on top of an obsidian pillar.
	SourceEndPillar = "end_spike"
)

// EntitySpawn is an entity generation places, for the engine to spawn when
// the chunk is first loaded: worldgen itself never makes entities.
type EntitySpawn struct {
	// X, Y and Z are the entity's position (its feet), Yaw and Pitch its
	// rotation in degrees.
	X, Y, Z    float64
	Yaw, Pitch float32
	// Identifier is the entity type ("minecraft:ender_crystal").
	Identifier string
	// Event is the spawn event that picks the entity's component groups
	// ("minecraft:spawn_from_village"); empty for the definition's default.
	Event string
	// Persistent marks a mob that never despawns, as BDS sets on every mob a
	// structure places.
	Persistent bool
	// NBT holds the saved fields BDS gives the entity beyond the type and
	// position ("ShowBottom" for an End crystal); nil for none. A mob a
	// Bedrock template holds (Source jigsaw) has its whole save here, its
	// places and turn already the world's, but its unique ID the template's.
	NBT map[string]any
	// Source names what placed it: one of the Source constants.
	Source string
	// OneIn, when above 0, makes this only a possible spot: the engine rolls a
	// 1 in OneIn chance and checks the finished blocks there when the chunk is
	// first ticked. Mineshaft chest carts are placed this way.
	OneIn int32
	// LootTable is the loot table of a container entity, empty for none.
	LootTable string
	// Variant is the entity's saved variant, as BDS saves it: a cushion's
	// colour in dye order (black 0 ... white 15). 0 for entities without one.
	Variant int32
}

// MobAt is the mob a structure places at block (x, y, z): BDS spawns it at
// the block's corner, unturned, and marks it persistent. source is one of the
// Source constants.
func MobAt(x, y, z int32, identifier, event, source string) EntitySpawn {
	return EntitySpawn{
		X: float64(x), Y: float64(y), Z: float64(z),
		Identifier: identifier, Event: event, Persistent: true, Source: source,
	}
}

// MarkerMob reads a jigsaw data marker's metadata as BDS does:
// "namespace:id[:event]", split on the first colon
// and then the next one, as in "minecraft:villager_v2:minecraft:spawn_from_village".
// A name with no colon has no namespace. ok is false for empty metadata.
func MarkerMob(metadata string) (identifier, event string, ok bool) {
	if metadata == "" {
		return "", "", false
	}
	ns, rest, found := strings.Cut(metadata, ":")
	if !found {
		return metadata, "", true
	}
	id, event, _ := strings.Cut(rest, ":")
	return ns + ":" + id, event, true
}
