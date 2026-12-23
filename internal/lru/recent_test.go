package lru

import (
	"sync"
	"testing"
)

// TestRecent checks that a Recent forgets what was not asked for in a long
// time, keeps what is, and never holds more than twice recentLen values.
func TestRecent(t *testing.T) {
	var r Recent
	if _, ok := r.Load([2]int32{}); ok {
		t.Fatal("an empty Recent has a value")
	}
	r.Store([2]int32{-1, 0}, "used")
	r.Store([2]int32{-2, 0}, "left")
	for i := range int32(10 * recentLen) {
		if v, loaded := r.LoadOrStore([2]int32{i, 1}, i); loaded || v != i {
			t.Fatalf("value %d: got %v, loaded %v", i, v, loaded)
		}
		if v, ok := r.Load([2]int32{-1, 0}); !ok || v != "used" {
			t.Fatalf("a value asked for all the time is gone after %d others", i)
		}
	}
	if _, ok := r.Load([2]int32{-2, 0}); ok {
		t.Error("a value nobody asked for is still held")
	}
	n := 0
	for _, m := range []*sync.Map{r.cur.Load(), r.old.Load()} {
		m.Range(func(_, _ any) bool { n++; return true })
	}
	if n > 2*recentLen {
		t.Errorf("%d values held", n)
	}
}

// TestRecentParallel checks that everyone who asks for a value at once gets
// it, whatever is let go meanwhile.
func TestRecentParallel(t *testing.T) {
	var (
		r  Recent
		wg sync.WaitGroup
	)
	for range 8 {
		wg.Go(func() {
			for i := range int32(20 * recentLen) {
				if v, _ := r.LoadOrStore([2]int32{i % (3 * recentLen), i}, i); v != i {
					t.Errorf("value %d: got %v", i, v)
					return
				}
			}
		})
	}
	wg.Wait()
}
