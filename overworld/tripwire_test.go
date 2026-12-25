package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/worldgen/structure"
)

// TestTemplateTripWire checks that a template's attached hook stays attached and its wire does not, as
// in the trial chambers of BDS 1.26.70.
func TestTemplateTripWire(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		java, bedrock string
		attached      bool
	}{{"minecraft:tripwire", blockname.TripWire, false}, {"minecraft:tripwire_hook", blockname.TripwireHook, true}} {
		id, _, ok := o.st.ConvertJavaState(structure.TemplateState{Name: c.java, Props: map[string]string{"attached": "true"}})
		if !ok {
			t.Fatalf("%s is not known", c.java)
		}
		s, _ := reg.State(id)
		if got := s.Props[statename.AttachedBit]; s.Name != c.bedrock || (got == true || got == uint8(1) || got == int32(1)) != c.attached {
			t.Errorf("%s: %s attached %v, want %s %v", c.java, s.Name, got, c.bedrock, c.attached)
		}
	}
}
