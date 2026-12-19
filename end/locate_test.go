package end

import "testing"

// TestLocateMatchesBDS checks Locate against /locate structure end_city run in the End of
// a BDS 1.26.70 world with seed 236621124415672384.
func TestLocateMatchesBDS(t *testing.T) {
	e := testEnd(t, 236621124415672384)
	for _, c := range [][4]int32{{0, 0, -888, -856}, {2000, -1000, 2632, -1208}} {
		l, ok := e.Locate("minecraft:end_city", c[0], c[1], nil)
		if !ok || l.X != c[2] || l.Z != c[3] {
			t.Errorf("from %d %d: got %d %d (found %v), BDS says %d %d", c[0], c[1], l.X, l.Z, ok, c[2], c[3])
		}
	}
}
