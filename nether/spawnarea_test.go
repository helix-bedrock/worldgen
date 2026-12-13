package nether

import (
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
	"github.com/helix-bedrock/worldgen/structure"
)

// TestFortressSpawnAreas checks the BDS-compared fortress's start chunk gives fortress areas
// clipped to it, among them its start piece's.
func TestFortressSpawnAreas(t *testing.T) {
	n := testNether(t, 236621124415672384)
	var r rand.MT
	cx, cz := n.complexStart(0, 0, &r)
	f := n.fortressAt(cx, cz)
	if f == nil {
		t.Fatalf("no fortress at chunk %d %d", cx, cz)
	}
	s := f.pieces[0].bb
	areas := n.SpawnAreas(s.x0>>4, s.z0>>4, nil)
	if len(areas) == 0 {
		t.Fatal("the fortress start's chunk gave no spawn areas")
	}
	var start bool
	for _, a := range areas {
		b := a.Box
		if a.Type != structure.SpawnAreaFortress || b.X0>>4 != s.x0>>4 || b.X1>>4 != s.x0>>4 || b.Z0>>4 != s.z0>>4 || b.Z1>>4 != s.z0>>4 {
			t.Fatalf("area %+v, want a fortress area inside chunk %d %d", a, s.x0>>4, s.z0>>4)
		}
		start = start || b.Y0 == s.y0 && b.Y1 == s.y1 && b.X0 == s.x0 && b.Z0 == s.z0
	}
	if !start {
		t.Fatalf("no area for the start piece %v in %+v", s, areas)
	}
}
