package diff

import (
	"math"

	"github.com/bauernkonig/open-compare/internal/model"
)

// appendOrdered commits only matches that the full LCS would select.
// On a conflict, discard the entire tentative middle (including any
// earlier matches) so the fallback can resolve moves and duplicate keys.
func appendOrdered(prefix []model.Op, left, right []string, offset int) ([]model.Op, bool) {
	diagonal := len(left) == len(right) && disjointEdits(left, right)
	var shared map[string]bool
	if !diagonal {
		// Index the smaller side. Only keys occurring on both sides can
		// participate in the LCS. If their sequences match exactly, every
		// occurrence is required, even when boilerplate repeats.
		a, b := left, right
		if len(a) > len(b) {
			a, b = b, a
		}
		shared = make(map[string]bool, len(a))
		for _, key := range a {
			shared[key] = false
		}
		for _, key := range b {
			if _, ok := shared[key]; ok {
				shared[key] = true
			}
		}
	}

	ops := prefix
	i, j := 0, 0
	for i < len(left) || j < len(right) {
		// Keep the same gap order as lcsMiddle: all deletions, then
		// all insertions, so alignGap can score the entire replacement.
		startL, startR := i, j
		if diagonal {
			for i < len(left) && left[i] != right[i] {
				i++
			}
			j = i
		} else {
			for i < len(left) && !shared[left[i]] {
				i++
			}
			for j < len(right) && !shared[right[j]] {
				j++
			}
		}
		for k := startL; k < i; k++ {
			ops = append(ops, model.Op{Kind: model.OpDelete, Left: offset + k, Right: -1})
		}
		for k := startR; k < j; k++ {
			ops = append(ops, model.Op{Kind: model.OpInsert, Left: -1, Right: offset + k})
		}
		if i == len(left) && j == len(right) {
			break
		}
		if i == len(left) || j == len(right) || left[i] != right[j] {
			return prefix, false
		}
		ops = append(ops, model.Op{Kind: model.OpKeep, Left: offset + i, Right: offset + j})
		i++
		j++
	}
	return ops, true
}

// With equal lengths, remove positional matches from both multisets.
// If the remainders are disjoint, the diagonal attains the multiset
// upper bound on exact matches and pairs every remaining position.
// It therefore wins both objectives of lcsMiddle, even if a repeated
// paragraph was edited in just one of its occurrences.
func disjointEdits(left, right []string) bool {
	removed := make(map[string]bool)
	for i, key := range left {
		if key != right[i] {
			removed[key] = true
		}
	}
	for i, key := range right {
		if key != left[i] && removed[key] {
			return false
		}
	}
	return true
}

// Either positional alignment (from the start or end) gives a feasible
// common subsequence. If it keeps k blocks, an optimal alignment cannot
// skip more than n-k on the left or m-k on the right. These limits
// preserve every optimal path, including ties around moves or duplicates.
func matchBand(left, right []string) (below, above int, ok bool) {
	n, m := len(left), len(right)
	short, long := min(n, m), max(n, m)
	// The full table limit normally bounds the score too. A narrow
	// matrix can be taller, so check the largest possible int32 score.
	if long >= maxDPCells || short > math.MaxInt32/(short+1) {
		return 0, 0, false
	}
	front, back := 0, 0
	for i := range short {
		if left[i] == right[i] {
			front++
		}
		if left[n-1-i] == right[m-1-i] {
			back++
		}
	}
	kept := max(front, back)
	below, above = n-kept, m-kept
	// Include the main diagonal and two sentinel columns. Test the
	// longer dimension so the budget decision is symmetric on reversal.
	return below, above, fitsTable(long, below+above+2)
}
