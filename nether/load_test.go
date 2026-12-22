package nether

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"os"
	"strconv"
	"testing"
)

// BenchmarkGenerate makes a 12x12 area of finished chunks through a fresh
// Cache, the ring of chunks the decoration reads included, and reports the
// time per finished chunk.
func BenchmarkGenerate(b *testing.B) {
	n := testNether(b, 236621124415672384)
	const w = 12
	var c Chunk
	b.ReportAllocs()
	for i := range b.N {
		cache := NewCache(n, 1024)
		for x := range int32(w) {
			for z := range int32(w) {
				cache.Generate(int32(i)*64+x, z, &c)
			}
		}
	}
	b.ReportMetric(float64(b.Elapsed().Microseconds())/1000/float64(b.N*w*w), "ms/chunk")
}

// TestFingerprint hashes finished chunks of three seeds, to prove a change
// (an optimization) leaves the output unchanged. Set WORLDGEN_FINGERPRINT to
// a file: the first run saves the hash, later runs fail if it differs. Delete
// the file after an intended output change.
func TestFingerprint(t *testing.T) {
	file := os.Getenv("WORLDGEN_FINGERPRINT")
	if file == "" {
		t.Skip("WORLDGEN_FINGERPRINT not set")
	}
	h := fnv.New64a()
	var c Chunk
	var buf []byte
	for _, seed := range []int64{236621124415672384, 1, -987654321} {
		cache := NewCache(testNether(t, seed), 1024)
		for x := int32(-16); x < 16; x++ {
			for z := int32(-16); z < 16; z++ {
				cache.Generate(x, z, &c)
				buf = buf[:0]
				for _, b := range c.Blocks {
					buf = binary.LittleEndian.AppendUint16(buf, b)
				}
				for _, b := range c.Biomes {
					buf = binary.LittleEndian.AppendUint16(buf, b)
				}
				buf = fmt.Append(buf, c.BlockEntities, c.Entities)
				h.Write(buf)
			}
		}
	}
	got := strconv.FormatUint(h.Sum64(), 16)
	want, err := os.ReadFile(file)
	switch {
	case os.IsNotExist(err):
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("saved fingerprint %s", got)
	case err != nil:
		t.Fatal(err)
	case string(want) != got:
		t.Fatalf("fingerprint %s, saved %s: the output changed", got, want)
	}
}

// BenchmarkGenerateChunk makes chunks without their decoration.
func BenchmarkGenerateChunk(b *testing.B) {
	n := testNether(b, 236621124415672384)
	var c Chunk
	// The structures around the area are assembled once.
	n.GenerateChunk(0, 0, &c)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		n.GenerateChunk(int32(i&15), int32(i>>4&15), &c)
	}
}
