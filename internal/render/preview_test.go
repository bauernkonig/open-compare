package render

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

// Read the written Word revisions independently, including their order
// and the placement of tracked paragraph breaks.
func writtenRevisions(t *testing.T, path string) []PreviewParagraph {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	var paragraphs []PreviewParagraph
	var p PreviewParagraph
	kind := "keep"
	moveID := 0
	inProps := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return paragraphs
		}
		if err != nil {
			t.Fatal(err)
		}
		switch tag := tok.(type) {
		case xml.StartElement:
			switch tag.Name.Local {
			case "p":
				p = PreviewParagraph{}
			case "pPr":
				inProps = true
			case "moveFromRangeStart", "moveToRangeStart":
				for _, attr := range tag.Attr {
					if attr.Name.Local == "name" {
						moveID, err = strconv.Atoi(strings.TrimPrefix(attr.Value, "OpenCompareMove"))
						if err != nil || moveID < 1 {
							t.Fatalf("invalid move name %q", attr.Value)
						}
					}
				}
			case "moveFromRangeEnd", "moveToRangeEnd":
				moveID = 0
			case "moveFrom":
				kind = "delete"
			case "moveTo":
				kind = "insert"
			case "ins", "del":
				kind = map[string]string{"ins": "insert", "del": "delete"}[tag.Name.Local]
				if inProps {
					p.Break = kind
				}
			case "t", "delText":
				var text string
				if err := dec.DecodeElement(&text, &tag); err != nil {
					t.Fatal(err)
				}
				if (tag.Name.Local == "delText") != (kind == "delete" && moveID == 0) {
					t.Fatalf("incorrect text node for %s", kind)
				}
				p.Runs = append(p.Runs, PreviewRun{Kind: kind, Text: text, MoveID: moveID})
			}
		case xml.EndElement:
			switch tag.Name.Local {
			case "p":
				paragraphs = append(paragraphs, p)
			case "pPr":
				inProps = false
			case "ins", "del", "moveFrom", "moveTo":
				kind = "keep"
			}
		}
	}
}

func TestDesktopAndWordShareRevisions(t *testing.T) {
	para := func(s string) string { return "<w:p>" + textRun(s) + "</w:p>" }
	const moved = "The revised terms take effect next month."
	for _, tc := range []struct{ name, left, right string }{
		{"words and typo", para("Pay in January under the seperate agreement."), para("Pay in February under the separate agreement.")},
		{"multiword replacement", para("The Company shall file in accordance with an effective registration statement."), para("The Company shall file pursuant to an effective registration statement.")},
		{"price and ordinal", para("The Purchaser shall pay $1,025 per share on the forty-fifth (45th) day after Closing."), para("The Purchaser shall pay $1,000 per share on the thirtieth (30th) day after Closing.")},
		{"fields", fieldParagraph("Pay ", "$100", "$100", "1"), fieldParagraph("Please pay ", "$200", "$200", "8")},
		{"repeated text", para("café café press — 10 days"), para("café press — 15 days")},
		{"append", para("Terms"), para("Terms") + para("New clause")},
		{"remove", para("Terms") + para("Old clause"), para("Terms")},
		{"shared final paragraph", para("alpha"), para("gamma") + para("beta")},
		{"moved paragraph", para(moved) + para("X") + para("Y"), para("X") + para("Y") + para(moved)},
		{"moved sentence", para(moved + " The rest stays."), para("The rest stays. " + moved)},
		{"between paragraphs", para("The original terms still apply. "+moved) + para("The date is still under discussion."), para("The original terms still apply.") + para(moved+" The date is still under discussion.")},
		{"move into shared final paragraph", para(moved) + para("X") + para("Y") + para("old"), para("X") + para("Y") + para(moved)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := testDocx(t, tc.left), testDocx(t, tc.right)
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			if strings.Contains(tc.left, moved) && cs.Stats.Moves != 1 {
				t.Fatalf("missing move: %+v", cs.Ops)
			}
			plan, shown := Preview(cs)
			z, err := zip.OpenReader(left.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			dir := t.TempDir()
			export, cli := filepath.Join(dir, "export.docx"), filepath.Join(dir, "cli.docx")
			if err := plan.Write(&z.Reader, export); err != nil {
				t.Fatal(err)
			}
			if err := TrackedChanges(left, cs, cli); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{export, cli} {
				actual := writtenRevisions(t, file)
				if len(actual) != len(shown) {
					t.Fatalf("got %d paragraphs, preview %d", len(actual), len(shown))
				}
				for i, p := range shown {
					if p.Break != actual[i].Break || !slices.Equal(p.Runs, actual[i].Runs) {
						t.Fatalf("preview %+v, written %+v", p, actual[i])
					}
					var a, b strings.Builder
					for _, r := range p.Runs {
						if r.Kind != "insert" {
							a.WriteString(r.Text)
						}
						if r.Kind != "delete" {
							b.WriteString(r.Text)
						}
					}
					if p.LeftIndex >= 0 && left.Blocks[p.LeftIndex].Text != a.String() || p.RightIndex >= 0 && right.Blocks[p.RightIndex].Text != b.String() {
						t.Fatalf("projection lost content: %+v", p)
					}
				}
			}
		})
	}
}

func TestPreviewFormattingAndUnavailableExports(t *testing.T) {
	left := testDocx(t, `<w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:r><w:t>Terms</w:t></w:r></w:p>`)
	right := testDocx(t, `<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Terms</w:t></w:r></w:p>`)
	_, shown := Preview(diff.Compare(left, right, diff.StructuralStrategy{}))
	if len(shown) != 1 || shown[0].StyleChange != "Title → Heading1" || len(shown[0].Runs) != 2 || !shown[0].Runs[1].Bold || shown[0].Runs[0].Bold {
		t.Fatalf("lost format change %+v", shown)
	}
	_, plain := Preview(diff.Compare(left, right, diff.TextStrategy{}))
	if plain[0].StyleChange != "" || plain[0].Runs[0].Kind != "keep" || plain[0].Runs[0].Bold {
		t.Fatalf("unexpected formatting %+v", plain)
	}
	table := func(s string) *model.Document {
		return testDocx(t, "<w:tbl><w:tr><w:tc><w:p>"+textRun(s)+"</w:p></w:tc></w:tr></w:tbl>")
	}
	cs := diff.Compare(table("Pay ten days"), table("Pay five days"), diff.StructuralStrategy{})
	_, rows := Preview(cs)
	if CheckRedline(cs) != nil || len(rows) != 1 || !rows[0].Table || len(rows[0].Runs) != 4 || rows[0].Runs[1].Text != "ten" || rows[0].Runs[2].Text != "five" {
		t.Fatalf("missing table preview %+v", rows)
	}
}
