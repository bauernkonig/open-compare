// Package diff compares two extracted documents and produces a
// ChangeSet. Two strategies are available:
//
//   - structural (default): block equality includes per-run formatting,
//     so format-only changes (bold, color, font) register as changes.
//   - text: block equality is normalized plain text only.
//
// The algorithm is a longest-common-subsequence diff over block keys,
// with common prefix/suffix trimming for speed, followed by a
// post-pass that pairs adjacent delete+insert blocks into modify ops
// when their word overlap is high enough.
package diff

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Strategy decides when two blocks count as "the same".
type Strategy interface {
	Name() string
	Key(b model.Block) string
}

// Strategies returns the available strategies by name.
func Strategies() map[string]Strategy {
	return map[string]Strategy{
		"structural": StructuralStrategy{},
		"text":       TextStrategy{},
	}
}

// DefaultStrategy is used when the caller does not pick one.
const DefaultStrategy = "structural"

// TextStrategy compares blocks by normalized text only.
type TextStrategy struct{}

func (TextStrategy) Name() string { return "text" }

func (s TextStrategy) Key(b model.Block) string {
	if b.Kind == model.BlockTable {
		return tableKey(b, s)
	}
	return normalizeText(b.Text)
}

// Key paragraphs independently so whitespace normalization cannot
// erase empty cells, and text cannot migrate unnoticed between cells.
func tableKey(b model.Block, strategy Strategy) string {
	if b.Table == nil {
		return "\x01\x00opaque\x00" + b.Text
	}
	var key strings.Builder
	key.WriteString("\x01\x00table\x00")
	for _, row := range b.Table.Rows {
		key.WriteByte('R')
		for _, cell := range row {
			fmt.Fprintf(&key, "C%q", cell.Geometry)
			if cell.Container != "" && strategy.Name() != "text" {
				fmt.Fprintf(&key, "S%d:%s", len(cell.Container), cell.Container)
			}
			for _, p := range cell.Blocks {
				k := strategy.Key(p)
				fmt.Fprintf(&key, "B%d:%d:", p.Kind, len(k))
				key.WriteString(k)
			}
		}
	}
	return key.String()
}

// CellKind skips untouched paragraphs in a modified row. Nested tables
// already have their own comparison, including format-only changes.
func CellKind(edit model.CellEdit, engine string) model.OpKind {
	if edit.Kind != model.OpModify || edit.Before.Kind == model.BlockTable {
		return edit.Kind
	}
	a, b := edit.Before, edit.After
	if a.Text != b.Text {
		return model.OpModify
	}
	if engine == "text" || (a.Container == b.Container && a.Style == b.Style && slices.Equal(a.Runs, b.Runs) && slices.Equal(a.Inline, b.Inline)) {
		return model.OpKeep
	}
	// Word may split runs without changing the visible formatting.
	s := StructuralStrategy{}
	if s.Key(*a) == s.Key(*b) {
		return model.OpKeep
	}
	return model.OpModify
}

// StructuralStrategy compares blocks by text plus formatting.
type StructuralStrategy struct{}

func (StructuralStrategy) Name() string { return "structural" }

func (s StructuralStrategy) Key(b model.Block) string {
	if b.Container != "" {
		path := b.Container
		b.Container = ""
		return "\x00control\x00" + path + "\x00" + s.Key(b)
	}
	if b.Kind == model.BlockTable {
		return tableKey(b, s)
	}
	var sb strings.Builder
	sb.WriteByte(byte(b.Kind))
	sb.WriteString(b.Text)
	sb.WriteByte(0)
	sb.WriteString(b.Style)
	// Word freely splits runs. Compare formatting transitions and
	// boundaries by text offset so only observable changes reach the
	// preview. NUL separates values because it is illegal in XML text.
	var offsets []int
	if len(b.Inline) > 0 {
		offsets = make([]int, len(b.Runs)+1)
	}
	var previous model.Run
	at := 0
	for i, run := range b.Runs {
		width := len(run.Text)
		run.Text = ""
		if width > 0 && (at == 0 || previous != run) {
			fmt.Fprintf(&sb, "\x00run %d %s", at, run.Signature())
			previous = run
		}
		at += width
		if offsets != nil {
			offsets[i+1] = at
		}
	}
	for _, mark := range b.Inline {
		fmt.Fprintf(&sb, "\x00%s %d %d %q", mark.Kind, offsets[mark.At], offsets[mark.At+mark.Count], mark.Value)
	}
	return sb.String()
}

