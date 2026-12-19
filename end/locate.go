package end

import "github.com/helix-bedrock/worldgen/structure"

// locateRadius is how many placement cells out /locate searches, as BDS passes it.
const locateRadius = 100

// LocateNames are the structures Locate finds in the End, with their namespace.
func (e *End) LocateNames() []string { return []string{"minecraft:end_city"} }

// Locate finds an End city as BDS's /locate does from block (x, z): placement regions
// ring by ring around the one the block is in, up to locateRadius rings, the first region
// whose candidate chunk holds a city winning. It reports the start chunk's middle. skip,
// when not nil, passes over the start chunks it reports. It is safe for concurrent use.
func (e *End) Locate(name string, x, z int32, skip func(cx, cz int32) bool) (structure.Located, bool) {
	if name != "minecraft:end_city" {
		return structure.Located{}, false
	}
	return structure.LocateRings(structure.Region(x>>4, citySpacing), structure.Region(z>>4, citySpacing), locateRadius,
		func(rx, rz int32) (structure.Located, bool) {
			cx, cz := e.cityPick(rx, rz)
			if skip != nil && skip(cx, cz) {
				return structure.Located{}, false
			}
			_, y, ok := e.isCityChunk(cx, cz)
			mx, mz := cx*16+chunkMiddle, cz*16+chunkMiddle
			return structure.Located{Name: name, ChunkX: cx, ChunkZ: cz, X: mx, Y: y, Z: mz,
				Inside: [3]int32{mx, y, mz}, HasInside: true}, ok
		})
}
