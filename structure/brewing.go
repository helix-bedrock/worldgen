package structure

import (
	"maps"

	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
	"github.com/helix-bedrock/worldgen/blocks"
)

// The damage values of Bedrock's potion items for the potions that
// structure templates hold.
const (
	potionStrongHealing int16 = 22
	potionWeakness      int16 = 34
)

// potionDamage is a potion item's damage value by its Java potion name.
var potionDamage = map[string]int16{
	"minecraft:strong_healing": potionStrongHealing,
	"minecraft:weakness":       potionWeakness,
}

// oldBrewingStandID is the block entity id of a brewing stand in the oldest
// templates (the End city's ship). Their bottle slots count from 0, those of
// every later template from 1.
const oldBrewingStandID = "Cauldron"

// brewingSlots are the state bits of a brewing stand's bottle slots 1 to 3.
var brewingSlots = [...]string{statename.BrewingStandSlotABit, statename.BrewingStandSlotBBit, statename.BrewingStandSlotCBit}

// FillBrewingStand puts the items of a template's brewing stand (nbt) into
// the block entity data and returns block state id with the bits of the
// bottle slots that hold one.
func FillBrewingStand(reg *blocks.Registry, id uint32, data, nbt map[string]any) uint32 {
	first := uint8(0)
	if old, _ := nbt["id"].(string); old == oldBrewingStandID {
		first = 1
	}
	list, _ := nbt[nbtkey.Items].([]any)
	items := make([]any, 0, len(list))
	var full [len(brewingSlots)]bool
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		slot, _ := m[nbtkey.Slot].(uint8)
		slot += first
		count, _ := m[nbtkey.Count].(uint8)
		name, _ := m["id"].(string)
		item := map[string]any{nbtkey.Name: name, nbtkey.Count: count, nbtkey.Slot: slot, nbtkey.Damage: int16(0), nbtkey.WasPickedUp: uint8(0)}
		if tag, ok := m["tag"].(map[string]any); ok {
			item[nbtkey.Tag] = tag
			potion, _ := tag["Potion"].(string)
			item[nbtkey.Damage] = potionDamage[potion]
		}
		items = append(items, item)
		if i := int(slot) - 1; i >= 0 && i < len(full) {
			full[i] = true
		}
	}
	data[nbtkey.Items] = items
	data["CookTime"], data["FuelAmount"], data["FuelTotal"] = int16(0), int16(0), int16(0)

	st, ok := reg.State(id)
	if !ok {
		return id
	}
	props := maps.Clone(st.Props)
	for i, bit := range brewingSlots {
		setProp(props, bit, full[i])
	}
	if filled, ok := reg.Lookup(st.Name, props); ok {
		return filled
	}
	return id
}
