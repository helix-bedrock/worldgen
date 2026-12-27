// Package lru is a small least-recently-used cache keyed by chunk position.
package lru

import (
	"container/list"
	"sync"
)

const (
	// GrowCheap is how many values more an LRU keeps for each value it made again that a larger
	// one would still have had, for values quickly made.
	GrowCheap = 2
	// GrowCostly is GrowCheap for values that take long to make, as terrain does. Replaying the
	// 4,800 chunks a server made for ten flying players, terrain and placements that grow by 8
	// took a fifth less time a chunk than by 2, in 5 MB more.
	GrowCostly = 8
	// shrinkEvery is how many new values in a row make an LRU keep one value less. With GrowCheap
	// it settles where some values are made again now and then. For players flying over new land
	// in ten places, growing by 4 and shrinking every 16 took half as much memory again for 4%
	// fewer chunks made; growing by 1 made 10% more.
	shrinkEvery = 4
	// leastShare is the part of its most values a cache made with NewForPlayers begins with and
	// goes back to: one player walking into new land reads the terrain of some 300 chunks by
	// turns, and one who joins or is teleported a whole view's at once. A cache that begins with
	// a sixteenth makes many of those again before it has grown.
	leastShare = 6
	// leastSize is the least such a cache keeps, enough to make a few chunks side by side.
	leastSize = 64
	// keptRows is how many rows of chunks across a player's view Shrink keeps: about what the
	// next chunks are made of when they walk on. Replaying a walk of ten players after a flight
	// and a rest, in views 17 chunks wide, 13 rows made 10% more terrain than keeping all of it,
	// in 40 of 150 MB less; 10 rows made 34% more, and 7 rows 61%.
	keptRows = 13
	// loadRows is how many rows of chunks across a player's view Expect makes room for: the
	// chunks a view loaded at once, by turns with others, goes back to. Ten players who joined and
	// were taken to ten places made 12,300 chunks of terrain with that room from the start, and
	// 13,800 in a cache that had to find out by making some again.
	loadRows = 30
	// loadTurns is how many times that room players fill before they have loaded what they see:
	// so long it stays. Given back from the first new chunk on, half of what it saved was lost.
	loadTurns = 2
)

// LRU is a least-recently-used cache of values made on first request. It
// keeps between least and most values, as many as those asking need: each
// value it has to make again makes it larger, and values nobody asked for
// before make it slowly smaller. It is safe for concurrent use; a value asked
// for by several goroutines at once is made once.
type LRU[V any] struct {
	least, most int
	growBy      int // how many values more it keeps for each made again
	mu          sync.Mutex
	size        int // how many values it keeps now
	fresh       int // the new values since it last grew or shrank, below 0 while Expect's room stays
	entries     map[[2]int32]*list.Element
	order       *list.List // front = most recently used
	// gone are the places of the values dropped last, front = dropped last,
	// so that a value made again is known from a new one.
	gone *list.List
}

type entry[V any] struct {
	pos   [2]int32
	ready chan struct{}
	v     V
}

// New returns a cache holding at most size values.
func New[V any](size int) LRU[V] { return NewRange[V](size, size) }

// NewForPlayers returns a cache of what the chunks around players are made of, holding at most
// most values and at least leastSize. How many it keeps between a leastShare of that and all of
// it follows the players: ten who load new land in ten places read by turns what one never does.
// For each value it makes again it keeps growBy more: GrowCheap or GrowCostly.
func NewForPlayers[V any](most, growBy int) LRU[V] {
	most = max(most, leastSize)
	return newLRU[V](max(most/leastShare, leastSize), most, growBy)
}

// NewRange returns a cache holding at most least values to begin with, and up
// to most when those asking read more places than that by turns.
func NewRange[V any](least, most int) LRU[V] { return newLRU[V](least, most, GrowCheap) }

// newLRU returns a cache holding least values to begin with and up to most, growing by growBy.
func newLRU[V any](least, most, growBy int) LRU[V] {
	return LRU[V]{least: least, most: max(least, most), size: least, growBy: growBy,
		entries: map[[2]int32]*list.Element{}, order: list.New(), gone: list.New()}
}

// Remove drops the value at pos.
func (l *LRU[V]) Remove(pos [2]int32) {
	l.mu.Lock()
	if el, ok := l.entries[pos]; ok {
		l.order.Remove(el)
		l.gone.Remove(el)
		delete(l.entries, pos)
	}
	l.mu.Unlock()
}

// Get returns the value at pos, calling build for it if it is not cached.
// Callers asking for a value being made wait for it.
func (l *LRU[V]) Get(pos [2]int32, build func() V) V {
	l.mu.Lock()
	el, known := l.entries[pos]
	if known {
		if e, ok := el.Value.(*entry[V]); ok {
			l.order.MoveToFront(el)
			l.mu.Unlock()
			<-e.ready
			return e.v
		}
		l.gone.Remove(el)
	}
	l.resize(known)
	e := &entry[V]{pos: pos, ready: make(chan struct{})}
	l.entries[pos] = l.order.PushFront(e)
	l.trim()
	l.mu.Unlock()
	e.v = build()
	close(e.ready)
	return e.v
}

// Shrink takes the cache back to what players who stand still need to walk on: their views are
// across chunks wide together. It never makes it larger, nor smaller than its least; when they
// need more it grows again.
func (l *LRU[V]) Shrink(across int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.size, l.fresh = min(max(across*keptRows, l.least), l.size), 0
	l.trim()
}

// Expect makes room for players who load all they see, their views across chunks wide together.
// It never makes the cache smaller, nor larger than its most; once they have loaded it, what they
// turned out not to need is given back as it is otherwise.
func (l *LRU[V]) Expect(across int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if size := min(across*loadRows, l.most); size > l.size {
		l.size, l.fresh = size, -loadTurns*size
		l.trim() // the places remembered of dropped values
	}
}

// resize counts a value about to be made: again is whether it was dropped
// lately. Under mu.
func (l *LRU[V]) resize(again bool) {
	if again {
		l.size, l.fresh = min(l.size+l.growBy, l.most), min(l.fresh, 0)
		return
	}
	if l.fresh++; l.fresh >= shrinkEvery {
		l.size, l.fresh = max(l.size-1, l.least), 0
	}
}

// trim drops the values past size, and forgets the places a cache of the most
// values would have dropped too. Under mu.
func (l *LRU[V]) trim() {
	for l.order.Len() > l.size {
		old := l.order.Back()
		l.order.Remove(old)
		if e, ok := old.Value.(*entry[V]); ok {
			l.entries[e.pos] = l.gone.PushFront(e.pos)
		}
	}
	for l.gone.Len() > l.most-l.size {
		old := l.gone.Back()
		l.gone.Remove(old)
		if pos, ok := old.Value.([2]int32); ok {
			delete(l.entries, pos)
		}
	}
}
