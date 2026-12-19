package structure

// Located is a structure a dimension's Locate found, as BDS's /locate reports it.
type Located struct {
	// Name is the structure's /locate name with its namespace (minecraft:village).
	Name string
	// ChunkX and ChunkZ are the structure's start chunk.
	ChunkX, ChunkZ int32
	// X and Z are the block /locate reports: the start chunk's middle for most structures,
	// the start piece's centre for jigsaw structures.
	X, Z int32
	// Y is the height the structure starts at, when known (Locate does not report it).
	Y int32
	// Inside is a spot in the structure a visitor can be sent to: a room of an underground
	// structure, the floor of a building. Valid when HasInside is set.
	Inside [3]int32
	// HasInside reports whether Inside is set.
	HasInside bool
	// Underground marks a structure built below the surface (mineshafts, strongholds,
	// trial chambers, ancient cities).
	Underground bool
}

// LocateRings calls try for placement cells around (rx0, rz0) in the order BDS's
// /locate searches its built-in structures (and mineshafts, by chunk): ring by ring out to
// radius, each ring's border cells with x rising, then z rising. The first cell try
// reports a structure for wins, even if a later cell of the same ring is nearer.
func LocateRings(rx0, rz0, radius int32, try func(rx, rz int32) (Located, bool)) (Located, bool) {
	for r := int32(0); r <= radius; r++ {
		for dx := -r; dx <= r; dx++ {
			step := int32(1)
			if dx != -r && dx != r {
				// Inside columns of the ring: only its two border cells.
				step = max(2*r, 1)
			}
			for dz := -r; dz <= r; dz += step {
				if l, ok := try(rx0+dx, rz0+dz); ok {
					return l, true
				}
			}
		}
	}
	return Located{}, false
}

// LocateSpiral calls try for placement cells around (rx0, rz0) in the order BDS's /locate
// searches data-driven structures (trail ruins, trial chambers, abandoned camps): a
// counter-clockwise square spiral, +z first, then -x, -z and +x, legs of 1, 1, 2, 2, 3, 3
// ... cells, for (2*radius+1)^2 cells. The first cell try reports a structure for wins.
func LocateSpiral(rx0, rz0, radius int32, try func(rx, rz int32) (Located, bool)) (Located, bool) {
	dirs := [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}
	total := int64(2*radius+1) * int64(2*radius+1)
	x, z := int32(0), int32(0)
	if l, ok := try(rx0, rz0); ok {
		return l, true
	}
	n := int64(1)
	for leg := int32(1); n < total; leg++ {
		for d := range 2 {
			dir := dirs[(2*(leg-1)+int32(d))%4]
			for range leg {
				if n >= total {
					return Located{}, false
				}
				x, z = x+dir[0], z+dir[1]
				n++
				if l, ok := try(rx0+x, rz0+z); ok {
					return l, true
				}
			}
		}
	}
	return Located{}, false
}
