package diff

import "iter"

// Each posting records one revised block containing a word. Keep its
// multiplicity so that repeated words contribute min(left, right) matches.
type posting struct {
	column, count int
}

type wordIndex struct {
	byWord    map[string][]posting
	common    []int // intersections for one original block against all revised blocks
	universal int   // matches common to every column
}

func wordCounts(sorted []string) iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		for len(sorted) > 0 {
			n := 1
			for n < len(sorted) && sorted[n] == sorted[0] {
				n++
			}
			if !yield(sorted[0], n) {
				return
			}
			sorted = sorted[n:]
		}
	}
}

func newWordIndex(blocks [][]string) *wordIndex {
	idx := &wordIndex{byWord: make(map[string][]posting), common: make([]int, len(blocks))}
	for j, words := range blocks {
		for word, count := range wordCounts(words) {
			idx.byWord[word] = append(idx.byWord[word], posting{j, count})
		}
	}
	return idx
}

func (idx *wordIndex) prepare(words []string) {
	clear(idx.common)
	idx.universal = 0
	for word, count := range wordCounts(words) {
		posts := idx.byWord[word]
		// A single occurrence of a ubiquitous word adds exactly one
		// to each score, regardless of the individual column counts.
		if count == 1 && len(posts) == len(idx.common) {
			idx.universal++
			continue
		}
		for _, p := range posts {
			idx.common[p.column] += min(count, p.count)
		}
	}
}

func (idx *wordIndex) similarity(j, total int) float64 {
	return dice(idx.common[j]+idx.universal, total)
}
