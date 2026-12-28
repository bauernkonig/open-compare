package diff

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/bauernkonig/open-compare/internal/model"
)

// A move must contain strictly more than this many words.
const moveWordThreshold = 6

// A field containing letters or numbers counts once, including hyphenated
// words and contractions. Keep punctuation at either edge when it travels
// with the words. All positions refer to the untouched input text.
type moveWord struct {
	start, end int
	lo, hi     int // including attached punctuation
}

func moveWords(text string) []moveWord {
	var words []moveWord
	offset := 0
	punct := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) }
	for field := range strings.FieldsSeq(text) {
		lo := offset + strings.Index(text[offset:], field)
		offset = lo + len(field)
		word := strings.TrimLeftFunc(field, punct)
		if word != "" {
			words = append(words, moveWord{offset - len(word), lo + len(strings.TrimRightFunc(field, punct)), lo, offset})
		}
	}
	return words
}

// The block aligner sometimes pins the moving passage and strands
// both short neighbors. Re-anchor only when the other two paragraphs
// match or removing the same passage from each recovers both neighbors.
func alignTransfers(ops []model.Op, left, right *model.Document, strategy Strategy) []model.Op {
	pair := func(l, r int) model.Op {
		a, b := left.Blocks[l], right.Blocks[r]
		if strategy.Key(a) == strategy.Key(b) {
			return model.Op{Kind: model.OpKeep, Left: l, Right: r}
		}
		return model.Op{Kind: model.OpModify, Left: l, Right: r, Similarity: wordSimilarity(sortedWords(a.Text), sortedWords(b.Text))}
	}
	out := ops[:0]
	for _, b := range ops {
		out = append(out, b)
		if len(out) < 3 || b.Kind != model.OpInsert && b.Kind != model.OpDelete {
			continue
		}
		// Gap alignment emits deletions before insertions on both passes.
		// Ignore unrelated one-sided edits in the other reading when
		// looking for the nearest neighbor on either side of the anchor.
		opposite := model.OpInsert
		if b.Kind == model.OpInsert {
			opposite = model.OpDelete
		}
		mid := len(out) - 2
		for mid > 0 && out[mid].Kind == opposite {
			mid--
		}
		if mid < 1 || out[mid].Left < 0 || out[mid].Right < 0 {
			continue
		}
		i := mid - 1
		for i >= 0 && out[i].Kind == b.Kind {
			i--
		}
		if i < 0 || out[i].Kind != opposite {
			continue
		}
		a, k := out[i], out[mid]
		l, r := max(a.Left, b.Left), max(a.Right, b.Right)
		x, y := left.Blocks[l], right.Blocks[r]
		u, v := left.Blocks[k.Left], right.Blocks[k.Right]
		if !moveParagraph(x) || !moveParagraph(y) || !moveParagraph(u) || !moveParagraph(v) ||
			len(moveWords(u.Text)) <= moveWordThreshold {
			continue
		}
		if k.Kind == model.OpModify {
			removed := extraWords(u.Text, y.Text)
			if len(moveWords(removed)) > moveWordThreshold && removed == extraWords(v.Text, x.Text) {
				copy(out[i:mid-1], out[i+1:mid])
				out[mid-1] = pair(min(l, k.Left), min(r, k.Right))
				out[mid] = pair(max(l, k.Left), max(r, k.Right))
				out = out[:len(out)-1]
			}
			continue
		}
		// For an exact swap, prefer the eligible paragraph over
		// a short alternative. Preserve strong neighboring edits.
		other := pair(l, r)
		if other.Kind == model.OpKeep && len(moveWords(x.Text)) > moveWordThreshold ||
			other.Kind == model.OpModify && other.Similarity < 0.6 {
			continue
		}
		del := model.Op{Kind: model.OpDelete, Left: k.Left, Right: -1}
		ins := model.Op{Kind: model.OpInsert, Left: -1, Right: k.Right}
		if a.Kind == model.OpDelete {
			del, ins = ins, del
		}
		// Move only the participating endpoints adjacent to the anchor.
		copy(out[i:mid-1], out[i+1:mid])
		copy(out[mid+2:], out[mid+1:])
		out[mid-1], out[mid], out[mid+1] = del, other, ins
	}
	return out
}

