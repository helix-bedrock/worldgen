package end

import (
	"github.com/helix-bedrock/worldgen/internal/mathx"
	"github.com/helix-bedrock/worldgen/structure"
)

// StructuresIn appends to dst the box around every End city that may reach chunk (cx, cz), under
// the name BDS tells a player's client while it is in the box. It is safe for concurrent use.
func (e *End) StructuresIn(cx, cz int32, dst []structure.Extent) []structure.Extent {
	for rx := structure.Region(cx-cityReach, citySpacing); rx <= structure.Region(cx+cityReach, citySpacing); rx++ {
		for rz := structure.Region(cz-cityReach, citySpacing); rz <= structure.Region(cz+cityReach, citySpacing); rz++ {
			sx, sz := e.cityPick(rx, rz)
			if mathx.Abs(sx-cx) > cityReach || mathx.Abs(sz-cz) > cityReach {
				continue
			}
			if c := e.cityAt(sx, sz); c != nil {
				dst = append(dst, structure.Extent{Name: "minecraft:end_city", Box: c.box})
			}
		}
	}
	return dst
}
