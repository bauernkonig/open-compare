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
	"sort"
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

func (TextStrategy) Key(b model.Block) string {
	return normalizeText(b.Text)
}

// StructuralStrategy compares blocks by text plus formatting.
type StructuralStrategy struct{}

func (StructuralStrategy) Name() string { return "structural" }

func (StructuralStrategy) Key(b model.Block) string {
	var sb strings.Builder
	sb.WriteString(normalizeText(b.Text))
	sb.WriteString("::")
	sb.WriteString(b.Style)
	for _, r := range b.Runs {
		sb.WriteString(r.Signature())
		sb.WriteByte('\n')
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
	lKeys := keys(left, strategy)
	rKeys := keys(right, strategy)

	ops := lcsDiff(lKeys, rKeys)
	ops = pairModifications(left, right, ops)

	cs := &model.ChangeSet{Left: left, Right: right, Ops: ops}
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
// Common prefix and suffix are stripped first (this alone resolves most
// of a real document), then a classic O(n*m) LCS dynamic program runs
// on the remaining middle. If the middle is too large for the DP table
// we fall back to marking everything as delete+insert, which keeps
// memory bounded on pathological inputs.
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

	ops = append(ops, lcsMiddle(lm, rm, p)...)

	for i := 0; i < s; i++ {
		li := len(l) - s + i
		ri := len(r) - s + i
		ops = append(ops, model.Op{Kind: model.OpKeep, Left: li, Right: ri})
	}
	return ops
}

// maxDPCells bounds the LCS dynamic programming table. Beyond this we
// degrade to bulk delete+insert instead of risking hundreds of MB.
const maxDPCells = 25_000_000

func lcsMiddle(l, r []string, offset int) []model.Op {
	n, m := len(l), len(r)
	if n == 0 && m == 0 {
		return nil
	}

	if n*m > maxDPCells {
		ops := make([]model.Op, 0, n+m)
		for i := 0; i < n; i++ {
			ops = append(ops, model.Op{Kind: model.OpDelete, Left: offset + i})
		}
		for j := 0; j < m; j++ {
			ops = append(ops, model.Op{Kind: model.OpInsert, Right: offset + j})
		}
		return ops
	}

	// LCS length table.
	d := make([][]int32, n+1)
	for i := range d {
		d[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if l[i] == r[j] {
				d[i][j] = d[i+1][j+1] + 1
			} else if d[i+1][j] >= d[i][j+1] {
				d[i][j] = d[i+1][j]
			} else {
				d[i][j] = d[i][j+1]
			}
		}
	}

	// Backtrack to build the edit script.
	ops := make([]model.Op, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case l[i] == r[j]:
			ops = append(ops, model.Op{Kind: model.OpKeep, Left: offset + i, Right: offset + j})
			i++
			j++
		case d[i+1][j] >= d[i][j+1]:
			ops = append(ops, model.Op{Kind: model.OpDelete, Left: offset + i})
			i++
		default:
			ops = append(ops, model.Op{Kind: model.OpInsert, Right: offset + j})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, model.Op{Kind: model.OpDelete, Left: offset + i})
	}
	for ; j < m; j++ {
		ops = append(ops, model.Op{Kind: model.OpInsert, Right: offset + j})
	}
	return ops
}

// modifyThreshold is the minimum word-overlap (Dice coefficient) for a
// delete+insert pair to be reported as a modification.
const modifyThreshold = 0.35

