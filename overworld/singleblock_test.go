package overworld

import (
	"encoding/json"
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/statename"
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

// A block that turns to what it hangs on takes the west side first, then south, east and north.
func TestSingleBlockTurns(t *testing.T) {
	o := newConfigured(t, nil)
	const js = `{"places_block":"minecraft:cocoa","may_attach_to":{"min_sides_must_attach":1,"sides":"minecraft:jungle_log"}}`
	log := blockname.JungleLog
	north, south, west, east := [3]int32{0, 0, -1}, [3]int32{0, 0, 1}, [3]int32{-1, 0, 0}, [3]int32{1, 0, 0}
	for _, c := range []struct {
		around map[[3]int32]string
		want   int32
	}{
		{map[[3]int32]string{north: log}, 2},
		{map[[3]int32]string{north: log, east: log}, 3},
		{map[[3]int32]string{north: log, east: log, south: log}, 0},
		{map[[3]int32]string{north: log, east: log, south: log, west: log}, 1},
	} {
		p, ok := placeAlone(t, o, singleBlock, js, c.around)
		st, _ := o.reg.State(p.Block)
		if got, _ := st.Props[statename.Direction].(int32); !ok || got != c.want {
			t.Errorf("%d logs: placed %v, direction %d, want %d", len(c.around), ok, got, c.want)
		}
	}
}

// The lists of may_attach_to: "all" and "sides" stand beside a side's own list, the diagonals
// must match theirs, and a side without any list counts as attached.
func TestSingleBlockAttach(t *testing.T) {
	o := newConfigured(t, nil)
	log, stone := blockname.JungleLog, blockname.Stone
	corners := map[[3]int32]string{{-1, 0, -1}: log, {1, 0, -1}: log, {-1, 0, 1}: log, {1, 0, 1}: log}
	threeCorners := map[[3]int32]string{{-1, 0, -1}: log, {1, 0, -1}: log, {-1, 0, 1}: log}
	for _, c := range []struct {
		attach string
		around map[[3]int32]string
		want   bool
	}{
		{`"diagonal":"minecraft:jungle_log"`, corners, true},
		{`"diagonal":"minecraft:jungle_log"`, threeCorners, false},
		{`"min_sides_must_attach":1,"north":"minecraft:stone","sides":"minecraft:jungle_log"`, map[[3]int32]string{{0, 0, -1}: log}, true},
		{`"min_sides_must_attach":4,"north":"minecraft:stone"`, map[[3]int32]string{{0, 0, -1}: stone}, true},
		{`"min_sides_must_attach":4,"north":"minecraft:stone"`, nil, false},
		{`"bottom":"minecraft:stone","all":["minecraft:air","minecraft:jungle_log"]`, map[[3]int32]string{{0, -1, 0}: log}, true},
		{`"north":"minecraft:jungle_log"`, map[[3]int32]string{{0, 0, -1}: log}, true},
		{`"north":"minecraft:jungle_log","east":"minecraft:jungle_log"`, map[[3]int32]string{{0, 0, -1}: log}, false},
		{`"all":"minecraft:jungle_log"`, map[[3]int32]string{{0, -1, 0}: log}, false},
	} {
		js := `{"places_block":"minecraft:stone","may_attach_to":{` + c.attach + `}}`
		if _, ok := placeAlone(t, o, singleBlock, js, c.around); ok != c.want {
			t.Errorf("%s between %v: placed %v, want %v", c.attach, c.around, ok, c.want)
		}
	}
}

// Every block of a weighted list is judged by its own rules and turned by itself, and weights
// need not be whole numbers.
func TestSingleBlockWeighted(t *testing.T) {
	o := newConfigured(t, nil)
	grass := map[[3]int32]string{{0, -1, 0}: blockname.GrassBlock, {-1, 0, 0}: blockname.JungleLog}
	stone := map[[3]int32]string{{0, -1, 0}: blockname.Stone, {-1, 0, 0}: blockname.JungleLog}
	const plants = `{"places_block":[{"block":"minecraft:cocoa","weight":0.1},{"block":"minecraft:fern","weight":1.5}],"enforce_survivability_rules":true}`
	if p, ok := placeAlone(t, o, singleBlock, plants, grass); !ok || o.blockName(p.Block) != blockname.Fern {
		t.Errorf("on grass: placed %v, %s", ok, o.blockName(p.Block))
	}
	if _, ok := placeAlone(t, o, singleBlock, plants, stone); ok {
		t.Error("a fern stands on stone")
	}
	const pods = `{"places_block":[{"block":"minecraft:stone","weight":0.1},{"block":"minecraft:cocoa","weight":1.5}],
		"may_attach_to":{"min_sides_must_attach":1,"sides":"minecraft:jungle_log"}}`
	p, ok := placeAlone(t, o, singleBlock, pods, grass)
	st, _ := o.reg.State(p.Block)
	if d, _ := st.Props[statename.Direction].(int32); !ok || st.Name != blockname.Cocoa || d != 1 {
		t.Errorf("cocoa on a west log: placed %v %s, direction %d", ok, st.Name, d)
	}
}
