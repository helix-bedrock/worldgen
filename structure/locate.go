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

// BiomeSearch is what LocateBiome reads of a dimension.
type BiomeSearch struct {
	// MinY and MaxY are the dimension's lowest and highest block heights.
	MinY, MaxY int32
	// Biome reports whether the sought biome is the noise biome at a block.
	Biome func(x, y, z int32) bool
	// Surface is the height of a column's surface: above its top block, water counted.
	Surface func(x, z int32) int32
}

// The reach of BDS's /locate biome: blocks out from the origin, the grid step of the
// first pass and of the refinement around its hit, how far the refinement reaches, and
// how far the second try moves the origin.
const (
	biomeReach      = 4000
	biomeStep       = 64
	biomeFineStep   = 16
	biomeFineReach  = 64
	biomeRetryShift = 32
	// biomeGroup is how many grid points across a group of the search has.
	biomeGroup = 16
)

// LocateBiome finds a biome as BDS's /locate biome does from block (x, z): a grid of 64
// blocks out to 4000 blocks, searched in groups of 16 points ring by ring around the
// origin, the first hit winning; a hit where the biome is also at the surface is
// reported there, any other is refined on a grid of 16 blocks around it, between the
// bottom and the surface. A search that finds nothing is tried once more from 32 blocks
// further along x and z.
func LocateBiome(s BiomeSearch, x, z int32) (rx, ry, rz int32, ok bool) {
	if rx, ry, rz, ok = s.search(x, z); ok {
		return rx, ry, rz, true
	}
	return s.search(x+biomeRetryShift, z+biomeRetryShift)
}

// search is one try of LocateBiome from block (x, z).
func (s BiomeSearch) search(x, z int32) (int32, int32, int32, bool) {
	y0 := s.MinY + 5
	hit, ok := gridSearch([3]int32{x - biomeReach, y0, z - biomeReach}, [3]int32{x + biomeReach, s.MaxY, z + biomeReach},
		[2]int32{x, z}, biomeStep, s.Biome)
	if !ok {
		return 0, 0, 0, false
	}
	h := s.Surface(hit[0], hit[2])
	if s.Biome(hit[0], h, hit[2]) {
		return hit[0], h, hit[2], true
	}
	fine, ok := gridSearch([3]int32{hit[0] - biomeFineReach, y0, hit[2] - biomeFineReach},
		[3]int32{hit[0] + biomeFineReach, h, hit[2] + biomeFineReach}, [2]int32{hit[0], hit[2]}, biomeFineStep, s.Biome)
	return fine[0], fine[1], fine[2], ok
}

// gridSearch walks the grid points lo + step*i inside the box lo..hi (blocks, inclusive)
// as BDS does: in groups of biomeGroup points per axis from the box's low corner, groups
// ring by ring around the group of the start, and inside a group ring by ring around the
// start held into the group's blocks. The start is origin (x, z) at the box's middle
// height. A start beyond a group's high side lands one point past the group (the group's
// bound is exclusive) and the rings inside a group stop one short of its size, so a few
// far points are never visited: BDS's search has the same gaps. Rings go x rising, then
// y, then z. It returns the first point match accepts.
func gridSearch(lo, hi [3]int32, origin [2]int32, step int32, match func(x, y, z int32) bool) ([3]int32, bool) {
	var n, groups, gStart [3]int32
	startBlock := [3]int32{origin[0], lo[1] + (hi[1]-lo[1]+1)/2, origin[1]}
	maxRing := int32(0)
	for a := range 3 {
		if hi[a] < lo[a] {
			return [3]int32{}, false
		}
		n[a] = (hi[a]-lo[a])/step + 1
		groups[a] = (n[a] + biomeGroup - 1) / biomeGroup
		gStart[a] = min(max((startBlock[a]-lo[a])/step, 0), n[a]-1) / biomeGroup
		maxRing = max(maxRing, gStart[a], groups[a]-1-gStart[a])
	}
	var found [3]int32
	hit := false
	eachRing([3]int32{}, groups, gStart, maxRing, func(g [3]int32) bool {
		var glo, ghi, centre [3]int32
		size := int32(0)
		for a := range 3 {
			glo[a] = g[a] * biomeGroup
			ghi[a] = min(glo[a]+biomeGroup, n[a])
			size = max(size, ghi[a]-glo[a])
			blockLo := lo[a] + glo[a]*step
			blockHi := lo[a] + ghi[a]*step
			centre[a] = glo[a] + (min(max(startBlock[a], blockLo), blockHi)-blockLo)/step
		}
		return eachRing(glo, ghi, centre, size-1, func(i [3]int32) bool {
			x, y, z := lo[0]+i[0]*step, lo[1]+i[1]*step, lo[2]+i[2]*step
			if match(x, y, z) {
				found, hit = [3]int32{x, y, z}, true
				return true
			}
			return false
		})
	})
	return found, hit
}

// eachRing calls f for the points of the box lo..hi (hi exclusive) ring by ring around c
// out to maxRing, each ring's points x rising, then y, then z, until f returns true; it
// reports whether one did.
func eachRing(lo, hi, c [3]int32, maxRing int32, f func(p [3]int32) bool) bool {
	for r := int32(0); r <= maxRing; r++ {
		for x := max(lo[0], c[0]-r); x < min(hi[0], c[0]+r+1); x++ {
			for y := max(lo[1], c[1]-r); y < min(hi[1], c[1]+r+1); y++ {
				for z := max(lo[2], c[2]-r); z < min(hi[2], c[2]+r+1); z++ {
					if max(abs(x-c[0]), abs(y-c[1]), abs(z-c[2])) != r {
						continue
					}
					if f([3]int32{x, y, z}) {
						return true
					}
				}
			}
		}
	}
	return false
}

// abs is |v|.
func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
