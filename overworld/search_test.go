package overworld

import (
	"encoding/json"
	"testing"

	"github.com/helix-bedrock/helix-data/blockname"
	"github.com/helix-bedrock/worldgen/rand"
)

// A search keeps what it placed only when it finds as many places as it needs.
func TestSearchFeatureUndo(t *testing.T) {
	o := newConfigured(t, nil)
	f, err := o.parseFeature(singleBlock, json.RawMessage(`{"places_block":"minecraft:stone","may_replace":["minecraft:dirt"]}`), o.features)
	if err != nil {
		t.Fatal(err)
	}
	o.features.byID["test:stone"] = f
	dirt, _ := o.reg.Default(blockname.Dirt)
	g := blockGrid{o.ids.air, map[[3]int32]uint32{{0, 1, 0}: dirt, {0, 3, 0}: dirt}}
	for required, want := range map[string]int{"1": 1, "2": 2, "3": 0} {
		f, err := o.parseFeature("minecraft:search_feature", json.RawMessage(`{"places_feature":"test:stone","search_axis":"+y",
			"search_volume":{"min":[0,0,0],"max":[0,5,0]},"required_successes":`+required+`}`), o.features)
		if err != nil {
			t.Fatal(err)
		}
		w := &featureWorld{o: o, live: g, overlay: map[[2]int32]*overlayChunk{}}
		at, ok := f.place(w, 0, 0, 0, rand.NewMT(1))
		if want > 0 && at != (blockPos{0, int32(2*want - 1), 0}) {
			t.Errorf("%s required: returned %v, not where the last block went", required, at)
		}
		if ok != (want > 0) || len(w.placed.Blocks) != want {
			t.Errorf("%s required: placed %d blocks, ok %v, want %d", required, len(w.placed.Blocks), ok, want)
		}
		if b, _ := w.block(0, 1, 0); (b != dirt) != (want > 0) {
			t.Errorf("%s required: the first block reads as %s", required, o.blockName(b))
		}
		if w.stages != 0 || len(w.staged) != 0 {
			t.Errorf("%s required: %d stages left open", required, w.stages)
		}
	}
}
