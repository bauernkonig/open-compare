package diff

import (
	"testing"

	"github.com/bauernkonig/open-compare/internal/model"
)

func doc(paras ...string) *model.Document {
	d := &model.Document{Format: "docx"}
	for i, p := range paras {
		d.Blocks = append(d.Blocks, model.Block{
			Kind:      model.BlockParagraph,
			Text:      p,
			Runs:      []model.Run{{Text: p}},
			ElemIndex: i,
		})
	}
	return d
}

func TestLCSBasic(t *testing.T) {
	left := doc("the cat sat on the mat", "second", "third")
	right := doc("the cat sat on a mat", "second", "third")
	cs := Compare(left, right, TextStrategy{})

	if cs.Stats.Kept != 2 || cs.Stats.Modified != 1 {
		t.Fatalf("kept=%d modified=%d, want 2/1", cs.Stats.Kept, cs.Stats.Modified)
	}
}

func TestInsertDeletePairing(t *testing.T) {
	left := doc("one", "two", "three")
	right := doc("one", "TWO revised slightly", "three", "four")
	cs := Compare(left, right, TextStrategy{})

	if cs.Stats.Modified != 1 {
		t.Fatalf("expected 1 modification, got %+v", cs.Stats)
	}
	if cs.Stats.Inserted != 1 {
		t.Fatalf("expected 1 insertion, got %+v", cs.Stats)
	}
}

func TestDissimilarPairStaysSeparate(t *testing.T) {
	left := doc("alpha beta gamma")
	right := doc("completely different sentence entirely")
	cs := Compare(left, right, TextStrategy{})

	if cs.Stats.Modified != 0 {
		t.Fatalf("dissimilar blocks should not pair, got %+v", cs.Stats)
	}
	if cs.Stats.Deleted != 1 || cs.Stats.Inserted != 1 {
		t.Fatalf("expected 1 delete + 1 insert, got %+v", cs.Stats)
	}
}

func TestUnpairedReplacementsDeleteFirst(t *testing.T) {
	// Both skips have equal scores before and after the middle edit.
	// The redline renderer expects deletions before insertions.
	left := doc("zulu", "pay ten dollars", "last")
	right := doc("alpha", "pay five dollars", "end")
	for _, inputs := range [][2]*model.Document{{left, right}, {right, left}} {
		ops := Compare(inputs[0], inputs[1], StructuralStrategy{}).Ops
		want := []model.OpKind{model.OpDelete, model.OpInsert, model.OpModify, model.OpDelete, model.OpInsert}
		if len(ops) != len(want) {
			t.Fatalf("got %+v, want %v", ops, want)
		}
		for i, kind := range want {
			if ops[i].Kind != kind {
				t.Fatalf("got %+v, want %v", ops, want)
			}
		}
	}
}

func TestStructuralDetectsFormatChange(t *testing.T) {
	mk := func(bold bool) *model.Document {
		r := model.Run{Text: "Title", Bold: bold}
		return &model.Document{Format: "docx", Blocks: []model.Block{
			{Kind: model.BlockParagraph, Text: "Title", Runs: []model.Run{r}},
		}}
	}
	cs := Compare(mk(false), mk(true), StructuralStrategy{})
	if cs.Stats.Modified != 1 {
		t.Fatalf("structural engine should catch bold-only change, got %+v", cs.Stats)
	}

	cs = Compare(mk(false), mk(true), TextStrategy{})
	if cs.Stats.Kept != 1 {
		t.Fatalf("text engine should ignore formatting, got %+v", cs.Stats)
	}
}

