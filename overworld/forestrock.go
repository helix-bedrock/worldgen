package overworld

import (
	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/rand"
)

// Forest rocks of the giant taigas, written from BDS 1.26.52: legacy:forest_rock_feature
// (LegacyForestRockFeature, place) drops zero to two rocks at random spots
// of the chunk on the heightmap; each is minecraft:forest_rock_feature, a BlockBlobFeature
// (place) of mossy cobblestone with start radius 0, registered in

// Forest rock constants.
const (
	// forestRockMaxCount bounds the rocks per chunk (zero to two).
	forestRockMaxCount = 3
	// blobFloorGap keeps the blob above the bottom of the world.
	blobFloorGap = 3
	// blobBalls is the number of balls in one blob.
	blobBalls = 3
	// blobRadiusScale and blobRadiusBias turn the three radii into the
	// ball's radius: their mean plus a half.
	blobRadiusScale = 0.333
	blobRadiusBias  = 0.5
)

type legacyForestRockFeature struct {
	rock featureRef
}

func (f *legacyForestRockFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	for n := r.IntN(forestRockMaxCount); n > 0; n-- {
		dz := r.IntN(chunkEdge)
		dx := r.IntN(chunkEdge)
		px, pz := x+dx, z+dz
		f.rock.place(w, px, w.heightmap(px, pz), pz, r)
	}
	return blockPos{x, y, z}, true
}

// blockBlobFeature is three overlapping balls of one block, each a little off the last,
// on the first grass block, dirt or stone below the origin.
type blockBlobFeature struct {
	// block is the block the balls are made of.
	block uint32
	// radius is the base ball radius; each axis adds 0 or 1.
	radius int32
}

// ground reports whether the blob may rest on b: grass_block, dirt,
// coarse dirt or stone, as in BDS. Coarse dirt counts because it was a kind
// of dirt before blocks were split; podzol, rooted dirt and the other
// dirt-tag blocks do not stop the walk down.
func (f *blockBlobFeature) ground(w *featureWorld, b uint32) bool {
	switch w.o.blockName(b) {
	case blockname.GrassBlock, blockname.Dirt, blockname.CoarseDirt, blockname.Stone:
		return true
	}
	return false
}

func (f *blockBlobFeature) place(w *featureWorld, x, y, z int32, r *rand.MT) (blockPos, bool) {
	for y > MinY+blobFloorGap {
		b, ok := w.block(x, y-1, z)
		if ok && b != w.o.ids.air && f.ground(w, b) {
			break
		}
		y--
	}
	if y <= MinY+blobFloorGap || f.radius < 0 {
		return blockPos{}, y > MinY+blobFloorGap
	}
	cx, cy, cz := x, y, z
	for range blobBalls {
		rx := f.radius + r.IntN(2)
		ry := f.radius + r.IntN(2)
		rz := f.radius + r.IntN(2)
		d := float32(rx+ry+rz)*blobRadiusScale + blobRadiusBias
		dd := d * d
		for bx := cx - rx; bx <= cx+rx; bx++ {
			for by := cy - ry; by <= cy+ry; by++ {
				for bz := cz - rz; bz <= cz+rz; bz++ {
					if dd >= float32((bx-cx)*(bx-cx)+(by-cy)*(by-cy)+(bz-cz)*(bz-cz)) {
						w.set(bx, by, bz, f.block)
					}
				}
			}
		}
		ox := r.IntN(2*f.radius + 2)
		oy := r.IntN(2)
		oz := r.IntN(2*f.radius + 2)
		cx += ox - f.radius - 1
		cy -= oy
		cz += oz - f.radius - 1
	}
	return blockPos{x, y, z}, true
}
