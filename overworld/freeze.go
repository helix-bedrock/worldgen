package overworld

import (
	"github.com/helix-bedrock/worldgen/blocks"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
)

// The freeze pass BDS runs at the end of decoration:
// per column, water at the top freezes to ice and a snow layer
// falls on the top block where the biome is cold enough.

// Constants of the biome temperature.
const (
	// coolingStart is how far above sea level the air starts to cool.
	coolingStart = 17
	// columnNoiseScale samples the column noise at 1/8 of block scale and
	// reads the stored byte back at 1/8.
	columnNoiseScale = 0.125
	// columnNoiseByte scales the noise up twice before it is stored in a
	// byte.
	columnNoiseByte = 8
	// coolingRate and coolingDivisor give the cooling per block of height.
	coolingRate    = -0.05
	coolingDivisor = 40
	// freezeTemperature is the temperature at or below which water freezes
	// and snow falls.
	freezeTemperature = 0.15
)

// temperature is the biome temperature at a block: the
// biome's own, frozen ocean patches, and cooling above sea level + 17 that
// varies per column.
func (o *Overworld) temperature(b uint32, x, y, z int32) float32 {
	if int(b) >= len(o.surfaces) || o.surfaces[b] == nil {
		return 1
	}
	t := o.temperatureAt(o.surfaces[b], x, z)
	const limit = SeaLevel + coolingStart
	if y <= limit {
		return t
	}
	// The column noise is stored in a byte at 1/8 resolution:
	// noise * 8 * 8, read back * 0.125.
	n := o.surfNoise.heightTemp.Sum2(float32(x)*columnNoiseScale, float32(z)*columnNoiseScale)
	col := float32(int8(int32(n * columnNoiseByte * columnNoiseByte)))
	return t + float32(float64(((float32(y)+col*columnNoiseScale)-limit)*coolingRate)/coolingDivisor)
}

// Temperature is BDS 1.26.60's biome temperature at a block: the biome's own, frozen ocean patches, and cooling above sea level + 17 that
// varies per column. biome is a biome ID as the chunk holds it. Snow falls and water freezes
// at freezeTemperature (0.15) and below. Runs: any goroutine.
func (o *Overworld) Temperature(biome uint32, x, y, z int32) float32 {
	return o.temperature(biome, x, y, z)
}

// rainTop is the y above the highest block that stops rain in a column of
// the chunk: solid blocks,
// liquids and leaves; plants and snow layers let it through. There is only air from y above up.
func (o *Overworld) rainTop(c *Chunk, x, z, above int) int32 {
	for y := above - 1; y >= MinY; y-- {
		b := c.Block(x, y, z)
		if b == o.ids.air {
			continue
		}
		if o.isWater(b) || b == o.ids.lava || b == o.ids.flowingLava || o.solidMaterial(b) || o.hasBlockTag(b, blocks.TagLeaves) {
			return int32(y + 1)
		}
	}
	return MinY
}

// emptyFrom is the lowest y from which on the whole chunk is air.
func (c *Chunk) emptyFrom(air uint32) int {
	var empty [chunkLayer]uint16
	for i := range empty {
		empty[i] = uint16(air)
	}
	for y := MaxY; y > MinY; y-- {
		if [chunkLayer]uint16(c.Blocks[(y-1-MinY)*chunkLayer:]) != empty {
			return y
		}
	}
	return MinY
}

// freeze freezes chunk (chunkX, chunkZ), whose biomes biomes gives: a stage of
// the chunk holds only its blocks (see stageChunk). It returns the sub-chunks it changed.
func (o *Overworld) freeze(chunkX, chunkZ int32, c *Chunk, biomes interface{ Biome(x, y, z int) uint32 }) (changed subSet) {
	snow, ok := o.reg.Default(blockname.SnowLayer)
	if !ok {
		return 0
	}
	above := c.emptyFrom(o.ids.air)
	for x := range 16 {
		for z := range 16 {
			wx, wz := chunkX*16+int32(x), chunkZ*16+int32(z)
			top := o.rainTop(c, x, z, above)
			below := top - 1
			if below >= MinY && below < MaxY {
				b := c.Block(x, int(below), z)
				// Only source water freezes; generated water is all source.
				if b == o.ids.water && o.temperature(biomes.Biome(x, int(below), z), wx, below, wz) <= freezeTemperature {
					c.set(x, int(below), z, o.ids.ice)
					changed.add(int(below-MinY) * chunkLayer)
				}
			}
			if top >= MinY && top < MaxY && o.snowReplaces(c.Block(x, int(top), z)) &&
				o.temperature(biomes.Biome(x, int(top), z), wx, top, wz) <= freezeTemperature && o.snowCanStand(c, x, int(top), z) {
				c.set(x, int(top), z, snow)
				changed.add(int(top-MinY) * chunkLayer)
			}
		}
	}
	return changed
}

// snowCanStand is the snow layer's placement rule for the block below, as
// BDS's: leaves, or a block whose top face gives full support and that is
// not ice, a fence, a wall or a fence gate. A path, a bottom-half stair and
// a bottom slab have no full top; an upside-down stair and a top slab do.
// VERIFY: other full-top blocks are approximated by the solid-material list.
func (o *Overworld) snowCanStand(c *Chunk, x, y, z int) bool {
	if y-1 < MinY {
		return false
	}
	b := c.Block(x, y-1, z)
	if o.hasBlockTag(b, blocks.TagLeaves) {
		return true
	}
	// Only plain ice has the ice material; packed and blue ice take snow
	// (BDS snow on the frozen peaks' packed ice at 3864 164 -1325 on the
	// comparison seed).
	if b == o.ids.ice {
		return false
	}
	// A campfire's top is not full: BDS leaves the abandoned camp's
	// campfire at -846 70 2226 bare on the comparison seed.
	name := o.blockName(b)
	switch name {
	case blockname.Campfire, blockname.SoulCampfire, blockname.GrassPath:
		return false
	// Powder snow takes no snow layer on top (matches BDS: none on the
	// grove's powder snow at 3567 94 5794 on the comparison seed).
	case blockname.PowderSnow:
		return false
	}
	switch {
	case o.hasProperty(b, blocks.PropertyFence|blocks.PropertyFenceGate):
		return false
	case o.hasProperty(b, blocks.PropertyStairs):
		return o.stateTrue(b, statename.UpsideDownBit)
	case o.hasProperty(b, blocks.PropertyHalfSlab):
		st, ok := o.reg.State(b)
		return ok && st.Props[statename.VerticalHalf] == statename.ValueTop
	}
	return o.solidMaterial(b)
}

// stateTrue reports whether a block's boolean state prop is set; BDS keeps
// such states as a byte, older tables as a bool or an int.
func (o *Overworld) stateTrue(b uint32, prop string) bool {
	st, ok := o.reg.State(b)
	if !ok {
		return false
	}
	switch v := st.Props[prop].(type) {
	case bool:
		return v
	case uint8:
		return v != 0
	case int32:
		return v != 0
	}
	return false
}

// snowReplaces reports whether a snow layer may take a block's place: air,
// or a plant snow settles into (snowlogging: grass, ferns, bushes, small
// flowers, mushrooms).
func (o *Overworld) snowReplaces(b uint32) bool {
	return b == o.ids.air || o.snowlogs[o.blockName(b)]
}
