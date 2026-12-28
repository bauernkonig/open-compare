package render

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

func renderPair(t *testing.T, left, right *model.Document) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "redline.docx")
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	if err := TrackedChanges(left, cs, out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Read the markup independently of the extractor. Ignore an inserted
// paragraph mark when rejecting, or a deleted one when accepting.
func revisionText(t *testing.T, data string, accept bool) []string {
	t.Helper()
	var paragraphs []string
	var text strings.Builder
	skip := "ins"
	if accept {
		skip = "del"
	}
	d := xml.NewDecoder(strings.NewReader(data))
	var path []string
	var omitBreak bool
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch v := token.(type) {
		case xml.StartElement:
			if v.Name.Local == skip || accept && v.Name.Local == "moveFrom" || !accept && v.Name.Local == "moveTo" {
				if strings.HasSuffix(strings.Join(path, "/"), "/p/pPr/rPr") {
					omitBreak = true
				}
				if err := d.Skip(); err != nil {
					t.Fatal(err)
				}
				continue
			}
			path = append(path, v.Name.Local)
		case xml.EndElement:
			if v.Name.Local == "p" {
				if !omitBreak {
					paragraphs = append(paragraphs, text.String())
					text.Reset()
				}
				omitBreak = false
			}
			path = path[:len(path)-1]
		case xml.CharData:
			if len(path) > 0 && (path[len(path)-1] == "t" || path[len(path)-1] == "delText") {
				text.Write(v)
			}
		}
	}
	return paragraphs
}

func TestInsertedParagraphKeepsDirectIndent(t *testing.T) {
	const indent = `<w:ind w:left="461" w:hanging="259"/>`
	p := `<w:p><w:pPr><w:pStyle w:val="Clause"/>` + indent + `</w:pPr><w:r><w:t>(i) Terms</w:t></w:r></w:p>`
	a, b := cellText("Start"), cellText("End")
	data := renderPair(t, testDocx(t, a+b), testDocx(t, a+p+b))
	if !strings.Contains(data, `<w:pStyle w:val="Clause"></w:pStyle><w:ind w:left="461" w:hanging="259"></w:ind><w:rPr><w:ins `) {
		t.Fatalf("inserted paragraph lost direct indentation or revision: %s", data)
	}
}

func TestBothRevisionDirections(t *testing.T) {
	body := func(lines []string) string {
		var b strings.Builder
		for _, line := range lines {
			fmt.Fprintf(&b, "<w:p><w:r><w:t>%s</w:t></w:r></w:p>", line)
		}
		return b.String()
	}
	a, b := "Buyer owes ten dollars.", "Seller delivers apples today."
	c, d := "Buyer owes twenty dollars.", "Seller delivers apples tomorrow."
	m := "Buyer will pay the full balance next Monday."
	for _, tc := range []struct {
		name        string
		left, right []string
	}{
		{"crossing edits", []string{a, b}, []string{d, c}},
		{"move to end", []string{m, a, b}, []string{a, b, m}},
		{"move from end", []string{a, b, m}, []string{m, a, b}},
		{"move sentence", []string{m + " " + a}, []string{a + " " + m}},
		{"modify then delete", []string{a, b}, []string{c}},
		{"append", []string{a}, []string{a, b, c}},
		{"remove last two", []string{a, b, c}, []string{a}},
		{"replace last", []string{a}, []string{b}},
		{"replace many", []string{a, c}, []string{b, d}},
		{"empty left", nil, []string{a, b}},
		{"empty right", []string{a, b}, nil},
		{"both empty", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := renderPair(t, testDocx(t, body(tc.left)), testDocx(t, body(tc.right)))
			if got := revisionText(t, data, true); !slices.Equal(got, tc.right) {
				t.Errorf("accepted: %q, want %q", got, tc.right)
			}
			if got := revisionText(t, data, false); !slices.Equal(got, tc.left) {
				t.Errorf("rejected: %q, want %q", got, tc.left)
			}
		})
	}
}

