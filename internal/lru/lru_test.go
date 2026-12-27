package lru

import (
	"sync"
	"testing"
)

// builds asks l for the n values from first up, in order, and returns how many it made.
func builds(l *LRU[int32], first, n int32) int {
	made := 0
	for i := first; i < first+n; i++ {
		l.Get([2]int32{i, 0}, func() int32 { made++; return i })
	}
	return made
}

// TestNewKeepsSize checks that a cache of one size never holds more, nor remembers the places
// of what it dropped.
func TestNewKeepsSize(t *testing.T) {
	l := New[int32](8)
	for range 5 {
		if n := builds(&l, 0, 9); n != 9 {
			t.Fatalf("made %d of 9 values that do not fit together", n)
		}
	}
	if l.size != 8 || l.order.Len() != 8 || len(l.entries) != 8 {
		t.Errorf("size %d, holding %d values and %d places, want 8", l.size, l.order.Len(), len(l.entries))
	}
}

// TestRangeGrows checks that values read by turns, more than the cache keeps to begin with, are
// soon all kept, and that the cache gets small again once only new ones are asked for.
func TestRangeGrows(t *testing.T) {
	l := NewRange[int32](16, 256)
	for range 20 {
		builds(&l, 0, 200)
	}
	if n := builds(&l, 0, 200); n != 0 {
		t.Errorf("made %d of 200 values read again and again", n)
	}
	if n := l.order.Len() + l.gone.Len(); n > 256 || n != len(l.entries) {
		t.Errorf("%d values and places in order, %d in the map, want the same and at most 256", n, len(l.entries))
	}
	builds(&l, 1000, 256*shrinkEvery)
	if l.size != 16 || l.order.Len() != 16 {
		t.Errorf("size %d and %d values after only new ones, want 16", l.size, l.order.Len())
	}
	if n := l.order.Len() + l.gone.Len(); n > 256 || n != len(l.entries) {
		t.Errorf("%d values and places in order, %d in the map, want the same and at most 256", n, len(l.entries))
	}
}

// TestExpect checks that players who come get their room at once, that it stays while they load
// what they see and is given back after, and that it is never more than the most nor less than it had.
func TestExpect(t *testing.T) {
	const across = 5
	l := NewRange[int32](16, 256)
	l.Expect(across)
	builds(&l, 0, loadTurns*across*loadRows)
	if want := across * loadRows; l.size != want || l.order.Len() != want {
		t.Errorf("size %d and %d values once they have loaded, want %d", l.size, l.order.Len(), want)
	}
	builds(&l, 1000, 256*shrinkEvery)
	if l.size != 16 {
		t.Errorf("size %d after only new ones, want 16", l.size)
	}
	if l.Expect(1000); l.size != 256 {
		t.Errorf("size %d for wide views, want 256", l.size)
	}
	if l.Expect(across); l.size != 256 {
		t.Errorf("size %d for narrower views, want 256 as before", l.size)
	}
	if n := l.order.Len() + l.gone.Len(); n > 256 || n != len(l.entries) {
		t.Errorf("%d values and places in order, %d in the map, want the same and at most 256", n, len(l.entries))
	}
}

// TestShrink checks that a cache of players who stand still goes back to what their views need, the
// values used last, never to more than it had nor less than its least, and grows again after.
func TestShrink(t *testing.T) {
	l := NewRange[int32](16, 256)
	for range 20 {
		builds(&l, 0, 200)
	}
	had := l.size
	if l.Shrink(1000); l.size != had {
		t.Errorf("size %d for wide views, want %d as before", l.size, had)
	}
	const across = 5
	l.Shrink(across)
	if want := across * keptRows; l.size != want || l.order.Len() != want {
		t.Errorf("size %d and %d values, want %d", l.size, l.order.Len(), want)
	}
	if n := builds(&l, 200-across*keptRows, across*keptRows); n != 0 {
		t.Errorf("made %d of the values used last again", n)
	}
	if l.Shrink(0); l.size != 16 || l.order.Len() != 16 {
		t.Errorf("size %d and %d values with no view, want 16", l.size, l.order.Len())
	}
	for range 20 {
		builds(&l, 0, 200)
	}
	if n := builds(&l, 0, 200); n != 0 {
		t.Errorf("made %d of 200 values read again and again after it shrank", n)
	}
}

// TestRangeBounded checks that reading more by turns than the cache may ever hold does not make
// it grow: it would make every value again all the same.
func TestRangeBounded(t *testing.T) {
	l := NewRange[int32](16, 64)
	for range 10 {
		builds(&l, 0, 100)
	}
	if l.size != 16 {
		t.Errorf("size %d, want 16", l.size)
	}
}

// TestForPlayers checks that a cache for players starts small, never below leastSize, and holds
// what many of them read by turns once they do.
func TestForPlayers(t *testing.T) {
	if small := NewForPlayers[int32](1, GrowCheap); small.size != leastSize || small.most != leastSize {
		t.Errorf("holds %d to %d values, want %d", small.size, small.most, leastSize)
	}
	const most = 100 * leastSize
	l := NewForPlayers[int32](most, GrowCheap)
	if l.size != most/leastShare {
		t.Errorf("begins with %d values, want %d", l.size, most/leastShare)
	}
	for range 10 {
		builds(&l, 0, most/2)
	}
	if n := builds(&l, 0, most/2); n != 0 {
		t.Errorf("made %d of %d values read again and again", n, most/2)
	}
}

// TestGrowBy checks that a cache for players grows by as much as it was told for each value made again.
func TestGrowBy(t *testing.T) {
	const most, again = 100 * leastSize, 10
	for _, growBy := range []int{GrowCheap, GrowCostly} {
		l := NewForPlayers[int32](most, growBy)
		builds(&l, 0, most/2)
		if n := builds(&l, 0, again); n != again || l.size != most/leastShare+again*growBy {
			t.Errorf("size %d after %d values made again, want %d more than %d", l.size, n, again*growBy, most/leastShare)
		}
	}
}

// TestRemove checks that a value taken out is made again, whether it was held or dropped before.
func TestRemove(t *testing.T) {
	l := NewRange[int32](4, 8)
	builds(&l, 0, 6)
	l.Remove([2]int32{0, 0}) // dropped before
	l.Remove([2]int32{5, 0}) // held
	if len(l.entries) != 4 || l.order.Len() != 3 || l.gone.Len() != 1 {
		t.Fatalf("%d entries, %d values, %d places", len(l.entries), l.order.Len(), l.gone.Len())
	}
	if n := builds(&l, 5, 1); n != 1 {
		t.Errorf("made %d values, want the removed one", n)
	}
}

// TestParallel checks that everyone who asks for a value at once gets it while the cache grows
// and shrinks.
func TestParallel(t *testing.T) {
	l := NewRange[int32](8, 128)
	var wg sync.WaitGroup
	for g := range int32(8) {
		wg.Go(func() {
			for i := range int32(5000) {
				want := (i*7 + g) % 100
				if got := l.Get([2]int32{want, 0}, func() int32 { return want }); got != want {
					t.Errorf("got %d, want %d", got, want)
					return
				}
			}
		})
	}
	wg.Wait()
	if l.size < 8 || l.size > 128 || l.order.Len() > l.size {
		t.Errorf("size %d with %d values", l.size, l.order.Len())
	}
}
