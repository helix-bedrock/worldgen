package overworld

import (
	"slices"
	"testing"
)

// TestWarmRuinLayout checks the layout of a large warm ocean ruin as BDS 1.26.70 builds it: the
// template is one draw, for a large ruin too.
func TestWarmRuinLayout(t *testing.T) {
	reg, ids := testRegistry(t)
	o, err := NewOverworld(31415926535, reg, ids)
	if err != nil {
		t.Fatal(err)
	}
	want := []ruinPiece{{path: "ruin/big_ruin_warm6", x: -2560, z: -161, rot: 3, integrity: ruinBigIntegrity, big: true, warm: true}}
	if got := o.ruinStart(-160, -11); !slices.Equal(got, want) {
		t.Errorf("pieces %+v, want %+v", got, want)
	}
}
