package diff

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/bauernkonig/open-compare/internal/model"
)

func TestIndexedSimilarityMatchesSortedWords(t *testing.T) {
	r := rand.New(rand.NewSource(970))
	for _, base := range []string{"", "fee FEE", "Terms"} {
		blocks := [][]string{sortedWords(base)}
		for range 80 {
			words := base
			for n := r.Intn(20); n > 0; n-- {
				words += " " + []string{"fee", "FEE", "and", "Échéance", "terms", "5.00"}[r.Intn(6)]
			}
			blocks = append(blocks, sortedWords(words))
		}
		idx := newWordIndex(blocks)
		for _, a := range blocks {
			idx.prepare(a)
			for j, b := range blocks {
				if got, want := idx.similarity(j, len(a)+len(b)), wordSimilarity(a, b); got != want {
					t.Fatalf("%q / %q: indexed %v, want %v", a, b, got, want)
				}
			}
		}
	}
}

func TestIndexedGapPairsAndReportedScores(t *testing.T) {
	// Distinctive words keep the correct 1:1 pairing strongest. Vary
	// each row's similarity so traceback cannot reuse the last row.
	const n = 80
	a, b := make([]string, n), make([]string, n)
	for i := range a {
		key := fmt.Sprintf("clause%d ", i)
		a[i] = key + key + "fee due"
		b[i] = key + key + "fee paid"
		if i%2 == 0 {
			b[i] += " now"
		}
	}
	b = slices.Insert(b, 30, "unrelated insertion")
	for _, pair := range [][2][]string{{a, b}, {b, a}} {
		cs := Compare(doc(pair[0]...), doc(pair[1]...), StructuralStrategy{})
		if cs.Stats.Modified != n || len(cs.Ops) != n+1 {
			t.Fatal(cs.Stats)
		}
		for i, op := range cs.Ops {
			if i == 30 {
				if op.Kind != model.OpInsert && op.Kind != model.OpDelete {
					t.Fatal(op)
				}
				continue
			}
			if op.Kind != model.OpModify {
				t.Fatal(op)
			}
			x, y := sortedWords(pair[0][op.Left]), sortedWords(pair[1][op.Right])
			if op.Similarity != wordSimilarity(x, y) || op.Similarity < 0.65 {
				t.Fatalf("pair %d: %+v", i, op)
			}
		}
	}
}
