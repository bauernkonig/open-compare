package render

import (
	"archive/zip"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

const richRun = `<w:rPr><w:rFonts w:ascii="Aptos" w:eastAsia="Yu Mincho" w:hAnsiTheme="minorHAnsi"/><w:b/><w:i w:val="0"/><w:smallCaps/><w:color w:val="203040" w:themeColor="accent2"/><w:sz w:val="27"/><w:highlight w:val="yellow"/><w:u w:val="double" w:color="006699"/><w:lang w:val="fr-FR"/></w:rPr>`
const richLayout = `<w:pPr><w:pStyle w:val="Clause"/><w:keepNext/><w:numPr><w:ilvl w:val="1"/><w:numId w:val="4"/></w:numPr><w:tabs><w:tab w:val="left" w:pos="1440"/></w:tabs><w:spacing w:before="120" w:after="60"/><w:ind w:left="720" w:hanging="360"/><w:jc w:val="both"/><w:rPr><w:sz w:val="27"/></w:rPr></w:pPr>`

func richText(text string) string {
	return `<w:r>` + richRun + `<w:t xml:space="preserve">` + text + `</w:t></w:r>`
}

func checkRichRuns(t *testing.T, xml string, want int) {
	t.Helper()
	for _, fragment := range []string{`w:eastAsia="Yu Mincho" w:hAnsiTheme="minorHAnsi"`, `<w:i w:val="0"`, "<w:smallCaps>",
		`w:themeColor="accent2"`, `<w:highlight w:val="yellow"`, `<w:u w:val="double" w:color="006699"`, `<w:lang w:val="fr-FR"`} {
		if strings.Count(xml, fragment) != want {
			t.Fatalf("expected %d copies of %s in %s", want, fragment, xml)
		}
	}
}

func TestOriginalFormattingAcrossTextEdit(t *testing.T) {
	const before, after = "Payment is due Monday at noon.", "Payment is due Friday at noon."
	for _, wrap := range []func(string) string{
		func(runs string) string { return "<w:p>" + richLayout + runs + "</w:p>" },
		func(runs string) string { return tableXML([]string{"<w:p>" + runs + "</w:p>"}) },
		func(runs string) string {
			return `<w:p><w:fldSimple w:instr=" REF Terms ">` + runs + "</w:fldSimple></w:p>"
		},
	} {
		left, right := testDocx(t, wrap(richText(before))), testDocx(t, wrap(textRun(after)))
		out := renderPair(t, left, right)
		checkRichRuns(t, out, 4)
		if !strings.Contains(out, ">Monday</w:delText>") || !strings.Contains(out, ">Friday</w:t>") ||
			!slices.Equal(revisionText(t, out, false), []string{before}) || !slices.Equal(revisionText(t, out, true), []string{after}) {
			t.Fatal(out)
		}
	}
}

func TestOriginalRunBoundariesSurviveCoalescing(t *testing.T) {
	// The run properties below are outside the alignment key. The first
	// two runs merge during tokenization and must split again on export.
	left := testDocx(t, `<w:p><w:r><w:rPr><w:lang w:val="de-DE"/></w:rPr><w:t>Grü</w:t></w:r>`+
		`<w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:t>ße</w:t></w:r>`+textRun(" are due today.")+"</w:p>")
	right := testDocx(t, cellText("Grüße are due tomorrow."))
	out := renderPair(t, left, right)
	if strings.Count(out, "de-DE") != 1 || strings.Count(out, "superscript") != 1 ||
		!strings.Contains(out, ">Grü</w:t>") || !strings.Contains(out, ">ße</w:t>") {
		t.Fatal(out)
	}
}

func TestEditInheritsCurrentRunPropertiesOnly(t *testing.T) {
	left := testDocx(t, `<w:p><w:r><w:rPr><w:highlight w:val="yellow"/><w:rPrChange w:id="42" w:author="Editor"><w:rPr><w:i/></w:rPr></w:rPrChange></w:rPr><w:t>Pay on Monday.</w:t></w:r></w:p>`)
	// Reject All must not restore historical character formatting in a
	// paragraph copied verbatim from the original package.
	if kept := renderPair(t, left, left); strings.Contains(kept, "rPrChange") || !strings.Contains(kept, "highlight") || strings.Contains(kept, "<w:i>") {
		t.Fatal(kept)
	}
	right := testDocx(t, cellText("Pay on Friday."))
	xml := renderPair(t, left, right)
	if strings.Count(xml, `w:highlight w:val="yellow"`) != 4 || strings.Contains(xml, "rPrChange") || strings.Contains(xml, "<w:i>") {
		t.Fatal(xml)
	}
}

func TestMoveRetainsOriginalParagraphAndRunProperties(t *testing.T) {
	const phrase = "Please pay the outstanding balance within seven days."
	moved := "<w:p>" + richLayout + richText("Please pay ") + textRun("the outstanding balance within seven days.") + "</w:p>"
	anchors := cellText("One") + cellText("Two")
	for _, early := range []bool{false, true} {
		before, after := moved+anchors, anchors+cellText(phrase)
		if early {
			before, after = anchors+moved, cellText(phrase)+anchors
		}
		left, right := testDocx(t, before), testDocx(t, after)
		cs := diff.Compare(left, right, diff.StructuralStrategy{})
		_, shown := Preview(cs)
		ends := 0
		for _, p := range shown {
			if len(p.Runs) > 0 && p.Runs[0].MoveID != 0 {
				ends++
				if p.Style != "Clause" || len(p.Runs) != 2 || !p.Runs[0].Bold || !p.Runs[0].Underline || p.Runs[1].Bold {
					t.Fatal(p)
				}
				layout := PreviewLayout{Align: "justify", Left: 36, FirstLine: -18, Before: 6, After: 3}
				if p.Layout == nil || *p.Layout != layout || p.Runs[0].Font != "Aptos" || p.Runs[0].Size != 13.5 || p.Runs[0].Color != "203040" {
					t.Fatalf("missing original layout or typography: %+v", p)
				}
			}
		}
		if ends != 2 {
			t.Fatal(shown)
		}
		out := renderPair(t, left, right)
		checkRichRuns(t, out, 2)
		for _, tag := range []string{`<w:pStyle w:val="Clause"`, `<w:keepNext>`, `<w:numId w:val="4"`, `<w:tab w:val="left" w:pos="1440"`, `<w:jc w:val="both"`, `<w:ind w:left="720" w:hanging="360"`, `<w:spacing w:before="120" w:after="60"`} {
			if strings.Count(out, tag) != 2 {
				t.Fatalf("missing %s in %s", tag, out)
			}
		}
		if strings.Count(out, "<w:ins ") != 1 || strings.Count(out, "<w:del ") != 1 {
			t.Fatalf("duplicated paragraph marks: %s", out)
		}
	}
}

func TestMoveRetainsFormattingAndUpdatesLinkTarget(t *testing.T) {
	const phrase = "Please pay the outstanding balance within seven days."
	anchors := cellText("Start") + cellText("End")
	left := testDocx(t, `<w:p><w:hyperlink w:anchor="Old">`+richText(phrase)+`</w:hyperlink></w:p>`+anchors)
	right := testDocx(t, anchors+`<w:p>`+textRun("Please pay ")+`<w:hyperlink w:anchor="New">`+textRun("the outstanding balance within seven days.")+`</w:hyperlink></w:p>`)
	xml := renderPair(t, left, right)
	checkRichRuns(t, xml, 3)
	if strings.Count(xml, `w:anchor="Old"`) != 1 || strings.Count(xml, `w:anchor="New"`) != 1 ||
		!strings.Contains(xml, "<w:moveToRangeStart ") || !slices.Equal(revisionText(t, xml, true), []string{"Start", "End", phrase}) {
		t.Fatal(xml)
	}
}

func TestTextModeMoveKeepsRunBoundariesWithRevisedSpelling(t *testing.T) {
	const revised = "THE   buyer will pay within thirty days."
	anchors := cellText("Start") + cellText("End")
	left := testDocx(t, anchors+"<w:p>"+richLayout+richText("The buyer ")+textRun("will pay within thirty days.")+"</w:p>")
	right := testDocx(t, cellText(revised)+anchors)
	cs := diff.Compare(left, right, diff.TextStrategy{})
	_, preview := Preview(cs)
	runs := preview[0].Runs
	if cs.Stats.Moves != 1 || len(runs) != 2 || runs[0].Text != "THE   buyer " ||
		!runs[0].Bold || runs[1].Bold || preview[0].Style != "Clause" {
		t.Fatal(preview)
	}
	out := filepath.Join(t.TempDir(), "redline.docx")
	if err := TrackedChanges(left, cs, out); err != nil {
		t.Fatal(err)
	}
	xml := documentXML(t, out)
	checkRichRuns(t, xml, 2)
	if !slices.Equal(revisionText(t, xml, true), []string{revised, "Start", "End"}) {
		t.Fatal(xml)
	}
}

func TestTextModeAndDesktopExportInheritSourceFormatting(t *testing.T) {
	const original = "Original terms apply until Monday."
	const edited = "Original terms apply until Friday."
	left := testDocx(t, "<w:p>"+richLayout+richText(original)+"</w:p>")
	right := &model.Document{Format: "pdf", Blocks: []model.Block{{Text: edited, Runs: []model.Run{{Text: edited}}}}}
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	plan, shown := Preview(cs)
	if shown[0].Style != "Clause" || len(shown[0].Runs) != 4 || !shown[0].Runs[2].Bold {
		t.Fatal(shown)
	}
	z, err := zip.OpenReader(left.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := filepath.Join(t.TempDir(), "out.docx")
	if err := plan.Write(&z.Reader, out); err != nil {
		t.Fatal(err)
	}
	checkRichRuns(t, documentXML(t, out), 4)
}

func documentXML(t *testing.T, out string) string {
	t.Helper()
	f, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	xml, err := fs.ReadFile(&f.Reader, "word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	return string(xml)
}