// pairModifications walks the op list and collapses delete+insert
// pairs into modify ops when the paired blocks share enough
// vocabulary. Matching within a delete/insert run is greedy
// best-similarity-first (not positional), so paragraphs that shifted
// position still pair correctly. Matched pairs are emitted at their
// delete's position; unmatched inserts follow, in order.
func pairModifications(left, right *model.Document, ops []model.Op) []model.Op {
	out := make([]model.Op, 0, len(ops))
	i := 0
	for i < len(ops) {
		if ops[i].Kind != model.OpDelete {
			out = append(out, ops[i])
			i++
			continue
		}

		// Collect the run of deletes followed by inserts.
		ii := i
		for ii < len(ops) && ops[ii].Kind == model.OpDelete {
			ii++
		}
		for ii < len(ops) && ops[ii].Kind == model.OpInsert {
			ii++
		}
		run := ops[i:ii]
		nDel := 0
		for _, o := range run {
			if o.Kind == model.OpDelete {
				nDel++
			}
		}
		deletes, inserts := run[:nDel], run[nDel:]

		// Greedy best-similarity matching.
		type match struct {
			di, ii int
			sim    float64
		}
		var cands []match
		for di := range deletes {
			for ii2 := range inserts {
				sim := wordSimilarity(left.Blocks[deletes[di].Left].Text,
					right.Blocks[inserts[ii2].Right].Text)
				if sim >= modifyThreshold {
					cands = append(cands, match{di, ii2, sim})
				}
			}
		}
		sort.Slice(cands, func(a, b int) bool { return cands[a].sim > cands[b].sim })

		usedD := make([]bool, len(deletes))
		usedI := make([]bool, len(inserts))
		modifyOf := make([]int, len(deletes)) // insert index matched to delete, -1 if none
		sims := make([]float64, len(deletes))
		for k := range modifyOf {
			modifyOf[k] = -1
		}
		for _, c := range cands {
			if usedD[c.di] || usedI[c.ii] {
				continue
			}
			usedD[c.di], usedI[c.ii] = true, true
			modifyOf[c.di] = c.ii
			sims[c.di] = c.sim
		}
		// Emit in right-document order so the redline, once accepted,
		// reproduces the right document. Pure deletes have no right
		// position and sort to the front of the run.
		type emitOp struct {
			op       model.Op
			byRight  int // insert/modify position; deletes sort first
			hasRight bool
		}
		var emits []emitOp
		for di := range deletes {
			if modifyOf[di] >= 0 {
				emits = append(emits, emitOp{
					op: model.Op{
						Kind:       model.OpModify,
						Left:       deletes[di].Left,
						Right:      inserts[modifyOf[di]].Right,
						Similarity: sims[di],
					},
					byRight:  inserts[modifyOf[di]].Right,
					hasRight: true,
				})
			} else {
				emits = append(emits, emitOp{op: deletes[di]})
			}
		}
		for ii2 := range inserts {
			if !usedI[ii2] {
				emits = append(emits, emitOp{op: inserts[ii2], byRight: inserts[ii2].Right, hasRight: true})
			}
		}
		sort.SliceStable(emits, func(a, b int) bool {
			if emits[a].hasRight != emits[b].hasRight {
				return emits[b].hasRight
			}
			if !emits[a].hasRight {
				return false // keep deletes in their original order
			}
			return emits[a].byRight < emits[b].byRight
		})
		for _, e := range emits {
			out = append(out, e.op)
		}
		i = ii
	}
	return out
}

// wordSimilarity computes the Dice coefficient on word multisets:
// 2*|common words| / (|words a| + |words b|).
func wordSimilarity(a, b string) float64 {
	aw := strings.Fields(strings.ToLower(a))
	bw := strings.Fields(strings.ToLower(b))
	if len(aw) == 0 && len(bw) == 0 {
		return 1
	}
	if len(aw) == 0 || len(bw) == 0 {
		return 0
	}

	countA := make(map[string]int, len(aw))
	for _, w := range aw {
		countA[w]++
	}
	common := 0
	for _, w := range bw {
		if countA[w] > 0 {
			countA[w]--
			common++
		}
	}
	return 2 * float64(common) / float64(len(aw)+len(bw))
}

func computeStats(cs *model.ChangeSet) {
	st := &cs.Stats
	st.LeftBlocks = len(cs.Left.Blocks)
	st.RightBlocks = len(cs.Right.Blocks)
	for _, op := range cs.Ops {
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
	if st.LeftBlocks > 0 {
		st.Similarity = float64(st.LeftBlocks-st.Deleted) / float64(st.LeftBlocks)
		if st.Similarity < 0 {
			st.Similarity = 0
		}
	}
}
