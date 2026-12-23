package blocks

// Bits of helix-data's blocktable.TypeFlags, BDS's numbering.
const (
	// PropertyStairs marks stairs.
	PropertyStairs = 1 << 0
	// PropertyHalfSlab marks single slabs, not double ones.
	PropertyHalfSlab = 1 << 1
	// PropertyFenceGate marks fence gates.
	PropertyFenceGate = 1 << 4
	// PropertyLeaves marks leaves, the flowered azalea's too.
	PropertyLeaves = 1 << 5
	// PropertyFence marks fences and walls.
	PropertyFence = 1 << 6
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
