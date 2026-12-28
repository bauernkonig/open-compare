package render

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

func textRun(s string) string {
	return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>`
}

func fieldParagraph(before, inside, result, id string) string {
	return `<w:p>` + textRun(before) +
		`<w:bookmarkStart w:id="` + id + `" w:name="Fee"/>` + textRun(inside) +
		`<w:bookmarkEnd w:id="` + id + `"/>` + textRun(" due ") +
		`<w:fldSimple w:instr=" REF Fee " w:fldLock="true">` + textRun(result) + `</w:fldSimple>` +
		textRun(" now") + `</w:p>`
}

func complexField(code, result string) string {
	return `<w:r><w:fldChar w:fldCharType="begin" w:fldLock="1"/></w:r>` +
		`<w:r><w:instrText xml:space="preserve"> REF </w:instrText></w:r>` +
		`<w:r><w:instrText>` + code + `</w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r>` + textRun(result) +
		`<w:r><w:fldChar w:fldCharType="end"/></w:r>`
}

func TestSimpleFieldAndBookmark(t *testing.T) {
	left := testDocx(t, fieldParagraph("Pay ", "$100", "$100", "8"))
	right := testDocx(t, fieldParagraph("Please pay ", "$200", "$200", "21"))
	if left.Blocks[0].Text != "Pay $100 due $100 now" {
		t.Errorf("missing field result: %q", left.Blocks[0].Text)
	}
	out := renderPair(t, left, right)
	start := strings.Index(out, `<w:bookmarkStart w:id="8" w:name="Fee"`)
	end := strings.Index(out, `<w:bookmarkEnd w:id="8"`)
	if start < 0 || end <= start || !strings.Contains(out[start:end], "<w:ins ") || !strings.Contains(out[start:end], "<w:del ") {
		t.Fatalf("bookmark no longer encloses edit: %s", out)
	}
	if !strings.Contains(out, `<w:fldSimple w:instr=" REF Fee " w:fldLock="true">`) ||
		!slices.Equal(revisionText(t, out, true), []string{"Please pay $200 due $200 now"}) ||
		!slices.Equal(revisionText(t, out, false), []string{"Pay $100 due $100 now"}) {
		t.Fatalf("field or result lost: %s", out)
	}
}

func TestEquivalentWordRunSplits(t *testing.T) {
	body := fieldParagraph("Pay ", "$100", "$100", "8")
	// Word can split runs before a bookmark or in the cached result
	// without changing any formatting, text or field boundaries.
	split := strings.Replace(body, textRun("Pay "), textRun("Pa")+textRun("y "), 1)
	split = strings.ReplaceAll(split, textRun("$100"), textRun("$")+textRun("100"))
	left := testDocx(t, body)
	cs := diff.Compare(left, testDocx(t, split), diff.StructuralStrategy{})
	if cs.Stats.Kept != 1 {
		t.Fatalf("preview reports a change with no corresponding revision: %+v", cs.Stats)
	}
	moved := fieldParagraph("Pay $", "100", "$100", "8")
	cs = diff.Compare(left, testDocx(t, moved), diff.StructuralStrategy{})
	if cs.Stats.Modified != 1 {
		t.Fatal("bookmark range change ignored")
	}
}

func TestComplexFieldAndCrossParagraphBookmark(t *testing.T) {
	doc := func(label, result string) *model.Document {
		return testDocx(t, `<w:p><w:bookmarkStart w:id="17" w:name="Terms"/>`+textRun(label+" days until ")+
			complexField("Fee", result)+textRun(" remain")+`</w:p><w:p>`+textRun("See terms "+label)+`<w:bookmarkEnd w:id="17"/></w:p>`)
	}
	left, right := doc("ten", "April"), doc("five", "June")
	out := renderPair(t, left, right)
	if strings.Count(out, "<w:fldChar ") != 3 || strings.Count(out, "<w:instrText") != 2 ||
		!strings.Contains(out, `w:fldLock="1"`) || !strings.Contains(out, `<w:bookmarkStart w:id="17"`) ||
		!strings.Contains(out, `<w:bookmarkEnd w:id="17"`) {
		t.Fatalf("lost markup: %s", out)
	}
	for _, accept := range []bool{true, false} {
		src := left
		if accept {
			src = right
		}
		if got := revisionText(t, out, accept); !slices.Equal(got, []string{src.Blocks[0].Text, src.Blocks[1].Text}) {
			t.Fatalf("accept=%v text=%q", accept, got)
		}
	}
}

func TestUnrepresentableInlineChange(t *testing.T) {
	body := fieldParagraph("Pay ", "$100", "$100", "8")
	for _, pair := range [][2]string{
		{body, strings.Replace(body, " REF Fee ", " REF Terms ", 1)},
		{body, strings.Replace(body, `w:name="Fee"`, `w:name="Other"`, 1)},
		{"<w:p>" + complexField("A", "same") + "</w:p>", "<w:p>" + complexField("B", "same") + "</w:p>"},
	} {
		left, right := testDocx(t, pair[0]), testDocx(t, pair[1])
		cs := diff.Compare(left, right, diff.StructuralStrategy{})
		if cs.Stats.Modified != 1 || diff.Compare(left, right, diff.TextStrategy{}).Stats.Kept != 1 {
			t.Errorf("expected structural-only change: %+v", cs.Stats)
		}
		out := filepath.Join(t.TempDir(), "existing.docx")
		if err := os.WriteFile(out, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := TrackedChanges(left, cs, out); err == nil || string(readBytes(t, out)) != "original" {
			t.Fatalf("unsafe export: %v", err)
		}
	}
}

func TestPreserveUnchangedFieldXML(t *testing.T) {
	makeDoc := func(label string) *model.Document {
		return testDocx(t, `<w:p>`+textRun(label+" filed ")+`<w:fldSimple w:instr=" DATE "><w:r><w:rPr><w:lang w:val="fr-FR"/></w:rPr><w:t>June</w:t></w:r></w:fldSimple>`+textRun(" contract")+`</w:p>`)
	}
	out := renderPair(t, makeDoc("Client"), makeDoc("Seller"))
	if !strings.Contains(out, `<w:lang w:val="fr-FR"`) {
		t.Fatal(out)
	}
	var doc struct {
		Result string `xml:"body>p>fldSimple>r>t"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil || doc.Result != "June" {
		t.Fatalf("result=%q, err=%v", doc.Result, err)
	}
}