// normalizeText lowercases and collapses whitespace so that casing and
// wrapping differences do not create noise in the text strategy.
func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// Compare runs the diff and returns the change set.
//
// When the two documents have different formats (e.g. .docx vs .pdf),
// formatting information is not comparable, so block matching
// automatically falls back to text-only equality regardless of the
// requested strategy.
func Compare(left, right *model.Document, strategy Strategy) *model.ChangeSet {
	if left.Format != right.Format {
		strategy = TextStrategy{}
	}
	ops := alignBlocks(left, right, keys(left, strategy), keys(right, strategy))
	ops = alignTransfers(ops, left, right, strategy)
	detectMoves(ops, left, right, strategy)
	for i, op := range ops {
		var a, b *model.Table
		if op.Left >= 0 {
			a = left.Blocks[op.Left].Table
		}
		if op.Right >= 0 {
			b = right.Blocks[op.Right].Table
		}
		if a != nil || b != nil {
			ops[i].Rows = alignRows(a, b, op.Kind, strategy)
		}
	}

	cs := &model.ChangeSet{Engine: strategy.Name(), Left: left, Right: right, Ops: ops}
	computeStats(cs)
	return cs
}

func keys(doc *model.Document, s Strategy) []string {
	out := make([]string, len(doc.Blocks))
	for i, b := range doc.Blocks {
		out[i] = s.Key(b)
	}
	return out
}

// lcsDiff computes the edit script between two key sequences.
//
// Strip equal ends. For large middles, try to establish the same exact
// matches in linear time before requesting a bounded quadratic table.
func lcsDiff(l, r []string) []model.Op {
	// Trim common prefix.
	p := 0
	for p < len(l) && p < len(r) && l[p] == r[p] {
		p++
	}
	// Trim common suffix.
	s := 0
	for s < len(l)-p && s < len(r)-p && l[len(l)-1-s] == r[len(r)-1-s] {
		s++
	}

	ops := make([]model.Op, 0, len(l)+len(r))
	for i := 0; i < p; i++ {
		ops = append(ops, model.Op{Kind: model.OpKeep, Left: i, Right: i})
	}

	lm := l[p : len(l)-s]
	rm := r[p : len(r)-s]

	// Small middles cost less to compare directly than to index.
	var aligned bool
	if min(len(lm), len(rm)) >= 384 || !fitsTable(len(lm), len(rm)) {
		ops, aligned = appendOrdered(ops, lm, rm, p)
	}
	if !aligned {
		ops = append(ops, lcsMiddle(lm, rm, p)...)
	}

	for i := 0; i < s; i++ {
		li := len(l) - s + i
		ri := len(r) - s + i
		ops = append(ops, model.Op{Kind: model.OpKeep, Left: li, Right: ri})
	}
	return ops
}

// maxDPCells bounds each dense table. Unresolved oversized gaps
// degrade to bulk delete+insert instead of risking hundreds of MB.
const maxDPCells = 25_000_000

func fitsTable(n, m int) bool {
	return n < maxDPCells && m < maxDPCells/(n+1)
}

func lcsMiddle(l, r []string, offset int) []model.Op {
	n, m := len(l), len(r)
	if n == 0 && m == 0 {
		return nil
	}

	// Leave each entire gap together for the word-overlap pass, even if
	// the path through it alternates between skipping left and right.
	ops := make([]model.Op, 0, n+m)
	startL, startR := 0, 0
	emitGap := func(endL, endR int) {
		for i := startL; i < endL; i++ {
			ops = append(ops, model.Op{Kind: model.OpDelete, Left: offset + i, Right: -1})
		}
		for j := startR; j < endR; j++ {
			ops = append(ops, model.Op{Kind: model.OpInsert, Left: -1, Right: offset + j})
		}
	}
	if n == 0 || m == 0 {
		emitGap(n, m)
		return ops
	}

	// In a full matrix k = i*(m+1)+j. For an oversized middle with
	// few moves, store only the diagonals that an optimal path can visit.
	below, above, stride, shift := n, m, m+1, 0
	width := m + 1
	if !fitsTable(n, m) {
		var ok bool
		below, above, ok = matchBand(l, r)
		if !ok {
			emitGap(n, m)
			return ops
		}
		// Column j-i+below+1 leaves one zero sentinel on either side.
		// Moving down advances a physical row and shifts one column left.
		width = below + above + 3
		stride, shift = width-1, below+1
	}

	// Maximize exact matches first. Among equally long subsequences,
	// prefer the one leaving the most potential pairs between matches.
	// A mismatch earns one point, so even all mismatches together can't
	// outweigh one exact match. A diagonal always scores at least one,
	// so a zero outside the band can never win a skip.
	exact := int32(min(n, m) + 1)
	d := make([]int32, (n+1)*width)
	for i := n - 1; i >= 0; i-- {
		lo := max(0, i-below)
		for j := min(m-1, i+above); j >= lo; j-- {
			k := i*stride + j + shift
			if l[i] == r[j] {
				d[k] = d[k+stride+1] + exact
			} else {
				d[k] = max(d[k+stride], d[k+1], d[k+stride+1]+1)
			}
		}
	}

	// Break remaining ties by key, so swapping inputs skips the same
	// block. Only exact matches commit a pair at this stage.
	i, j := 0, 0
	for i < n && j < m {
		k := i*stride + j + shift
		switch {
		case l[i] == r[j]:
			emitGap(i, j)
			ops = append(ops, model.Op{Kind: model.OpKeep, Left: offset + i, Right: offset + j})
			i++
			j++
			startL, startR = i, j
		case d[k] == d[k+stride+1]+1:
			i++
			j++
		case d[k+stride] > d[k+1] || d[k+stride] == d[k+1] && l[i] < r[j]:
			i++
		default:
			j++
		}
	}
	emitGap(n, m)
	return ops
}

