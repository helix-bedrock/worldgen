package structure

// SpawnAreaType is which structure a spawn area belongs to, numbered as BDS numbers it.
type SpawnAreaType uint8

// The spawn area types BDS uses.
const (
	// SpawnAreaFortress is a nether fortress piece: blazes, wither skeletons and others.
	SpawnAreaFortress SpawnAreaType = 1
	// SpawnAreaSwampHut is a swamp hut: witches.
	SpawnAreaSwampHut SpawnAreaType = 2
	// SpawnAreaMonument is an ocean monument piece: guardians.
	SpawnAreaMonument SpawnAreaType = 3
	// SpawnAreaOutpost is a pillager outpost's watchtower: pillagers and captains.
	SpawnAreaOutpost SpawnAreaType = 5
)

// SpawnArea is a box, clipped to one chunk, where the server keeps spawning a structure's
// mobs after the structure is built (BDS's structure spawn areas): killing them does not
// empty it.
type SpawnArea struct {
	// Box is the area, both corners inside.
	Box Box
	// Type is the structure the area belongs to.
	Type SpawnAreaType
}

// AppendSpawnArea adds the part of box inside chunk to dst as an area of type t, as BDS adds
// a piece's box: nothing when they do not meet, and no entry twice.
func AppendSpawnArea(dst []SpawnArea, chunk, box Box, t SpawnAreaType) []SpawnArea {
	if !box.Intersects(chunk) {
		return dst
	}
	a := SpawnArea{Box: Box{
		X0: max(box.X0, chunk.X0), Y0: max(box.Y0, chunk.Y0), Z0: max(box.Z0, chunk.Z0),
		X1: min(box.X1, chunk.X1), Y1: min(box.Y1, chunk.Y1), Z1: min(box.Z1, chunk.Z1),
	}, Type: t}
	for _, e := range dst {
		if e == a {
			return dst
		}
	}
	return append(dst, a)
}