func TestNestedFieldCannotDisappearDuringRebuild(t *testing.T) {
	doc := func(label string) *model.Document {
		return testDocx(t, "<w:p>"+textRun(label+" filed on ")+
			`<w:sdt><w:sdtContent><w:fldSimple w:instr=" DATE ">`+textRun("June")+
			`</w:fldSimple></w:sdtContent></w:sdt></w:p>`)
	}
	left, right := doc("Buyer"), doc("Seller")
	out := renderPair(t, left, right)
	if !strings.Contains(out, `<w:sdtContent><w:fldSimple w:instr=" DATE ">`) ||
		!slices.Equal(revisionText(t, out, true), []string{"Seller filed on June"}) ||
		!slices.Equal(revisionText(t, out, false), []string{"Buyer filed on June"}) {
		t.Fatalf("nested field changed during surrounding edit: %s", out)
	}
}

func contentControl(settings, value string) string {
	return `<w:sdt><w:sdtPr><w:alias w:val="Amount"/><w:tag w:val="fee"/><w:id w:val="42"/>` + settings +
		`</w:sdtPr><w:sdtContent>` + textRun(value) + `</w:sdtContent></w:sdt>`
}

func TestInlineContentControl(t *testing.T) {
	for _, settings := range []string{"<w:text/>", "<w:richText/>", ""} {
		doc := func(before, value string) *model.Document {
			return testDocx(t, tableXML([]string{"<w:p>" + textRun(before) + contentControl(settings, value) + textRun(" due") + "</w:p>"}))
		}
		left, right := doc("Old fee ", "$100"), doc("New fee ", "$200")
		out := renderPair(t, left, right)
		_, inside, ok := strings.Cut(out, "<w:sdtContent>")
		inside, _, end := strings.Cut(inside, "</w:sdtContent>")
		if !ok || !end || !strings.Contains(out, `w:tag w:val="fee"`) || !strings.Contains(out, `w:id w:val="42"`) ||
			!strings.Contains(inside, "<w:del ") || !strings.Contains(inside, "<w:ins ") ||
			!slices.Equal(revisionText(t, out, true), []string{"New fee $200 due"}) ||
			!slices.Equal(revisionText(t, out, false), []string{"Old fee $100 due"}) {
			t.Fatalf("control lost or revisions outside wrapper: %s", out)
		}
	}
}

