package overworld

import (
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/worldgen/structure"
)

// TestTemplateFacing checks facing_direction of template blocks: a sideways
// piston names its back and a head on the floor faces up, both as in the ancient
// cities of BDS worlds. A piston that points up keeps its front (no BDS sample).
func TestTemplateFacing(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		props map[string]string
		want  int32
	}{
		{blockname.StickyPiston, map[string]string{"facing": "north"}, 3},
		{blockname.StickyPiston, map[string]string{"facing": "south"}, 2},
		{blockname.StickyPiston, map[string]string{"facing": "up"}, 1},
		{blockname.SkeletonSkull, map[string]string{"rotation": "4"}, 1},
	} {
		cs, _, ok := o.st.ConvertJavaState(structure.TemplateState{Name: c.name, Props: c.props})
		if !ok {
			t.Fatalf("%s: not converted", c.name)
		}
		st, _ := reg.State(cs)
		if got := structure.NBTInt(st.Props[statename.FacingDirection]); got != c.want {
			t.Errorf("%s %v: facing_direction %d, want %d", c.name, c.props, got, c.want)
		}
	}
}

// TestTemplateCauldronFill checks that a full Java cauldron (level 3) is a full
// Bedrock one, and a partly filled one is filled by the same share.
func TestTemplateCauldronFill(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for level, want := range map[string]int32{"1": 2, "2": 4, "3": 6} {
		cs, _, ok := o.st.ConvertJavaState(structure.TemplateState{Name: javaWaterCauldron, Props: map[string]string{"level": level}})
		if !ok {
			t.Fatalf("level %s: not converted", level)
		}
		st, _ := reg.State(cs)
		if got := structure.NBTInt(st.Props[statename.FillLevel]); got != want {
			t.Errorf("level %s: fill %d, want %d", level, got, want)
		}
	}
}

// javaWaterCauldron is Java's own name of a cauldron with water in it.
const javaWaterCauldron = "minecraft:water_cauldron"

// TestTemplateOwnFacing checks that a block whose template names no facing
// turns with its piece, a quarter clockwise at a time from its own default.
func TestTemplateOwnFacing(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	piece := &structure.JigsawTemplate{Template: &structure.Template{Palette: []structure.TemplateState{{Name: blockname.Pumpkin}}}}
	for rot, want := range []string{"south", "west", "north", "east"} {
		st, _ := reg.State(o.st.TemplateStatesMirror(piece, rot, structure.MirrorNone)[0].ID)
		if got := st.Props[statename.CardinalDirection]; got != want {
			t.Errorf("turned %d times: %v, want %s", rot, got, want)
		}
	}
}

// javaSnow is Java's own name of a snow layer.
const javaSnow = "minecraft:snow"

// TestTemplateSnowIsOneLayer checks that a template's snow lies one layer high,
// however many layers the template gives it.
func TestTemplateSnowIsOneLayer(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, layers := range []string{"1", "5", "8"} {
		cs, _, ok := o.st.ConvertJavaState(structure.TemplateState{Name: javaSnow, Props: map[string]string{"layers": layers}})
		if !ok {
			t.Fatalf("%s layers: not converted", layers)
		}
		st, _ := reg.State(cs)
		if st.Name != blockname.SnowLayer {
			t.Fatalf("%s layers: became %s, want %s", layers, st.Name, blockname.SnowLayer)
		}
		if got := structure.NBTInt(st.Props[statename.Height]); got != 0 {
			t.Errorf("%s layers: height %d, want 0", layers, got)
		}
	}
}