func TestReverseComparisonPreservesPairs(t *testing.T) {
	// A moved definition competes with a stationary one for the only
	// exact match. Keeping the moved one strands both nearby edits.
	original := doc("DTC", "notice within ten days", "Effective Date", "escrow amount")
	revised := doc("notice within five days", "Effective Date", "escrow amount", "DTC")
	revised.Blocks[2].Runs[0].Bold = true
	for _, tc := range []struct {
		name                   string
		left, right            *model.Document
		wantKept, wantModified int
	}{
		{"moved definition", original, revised, 1, 2},
		{"equal length alternatives", doc("A", "B"), doc("B", "A"), 1, 0},
		{"crossed modifications", doc("price ten", "term May"), doc("term June", "price five"), 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forward := Compare(tc.left, tc.right, StructuralStrategy{})
			reverse := Compare(tc.right, tc.left, StructuralStrategy{})
			f, r := forward.Stats, reverse.Stats
			if f.Kept != tc.wantKept || f.Modified != tc.wantModified || f.Modified != r.Modified ||
				f.Kept != r.Kept || f.Deleted != r.Inserted || f.Inserted != r.Deleted {
				t.Fatalf("forward %+v, reverse %+v, want %d kept and %d modified each", f, r, tc.wantKept, tc.wantModified)
			}
			// Independent insertions and deletions can be listed in either
			// order. Every two-sided match must identify the same blocks.
			pairs := make(map[[2]int]model.OpKind)
			for _, op := range forward.Ops {
				if op.Left >= 0 && op.Right >= 0 {
					pairs[[2]int{op.Left, op.Right}] = op.Kind
				}
			}
			for _, op := range reverse.Ops {
				if op.Left >= 0 && op.Right >= 0 {
					if kind, ok := pairs[[2]int{op.Right, op.Left}]; !ok || kind != op.Kind {
						t.Fatalf("reverse pair %+v missing from forward pairs %v", op, pairs)
					}
				}
			}
		})
	}
}

func TestMoveAcrossEditedParagraphs(t *testing.T) {
	a := doc("deliver cash today", "give notice today", "send documents today", "moved clause")
	b := doc("new requirement", "moved clause", "deliver cash tomorrow", "give notice tomorrow", "send documents tomorrow")
	for _, strategy := range Strategies() {
		for _, reverse := range []bool{false, true} {
			l, r := a, b
			if reverse {
				l, r = r, l
			}
			cs := Compare(l, r, strategy)
			if cs.Stats.Modified != 3 || cs.Stats.Kept != 0 {
				t.Fatalf("%s reverse=%t: %+v", strategy.Name(), reverse, cs.Ops)
			}
			for _, op := range cs.Ops {
				if op.Kind == model.OpModify && ((!reverse && op.Right != op.Left+2) || (reverse && op.Left != op.Right+2)) {
					t.Fatalf("incorrect pairing %+v", op)
				}
			}
		}
	}
	// A real stationary clause between unrelated edits must remain a keep.
	l := doc("a red rose", "a white rose", "terms")
	r := doc("terms", "a blue car", "a white car")
	if cs := Compare(l, r, TextStrategy{}); cs.Stats.Kept != 1 {
		t.Fatalf("lost stationary clause: %+v", cs.Ops)
	}
}

func TestPrefixSuffixTrim(t *testing.T) {
	// Large identical prefix/suffix around a small change.
	var l, r []string
	for i := 0; i < 500; i++ {
		l = append(l, "line")
		r = append(r, "line")
	}
	l[250] = "line changed today"
	r[250] = "line modified today"
	cs := Compare(doc(l...), doc(r...), TextStrategy{})
	if cs.Stats.Kept != 499 || cs.Stats.Modified != 1 {
		t.Fatalf("got %+v", cs.Stats)
	}
}

func TestIdenticalDocs(t *testing.T) {
	d := doc("x", "y", "z")
	cs := Compare(d, d, TextStrategy{})
	if cs.Stats.Deleted != 0 || cs.Stats.Inserted != 0 || cs.Stats.Modified != 0 {
		t.Fatalf("identical docs must produce no changes, got %+v", cs.Stats)
	}
	if cs.Stats.Similarity != 1 {
		t.Fatalf("similarity = %v, want 1", cs.Stats.Similarity)
	}
}

