package feature

import "github.com/helix-bedrock/helix-data/sinetable"

// SinTable returns BDS's sine table, indexed by angle*10430.378 wrapped to
// 16 bits; 16384 entries further on is the cosine. Callers must not modify
// it.
func SinTable() *[sinetable.Size]float32 { return sinetable.Table() }