// modifyThreshold is the minimum word-overlap (Dice coefficient) for a
// delete+insert pair to be reported as a modification.
const modifyThreshold = 0.35

// alignBlocks aligns each replacement gap without crossing pairs.
// Both the left and right indexes must increase, so rejecting revisions
// can recover the original order as well as accepting the revised order.
func alignBlocks(left, right *model.Document, lKeys, rKeys []string) []model.Op {
	ops := lcsDiff(lKeys, rKeys)
	out := make([]model.Op, 0, len(ops))
	for len(ops) > 0 {
		if ops[0].Kind != model.OpDelete {
			out = append(out, ops[0])
			ops = ops[1:]
			continue
		}
		n := 0
		for n < len(ops) && ops[n].Kind == model.OpDelete {
			n++
		}
		end := n
		for end < len(ops) && ops[end].Kind == model.OpInsert {
			end++
		}
		// A replacement gap contains no common key. Use its first keys
		// to settle equal overlap scores independently of input order.
		preferInsert := n < end && rKeys[ops[n].Right] < lKeys[ops[0].Left]
		out = alignGap(out, left, right, ops[:n], ops[n:end], preferInsert)
		ops = ops[end:]
	}
	return reconsiderMoves(out, left, right)
}

// A single moved paragraph can be the only exact match in a run of
// edits. Pinning it strands the surrounding close matches on opposite
// sides. Retry only the unmatched gaps immediately around such a keep.
func reconsiderMoves(ops []model.Op, left, right *model.Document) []model.Op {
	unpaired := func(op model.Op) bool { return op.Left < 0 || op.Right < 0 }
	for i := 2; i+2 < len(ops); i++ {
		anchor := ops[i]
		if anchor.Kind != model.OpKeep || !unpaired(ops[i-1]) || !unpaired(ops[i+1]) {
			continue
		}
		start, end := i, i+1
		for start > 0 && unpaired(ops[start-1]) {
			start--
		}
		for end < len(ops) && unpaired(ops[end]) {
			end++
		}
		if i-start < 2 || end-i-1 < 2 {
			continue
		}
		var del, ins []model.Op
		for _, op := range ops[start:end] {
			if op.Left >= 0 {
				del = append(del, model.Op{Kind: model.OpDelete, Left: op.Left, Right: -1})
			}
			if op.Right >= 0 {
				ins = append(ins, model.Op{Kind: model.OpInsert, Left: -1, Right: op.Right})
			}
		}
		// Never displace table, field or content-control anchors.
		plain := func(b model.Block) bool {
			return b.Kind == model.BlockParagraph && b.Container == "" && len(b.Inline) == 0
		}
		if len(del) < 3 || len(ins) < 3 ||
			slices.ContainsFunc(del, func(op model.Op) bool { return !plain(left.Blocks[op.Left]) }) ||
			slices.ContainsFunc(ins, func(op model.Op) bool { return !plain(right.Blocks[op.Right]) }) {
			continue
		}
		preferInsert := anchor.Right-ins[0].Right < anchor.Left-del[0].Left
		candidate := alignGap(nil, left, right, del, ins, preferInsert)
		// Keep the exact pair unless both ends become a move and at
		// least two strong edits cross its former position.
		strong := 0
		for _, op := range candidate {
			if op.Kind != model.OpModify {
				continue
			}
			if op.Left == anchor.Left || op.Right == anchor.Right {
				strong = 0
				break
			}
			if op.Similarity >= 0.6 && (op.Left < anchor.Left) != (op.Right < anchor.Right) {
				strong++
			}
		}
		if strong >= 2 {
			ops = slices.Replace(ops, start, end, candidate...)
			i = start + len(candidate) - 1
		}
	}
	return ops
}