func TestHyperlinkText(t *testing.T) {
	link := func(before, amount string) *model.Document {
		return testDocx(t, `<w:p><w:r><w:t>`+before+`</w:t></w:r><w:hyperlink w:anchor="fees"><w:r><w:rPr><w:b/></w:rPr><w:t>`+amount+`</w:t></w:r></w:hyperlink></w:p>`)
	}
	left, right := link("See ", "$100"), link("See ", "$900")
	for _, engine := range diff.Strategies() {
		if diff.Compare(left, right, engine).Stats.Modified != 1 {
			t.Errorf("%s missed hyperlink amount change", engine.Name())
		}
	}
	for _, tc := range []struct {
		a, b     *model.Document
		old, new []string
	}{
		{left, right, []string{"See $100"}, []string{"See $900"}},
		{left, link("See also ", "$100"), []string{"See $100"}, []string{"See also $100"}},
		{left, testDocx(t, ""), []string{"See $100"}, nil},
		{testDocx(t, ""), right, nil, []string{"See $900"}},
	} {
		data := renderPair(t, tc.a, tc.b)
		if !strings.Contains(data, `<w:hyperlink w:anchor="fees"`) || !strings.Contains(data, "<w:b>") ||
			!slices.Equal(revisionText(t, data, true), tc.new) || !slices.Equal(revisionText(t, data, false), tc.old) {
			t.Errorf("lost hyperlink or amount in %s", data)
		}
	}
}

