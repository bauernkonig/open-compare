package diff

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/bauernkonig/open-compare/internal/model"
)

func clauses(n, stride int) (*model.Document, *model.Document) {
	a, b := make([]string, n), make([]string, n)
	for i := range a {
		a[i] = fmt.Sprintf("Clause %05d requires payment in thirty days.", i)
		b[i] = a[i]
		if i == 0 || i == n-1 || stride > 0 && i%stride == 0 {
			b[i] = fmt.Sprintf("Clause %05d requires payment in sixty days.", i)
		}
	}
	return doc(a...), doc(b...)
}

// Editing the ends prevents prefix/suffix trimming. A 5,000 x 5,000
// middle plus its sentinel row and column exceeds maxDPCells.
func TestSparseChangesAtMatrixLimit(t *testing.T) {
	for _, n := range []int{4999, 5000, 5001, 10000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a, b := clauses(n, 0)
			for _, strategy := range Strategies() {
				for _, pair := range [][2]*model.Document{{a, b}, {b, a}} {
					cs := Compare(pair[0], pair[1], strategy)
					if cs.Stats.Kept != n-2 || cs.Stats.Modified != 2 || len(cs.Ops) != n {
						t.Fatalf("%s: %+v", strategy.Name(), cs.Stats)
					}
					for i, op := range cs.Ops {
						want := model.OpKeep
						if i == 0 || i == n-1 {
							want = model.OpModify
						}
						if op.Left != i || op.Right != i || op.Kind != want {
							t.Fatalf("%s: block %d: %+v, want %v", strategy.Name(), i, op, want)
						}
					}
				}
			}
		})
	}
}

func BenchmarkClauseAlignment(b *testing.B) {
	for _, tc := range []struct {
		name      string
		n, stride int
	}{{"Ends4999", 4999, 0}, {"Ends5000", 5000, 0}, {"Scattered", 2000, 25}, {"Rewrite", 2000, 1}} {
		b.Run(tc.name, func(b *testing.B) {
			left, right := clauses(tc.n, tc.stride)
			b.ReportAllocs()
			for b.Loop() {
				Compare(left, right, StructuralStrategy{})
			}
		})
	}
}

func TestOrderedMiddlesMatchMatrix(t *testing.T) {
	// Exhaust all sequences up to four blocks long, including ties,
	// duplicates, unequal counts and late conflicts after a kept prefix.
	sequences := [][]string{nil}
	for i := 0; i < 4; i++ {
		var next [][]string
		for _, s := range sequences {
			if len(s) == i {
				for _, k := range []string{"", "a", "b"} {
					next = append(next, append(slices.Clone(s), k))
				}
			}
		}
		sequences = append(sequences, next...)
	}
	prefix := []model.Op{{Kind: model.OpKeep, Left: 0, Right: 0}}
	for _, l := range sequences {
		for _, r := range sequences {
			got, ok := appendOrdered(prefix, l, r, 1)
			want := prefix
			if ok {
				want = append(slices.Clone(prefix), lcsMiddle(l, r, 1)...)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("left %q right %q aligned %t: got %v, want %v", l, r, ok, got, want)
			}
		}
	}
}

func TestLargeRepeatedAndShiftedParagraphs(t *testing.T) {
	const n = 5100
	a := make([]string, n)
	for i := range a {
		a[i] = "payment within thirty days"
	}
	b := slices.Clone(a)
	b[0], b[n-1] = "payment within sixty days", "payment within ten days"
	if cs := Compare(doc(a...), doc(b...), TextStrategy{}); cs.Stats.Modified != 2 || cs.Stats.Kept != n-2 {
		t.Fatal(cs.Stats)
	}
	// Shift all unchanged blocks, including the repeated paragraphs.
	a[0], a[n-1] = "start payment within thirty days", "end payment within thirty days"
	b = slices.Insert(b, 100, "additional requirement")
	for _, pair := range [][2][]string{{a, b}, {b, a}} {
		cs := Compare(doc(pair[0]...), doc(pair[1]...), TextStrategy{})
		if cs.Stats.Modified != 2 || cs.Stats.Kept != n-2 || cs.Stats.Inserted+cs.Stats.Deleted != 1 {
			t.Fatal(cs.Stats)
		}
		for i, op := range cs.Ops {
			l, r := i, i
			if i == 100 {
				l = -1
			} else if i > 100 {
				l--
			}
			if len(pair[0]) > n {
				l, r = r, l
			}
			if op.Left != l || op.Right != r {
				t.Fatalf("index %d: %+v, want %d/%d", i, op, l, r)
			}
		}
	}
}

func TestLargeMiddleWithMoves(t *testing.T) {
	a, b := clauses(5000, 0)
	b.Blocks[0], b.Blocks[4999] = a.Blocks[4999], a.Blocks[0]
	for _, pair := range [][2]*model.Document{{a, b}, {b, a}} {
		cs := Compare(pair[0], pair[1], StructuralStrategy{})
		if cs.Stats.Kept != 4998 || cs.Stats.Modified != 2 {
			t.Fatal(cs.Stats)
		}
		for i, op := range cs.Ops {
			if op.Left != i || op.Right != i {
				t.Fatal(i, op)
			}
		}
	}
}

func TestOversizedBandMatchesFullMatrix(t *testing.T) {
	// Pad the two short inputs with a shared tail disjoint from all
	// other keys. Call lcsMiddle directly so the tail forces a narrow
	// matrix without changing which pairs win in the original input.
	tail := make([]string, 5000)
	for i := range tail {
		tail[i] = "tail"
	}
	rng := rand.New(rand.NewSource(842))
	sample := func() []string {
		side := make([]string, 3+rng.Intn(10))
		for i := range side {
			side[i] = []string{"one", "two", "three"}[rng.Intn(3)]
		}
		return side
	}
	for range 60 {
		l, r := sample(), sample()
		want := lcsMiddle(l, r, 3)
		got := lcsMiddle(append(l, tail...), append(r, tail...), 3)
		if len(got) != len(want)+len(tail) || !reflect.DeepEqual(got[:len(want)], want) {
			t.Fatalf("different pairing for %v vs %v", l, r)
		}
	}
	// A dense rewrite must still respect the memory cap.
	if _, _, ok := matchBand(tail, make([]string, len(tail))); ok {
		t.Fatal("over-budget alignment accepted")
	}
}
