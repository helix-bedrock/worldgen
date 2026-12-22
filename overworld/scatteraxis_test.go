package overworld

import (
	"encoding/json"
	"testing"

	"github.com/helix-bedrock/worldgen/rand"
)

// A grid axis takes the remainder of its lower end, offset and steps, and hands the rest of
// the try's number to the next axis.
func TestScatterGridAxis(t *testing.T) {
	ax, ok := parseScatterAxis(json.RawMessage(`{"distribution": "fixed_grid", "extent": [-1, 1], "step_size": 2, "grid_offset": 1}`), false)
	if !ok {
		t.Fatal("not parsed")
	}
	r := rand.NewMT(1)
	for i, want := range [][2]int32{{0, 0}, {2, 1}, {1, 1}, {0, 2}} {
		idx := uint32(i)
		if got := ax.draw(&idx, r); got != want[0] || int32(idx) != want[1] {
			t.Errorf("try %d: %d, rest %d, want %v", i, got, idx, want)
		}
	}
	jitter, ok := parseScatterAxis(json.RawMessage(`{"distribution": "jittered_grid", "extent": [0, 63], "step_size": 8}`), false)
	if !ok {
		t.Fatal("jittered grid not parsed")
	}
	moved := false
	for i := range uint32(8) {
		idx := i
		got := jitter.draw(&idx, r) - int32(i)*8
		if got < 0 || got > 7 {
			t.Errorf("try %d: jitter %d, want 0 to 7", i, got)
		}
		moved = moved || got != 0
	}
	if !moved {
		t.Error("the jitter never moved a position")
	}
	if _, ok := parseScatterAxis(json.RawMessage(`{"distribution": "fixed_grid", "extent": [1, -1]}`), false); ok {
		t.Error("an extent that ends before it starts parsed")
	}
	if _, ok := parseScatterAxis(json.RawMessage(`{"distribution": "fixed_grid", "extent": [-2147483648, 2147483647]}`), false); ok {
		t.Error("an extent with no size parsed")
	}
}

// An inverse gaussian too narrow to draw from picks one of its two ends.
func TestNarrowInverseGaussian(t *testing.T) {
	a, r := axis{kind: distInverseGaussian, min: 4, max: 5}, rand.NewMT(1)
	seen := map[int32]bool{}
	for range 64 {
		seen[a.sample(r)] = true
	}
	if len(seen) != 2 || !seen[4] || !seen[5] {
		t.Errorf("drew %v, want both 4 and 5", seen)
	}
}

// Settings BDS does not load leave the scatter out.
func TestScatterRefused(t *testing.T) {
	o := newConfigured(t, nil)
	const axes = `"x":0,"y":0,"z":0`
	for js, want := range map[string]bool{
		`{` + axes + `}`: true,
		`{"x":0,"z":0}`:  false,
		`{` + axes + `,"scatter_chance":{"numerator":1,"denominator":30}}`:                true,
		`{` + axes + `,"scatter_chance":{"numerator":1,"denominator":0}}`:                 false,
		`{` + axes + `,"scatter_chance":{"numerator":0,"denominator":1}}`:                 false,
		`{"y":0,"z":0,"x":{"distribution":"fixed_grid","extent":[0,1],"step_size":0}}`:    false,
		`{"y":0,"z":0,"x":{"distribution":"fixed_grid","extent":[0,1],"grid_offset":-1}}`: false,
		`{"y":0,"z":0,"x":{"distribution":"fixed_grid","extent":[0,1],"grid_offset":1}}`:  true,
	} {
		f, err := o.parseFeature("minecraft:scatter_feature", json.RawMessage(js), o.features)
		if got := err == nil && f != nil; got != want {
			t.Errorf("%s: loaded %v, want %v", js, got, want)
		}
	}
}
