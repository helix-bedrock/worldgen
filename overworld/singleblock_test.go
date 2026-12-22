package overworld

import (
	"encoding/json"
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/rand"
)

// blockGrid is a live world of a few blocks in the air.
type blockGrid struct {
	air    uint32
	blocks map[[3]int32]uint32
}

func (g blockGrid) Block(x, y, z int32) (uint32, bool) {
	if b, ok := g.blocks[[3]int32{x, y, z}]; ok {
		return b, true
	}
	return g.air, true
}
func (g blockGrid) Biome(int32, int32, int32) (uint32, bool) { return 0, true }
func (g blockGrid) Height(int32, int32) int32                { return 0 }

// placeAlone places one feature, given as its JSON, at 0 0 0 between the named blocks and returns
// what it placed there ("" for nothing).
func placeAlone(t *testing.T, o *Overworld, typ, js string, around map[[3]int32]string) (PlacedBlock, bool) {
	t.Helper()
	f, err := o.parseFeature(typ, json.RawMessage(js), o.features)
	if err != nil || f == nil {
		t.Fatalf("%s: %v", js, err)
	}
	o.features.byID["test:alone"] = f
	g := blockGrid{o.ids.air, map[[3]int32]uint32{}}
	for at, name := range around {
		id, ok := o.reg.Default(name)
		if !ok {
			t.Fatal("unknown block", name)
		}
		g.blocks[at] = id
	}
	p, ok := o.PlaceFeature("test:alone", 0, 0, 0, rand.NewMT(1), g)
	if !ok {
		return PlacedBlock{}, false
	}
	return p.Blocks[len(p.Blocks)-1], true
}

const singleBlock = "minecraft:single_block_feature"

// A feature without may_replace takes the place of any block; the placement rules still
// ask for one a placed block replaces.
func TestSingleBlockReplaces(t *testing.T) {
	o := newConfigured(t, nil)
	for _, c := range []struct {
		js, at string
		want   bool
	}{
		{`{"places_block":"minecraft:stone"}`, blockname.Vine, true},
		{`{"places_block":"minecraft:stone"}`, blockname.OakLeaves, true},
		{`{"places_block":"minecraft:stone","enforce_placement_rules":true}`, blockname.Vine, true},
		{`{"places_block":"minecraft:stone","enforce_placement_rules":true}`, blockname.OakLeaves, false},
		{`{"places_block":"minecraft:stone","may_replace":["minecraft:air"]}`, blockname.Vine, false},
	} {
		if _, ok := placeAlone(t, o, singleBlock, c.js, map[[3]int32]string{{}: c.at}); ok != c.want {
			t.Errorf("%s on %s: placed %v, want %v", c.js, c.at, ok, c.want)
		}
	}
}
