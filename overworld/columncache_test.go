package overworld

import (
	"sync"
	"testing"
)

// TestColumnCache checks that the columns kept are those worked out anew, for several goroutines
// at once and for chunks that take each other's place.
func TestColumnCache(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	// Around chunk 0 and one that shares its place.
	starts := []int32{-5, columnTilesWide*quartsPerChunk - 5}
	const wide = 10
	want := map[[2]int32]column{}
	for _, from := range starts {
		for i := range int32(wide * wide) {
			at := [2]int32{from + i/wide, i%wide - 5}
			want[at] = o.sampleColumn(at[0], at[1])
		}
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 20 {
				for at, col := range want {
					if got := o.column(at[0], at[1]); got != col {
						t.Errorf("column %v is %+v, want %+v", at, got, col)
						return
					}
				}
			}
		})
	}
	wg.Wait()
}

// TestAquiferReuse checks that nothing of a released aquifer is left in the next one.
func TestAquiferReuse(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	fresh := func(chunkX, chunkZ int32) *aquifer {
		return &aquifer{o: o, gridX: chunkX - 1, gridZ: chunkZ - 1, cells: map[[3]int32]*aquiferCenter{}}
	}
	for n := range int32(6) {
		chunkX, chunkZ := n*37-90, n*53-120
		got, want := newAquifer(o, chunkX, chunkZ), fresh(chunkX, chunkZ)
		for i := range int32(2000) {
			// Some of them outside the chunk's own cells.
			x, y, z := chunkX*16+i%48-16, i%120-60, chunkZ*16+i/48%48-16
			got.sample(x, y, z)
			want.sample(x, y, z)
			if got.level != want.level || got.isLava != want.isLava || got.density != want.density || got.needsTick() != want.needsTick() {
				t.Fatalf("at %d %d %d: level %d, density %v, want %d, %v", x, y, z, got.level, got.density, want.level, want.density)
			}
		}
		got.release()
	}
}
