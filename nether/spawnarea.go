package nether

import "github.com/helix-bedrock/worldgen/structure"

// SpawnAreas appends to dst the structure spawn areas of chunk (cx, cz): every nether
// fortress piece's box, clipped to the chunk, where the server keeps spawning blazes, wither
// skeletons and the fortress's other mobs (BDS's hardcoded spawn areas, read from BDS
// 1.21.3). They follow from the seed alone, so a server rebuilds them when a chunk loads, as
// BDS 1.26.70 no longer saves them. Safe for use by many goroutines.
func (n *Nether) SpawnAreas(cx, cz int32, dst []structure.SpawnArea) []structure.SpawnArea {
	cbox := box{cx * 16, 0, cz * 16, cx*16 + 15, Height - 1, cz*16 + 15}
	chunk := structure.NewBox(cbox.x0, cbox.y0, cbox.z0, cbox.x1, cbox.y1, cbox.z1)
	for sx := cx - nbReach; sx <= cx+nbReach; sx++ {
		for sz := cz - nbReach; sz <= cz+nbReach; sz++ {
			f := n.fortressAt(sx, sz)
			if f == nil || !f.bb.intersects(cbox) {
				continue
			}
			for _, p := range f.pieces {
				b := p.bb
				dst = structure.AppendSpawnArea(dst, chunk, structure.NewBox(b.x0, b.y0, b.z0, b.x1, b.y1, b.z1), structure.SpawnAreaFortress)
			}
		}
	}
	return dst
}
