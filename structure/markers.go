package structure

// Marker is a data structure block of a placed template: where it stands and
// the name it carries.
type Marker struct {
	Pos  [3]int32
	Name string
}

// OrderMarkers returns the markers in the order BDS walks them: BDS keeps a
// template's markers in a hash map keyed by position (the first of equal
// positions kept), filled in template order, and walks the map. The map
// is libc++'s unordered_map (max load 1, buckets 2, 5, 11, 23... or a
// power of two), with a boost-style combine of the three coordinates.
func OrderMarkers(ms []Marker) []Marker {
	if len(ms) < 2 {
		return ms
	}
	// nodes[0] is the list head; next == -1 ends the list.
	type node struct {
		h    uint64
		m    Marker
		next int
	}
	nodes := []node{{next: -1}}
	var buckets []int // per bucket: the node before its first node, -1 if empty
	constrain := func(h uint64, n int) int {
		if n&(n-1) == 0 {
			return int(h & uint64(n-1))
		}
		return int(h % uint64(n))
	}
	rehash := func(n int) {
		buckets = make([]int, n)
		for i := range buckets {
			buckets[i] = -1
		}
		pp, cp := 0, nodes[0].next
		if cp == -1 {
			return
		}
		ph := constrain(nodes[cp].h, n)
		buckets[ph] = pp
		for pp, cp = cp, nodes[cp].next; cp != -1; cp = nodes[pp].next {
			ch := constrain(nodes[cp].h, n)
			switch {
			case ch == ph:
				pp = cp
			case buckets[ch] == -1:
				buckets[ch] = pp
				pp, ph = cp, ch
			default:
				nodes[pp].next = nodes[cp].next
				nodes[cp].next = nodes[buckets[ch]].next
				nodes[buckets[ch]].next = cp
			}
		}
	}
	seen := make(map[[3]int32]bool, len(ms))
	for _, m := range ms {
		if seen[m.Pos] {
			continue
		}
		seen[m.Pos] = true
		h := markerHash(m.Pos)
		size, bc := len(nodes)-1, len(buckets)
		if bc == 0 || size+1 > bc {
			n := 2 * bc
			if bc <= 2 || bc&(bc-1) != 0 {
				n++
			}
			n = max(n, size+1)
			if n == 1 {
				n = 2
			} else if n&(n-1) != 0 {
				n = nextPrime(n)
			}
			rehash(n)
		}
		nd := len(nodes)
		nodes = append(nodes, node{h: h, m: m})
		ch := constrain(h, len(buckets))
		if pn := buckets[ch]; pn != -1 {
			nodes[nd].next = nodes[pn].next
			nodes[pn].next = nd
			continue
		}
		nodes[nd].next = nodes[0].next
		nodes[0].next = nd
		buckets[ch] = 0
		if nx := nodes[nd].next; nx != -1 {
			buckets[constrain(nodes[nx].h, len(buckets))] = nd
		}
	}
	out := make([]Marker, 0, len(nodes)-1)
	for i := nodes[0].next; i != -1; i = nodes[i].next {
		out = append(out, nodes[i].m)
	}
	return out
}

// markerHash is BDS's position hash: each coordinate as its own hash
// (the value itself), folded in x, y, z order by a boost-style combine.
func markerHash(p [3]int32) uint64 {
	const k = 0x9E3779B9
	var h uint64
	for _, v := range p {
		h ^= uint64(int64(v)) + k + h<<6 + h>>2
	}
	return h
}

// nextPrime returns the smallest prime at or above n.
func nextPrime(n int) int {
	for ; ; n++ {
		prime := n >= 2
		for d := 2; d*d <= n && prime; d++ {
			prime = n%d != 0
		}
		if prime {
			return n
		}
	}
}
