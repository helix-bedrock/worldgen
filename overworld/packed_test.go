package overworld

import (
	"math/rand/v2"
	"testing"
)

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
	live := []Tick{tick(0, MinY, 0, 1), tick(15, MinY+Height-1, 15, 7), tick(3, 40, 9, 1<<20)}
	dead := Tick{X: 49, Y: 10, Z: -110, Block: c.Block(1, 10, 2) + 1, Delay: 1}
	for _, wide := range []bool{false, true} {
		c.Ticks = append([]Tick{live[0], dead}, live[1:]...)
		want := live
		if wide {
			late := tick(4, 0, 4, -1)
			c.Ticks = append(c.Ticks, late)
			want = append(append([]Tick(nil), live...), late)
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

// TestDeltas checks that a packed list reads back as written.
func TestDeltas(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	want := make([][2]uint32, 0, 15000)
	for range 5000 {
		e := [2]uint32{r.Uint32N(16 * 16 * Height), r.Uint32() >> r.UintN(32)}
		want = append(want, e, [2]uint32{e[0], e[1]}, [2]uint32{e[0] ^ 1, e[1]})
	}
	var list []byte
	var at, last uint32
	for _, e := range want {
		list = appendDelta(list, e[0], e[1], &at, &last)
	}
	rd := deltaReader{b: list}
	for k, e := range want {
		if i, v := rd.next(); i != e[0] || v != e[1] {
			t.Fatalf("entry %d reads %d %d, want %v", k, i, v, e)
		}
	}
	if len(rd.b) != 0 {
		t.Fatalf("%d bytes left over", len(rd.b))
	}
}

// TestPackSubs checks that sub-chunks of every palette size read and unpack as they were, on
// their own and over another one, and that an unchanged one shares its memory.
func TestPackSubs(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, states := range []int{1, 2, 3, 4, 5, 16, 17, 256, 257} {
		for _, changes := range []int{-1, 0, 1, maxOverlay / 2, subChunkBlocks} {
			var src, got [16 * 16 * Height]uint16
			for i := range src {
				src[i] = uint16(100 + r.IntN(states))
			}
			var base, subs [Height / subChunkHeight]packedSub
			packSubs(&base, src[:], nil)
			under := &base
			if changes < 0 {
				under = nil
			}
			for range changes {
				src[r.IntN(subChunkBlocks)] = uint16(r.IntN(1000))
			}
			packSubs(&subs, src[:], under)
			unpackSubs(&subs, got[:])
			for i, b := range src {
				if v := subs[i>>subChunkShift].at(i); v != b || got[i] != b {
					t.Fatalf("%d states, %d changes: block %d reads %d and unpacks as %d, want %d", states, changes, i, v, got[i], b)
				}
			}
			if s := &subs[1]; changes >= 0 && s.idx != nil && &s.idx[0] != &base[1].idx[0] {
				t.Fatalf("%d states: an unchanged sub-chunk was packed again", states)
			}
		}
	}
}
