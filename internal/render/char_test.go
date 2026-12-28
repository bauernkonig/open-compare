package render

import (
	"archive/zip"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestLargeParagraphFallback(t *testing.T) {
	// Oversized token and whole-run matrices must both fall back.
	a, b := make([]model.Run, 5001), make([]model.Run, 5001)
	for i := range a {
		a[i] = model.Run{Text: "old", Bold: i%2 == 0}
		b[i] = model.Run{Text: "new", Italic: i%2 == 0}
	}
	spans := runSpans(a, b)
	if len(spans) != 2 || spans[0].kind != spanDel || spans[1].kind != spanIns ||
		!slices.Equal(spans[0].runs, a) || !slices.Equal(spans[1].runs, b) {
		t.Fatal("whole replacement lost text or formatting")
	}
}

func TestLongTokenFallback(t *testing.T) {
	a, b := strings.Repeat("é", 10000), strings.Repeat("é", 9999)+"x"
	spans := runSpans([]model.Run{{Text: a}}, []model.Run{{Text: b}})
	if spanText(spans, spanDel) != a || spanText(spans, spanIns) != b {
		t.Fatal("oversized word must be replaced as a unit")
	}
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
	// Dissimilar words are replaced whole, not stitched via the
	// shared interior letters "uary".
	if got := spanText(spans, spanDel); got != "January" {
		t.Errorf("del = %q, want %q", got, "January")
	}
	if got := spanText(spans, spanIns); got != "February" {
		t.Errorf("ins = %q, want %q", got, "February")
	}
	// Common suffix must survive as kept text.
	if got := spanText(spans, spanKeep); got != " 1, 2025" {
		t.Errorf("keep = %q, want %q", got, " 1, 2025")
	}
}

func TestCharSpansDissimilarWordWholeToken(t *testing.T) {
	spans, ok := charSpans(
		[]model.Run{{Text: "thirty (30) days"}},
		[]model.Run{{Text: "sixty (60) days"}},
	)
	if !ok {
		t.Fatal("charSpans reported oversize DP")
	}
	// Replace dissimilar words whole. The number shares its last digit.
	if got := spanText(spans, spanDel); got != "thirty3" {
		t.Errorf("del = %q, want %q", got, "thirty3")
	}
	if got := spanText(spans, spanIns); got != "sixty6" {
		t.Errorf("ins = %q, want %q", got, "sixty6")
	}
	if got := spanText(spans, spanKeep); got != " (0) days" {
		t.Errorf("keep = %q, want %q", got, " (0) days")
	}
}

func TestCharSpansSimilarWordCharRefined(t *testing.T) {
	spans, ok := charSpans(
		[]model.Run{{Text: "seperate agreement"}},
		[]model.Run{{Text: "separate agreement"}},
	)
	if !ok {
		t.Fatal("charSpans reported oversize DP")
	}
	if reconstruct(spans, true) != "seperate agreement" ||
		reconstruct(spans, false) != "separate agreement" {
		t.Fatalf("reconstruction mismatch: %+v", spans)
	}
	// Close words keep their shared prefix/suffix instead of being
	// replaced whole.
	if got := spanText(spans, spanKeep); !strings.Contains(got, "sep") ||
		!strings.Contains(got, "agreement") {
		t.Errorf("keep = %q, want shared prefix and unchanged word", got)
	}
	if len(spanText(spans, spanDel)) >= len("seperate") ||
		len(spanText(spans, spanIns)) >= len("separate") {
		t.Errorf("del=%q ins=%q: similar word should be char-refined",
			spanText(spans, spanDel), spanText(spans, spanIns))
	}
}

func TestInlineReplacementOrder(t *testing.T) {
	for _, tc := range []struct {
		left, right, want string
	}{
		{"$1,025", "$1,000", "$1,0[-25][+00]"},
		{"$1,000", "$1,025", "$1,0[-00][+25]"},
		{"forty-fifth (45th)", "thirtieth (30th)", "[-forty-fifth][+thirtieth] ([-45][+30]th)"},
		{"thirtieth (30th)", "forty-fifth (45th)", "[-thirtieth][+forty-fifth] ([-30][+45]th)"},
		{"fortieth", "thirtieth", "[-fortieth][+thirtieth]"},
		{"fourtieth", "thirtieth", "[-fourtieth][+thirtieth]"},
		{"45th and 21st", "30th and 22nd", "[-45][+30]th and 2[-1st][+2nd]"},
		{"25.45%", "52.40%", "[-25][+52].4[-5][+0]%"},
		{"1107", "2109", "[-1][+2]10[-7][+9]"},
		{"125th", "15th", "1[-2]5th"},
		{"١٢٥", "١٠٠", "١[-٢٥][+٠٠]"},
		{"$1,025.99 on 45th", "$1,000.99 on 30th", "$1,0[-25][+00].99 on [-45][+30]th"},
		{"one-time-only", "final", "[-one-time-only][+final]"},
		{"and in accordance with an", "and pursuant to an", "and [-in accordance with][+pursuant to] an"},
		{"and pursuant to an", "and in accordance with an", "and [-pursuant to][+in accordance with] an"},
		{"and pursuant to an effective statement filed", "and in accordance with an effective statement delivered", "and [-pursuant to][+in accordance with] an effective statement [-filed][+delivered]"},
		{"Public Filings", "SEC Reports", "[-Public Filings][+SEC Reports]"},
		{"by written agreement", "from time to time", "[-by written agreement][+from time to time]"},
		{"a  b", "x  y", "[-a  b][+x  y]"},
		{"a\u00a0b", "x\u00a0y", "[-a\u00a0b][+x\u00a0y]"},
		{"a and b", "x and y", "[-a][+x] and [-b][+y]"},
		{"March 25", "April 20", "[-March][+April] 2[-5][+0]"},
		{"a, b", "x, y", "[-a][+x], [-b][+y]"},
		{"a\tb\nc", "x\ty\nz", "[-a][+x]\t[-b][+y]\n[-c][+z]"},
		{"a b c", "x 2 c", "[-a b][+x 2] c"},
		{"a b", "a, at will, b", "a[+, at will,] b"},
		{"a b today", "a, at will, b tomorrow", "a[+, at will,] b [-today][+tomorrow]"},
		{"as amended or supplemented today", "as amended or restated or supplemented tomorrow", "as amended[+ or restated] or supplemented [-today][+tomorrow]"},
		{"terms and conditions today", "terms and schedules and conditions tomorrow", "terms[+ and schedules] and conditions [-today][+tomorrow]"},
		{"but only to the extent", "but only only to the extent", "but only [+only ]to the extent"},
		{"4.5%", "5.0%", "[-4][+5].[-5][+0]%"},
		{"5.0%", "4.5%", "[-5][+4].[-0][+5]%"},
		{"Section 3.2(g)", "Section 3.2(c)(g)", "Section 3.2[+(c)](g)"},
		{"Section 3.2(c)(g)", "Section 3.2(g)", "Section 3.2[-(c)](g)"},
		{"terms), and", "terms) and", "terms)[-,] and"},
		{"reasonable best efforts", "commercially reasonable efforts", "[+commercially ]reasonable[- best] efforts"},
		{"commercially reasonable efforts", "reasonable best efforts", "[-commercially ]reasonable[+ best] efforts"},
	} {
		t.Run(tc.left+" to "+tc.right, func(t *testing.T) {
			spans := runSpans([]model.Run{{Text: tc.left}}, []model.Run{{Text: tc.right}})
			var got strings.Builder
			for _, sp := range spans {
				if sp.kind != spanKeep {
					got.WriteString(map[spanKind]string{spanDel: "[-", spanIns: "[+"}[sp.kind])
				}
				for _, r := range sp.runs {
					got.WriteString(r.Text)
				}
				if sp.kind != spanKeep {
					got.WriteByte(']')
				}
			}
			if got.String() != tc.want {
				t.Errorf("redline = %q, want %q", got.String(), tc.want)
			}
			if reconstruct(spans, true) != tc.left || reconstruct(spans, false) != tc.right {
				t.Errorf("incorrect revision readings: %+v", spans)
			}
		})
	}
}

func TestReplacementKeepsRunFormatting(t *testing.T) {
	checkFormattedReplacement(t,
		[]model.Run{{Text: "forty", Bold: true}, {Text: "-", Italic: true}, {Text: "fifth"}},
		[]model.Run{{Text: "thir", Underline: true}, {Text: "tieth", Bold: true}})
	space := model.Run{Text: " ", Italic: true}
	checkFormattedReplacement(t,
		[]model.Run{{Text: "Public", Bold: true}, space, {Text: "Filings"}},
		[]model.Run{{Text: "SEC"}, space, {Text: "Reports", Underline: true}})
}

func FuzzTokenEditBoundaries(f *testing.F) {
	f.Add("Section 3.2(g)", "Section 3.2(c)(g)")
	f.Add("a b x", "a, at will, b y")
	f.Add("a and b c", "a and x and b d")
	f.Add("a b c", "a b b c")
	f.Fuzz(func(t *testing.T, left, right string) {
		if len(left)+len(right) > 1024 || !utf8.ValidString(left) || !utf8.ValidString(right) {
			t.Skip()
		}
		for _, pair := range [][2]string{{left, right}, {right, left}} {
			s := runSpans([]model.Run{{Text: pair[0]}}, []model.Run{{Text: pair[1]}})
			if reconstruct(s, true) != pair[0] || reconstruct(s, false) != pair[1] {
				t.Fatalf("changing revision boundaries lost content: %+v", s)
			}
			afterInsert := false
			for _, sp := range s {
				if sp.kind == spanKeep && wordSpaces(sp.runs[0].Text) {
					continue
				}
				if sp.kind == spanDel && afterInsert {
					t.Fatalf("interleaved replacement: %+v", s)
				}
				afterInsert = sp.kind == spanIns
			}
		}
	})
}

func checkFormattedReplacement(t *testing.T, left, right []model.Run) {
	t.Helper()
	var deleted, inserted []model.Run
	for _, sp := range runSpans(left, right) {
		switch sp.kind {
		case spanDel:
			if len(inserted) != 0 {
				t.Fatal("insertion splits the deleted phrase")
			}
			deleted = append(deleted, sp.runs...)
		case spanIns:
			inserted = append(inserted, sp.runs...)
		default:
			t.Fatalf("unexpected keep inside replacement: %+v", sp)
		}
	}
	if !slices.Equal(deleted, left) || !slices.Equal(inserted, right) {
		t.Fatalf("formatting changed: deleted %+v, inserted %+v", deleted, inserted)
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
