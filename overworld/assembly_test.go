package overworld

import "testing"

// BenchmarkAssembleTrialChambers assembles one trial chamber from its start.
func BenchmarkAssembleTrialChambers(b *testing.B) {
	reg, ids := testRegistry(b)
	o, err := NewOverworld(1234, reg, ids)
	if err != nil {
		b.Fatal(err)
	}
	for _, d := range o.dataJigsaws {
		if d.kind != "trial_chambers" {
			continue
		}
		cx, cz := d.pick(o, 0, 0)
		s := d.assemble(o, cx, cz)
		if s == nil {
			b.Fatal("no trial chamber starts in the first region")
		}
		b.ReportAllocs()
		for b.Loop() {
			s = d.assemble(o, cx, cz)
		}
		b.ReportMetric(float64(len(s.pieces)), "pieces")
	}
}
