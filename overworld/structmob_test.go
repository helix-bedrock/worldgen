package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/entityname"
)

// structureMobs counts the mobs generation places in the chunks around a
// block position, by identifier.
func structureMobs(o *Overworld, x, z, reach int32) map[string]int {
	got := map[string]int{}
	var c Chunk
	tc := NewTerrainCache(o, 256)
	for cx := x>>4 - reach; cx <= x>>4+reach; cx++ {
		for cz := z>>4 - reach; cz <= z>>4+reach; cz++ {
			tc.Generate(cx, cz, &c)
			for _, e := range c.Entities {
				got[e.Identifier]++
			}
		}
	}
	return got
}

// TestSwampHutMobs checks a witch hut places one witch and one cat.
func TestSwampHutMobs(t *testing.T) {
	o := newConfigured(t, Vanilla())
	s, ok := o.NearestScattered(0, 0, "swamp_hut", 40)
	if !ok {
		t.Skip("no swamp hut near the origin")
	}
	got := structureMobs(o, s.X, s.Z, 1)
	if got[entityname.Witch] != 1 || got[entityname.Cat] != 1 {
		t.Errorf("hut at %d %d: %d witches and %d cats, want 1 and 1", s.X, s.Z, got[entityname.Witch], got[entityname.Cat])
	}
}

// TestMonumentMobs checks a monument places its three elder guardians and
// some guardians.
func TestMonumentMobs(t *testing.T) {
	o := newConfigured(t, Vanilla())
	s, ok := o.NearestMonument(0, 0, 20)
	if !ok {
		t.Skip("no monument near the origin")
	}
	got := structureMobs(o, s.X, s.Z, 3)
	if got[entityname.ElderGuardian] != 3 {
		t.Errorf("monument at %d %d: %d elder guardians, want 3", s.X, s.Z, got[entityname.ElderGuardian])
	}
	if got[entityname.Guardian] == 0 {
		t.Errorf("monument at %d %d: no guardians", s.X, s.Z)
	}
	t.Logf("monument at %d %d: %v", s.X, s.Z, got)
}