func TestProtectedControlAndDefinitionChanges(t *testing.T) {
	for _, settings := range []string{`<w:lock w:val="contentLocked"/>`, `<w:dataBinding w:xpath="/fee"/>`, `<w:date/>`, `<w:showingPlcHdr/>`} {
		doc := func(label, settings, value string) *model.Document {
			return testDocx(t, "<w:p>"+textRun(label)+contentControl(settings, value)+"</w:p>")
		}
		left := doc("Old fee ", settings, "$100")
		out := renderPair(t, left, doc("New fee ", settings, "$100"))
		if !strings.Contains(out, `<w:sdtContent><w:r><w:t xml:space="preserve">$100`) ||
			!strings.Contains(out, strings.TrimSuffix(settings, "/>")) {
			t.Fatal(out)
		}
		for _, right := range []*model.Document{doc("Old fee ", settings, "$200"), doc("Old fee ", "<w:text/>", "$100")} {
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "content control") {
				t.Fatalf("expected protected control warning: %v", err)
			}
		}
	}
}

func TestProtectUnmodeledContentInEditedParagraphs(t *testing.T) {
	for _, item := range []string{`<w:drawing/>`, `<w:footnoteReference w:id="1"/>`, `<w:br w:type="page"/>`} {
		doc := func(a, b string) *model.Document {
			p := "<w:p>" + textRun(a) + "<w:r>" + item + "</w:r></w:p>"
			return testDocx(t, tableXML([]string{p, cellText(b)}))
		}
		left := doc("Original", "Fee")
		out := renderPair(t, left, doc("Original", "Charge"))
		if !strings.Contains(out, strings.TrimSuffix(item, "/>")) {
			t.Fatal(out)
		}
		cs := diff.Compare(left, doc("Revised", "Fee"), diff.StructuralStrategy{})
		if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "column 1") {
			t.Fatal(err)
		}
	}
}

func TestTabsAndBreaksStayInsideCell(t *testing.T) {
	doc := func(value string) *model.Document {
		return testDocx(t, tableXML([]string{`<w:p><w:r><w:t>Price</w:t><w:tab/><w:t>` + value + `</w:t><w:br/><w:t>per hour</w:t></w:r></w:p>`, cellText("Net")}))
	}
	left, right := doc("ten"), doc("five")
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	_, shown := Preview(cs)
	var separators []string
	for _, run := range shown[0].Runs {
		if run.Separator != "" {
			separators = append(separators, run.Separator)
		}
	}
	if !slices.Equal(separators, []string{"cell"}) || right.Blocks[0].Text != "Price\tfive\nper hour\tNet" {
		t.Fatal(shown)
	}
	out := renderPair(t, left, right)
	if strings.Count(out, "<w:tab") != 1 || strings.Count(out, "<w:br") != 1 {
		t.Fatal(out)
	}
}

func wrapControl(id, settings, body string) string {
	return `<w:sdt><w:sdtPr><w:id w:val="` + id + `"/>` + settings + `</w:sdtPr><w:sdtContent>` + body + `</w:sdtContent></w:sdt>`
}

