package structure

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/helix-data/entityname"
	"github.com/helix-bedrock/helix-data/statename"
	"github.com/helix-bedrock/world/nbtkey"
	"github.com/helix-bedrock/worldgen/blocks"
)

// testLib is a Lib with the vanilla blocks.
func testLib(t *testing.T) (*Lib, *blocks.Registry) {
	t.Helper()
	var files [2]*os.File
	for i, name := range [...]string{"block_palette.nbt", "block_types.json"} {
		f, err := os.Open(filepath.Join("..", "overworld", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		files[i] = f
	}
	reg, err := blocks.Load(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	l, err := NewLib(1, reg)
	if err != nil {
		t.Fatal(err)
	}
	return l, reg
}

// TestTemplateEntity checks what a template's block keeps of its data, with the values worlds of
// the game have.
func TestTemplateEntity(t *testing.T) {
	l, _ := testLib(t)
	plant := func(name string, states map[string]any) map[string]any {
		return map[string]any{nbtkey.BlockName: name, nbtkey.States: states}
	}
	flower := []any{map[string]any{"Color": int32(15), "Pattern": "flo"}}
	sherds := []any{"minecraft:flow_pottery_sherd", "minecraft:brick", "minecraft:brick", "minecraft:brick"}
	for _, tt := range []struct {
		name string
		st   TemplateState
		nbt  map[string]any
		want map[string]any
	}{
		{"white bed", TemplateState{Name: "minecraft:white_bed"}, nil, map[string]any{bedColorTag: uint8(0)}},
		{"blue bed", TemplateState{Name: "minecraft:blue_bed"}, nil, map[string]any{bedColorTag: uint8(11)}},
		{"red bed", TemplateState{Name: "minecraft:red_bed"}, nil, map[string]any{bedColorTag: uint8(14)}},
		{"brown bed", TemplateState{Name: "minecraft:brown_bed"}, nil, map[string]any{bedColorTag: uint8(14)}},
		{"magenta bed", TemplateState{Name: "minecraft:magenta_bed"}, nil, map[string]any{bedColorTag: uint8(14)}},
		{"village banner", TemplateState{Name: "minecraft:brown_wall_banner"}, nil, map[string]any{nbtkey.Base: int32(3), bannerTypeTag: int32(0)}},
		{"outpost banner", TemplateState{Name: "minecraft:illager_captain_wall_banner"}, nil, map[string]any{nbtkey.Base: int32(0), bannerTypeTag: int32(1)}},
		{
			"mansion banner", TemplateState{Name: "minecraft:wall_banner"},
			map[string]any{nbtkey.Base: int32(7), bannerPatternsTag: flower},
			map[string]any{nbtkey.Base: int32(7), bannerTypeTag: int32(0), bannerPatternsTag: flower},
		},
		{"head", TemplateState{Name: "minecraft:skeleton_skull", Props: map[string]string{javaRotationProp: "14"}}, nil, map[string]any{rotationTag: float32(315)}},
		{"potted cactus", TemplateState{Name: "minecraft:potted_cactus"}, nil, map[string]any{PlantTag: plant(blockname.Cactus, map[string]any{statename.Age: int32(0)})}},
		{"potted dead bush", TemplateState{Name: "minecraft:potted_dead_bush"}, nil, map[string]any{PlantTag: plant(blockname.Deadbush, map[string]any{})}},
		{
			"old pot", TemplateState{Name: "minecraft:flower_pot"}, map[string]any{javaPlantItemTag: "minecraft:red_flower", javaPlantDataTag: int32(2)},
			map[string]any{PlantTag: plant(blockname.Allium, map[string]any{})},
		},
		{
			"old pot with a sapling", TemplateState{Name: "minecraft:flower_pot"}, map[string]any{javaPlantItemTag: "minecraft:sapling", javaPlantDataTag: int32(2)},
			map[string]any{},
		},
		{"empty pot", TemplateState{Name: "minecraft:flower_pot"}, nil, map[string]any{}},
		{"decorated pot", TemplateState{Name: "minecraft:decorated_pot"}, map[string]any{potSherdsTag: sherds}, map[string]any{potSherdsTag: sherds}},
		{
			"mansion spawner", TemplateState{Name: "minecraft:mob_spawner"}, map[string]any{javaSpawnDataTag: map[string]any{"id": "Spider"}},
			map[string]any{spawnerMobTag: entityname.Spider},
		},
		{
			"bastion spawner", TemplateState{Name: "minecraft:spawner"}, map[string]any{javaSpawnDataTag: map[string]any{"id": "minecraft:magma_cube"}},
			map[string]any{spawnerMobTag: entityname.MagmaCube},
		},
	} {
		id, _, ok := l.ConvertJavaState(tt.st)
		if !ok {
			t.Errorf("%s: no block", tt.name)
			continue
		}
		_, got := l.TemplateEntity(id, tt.st, tt.nbt, [3]int32{1, 2, 3})
		for _, k := range []string{nbtkey.ID, nbtkey.X, nbtkey.Y, nbtkey.Z, nbtkey.IsMovable} {
			if _, ok := got[k]; !ok {
				t.Errorf("%s: no %s", tt.name, k)
			}
			delete(got, k)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestJoinChests checks which chests of a row become a double chest and which half leads.
func TestJoinChests(t *testing.T) {
	l, reg := testLib(t)
	facing := func(side string) uint32 {
		id, ok := reg.Lookup(blockname.Chest, map[string]any{statename.CardinalDirection: side})
		if !ok {
			t.Fatal("no chest facing", side)
		}
		return id
	}
	north, east := facing("north"), facing("east")
	at := map[[3]int32]uint32{
		{0, 0, 0}: north, {1, 0, 0}: north, {2, 0, 0}: north, // a pair and one over
		{0, 0, 5}: north, {0, 0, 6}: north, // in front of each other
		{5, 0, 5}: east, {5, 0, 6}: east, // beside each other
		{9, 0, 0}: north, {10, 0, 0}: north, // of a dungeon
	}
	entities := make([]BlockEntity, 0, len(at))
	for _, pos := range [][3]int32{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}, {0, 0, 5}, {0, 0, 6}, {5, 0, 5}, {5, 0, 6}, {9, 0, 0}, {10, 0, 0}} {
		be := TemplateBlockEntity(pos, map[string]any{nbtkey.ID: nbtkey.BlockEntityChest})
		be.Joins = be.Joins && pos[0] < 9
		entities = append(entities, be)
	}
	l.JoinChests(entities, func(x, y, z int32) uint32 { return at[[3]int32{x, y, z}] })
	type half struct{ x, z, lead any }
	want := []half{
		{int32(1), int32(0), uint8(1)}, {int32(0), int32(0), uint8(0)}, {},
		{}, {},
		{int32(5), int32(6), uint8(1)}, {int32(5), int32(5), uint8(0)},
		{}, {},
	}
	for i, be := range entities {
		if got := (half{be.Data[nbtkey.PairX], be.Data[nbtkey.PairZ], be.Data[nbtkey.PairLead]}); got != want[i] {
			t.Errorf("chest at %d %d: %v, want %v", be.X, be.Z, got, want[i])
		}
	}
}
