package structure

import (
	"maps"

	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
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

// itemCountKeys are the names templates give a stack's count: the newest ones write it small.
var itemCountKeys = [...]string{nbtkey.Count, "count"}

// FillFromTemplate puts the items a template's container holds (nbt) into the block entity data
// of the placed one, under the names and data values they go by now, and returns block state id,
// for a brewing stand with the bits of the bottle slots that hold one. A block without items
// comes back as it is, without a change to data.
func (l *Lib) FillFromTemplate(id uint32, data, nbt map[string]any) uint32 {
	stand := data[nbtkey.ID] == nbtkey.BlockEntityBrewingStand
	list, _ := nbt[nbtkey.Items].([]any)
	if data == nil || len(list) == 0 && !stand {
		return id
	}
	first := uint8(0)
	if old, _ := nbt["id"].(string); stand && old == oldBrewingStandID {
		first = 1
	}
	items := make([]any, 0, len(list))
	var full [len(brewingSlots)]bool
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		item := l.templateItem(m)
		slot := uint8(NBTInt(m[nbtkey.Slot])) + first //nolint:gosec // a container's slot
		item[nbtkey.Slot] = slot
		items = append(items, item)
		if i := int(slot) - 1; i >= 0 && i < len(full) {
			full[i] = true
		}
	}
	data[nbtkey.Items] = items
	if !stand {
		return id
	}
	data["CookTime"], data["FuelAmount"], data["FuelTotal"] = int16(0), int16(0), int16(0)
	st, ok := l.reg.State(id)
	if !ok {
		return id
	}
	props := maps.Clone(st.Props)
	for i, bit := range brewingSlots {
		setProp(props, bit, full[i])
	}
	if filled, ok := l.reg.Lookup(st.Name, props); ok {
		return filled
	}
	return id
}

// templateItem is an item stack of a template as the game saves it, without its slot.
func (l *Lib) templateItem(m map[string]any) map[string]any {
	var count int32
	for _, k := range itemCountKeys {
		if v, ok := m[k]; ok {
			count = NBTInt(v)
		}
	}
	old, _ := m["id"].(string)
	name, damage := l.oldItems.Upgrade(old, int16(NBTInt(m[nbtkey.Damage])))                                                   //nolint:gosec // an item's data value
	item := map[string]any{nbtkey.Name: name, nbtkey.Count: uint8(count), nbtkey.Damage: damage, nbtkey.WasPickedUp: uint8(0)} //nolint:gosec // a stack's count
	if tag, ok := m["tag"].(map[string]any); ok {
		item[nbtkey.Tag] = tag
		if potion, ok := tag["Potion"].(string); ok {
			item[nbtkey.Damage] = potionDamage[potion]
		}
	}
	return item
}