func TestNestedControlRegions(t *testing.T) {
	doc := func(before, fee, result, after string) *model.Document {
		amount := `<w:bookmarkStart w:id="5" w:name="Fee"/>` + textRun(fee) + `<w:bookmarkEnd w:id="5"/>`
		inner := wrapControl("13", "<w:text/>", amount)
		group := wrapControl("12", "<w:richText/>", inner+textRun(" due ")+complexField("Fee", result))
		return testDocx(t, "<w:p>"+textRun(before)+wrapControl("11", "<w:richText/>", textRun("pay ")+group+textRun(" now"))+textRun(after)+"</w:p>")
	}
	left, right := doc("We ", "$100", "$100", "."), doc("They ", "$200", "$200", "!")
	out := renderPair(t, left, right)
	if !slices.Equal(revisionText(t, out, false), []string{"We pay $100 due $100 now."}) ||
		!slices.Equal(revisionText(t, out, true), []string{"They pay $200 due $200 now!"}) ||
		strings.Count(out, "<w:sdt>") != 3 || strings.Count(out, "<w:fldChar ") != 3 {
		t.Fatal(out)
	}
	_, inside, _ := strings.Cut(out, `<w:bookmarkStart w:id="5"`)
	inside, _, _ = strings.Cut(inside, "<w:bookmarkEnd")
	if !strings.Contains(inside, "<w:del ") || !strings.Contains(inside, "<w:ins ") {
		t.Fatal(out)
	}
	_, shown := Preview(diff.Compare(left, right, diff.StructuralStrategy{}))
	var deleted, added strings.Builder
	for _, r := range shown[0].Runs {
		if r.Kind == "delete" {
			deleted.WriteString(r.Text)
		}
		if r.Kind == "insert" {
			added.WriteString(r.Text)
		}
	}
	if deleted.String() != "We11." || added.String() != "They22!" {
		t.Fatal(shown)
	}
}

func TestNestedBlockControls(t *testing.T) {
	makeDoc := func(value string) *model.Document {
		ctrl := wrapControl("2", "", cellText(value)+cellText("Terms"))
		tbl := tableXML([]string{wrapControl("3", "", cellText("Cost "+value))})
		return testDocx(t, cellText("Before")+wrapControl("1", "", ctrl+tbl)+cellText("After"))
	}
	a, b := makeDoc("one"), makeDoc("two")
	cs := diff.Compare(a, b, diff.StructuralStrategy{})
	if cs.Stats.Modified != 2 || cs.Stats.Kept != 3 || b.Blocks[3].Text != "Cost two" {
		t.Fatalf("missing controlled blocks: %+v", cs)
	}
	out := renderPair(t, a, b)
	if strings.Count(out, "<w:sdt>") != 3 ||
		!slices.Equal(revisionText(t, out, false), []string{"Before", "one", "Terms", "Cost one", "After"}) ||
		!slices.Equal(revisionText(t, out, true), []string{"Before", "two", "Terms", "Cost two", "After"}) {
		t.Fatal(out)
	}
}

func TestNestedControlProtection(t *testing.T) {
	lock := `<w:lock w:val="contentLocked"/>`
	for _, fixed := range []bool{true, false} {
		doc := func(label, value, id string) *model.Document {
			settings := ""
			if fixed {
				settings = lock
			}
			child := wrapControl(id, "<w:text/>", textRun(value))
			return testDocx(t, "<w:p>"+textRun(label)+wrapControl("1", settings, child)+"</w:p>")
		}
		left := doc("Fee ", "$100", "2")
		if !strings.Contains(renderPair(t, left, doc("Amount ", "$100", "2")), `w:id w:val="2"`) {
			t.Fatal("lost inner control")
		}
		right := doc("Fee ", "$100", "3")
		if fixed {
			right = doc("Fee ", "$200", "2")
		}
		if err := CheckRedline(diff.Compare(left, right, diff.StructuralStrategy{})); err == nil || !strings.Contains(err.Error(), "control") {
			t.Fatal(err)
		}
	}
	block := func(value string) *model.Document {
		return testDocx(t, wrapControl("1", lock, wrapControl("2", "", cellText(value))))
	}
	if err := CheckRedline(diff.Compare(block("10"), block("20"), diff.StructuralStrategy{})); err == nil || !strings.Contains(err.Error(), "protected") {
		t.Fatal(err)
	}
}
