package structure

// Extent is the box of one structure and the name a player's client is told while the player is
// in it.
type Extent struct {
	// Name is the structure's identifier with its namespace: minecraft:shipwreck.
	Name string
	// Box is around the whole structure, both corners inside.
	Box Box
}

// ExtentAt is the name of the first box the block p is in, empty when it is in none.
func ExtentAt(all []Extent, p [3]int32) string {
	for i := range all {
		if all[i].Box.Contains(p) {
			return all[i].Name
		}
	}
	return ""
}