// Return the single extra phrase when all other words stay in order.
func extraWords(longer, shorter string) string {
	a, b := strings.Fields(longer), strings.Fields(shorter)
	d := len(a) - len(b)
	if d <= moveWordThreshold || len(b) == 0 {
		return ""
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	if !slices.Equal(a[i+d:], b[i:]) {
		return ""
	}
	return strings.Join(a[i:i+d], " ")
}

func moveParagraph(b model.Block) bool {
	return b.Kind == model.BlockParagraph && len(b.Inline) == 0 && !b.Protected && b.Container == ""
}

type passage struct {
	op, gap     int
	text, other string
	words       []moveWord
	used        []bool
	keys        []*windows
	delta       map[string]int
}

type windows struct{ from, to []position }

type position struct {
	*passage
	at int
}

func (p position) key(n int) string {
	return p.text[p.words[p.at].start:p.words[p.at+n-1].end]
}

// A shared turn of phrase with one edited word in two different clauses
// is not a move. Check that most of the candidate actually disappeared
// from the source paragraph and appeared in the destination.
func (p position) changed(n int) bool {
	if p.other == "" {
		return true
	}
	if p.delta == nil {
		p.delta = make(map[string]int)
		for _, w := range p.words {
			p.delta[strings.ToLower(p.text[w.start:w.end])]++
		}
		for _, w := range moveWords(p.other) {
			p.delta[strings.ToLower(p.other[w.start:w.end])]--
		}
	}
	count := 0
	seen := make(map[string]int)
	for _, w := range p.words[p.at : p.at+n] {
		word := strings.ToLower(p.text[w.start:w.end])
		seen[word]++
		if seen[word] <= p.delta[word] {
			count++
		}
	}
	return count*2 > n
}

// Cancel matching occurrences in the same paragraph first. Pair the
// remainder in document order, consuming each occurrence at most once.
func (w *windows) pairs(yield func(position, position) bool) {
	a, b := w.from[:0], w.to[:0]
	x, y := w.from, w.to
	for len(x) > 0 && len(y) > 0 {
		switch {
		case x[0].op < y[0].op:
			a, x = append(a, x[0]), x[1:]
		case x[0].op > y[0].op:
			b, y = append(b, y[0]), y[1:]
		default:
			if !yield(x[0], y[0]) {
				return
			}
			x, y = x[1:], y[1:]
		}
	}
	a, b = append(a, x...), append(b, y...)
	for i := range min(len(a), len(b)) {
		if !yield(a[i], b[i]) {
			return
		}
	}
}

type moveCandidate struct {
	from, to position
	count    int
}

// Only index changed paragraphs. Keep per-window occurrence lists so
// repeated boilerplate never requires an all-pairs search.
func detectMoves(ops []model.Op, left, right *model.Document, strategy Strategy) {
	const size = moveWordThreshold + 1
	fold := strategy.Name() == "text"
	index := make(map[string]*windows)
	gap := 0
	add := func(i int, block model.Block, other string, original bool) {
		if !moveParagraph(block) {
			return
		}
		words := moveWords(block.Text)
		if len(words) < size {
			return
		}
		p := &passage{op: i, gap: gap, text: block.Text, other: other, words: words,
			keys: make([]*windows, len(words)-size+1), used: make([]bool, len(words))}
		for j := range p.keys {
			pos := position{p, j}
			key := pos.key(size)
			if fold {
				key = normalizeText(key)
			}
			w := index[key]
			if w == nil {
				w = &windows{}
				index[key] = w
			}
			p.keys[j] = w
			if original {
				w.from = append(w.from, pos)
			} else {
				w.to = append(w.to, pos)
			}
		}
	}
	for i, op := range ops {
		switch op.Kind {
		case model.OpKeep:
			gap++
		case model.OpModify:
			gap++
			a, b := left.Blocks[op.Left], right.Blocks[op.Right]
			if a.Text != b.Text {
				add(i, a, b.Text, true)
				add(i, b, a.Text, false)
			}
			gap++
		case model.OpDelete:
			add(i, left.Blocks[op.Left], "", true)
		case model.OpInsert:
			add(i, right.Blocks[op.Right], "", false)
		}
	}

	var candidates []moveCandidate
	for _, w := range index {
		for x, y := range w.pairs {
			// An unaligned replacement gap alone is no evidence of motion.
			if x.gap == y.gap && x.op != y.op {
				continue
			}
			if x.at > 0 && y.at > 0 && x.keys[x.at-1] == y.keys[y.at-1] {
				continue
			}
			// Extend through repeated boilerplate even if a different
			// occurrence of an interior window was paired first.
			k := 1
			for x.at+k < len(x.keys) && y.at+k < len(y.keys) && x.keys[x.at+k] == y.keys[y.at+k] {
				k++
			}
			n := size + k - 1
			if x.op == y.op {
				if !rotated(x, y, n, fold) {
					continue
				}
			} else if (n != len(x.words) || n != len(y.words)) && (!x.changed(n) || !y.changed(n)) {
				continue
			}
			candidates = append(candidates, moveCandidate{x, y, n})
		}
	}
	// Prefer complete passages to overlapping fragments. Break ties by
	// document position so IDs do not depend on map iteration order.
	slices.SortFunc(candidates, func(a, b moveCandidate) int {
		return cmp.Or(cmp.Compare(b.count, a.count), cmp.Compare(a.from.op, b.from.op), cmp.Compare(a.from.at, b.from.at))
	})
	selected := candidates[:0]
	for _, c := range candidates {
		x, y, n := c.from, c.to, c.count
		if slices.Contains(x.used[x.at:x.at+n], true) || slices.Contains(y.used[y.at:y.at+n], true) {
			continue
		}
		for i := range n {
			x.used[x.at+i], y.used[y.at+i] = true, true
		}
		selected = append(selected, c)
	}
	// Number the surviving pairs in original reading order.
	slices.SortFunc(selected, func(a, b moveCandidate) int {
		return cmp.Or(cmp.Compare(a.from.op, b.from.op), cmp.Compare(a.from.at, b.from.at))
	})
	for i, c := range selected {
		x, y, n := c.from, c.to, c.count
		a, b := &ops[x.op], &ops[y.op]
		a.MovedFrom = append(a.MovedFrom, moveRange(i+1, x, y, n, b.Right))
		b.MovedTo = append(b.MovedTo, moveRange(i+1, y, x, n, a.Left))
	}
	byStart := func(a, b model.MoveRange) int { return cmp.Compare(a.Start, b.Start) }
	for i := range ops {
		slices.SortFunc(ops[i].MovedTo, byStart)
	}
}

// Within one paragraph the same words can shift simply because of an
// edit before them. Require a second piece of text crossing the passage.
// If either side of a swap qualifies, report just one of them.
func rotated(x, y position, n int, fold bool) bool {
	// Measure displacement from either end. A separate edit before
	// or after the swap can change one of these two distances.
	crosses := func(p, q position, d int) bool {
		if d <= 0 || p.at < d || q.at+n+d > len(q.words) {
			return false
		}
		a := position{p.passage, p.at - d}.key(d)
		b := position{q.passage, q.at + n}.key(d)
		phrase := p.key(n)
		if fold {
			a, b, phrase = normalizeText(a), normalizeText(b), normalizeText(phrase)
		}
		return a == b && (d <= moveWordThreshold || n < d || n == d && phrase < a)
	}
	before := x.at - y.at
	after := before + len(y.words) - len(x.words)
	return crosses(x, y, before) || crosses(y, x, -before) ||
		before != after && (crosses(x, y, after) || crosses(y, x, -after))
}

func moveRange(id int, p, other position, n, block int) model.MoveRange {
	first, last := p.words[p.at], p.words[p.at+n-1]
	a, b := other.words[other.at], other.words[other.at+n-1]
	start, end := first.start, last.end
	if p.text[first.lo:start] == other.text[a.lo:a.start] {
		start = first.lo
	}
	if p.text[end:last.hi] == other.text[b.end:b.hi] {
		end = last.hi
	}
	return model.MoveRange{ID: id, Start: start, End: end, OtherBlock: block}
}
