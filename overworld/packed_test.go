package overworld

import "testing"

// TestPackRoundTrip checks that a packed chunk reads and unpacks to the
// chunk it was made from, including a sub-chunk with more than 256 states.
func TestPackRoundTrip(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(12345, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	c := new(Chunk)
	o.GenerateChunk(3, -7, c)
	for i := range 300 {
		c.Blocks[5<<12+i*7] = uint16(i + 1)
	}
	p := Pack(c)
	if p.subs[5].wide == nil {
		t.Fatal("sub-chunk with 300 states is not stored wide")
	}
	var u Chunk
	p.Unpack(&u)
	for i := range c.Blocks {
		if got := p.at(i); got != uint32(c.Blocks[i]) {
			t.Fatalf("at(%d) = %d, want %d", i, got, c.Blocks[i])
		}
		if u.Blocks[i] != c.Blocks[i] {
			t.Fatalf("unpacked block %d = %d, want %d", i, u.Blocks[i], c.Blocks[i])
		}
	}
	if u.Biomes != c.Biomes {
		t.Fatal("unpacked biomes differ")
	}
}

// TestPackTicks checks that a packed chunk keeps the live ticks of the chunk
// in their order, packed when they fit and whole when one does not.
func TestPackTicks(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(12345, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	c := new(Chunk)
	o.GenerateChunk(3, -7, c)
	tick := func(x, y, z int, delay int32) Tick {
		return Tick{X: 48 + int32(x), Y: int32(y), Z: -112 + int32(z), Block: c.Block(x, y, z), Delay: delay}
	}
	live := []Tick{tick(0, MinY, 0, 1), tick(15, MinY+Height-1, 15, 7), tick(3, 40, 9, 1)}
	dead := Tick{X: 49, Y: 10, Z: -110, Block: c.Block(1, 10, 2) + 1, Delay: 1}
	for _, wide := range []bool{false, true} {
		c.Ticks = append([]Tick{live[0], dead}, live[1:]...)
		want := live
		if wide {
			long := tick(4, 0, 4, packedTickMaxDelay+1)
			c.Ticks = append(c.Ticks, long)
			want = append(append([]Tick(nil), live...), long)
		}
		p := Pack(c)
		if (p.wideTicks != nil) != wide {
			t.Fatalf("wide=%v: wideTicks %v", wide, p.wideTicks)
		}
		var u Chunk
		p.Unpack(&u)
		if len(u.Ticks) != len(want) {
			t.Fatalf("wide=%v: %d ticks, want %d", wide, len(u.Ticks), len(want))
		}
		for i := range want {
			if u.Ticks[i] != want[i] {
				t.Fatalf("wide=%v: tick %d = %+v, want %+v", wide, i, u.Ticks[i], want[i])
			}
		}
	}
}
