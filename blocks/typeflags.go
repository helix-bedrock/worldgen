package blocks

// Bits of helix-data's blocktable.TypeFlags, BDS's numbering.
const (
	// PropertyCubeShaped marks a block type that is a cube.
	PropertyCubeShaped = 1 << 18
	// MaterialNeverBuildable marks a material nothing is built against.
	MaterialNeverBuildable = 1 << 0
	// MaterialLiquid marks a liquid's material.
	MaterialLiquid = 1 << 1
	// MaterialBlocksMotion marks a material that stops movement.
	MaterialBlocksMotion = 1 << 2
	// MaterialSolid marks a solid material.
	MaterialSolid = 1 << 4
)
