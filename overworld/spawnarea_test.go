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

// TestSwampHutSpawnArea finds a swamp hut and checks its chunk gives the hut's box as a
// swamp hut area, at the hut's height.
func TestSwampHutSpawnArea(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := o.NearestScattered(0, 0, "swamp_hut", 40)
	if !ok {
		t.Skip("no swamp hut near the origin for this seed")
	}
	areas := o.SpawnAreas(s.X>>4, s.Z>>4, nil)
	if len(areas) != 1 || areas[0].Type != structure.SpawnAreaSwampHut {
		t.Fatalf("hut at %d,%d: areas %+v, want one swamp hut area", s.X, s.Z, areas)
	}
	b := areas[0].Box
	if b.X1-b.X0 != 6 || b.Z1-b.Z0 != 8 || b.Y1-b.Y0 != 6 || b.Y0 < SeaLevel-8 {
		t.Fatalf("hut box %+v, want 7x7x9 at the hut's height", b)
	}
}

// TestMonumentSpawnAreas finds an ocean monument and checks its chunks give monument areas
// inside the monument's building.
func TestMonumentSpawnAreas(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := o.NearestMonument(0, 0, 20)
	if !ok {
		t.Skip("no monument near the origin for this seed")
	}
	areas := o.SpawnAreas(s.X>>4, s.Z>>4, nil)
	if len(areas) == 0 {
		t.Fatalf("monument at %d,%d gave no spawn areas", s.X, s.Z)
	}
	for _, a := range areas {
		if a.Type != structure.SpawnAreaMonument || a.Box.Y0 < MinY || a.Box.Y1 > SeaLevel+8 {
			t.Fatalf("area %+v, want a monument area under the sea", a)
		}
	}
	t.Logf("monument at %d,%d: %d areas in its middle chunk", s.X, s.Z, len(areas))
}
