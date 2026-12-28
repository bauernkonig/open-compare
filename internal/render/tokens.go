package render

// The dictionary uses the entire token (including formatting and links).
// IDs start at one. A zero on the other side cannot match any entry.
// Only the shorter side needs indexing, even for very unequal inputs.
type tokenKey struct {
	id, weight int32
}

func tokenKeys(a, b []token) ([]tokenKey, []tokenKey) {
	if len(a) > len(b) {
		right, left := tokenKeys(b, a)
		return left, right
	}
	ids := make(map[token]int32, len(a)/4)
	left, right := make([]tokenKey, len(a)), make([]tokenKey, len(b))
	for i, t := range a {
		id := ids[t]
		if id == 0 {
			id = int32(len(ids) + 1)
			ids[t] = id
		}
		left[i] = tokenKey{id, tokenWeight(t)}
	}
	for j, t := range b {
		right[j] = tokenKey{ids[t], tokenWeight(t)}
	}
	return left, right
}

func tokenSteps(a, b []token) ([]spanStep, bool) {
	p, s := commonEnds(a, b)
	a, b = a[p:len(a)-s], b[p:len(b)-s]
	n, m := len(a), len(b)
	// Small edits cost less to compare directly. Keep the original
	// size guard before allocating a dictionary or either DP path.
	if min(n, m) < 20 || !fitsSpanTable(n, m) {
		return denseSteps(a, b, p, s, tokenWeight)
	}
	left, right := tokenKeys(a, b)
	if steps, ok := bandSteps(left, right, p, s); ok {
		return steps, true
	}
	return denseSteps(left, right, p, s, func(k tokenKey) int32 { return k.weight })
}

// bandSteps minimizes the weight of skipped tokens, equivalent to
// maximizing twice the weight of the common subsequence. A keep consumes
// equal weights on both sides. On a tie skip left, just as denseSteps does.
// Return false if a path outside the band might tie or beat this one.
func bandSteps(a, b []tokenKey, p, s int) ([]spanStep, bool) {
	n, m := len(a), len(b)
	delta := max(n-m, m-n)
	radius := max(32, delta+10)
	width := 2*radius + 1
	if width > min(n, m)/2 {
		return nil, false
	}

	// Score by absolute column, but retain only the directions within
	// the band. Neighbors outside the band are unreachable.
	const inf int32 = 1 << 29
	next, row := make([]int32, m+1), make([]int32, m+1)
	path := make([]spanKind, (n+1)*width)
	for i := n; i >= 0; i-- {
		lo, hi := max(0, i-radius), min(m, i+radius)
		for j := hi; j >= lo; j-- {
			k := i*width + j - lo
			if i == n && j == m {
				row[j] = 0
				continue
			}
			if i < n && j < m && a[i] == b[j] {
				row[j], path[k] = next[j+1], spanKeep
				continue
			}
			del, ins := inf, inf
			if i < n && j > i-radius {
				del = next[j] + a[i].weight
			}
			if j < hi {
				ins = row[j+1] + b[j].weight
			}
			if del <= ins {
				row[j], path[k] = del, spanDel
			} else {
				row[j], path[k] = ins, spanIns
			}
		}
		next, row = row, next
	}

	// Each skip costs at least one. Exiting the band needs radius+1
	// skips and returning to the final diagonal needs at least another
	// radius+1-delta. Equality is inconclusive because tie order matters.
	if int(next[0]) >= 2*(radius+1)-delta {
		return nil, false
	}

	return traceSteps(n, m, p, s, func(i, j int) spanKind {
		return path[i*width+j-max(0, i-radius)]
	}), true
}
