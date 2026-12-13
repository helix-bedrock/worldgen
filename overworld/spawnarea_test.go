package overworld

import (
	"testing"

	"github.com/helix-bedrock/worldgen/structure"
)

// TestOutpostSpawnAreas finds an outpost and checks its watchtower gives spawn areas in the
// chunks it covers: outpost type, clipped to each chunk, at the tower's height.
func TestOutpostSpawnAreas(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := o.NearestOutpost(0, 0, 10)
	if !ok {
		t.Skip("no outpost near the origin for this seed")
	}
	cx, cz := s.X>>4, s.Z>>4
	var found int
	for dx := int32(-2); dx <= 2; dx++ {
		for dz := int32(-2); dz <= 2; dz++ {
			for _, a := range o.SpawnAreas(cx+dx, cz+dz, nil) {
				found++
				b := a.Box
				if a.Type != structure.SpawnAreaOutpost {
					t.Errorf("chunk %d,%d: type %d, want outpost", cx+dx, cz+dz, a.Type)
				}
				if b.X0>>4 != cx+dx || b.X1>>4 != cx+dx || b.Z0>>4 != cz+dz || b.Z1>>4 != cz+dz {
					t.Errorf("chunk %d,%d: box %+v not clipped to the chunk", cx+dx, cz+dz, b)
				}
				if b.Y0 < SeaLevel-8 || b.Y1 <= b.Y0 {
					t.Errorf("chunk %d,%d: box %+v has no tower height", cx+dx, cz+dz, b)
				}
			}
		}
	}
	if found == 0 {
		t.Fatalf("outpost at %d,%d gave no spawn areas", s.X, s.Z)
	}
	t.Logf("outpost at %d,%d,%d: %d areas", s.X, s.Y, s.Z, found)
}
