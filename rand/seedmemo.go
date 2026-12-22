package rand

import "sync/atomic"

// seedMemoBits sets a SeedMemo's size: 1<<seedMemoBits answers.
const seedMemoBits = 14

// SeedMemo remembers the answer of a yes or no test made on the first draws
// of an MT, by seed. A carver asks it for the hundreds of source chunks around
// every chunk, most of which start nothing, and seeding an MT costs far more
// than looking the answer up. An answer may be forgotten, never wrong. It is
// safe for concurrent use.
type SeedMemo struct {
	// slots hold seed<<2 | known<<1 | answer.
	slots [1 << seedMemoBits]atomic.Uint64
}

func (m *SeedMemo) slot(seed uint32) *atomic.Uint64 {
	return &m.slots[seed*0x9e3779b1>>(32-seedMemoBits)]
}

// Lookup returns the answer stored for seed, and whether there is one.
func (m *SeedMemo) Lookup(seed uint32) (answer, known bool) {
	v := m.slot(seed).Load()
	return v&1 != 0, v>>1 == uint64(seed)<<1|1
}

// Store remembers the answer for seed.
func (m *SeedMemo) Store(seed uint32, answer bool) {
	v := uint64(seed)<<2 | 2
	if answer {
		v |= 1
	}
	m.slot(seed).Store(v)
}
