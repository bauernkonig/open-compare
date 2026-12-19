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
	if s := wordSimilarity("the cat sat", "the cat sat"); s != 1 {
		t.Fatalf("identical = %v", s)
	}
	if s := wordSimilarity("the cat sat", "dog ran"); s != 0 {
		t.Fatalf("disjoint = %v", s)
	}
}