func TestParagraphStyleRevision(t *testing.T) {
	styled := func(style string) *model.Document {
		var prop string
		if style != "" {
			prop = `<w:pStyle w:val="` + style + `"/>`
		}
		return testDocx(t, `<w:p><w:pPr>`+prop+`<w:jc w:val="center"/></w:pPr><w:r><w:t>Fees</w:t></w:r></w:p>`)
	}
	for _, pair := range [][2]string{{"Normal", "Heading1"}, {"", "Heading1"}, {"Heading1", ""}} {
		data := renderPair(t, styled(pair[0]), styled(pair[1]))
		type style struct {
			Val string `xml:"val,attr"`
		}
		var doc struct {
			Props struct {
				Style style `xml:"pStyle"`
				Old   *struct {
					Style style `xml:"pStyle"`
				} `xml:"pPrChange>pPr"`
			} `xml:"body>p>pPr"`
		}
		if err := xml.Unmarshal([]byte(data), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Props.Old == nil || doc.Props.Old.Style.Val != pair[0] || doc.Props.Style.Val != pair[1] || strings.Count(data, "<w:jc ") != 2 {
			t.Errorf("style revision %q: %s", pair, data)
		}
	}
}

func TestExternalHyperlinkRelationships(t *testing.T) {
	link := func(id, target, amount string) *model.Document {
		body := `<w:p><w:r><w:t>Fees due </w:t></w:r><w:hyperlink r:id="` + id + `"><w:r><w:rPr><w:rStyle w:val="Hyperlink"/></w:rPr><w:t>` + amount + `</w:t></w:r></w:hyperlink></w:p>`
		rels := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="` + id + `" Type="` + relNS + `/hyperlink" Target="` + target + `" TargetMode="External"/></Relationships>`
		return testDocxWithLinks(t, body, rels)
	}
	const url = "https://example.org/fees"
	left := link("rId5", url, "$100")
	identical := link("rId9", url, "$100")
	if diff.Compare(left, identical, diff.StructuralStrategy{}).Stats.Kept != 1 {
		t.Fatal("a package-local ID change alone should not register")
	}
	data := renderPair(t, left, link("rId9", url, "$900"))
	if !strings.Contains(data, `r:id="rId5"`) || strings.Contains(data, "rId9") ||
		!strings.Contains(data, `<w:rStyle w:val="Hyperlink"`) ||
		!slices.Equal(revisionText(t, data, true), []string{"Fees due $900"}) ||
		!slices.Equal(revisionText(t, data, false), []string{"Fees due $100"}) {
		t.Fatalf("incorrect hyperlink mapping: %s", data)
	}
	other := link("rId5", url+"/new", "$100")
	cs := diff.Compare(left, other, diff.StructuralStrategy{})
	if cs.Stats.Modified != 1 {
		t.Fatal("missed changed destination")
	}
	if err := TrackedChanges(left, cs, filepath.Join(t.TempDir(), "result.docx")); err == nil || !strings.Contains(err.Error(), "external hyperlink") {
		t.Fatalf("expected unsupported new destination: %v", err)
	}
}

func TestHyperlinkWithExistingRevisions(t *testing.T) {
	left := testDocx(t, `<w:p><w:hyperlink w:anchor="fees"><w:del><w:r><w:t>old</w:t></w:r></w:del><w:ins><w:r><w:t>current</w:t></w:r></w:ins></w:hyperlink></w:p>`)
	if left.Blocks[0].Text != "current" || left.Blocks[0].Runs[0].Link.Anchor != "fees" {
		t.Fatalf("unexpected extraction: %+v", left.Blocks)
	}
}

func TestMoveAcrossRunBoundaries(t *testing.T) {
	const phrase = "Payment is due within thirty calendar days."
	part := textRun("Payment is ") + "<w:r><w:rPr><w:b/></w:rPr><w:t>due within</w:t></w:r>" + textRun(" thirty calendar days.")
	old := testDocx(t, "<w:p>"+part+textRun(" Other terms remain.")+"</w:p>")
	newDoc := testDocx(t, "<w:p>"+textRun("Other terms remain. ")+part+"</w:p>")
	cs := diff.Compare(old, newDoc, diff.StructuralStrategy{})
	_, paragraphs := Preview(cs)
	if cs.Stats.Moves != 1 || len(paragraphs) != 1 {
		t.Fatal(cs.Stats)
	}
	bold := 0
	for _, run := range paragraphs[0].Runs {
		if run.Bold && run.MoveID == 1 && run.Text == "due within" {
			bold++
		}
	}
	if bold != 2 {
		t.Fatal(paragraphs)
	}
	data := renderPair(t, old, newDoc)
	if strings.Count(data, `w:name="OpenCompareMove1"`) != 2 || strings.Count(data, "<w:b>") != 2 ||
		strings.Contains(data, "<w:color") || !slices.Equal(revisionText(t, data, true), []string{"Other terms remain. " + phrase}) ||
		!slices.Equal(revisionText(t, data, false), []string{phrase + " Other terms remain."}) {
		t.Fatalf("move lost markup or formatting: %s", data)
	}
}

func TestUnresolvedBodyRevisions(t *testing.T) {
	const clause = "Funds are due in thirty calendar days."
	moved := "<w:p><w:moveFrom>" + textRun(clause) + "</w:moveFrom>" + textRun("Terms") + "</w:p>" +
		"<w:p><w:moveTo>" + textRun(clause) + "</w:moveTo></w:p>"
	inserted := "<w:p><w:ins>" + textRun("Terms") + "</w:ins></w:p>"
	deleted := "<w:p><w:del><w:r><w:delText>old</w:delText></w:r></w:del>" + textRun("Terms") + "</w:p>"
	for _, tc := range []struct{ name, old, current string }{
		{"deleted move destination", moved, cellText("Terms")},
		{"kept insertion", inserted, cellText("Terms")},
		{"kept deletion", deleted, cellText("Terms")},
		{"nested in table", tableXML([]string{inserted}), tableXML([]string{cellText("Terms")})},
		{"paragraph style", "<w:p><w:pPr><w:pPrChange><w:pPr><w:pStyle w:val=\"Old\"/></w:pPr></w:pPrChange></w:pPr>" + textRun("Terms") + "</w:p>", cellText("Terms")},
		{"paragraph mark", "<w:p><w:pPr><w:rPr><w:del/></w:rPr></w:pPr>" + textRun("Terms") + "</w:p>", cellText("Terms")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := testDocx(t, tc.old+cellText("End")), testDocx(t, tc.current+cellText("End"))
			for _, pair := range [][2]*model.Document{{left, right}, {right, left}} {
				cs := diff.Compare(pair[0], pair[1], diff.StructuralStrategy{})
				if _, preview := Preview(cs); len(preview) == 0 {
					t.Fatal("comparison must remain available")
				}
				if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "resolve") {
					t.Fatalf("preflight: %v", err)
				}
				if err := TrackedChanges(cs.Left, cs, filepath.Join(t.TempDir(), "out.docx")); err == nil {
					t.Fatal("exported pre-existing revisions")
				}
			}
		})
	}
}

func TestBreakOnProtectedParagraph(t *testing.T) {
	locked := wrapControl("1", "<w:lock w:val=\"sdtContentLocked\"/>", cellText("Terms"))
	a, b := testDocx(t, locked), testDocx(t, locked+cellText("End"))
	for _, docs := range [][2]*model.Document{{a, b}, {b, a}} {
		cs := diff.Compare(docs[0], docs[1], diff.StructuralStrategy{})
		if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "protected") {
			t.Fatalf("unsafe paragraph break: %v", err)
		}
	}
}
