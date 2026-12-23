package lru

import (
	"sync"
	"sync/atomic"
)

// recentLen is how many values a Recent holds before it lets the older ones
// go: far more structure starts of one kind than the players of a full
// server have around them.
const recentLen = 256

// Recent remembers values by chunk, at least the recentLen used last and at
// most twice as many: for what can be built again but is asked for by every
// chunk nearby, such as the structures of a world. Reads take no lock. The
// zero Recent is empty and ready to use. It is safe for concurrent use.
type Recent struct {
	// cur gets the new values and those asked for again; when it is full it
	// becomes old, and what was still in old goes.
	cur, old atomic.Pointer[sync.Map]
	n        atomic.Int32 // the values in cur
	mu       sync.Mutex   // held to replace cur and old
}

// Load returns the value of pos, and false if there is none.
func (r *Recent) Load(pos [2]int32) (any, bool) {
	if m := r.cur.Load(); m != nil {
		if v, ok := m.Load(pos); ok {
			return v, true
		}
	}
	if m := r.old.Load(); m != nil {
		if v, ok := m.Load(pos); ok {
			return r.keep(pos, v), true
		}
	}
	return nil, false
}

// LoadOrStore returns the value of pos and true, or stores v and returns it
// and false if there is none.
func (r *Recent) LoadOrStore(pos [2]int32, v any) (any, bool) {
	if had, ok := r.Load(pos); ok {
		return had, true
	}
	return r.keep(pos, v), false
}

// Store sets the value of pos if it has none yet: whoever builds a chunk's
// value builds the same one.
func (r *Recent) Store(pos [2]int32, v any) { r.keep(pos, v) }

// keep puts v into cur, unless another call was first, and returns the value
// cur has.
func (r *Recent) keep(pos [2]int32, v any) any {
	m := r.cur.Load()
	if m == nil {
		r.cur.CompareAndSwap(nil, new(sync.Map))
		m = r.cur.Load()
	}
	had, ok := m.LoadOrStore(pos, v)
	if ok || r.n.Add(1) < recentLen {
		return had
	}
	r.mu.Lock()
	if r.n.Load() >= recentLen {
		r.old.Store(m)
		r.cur.Store(new(sync.Map))
		r.n.Store(0)
	}
	r.mu.Unlock()
	return had
}
