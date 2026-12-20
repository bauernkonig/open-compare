package render

import (
	"archive/zip"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
)

// reconstructLeft joins keep+del segments; reconstructRight joins
// keep+ins. Both must reproduce the source paragraph text exactly.
func reconstruct(spans []span, left bool) string {
	var b strings.Builder
	for _, sp := range spans {
		if left && sp.kind == spanIns {
			continue
		}
		if !left && sp.kind == spanDel {
			continue
		}
		for _, r := range sp.runs {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

func spanText(spans []span, kind spanKind) string {
	var b strings.Builder
	for _, sp := range spans {
		if sp.kind != kind {
			continue
		}
		for _, r := range sp.runs {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

func TestCharSpansIntraRunWordChange(t *testing.T) {
	spans, ok := charSpans(
		[]model.Run{{Text: "January 1, 2025"}},
		[]model.Run{{Text: "February 1, 2025"}},
	)
	if !ok {
		t.Fatal("charSpans reported oversize DP for short paragraph")
	}
	if got := reconstruct(spans, true); got != "January 1, 2025" {
		t.Errorf("left reconstruction = %q", got)
	}
	if got := reconstruct(spans, false); got != "February 1, 2025" {
		t.Errorf("right reconstruction = %q", got)
	}
	if spanText(spans, spanKeep) == "" {
		t.Fatal("expected some kept characters, not whole-run del+ins")
	}
	if len(spanText(spans, spanDel)) >= len("January 1, 2025") ||
		len(spanText(spans, spanIns)) >= len("February 1, 2025") {
		t.Errorf("del=%q ins=%q: should be intra-run, not whole run",
			spanText(spans, spanDel), spanText(spans, spanIns))
	}
	// Common suffix must survive as kept text.
	if !strings.Contains(spanText(spans, spanKeep), " 1, 2025") {
		t.Errorf("kept text %q missing common suffix", spanText(spans, spanKeep))
	}
}

func TestCharSpansInsertionOnly(t *testing.T) {
	spans, ok := charSpans(
		[]model.Run{{Text: "Two Hundred Dollars"}},
		[]model.Run{{Text: "Two Hundred Fifty Dollars"}},
	)
	if !ok {
		t.Fatal("charSpans reported oversize DP")
	}
	if got := spanText(spans, spanIns); got != "Fifty " {
		t.Errorf("ins = %q, want %q", got, "Fifty ")
	}
	if got := spanText(spans, spanDel); got != "" {
		t.Errorf("del = %q, want empty", got)
	}
	if got := reconstruct(spans, false); got != "Two Hundred Fifty Dollars" {
		t.Errorf("right reconstruction = %q", got)
	}
}

func TestCharSpansPreservesRunFormatting(t *testing.T) {
	left := []model.Run{
		{Text: "The "},
		{Text: "cat", Bold: true},
		{Text: " sat."},
	}
	right := []model.Run{
		{Text: "The "},
		{Text: "dog", Bold: true},
		{Text: " sat."},
	}
	spans, ok := charSpans(left, right)
	if !ok {
		t.Fatal("charSpans reported oversize DP")
	}
	for _, sp := range spans {
		for _, r := range sp.runs {
			switch sp.kind {
			case spanDel, spanIns:
				if !r.Bold {
					t.Errorf("%v run %q lost bold formatting", sp.kind, r.Text)
				}
			case spanKeep:
				if r.Bold {
					t.Errorf("keep run %q should be plain", r.Text)
				}
			}
		}
	}
	if got := spanText(spans, spanDel); got != "cat" {
		t.Errorf("del = %q, want %q", got, "cat")
	}
	if got := spanText(spans, spanIns); got != "dog" {
		t.Errorf("ins = %q, want %q", got, "dog")
	}
	if got := reconstruct(spans, true); got != "The cat sat." {
		t.Errorf("left reconstruction = %q", got)
	}
	if got := reconstruct(spans, false); got != "The dog sat." {
		t.Errorf("right reconstruction = %q", got)
	}
}

func TestCharSpansFormatOnlyChangeIsNotKept(t *testing.T) {
	spans, ok := charSpans(
		[]model.Run{{Text: "Title"}},
		[]model.Run{{Text: "Title", Bold: true}},
	)
	if !ok {
		t.Fatal("charSpans reported oversize DP")
	}
	if got := spanText(spans, spanKeep); got != "" {
		t.Errorf("format-only change produced keep %q", got)
	}
	if spanText(spans, spanDel) != "Title" || spanText(spans, spanIns) != "Title" {
		t.Errorf("del=%q ins=%q, want del+ins of full text",
			spanText(spans, spanDel), spanText(spans, spanIns))
	}
}

func TestRunSpansKeepsAllUnchangedRuns(t *testing.T) {
	// Regression: keep groups used to emit only the last run.
	runs := []model.Run{
		{Text: "plain "},
		{Text: "bold", Bold: true},
		{Text: " tail"},
	}
	spans := runSpans(runs, runs)
	// One keep span per formatting segment, all three runs present.
	if len(spans) != 3 {
		t.Fatalf("spans = %+v, want 3 keep spans", spans)
	}
	for _, sp := range spans {
		if sp.kind != spanKeep || len(sp.runs) != 1 {
			t.Fatalf("span = %+v, want single-run keep", sp)
		}
	}
	if got := reconstruct(spans, true); got != "plain bold tail" {
		t.Fatalf("reconstruction = %q", got)
	}
}

func TestCharSpansEmptySide(t *testing.T) {
	spans, ok := charSpans(nil, []model.Run{{Text: "new"}})
	if !ok || spanText(spans, spanIns) != "new" || len(spans) != 1 {
		t.Fatalf("empty left: spans=%+v ok=%v", spans, ok)
	}
	spans, ok = charSpans([]model.Run{{Text: "gone"}}, nil)
	if !ok || spanText(spans, spanDel) != "gone" || len(spans) != 1 {
		t.Fatalf("empty right: spans=%+v ok=%v", spans, ok)
	}
}

var delTextRe = regexp.MustCompile(`<w:delText[^>]*>([^<]*)</w:delText>`)

// TestTrackedChangesCharLevelInXML proves intra-run precision reaches
// the output: the changed date is deleted as fragments, not as the
// whole left paragraph.
func TestTrackedChangesCharLevelInXML(t *testing.T) {
	origPath := fixture(t, "original.docx")
	modPath := fixture(t, "modified.docx")

	left, err := extract.Extract(origPath)
	if err != nil {
		t.Fatal(err)
	}
	right, err := extract.Extract(modPath)
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "redline.docx")
	if err := TrackedChanges(left, diff.Compare(left, right, diff.StructuralStrategy{}), out); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			docXML, err = io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	frags := delTextRe.FindAllStringSubmatch(string(docXML), -1)
	if len(frags) == 0 {
		t.Fatal("no w:delText fragments in redline")
	}
	for _, frag := range frags {
		if frag[1] == left.Blocks[1].Text {
			t.Fatalf("whole modified paragraph deleted as one fragment: %q", frag[1])
		}
	}
}