// Maximize total word overlap over order-preserving matches. Keep two
// score rows and one byte per cell for the path. Honor the same budget
// as lcsMiddle so its bulk fallback cannot trigger an unbounded pass.
func alignGap(out []model.Op, left, right *model.Document, del, ins []model.Op, preferInsert bool) []model.Op {
	n, m := len(del), len(ins)
	if n == 0 || m == 0 || !fitsTable(n, m) {
		return append(append(out, del...), ins...)
	}
	path := make([]byte, n*m)
	next, row := make([]float64, m+1), make([]float64, m+1)
	// Tokenize once per block. Rebuilding maps for every potential
	// pairing caused quadratic allocation on heavily rewritten documents.
	a, b := make([][]string, n), make([][]string, m)
	for i, op := range del {
		a[i] = sortedWords(left.Blocks[op.Left].Text)
	}
	for j, op := range ins {
		b[j] = sortedWords(right.Blocks[op.Right].Text)
	}
	// Amortize the index over large replacement gaps. The pairing
	// objective and the scores for structural anchors stay unchanged.
	var index *wordIndex
	if min(n, m) >= 48 {
		index = newWordIndex(b)
	}
	similarity := func(i, j int) float64 {
		if index != nil {
			return index.similarity(j, len(a[i])+len(b[j]))
		}
		return wordSimilarity(a[i], b[j])
	}
	for i := n - 1; i >= 0; i-- {
		if index != nil {
			index.prepare(a[i])
		}
		for j := m - 1; j >= 0; j-- {
			best, kind := next[j], model.OpDelete
			if row[j+1] > best || preferInsert && row[j+1] == best {
				best, kind = row[j+1], model.OpInsert
			}
			// Stable cell positions or unchanged inline definitions can
			// anchor a replacement even if every word changed.
			lb, rb := &left.Blocks[del[i].Left], &right.Blocks[ins[j].Right]
			score := 0.0
			switch {
			case lb.Kind != rb.Kind:
				// Tables and paragraphs never share an XML revision.
			case lb.Kind == model.BlockTable:
				if lb.Table.CanAlignRows(rb.Table) {
					score = 1 + similarity(i, j)
					if lb.Container != rb.Container {
						score--
					} else if lb.Container != "" {
						score++
					}
					if lb.Container == rb.Container && matchingRowCells(lb.Table, rb.Table) {
						score++
					}
				}
			default:
				score = similarity(i, j)
				if lb.Container != "" && lb.Container == rb.Container || len(lb.Inline) > 0 && model.SameInline(lb.Inline, rb.Inline) {
					score++
				}
			}
			if score >= modifyThreshold && score+next[j+1] >= best {
				best, kind = score+next[j+1], model.OpModify
			}
			row[j], path[i*m+j] = best, byte(kind)
		}
		next, row = row, next
	}

	// Defer insertions until the next pair so unpaired replacements
	// still list deletions first, including at the end of the document.
	i, j, pending := 0, 0, 0
	for i < n && j < m {
		switch model.OpKind(path[i*m+j]) {
		case model.OpDelete:
			out = append(out, del[i])
			i++
		case model.OpInsert:
			j++
		case model.OpModify:
			out = append(out, ins[pending:j]...)
			// The index only retains the last score row. Recompute the
			// selected pair's raw overlap without structural bonuses.
			out = append(out, model.Op{Kind: model.OpModify, Left: del[i].Left, Right: ins[j].Right, Similarity: wordSimilarity(a[i], b[j])})
			i++
			j++
			pending = j
		}
	}
	out = append(out, del[i:]...)
	return append(out, ins[pending:]...)
}

func sortedWords(text string) []string {
	words := strings.Fields(strings.ToLower(text))
	slices.Sort(words)
	return words
}

// wordSimilarity computes the Dice coefficient on sorted word multisets.
func wordSimilarity(a, b []string) float64 {
	common := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch strings.Compare(a[i], b[j]) {
		case -1:
			i++
		case 1:
			j++
		default:
			common++
			i++
			j++
		}
	}
	return dice(common, len(a)+len(b))
}

func dice(common, total int) float64 {
	if total == 0 {
		return 1
	}
	return 2 * float64(common) / float64(total)
}

func computeStats(cs *model.ChangeSet) {
	st := &cs.Stats
	st.LeftBlocks = len(cs.Left.Blocks)
	st.RightBlocks = len(cs.Right.Blocks)
	for _, op := range cs.Ops {
		st.Moves += len(op.MovedFrom)
		switch op.Kind {
		case model.OpKeep:
			st.Kept++
		case model.OpInsert:
			st.Inserted++
		case model.OpDelete:
			st.Deleted++
		case model.OpModify:
			st.Modified++
		}
	}
	// Dice coefficient for unchanged blocks. A matched block contributes
	// once on each side. Two empty documents are equivalent.
	st.Similarity = 1
	if total := st.LeftBlocks + st.RightBlocks; total > 0 {
		st.Similarity = 2 * float64(st.Kept) / float64(total)
	}
}
