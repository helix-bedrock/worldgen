package overworld

import (
	"slices"
	"testing"
)

// waterWorld is a live world of nothing but water, with its surface at y 64.
type waterWorld struct{ water uint32 }

func (w waterWorld) Block(_, y, _ int32) (uint32, bool) { return w.water, y >= MinY && y < MaxY }
func (waterWorld) Biome(_, _, _ int32) (uint32, bool)   { return 0, true }
func (waterWorld) Height(_, _ int32) int32              { return 64 }

// TestAssembleStructure checks that a structure put together for a running world is the one the
// generator builds from the same start, and that its parts come out whole and as asked.
func TestAssembleStructure(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(236621124415672384, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range o.dataJigsaws {
		var cx, cz int32
		var want *djStructure
		for rx := int32(0); want == nil && rx < 40; rx++ {
			cx, cz = d.pick(o, rx, 0)
			want = d.assemble(o, cx, cz)
		}
		if want == nil {
			t.Fatalf("%s: no start found", d.id)
		}
		s, ok := o.AssembleStructure(want.id, [3]int32{cx * 16, 0, cz * 16}, true, o.surfaceNoStructures)
		if !ok || s.Bounds() != want.bb || len(s.s.pieces) != len(want.pieces) || s.s.start != want.start {
			t.Fatalf("%s: assembled %v %v, generated %v", want.id, ok, s, want.bb)
		}
		w := waterWorld{o.ids.water}
		var blocks, wet, dryWet int
		var jigsaws bool
		for x := want.bb.X0 >> 4; x <= want.bb.X1>>4; x++ {
			for z := want.bb.Z0 >> 4; z <= want.bb.Z1>>4; z++ {
				p := s.PlaceChunk(x, z, w, LiveStructureOptions{})
				blocks += len(p.Blocks)
				for _, b := range p.Blocks {
					if b.X>>4 == x && b.Z>>4 == z && b.Waterlogged {
						wet++
					}
				}
				p = s.PlaceChunk(x, z, w, LiveStructureOptions{IgnoreWater: true, KeepJigsaws: true, LeaveOutEntities: true})
				for _, b := range p.Blocks {
					if b.Waterlogged {
						dryWet++
					}
					jigsaws = jigsaws || o.blockName(b.Block) == "minecraft:jigsaw"
				}
				if len(p.Mobs) != 0 {
					t.Errorf("%s: %d mobs placed though left out", want.id, len(p.Mobs))
				}
			}
		}
		if blocks == 0 || !jigsaws || dryWet > wet {
			t.Errorf("%s: %d blocks, jigsaws kept %v, waterlogged %d and %d with water ignored", want.id, blocks, jigsaws, wet, dryWet)
		}
		t.Logf("%s: %d pieces, %d blocks, waterlogged %d, ignored %d", want.id, len(want.pieces), blocks, wet, dryWet)
	}
	names := o.StructureNames()
	if !slices.Contains(names, "minecraft:trail_ruins") || !o.HasStructure("trial_chambers") || o.HasStructure("village_plains") {
		t.Errorf("structures: %v", names)
	}
}

// TestAssembleJigsaw checks that the named jigsaw of the first piece ends up at the position,
// and what is refused.
func TestAssembleJigsaw(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	const pool = "minecraft:trail_ruins/tower"
	at := [3]int32{100, 40, -30}
	// Without a target the same first piece starts at the position: it tells what names there are.
	plain, ok := o.AssembleJigsaw(pool, "", 5, at)
	if !ok {
		t.Fatalf("%s at %v: nothing assembled", pool, at)
	}
	target := plain.s.pieces[0].Template.Jigsaws[0].Name
	t.Logf("%s starts with a jigsaw named %q", pool, target)
	s, ok := o.AssembleJigsaw(pool, target, 5, at)
	if !ok || !s.Within(MinY, MaxY) {
		t.Fatalf("%s at %v: %v", pool, at, ok)
	}
	first := s.s.pieces[0]
	found := false
	for i, j := range first.Template.Jigsaws {
		// The first piece's ground, one above its bottom, goes to the height asked for.
		if p := first.Template.PlacedJigsaw(i, first.Pos, first.Rotation).Pos; j.Name == target && p == [3]int32{at[0], at[1] - 1, at[2]} {
			found = true
		}
	}
	if !found {
		t.Errorf("no jigsaw %s of the first piece at %v", target, at)
	}
	if _, ok := o.AssembleJigsaw(pool, "nosuch", 5, at); ok {
		t.Error("a target that does not exist is accepted")
	}
	if _, ok := o.AssembleJigsaw("minecraft:nosuch", target, 5, at); ok {
		t.Error("a pool that does not exist is accepted")
	}
}
