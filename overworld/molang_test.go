package overworld

import "testing"

// TestMolangDivide checks how / rounds, where it stands among the operators and what a tiny
// divisor gives. originx is 144 and worldx 80.
func TestMolangDivide(t *testing.T) {
	env := &molangEnv{originX: 144, worldX: 80}
	x, w := float32(144), float32(80)
	for src, want := range map[string]float32{
		"variable.originx / 80.0":                x * (1 / w),
		"variable.originx / variable.worldx":     x / w,
		"144 / 80":                               x / w,
		"variable.originx * 7 / variable.worldx": x * (7 / w),
		"3 / 0":                                  0,
		"3 / 0.0000001":                          0,
		"3 / -0.0000001":                         0,
		"1 / 0.00000011920928955078125":          1 << 23,
	} {
		e, err := parseMolang(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := e.eval(env); got != want {
			t.Errorf("%s = %v, want %v", src, got, want)
		}
	}
}