func TestCrossFormatDowngradesToText(t *testing.T) {
	// Same text, different formats, formatting-bearing runs: the
	// structural strategy must not fail to match them.
	left := &model.Document{Format: "docx", Blocks: []model.Block{
		{Kind: model.BlockParagraph, Text: "Hello world", Runs: []model.Run{
			{Text: "Hello world", Font: "Times New Roman", Size: "24"},
		}},
	}}
	right := &model.Document{Format: "pdf", Blocks: []model.Block{
		{Kind: model.BlockParagraph, Text: "Hello world", Runs: []model.Run{
			{Text: "Hello world"},
		}},
	}}
	cs := Compare(left, right, StructuralStrategy{})
	if cs.Stats.Kept != 1 {
		t.Fatalf("cross-format compare should match on text, got %+v", cs.Stats)
	}
}

func TestWordSimilarity(t *testing.T) {
	score := func(a, b string) float64 {
		return wordSimilarity(sortedWords(a), sortedWords(b))
	}
	if s := score("the cat sat", "the cat sat"); s != 1 {
		t.Fatalf("identical = %v", s)
	}
	if s := score("the cat sat", "dog ran"); s != 0 {
		t.Fatalf("disjoint = %v", s)
	}
	if s := score("fee FEE fee", "Fee fee due"); s != 2.0/3.0 {
		t.Fatalf("multiset score = %v", s)
	}
}

func BenchmarkRewrittenClauses(b *testing.B) {
	a, z := make([]string, 500), make([]string, 500)
	for i := range a {
		a[i] = "Buyer will pay the outstanding amount in thirty days."
		z[i] = "Buyer shall pay the outstanding amount in sixty days."
	}
	left, right := doc(a...), doc(z...)
	b.ReportAllocs()
	for b.Loop() {
		if cs := Compare(left, right, TextStrategy{}); cs.Stats.Modified != len(a) {
			b.Fatal(cs.Stats)
		}
	}
}

// Applying the edit script in either direction must visit every block
// exactly once, in order. Only the missing side may have index -1.
func TestEditScriptOrder(t *testing.T) {
	large := make([]string, 5001)
	for i := range large {
		large[i] = "different"
	}
	for _, tc := range []struct {
		name        string
		left, right *model.Document
	}{
		{"insert only", doc(), doc("a", "b")},
		{"delete only", doc("a", "b"), doc()},
		{"modify then delete", doc("buyer pays ten dollars", "seller ships goods"), doc("buyer pays twenty dollars")},
		{"crossed edits", doc("buyer pays ten dollars", "seller ships goods"), doc("seller ships apples", "buyer pays twenty dollars")},
		{"middle insertion", doc("one", "two"), doc("one", "new", "two")},
		{"oversize middle", doc(large...), doc(make([]string, 5000)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cs := Compare(tc.left, tc.right, TextStrategy{})
			checkEditScriptOrder(t, cs)
		})
	}
}

func checkEditScriptOrder(t *testing.T, cs *model.ChangeSet) {
	t.Helper()
	l, r := 0, 0
	for _, op := range cs.Ops {
		wantL, wantR := l, r
		if op.Kind == model.OpInsert {
			wantL = -1
		} else {
			l++
		}
		if op.Kind == model.OpDelete {
			wantR = -1
		} else {
			r++
		}
		if op.Left != wantL || op.Right != wantR {
			t.Fatalf("op %+v, want indexes (%d,%d)", op, wantL, wantR)
		}
	}
	if l != len(cs.Left.Blocks) || r != len(cs.Right.Blocks) {
		t.Fatalf("visited %d/%d blocks", l, r)
	}
}

func TestUnchangedBlockShare(t *testing.T) {
	for _, tc := range []struct {
		left, right *model.Document
		want        float64
	}{
		{doc(), doc(), 1},
		{doc("one"), doc(), 0},
		{doc("one"), doc("one", "two"), 2.0 / 3.0},
		{doc("one", "ten dollars due"), doc("one", "twenty dollars due"), 0.5},
		{doc("ten dollars due"), doc("twenty dollars due"), 0},
	} {
		for _, pair := range [][2]*model.Document{{tc.left, tc.right}, {tc.right, tc.left}} {
			if got := Compare(pair[0], pair[1], TextStrategy{}).Stats.Similarity; got != tc.want {
				t.Errorf("unchanged block share = %v, want %v", got, tc.want)
			}
		}
	}
}
