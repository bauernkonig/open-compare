package render

import (
	"archive/zip"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
)

func tableXML(rows ...[]string) string {
	var s strings.Builder
	s.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/></w:tblPr><w:tblGrid>`)
	s.WriteString(strings.Repeat(`<w:gridCol w:w="3000"/>`, len(rows[0])))
	s.WriteString("</w:tblGrid>")
	for _, row := range rows {
		s.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		for _, cell := range row {
			s.WriteString(`<w:tc><w:tcPr><w:shd w:fill="C0FFEE"/></w:tcPr>` + cell + `</w:tc>`)
		}
		s.WriteString("</w:tr>")
	}
	return s.String() + "</w:tbl>"
}

func cellText(s string) string { return "<w:p>" + textRun(s) + "</w:p>" }

func TestShiftedRowShading(t *testing.T) {
	// An inserted row pushes the same retained row onto a different band.
	first, last := []string{cellText("Start")}, []string{cellText("End")}
	left := testDocx(t, tableXML(first, last))
	right := testDocx(t, strings.ReplaceAll(tableXML(first, []string{cellText("New")}, last),
		`w:fill="C0FFEE"`, `w:fill="FFFFFF"`))
	for _, pair := range [][2]*model.Document{{left, right}, {right, left}} {
		out := renderPair(t, pair[0], pair[1])
		if strings.Count(out, "<w:tcPrChange ") != 1 {
			t.Fatalf("only the shifted row needs a shading revision: %s", out)
		}
		doc, err := parseXML([]byte(out))
		if err != nil {
			t.Fatal(err)
		}
		tbl := findChild(findChild(doc, "body"), "tbl")
		tr := tbl.children[len(tbl.children)-1]
		grid := findChild(findChild(tbl, "tblGrid"), "tblGridChange")
		row := findChild(findChild(tr, "trPr"), "trPrChange")
		if findChild(findChild(grid, "tblGrid"), "gridCol") == nil || len(grid.attrs) != 1 ||
			findChild(findChild(row, "trPr"), "cantSplit") == nil {
			t.Fatalf("missing original grid or row properties for Reject All: %s", out)
		}
		pr := findChild(findChild(tr, "tc"), "tcPr")
		old := findChild(findChild(pr, "tcPrChange"), "tcPr")
		wantOld, wantNew := "C0FFEE", "FFFFFF"
		if pair[0] == right {
			wantOld, wantNew = wantNew, wantOld
		}
		fill := func(props *node) string {
			if shd := findChild(props, "shd"); shd != nil && len(shd.attrs) > 0 {
				return shd.attrs[0].Value
			}
			return ""
		}
		if fill(old) != wantOld || fill(pr) != wantNew {
			t.Fatalf("incorrect banding for shifted row: %s", out)
		}
	}
}

func TestChangedRowBetweenDeletionAndInsertion(t *testing.T) {
	row := func(label, party, price string) []string {
		return []string{cellText(label), cellText(party), cellText(price)}
	}
	a := testDocx(t, tableXML(row("Reserve", "Buyer", "$12,000"), row("Escrow fee", "Company", "$2,500")))
	b := testDocx(t, tableXML(row("Escrow fee", "Company", "$2,050"), row("Settlement", "Escrow Agent", "$9,000")))
	for _, strategy := range diff.Strategies() {
		for _, pair := range [][2]*model.Document{{a, b}, {b, a}} {
			cs := diff.Compare(pair[0], pair[1], strategy)
			_, shown := Preview(cs)
			kinds := []string{"delete", "modify", "insert"}
			if pair[0] == b {
				slices.Reverse(kinds)
			}
			if len(shown) != 1 || !slices.Equal(shown[0].RowKinds, kinds) {
				t.Fatalf("shifted row in %s: %+v", strategy.Name(), cs.Ops)
			}
			for _, r := range shown[0].Runs {
				if (r.Text == "Company" || r.Text == "Escrow fee") && r.Kind != "keep" {
					t.Fatalf("unchanged cell marked up: %+v", r)
				}
			}
		}
	}
}

func TestTableCellBoundaries(t *testing.T) {
	for _, strategy := range []diff.Strategy{diff.StructuralStrategy{}, diff.TextStrategy{}} {
		makeDoc := func(a, b string) *model.Document {
			return testDocx(t, tableXML([]string{cellText(a), cellText(b)}))
		}
		for _, tc := range [][4]string{
			{"AB", "C", "A", "BC"}, {"A", "", "", "A"}, {"10", "12", "20", "24"},
			{"North East", "South", "North", "East South"},
		} {
			left, right := makeDoc(tc[0], tc[1]), makeDoc(tc[2], tc[3])
			cs := diff.Compare(left, right, strategy)
			if cs.Stats.Modified != 1 || len(cs.Ops) != 1 || CheckRedline(cs) != nil {
				t.Fatalf("%s, %v: %+v", strategy.Name(), tc, cs.Ops)
			}
			if left.Blocks[0].Text != tc[0]+"\t"+tc[1] {
				t.Fatal("cell boundary lost", left.Blocks[0].Text)
			}
			out := renderPair(t, left, right)
			if !slices.Equal(revisionText(t, out, false), tc[:2]) || !slices.Equal(revisionText(t, out, true), tc[2:]) {
				t.Fatalf("crossed cells: %v, %s", tc, out)
			}
		}
	}
}

func TestTableDesktopAndWordRevisions(t *testing.T) {
	doc := func(amount, days, id string) *model.Document {
		return testDocx(t, cellText("Terms")+tableXML(
			[]string{`<w:p><w:r><w:rPr><w:lang w:val="fr-FR"/></w:rPr><w:t>Fee</w:t></w:r></w:p>`, fieldParagraph("Pay ", amount, amount, id)},
			[]string{cellText("Notice") + "<w:p/>", cellText("Within " + days + " days")},
		)+cellText("End"))
	}
	left, right := doc("$100", "ten", "3"), doc("$200", "five", "9")
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	plan, preview := Preview(cs)
	if len(preview) != 3 || !preview[1].Table || preview[1].Break != "" || cs.Stats.Kept != 2 || cs.Stats.Modified != 1 {
		t.Fatalf("unexpected preview %+v", preview)
	}
	var original, revised strings.Builder
	var separators []string
	paragraphs := [][]PreviewRun{nil}
	for _, run := range preview[1].Runs {
		if run.Kind != "insert" {
			original.WriteString(run.Text)
		}
		if run.Kind != "delete" {
			revised.WriteString(run.Text)
		}
		if run.Separator != "" {
			separators = append(separators, run.Separator)
			paragraphs = append(paragraphs, nil)
		} else {
			i := len(paragraphs) - 1
			paragraphs[i] = append(paragraphs[i], run)
		}
	}
	if original.String() != left.Blocks[1].Text || revised.String() != right.Blocks[1].Text ||
		revised.String() != "Fee\tPay $200 due $200 now\nNotice\n\tWithin five days" ||
		!slices.Equal(separators, []string{"cell", "row", "paragraph", "cell"}) {
		t.Fatalf("lost table structure %q / %q: %v", original.String(), revised.String(), separators)
	}
	z, err := zip.OpenReader(left.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	dir := t.TempDir()
	gui, cli := filepath.Join(dir, "gui.docx"), filepath.Join(dir, "cli.docx")
	if err := plan.Write(&z.Reader, gui); err != nil {
		t.Fatal(err)
	}
	if err := TrackedChanges(left, cs, cli); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{gui, cli} {
		actual := writtenRevisions(t, path)
		if len(actual) != len(paragraphs)+2 {
			t.Fatal(actual)
		}
		for i, want := range paragraphs {
			got := actual[1+i]
			if !slices.Equal(got.Runs, want) || got.Break != "" {
				t.Fatalf("paragraph %d: %+v, want %+v", i, got, want)
			}
		}
	}
	xml := renderPair(t, left, right)
	for _, fragment := range []string{`w:val="TableGrid"`, `w:w="3000"`, `<w:cantSplit`, `w:fill="C0FFEE"`, `w:val="fr-FR"`, `w:bookmarkStart w:id="3"`, `w:fldSimple w:instr=" REF Fee "`} {
		if !strings.Contains(xml, fragment) {
			t.Errorf("missing %s", fragment)
		}
	}
}

func TestTableEngineAndStyles(t *testing.T) {
	doc := func(label, style, format string) *model.Document {
		return testDocx(t, tableXML([]string{cellText(label), `<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr><w:r><w:rPr>` + format + `</w:rPr><w:t>Amount</w:t></w:r></w:p>`}))
	}
	left, right := doc("Fee", "Normal", ""), doc("Fee", "Heading1", "<w:b/>")
	if cs := diff.Compare(left, right, diff.TextStrategy{}); cs.Stats.Kept != 1 {
		t.Fatal(cs.Stats)
	}
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	_, shown := Preview(cs)
	if cs.Stats.Modified != 1 || !strings.Contains(shown[0].StyleChange, "column 2") ||
		!shown[0].Runs[len(shown[0].Runs)-1].Bold || !strings.Contains(renderPair(t, left, right), "<w:pPrChange") {
		t.Fatalf("formatting %+v", shown)
	}
	cs = diff.Compare(left, doc("Charge", "Heading1", "<w:b/>"), diff.TextStrategy{})
	_, shown = Preview(cs)
	last := shown[0].Runs[len(shown[0].Runs)-1]
	if shown[0].StyleChange != "" || last.Bold || last.Kind != "keep" {
		t.Fatalf("format-only cell changed in text mode: %+v", shown)
	}
}

func TestUnsupportedTableChanges(t *testing.T) {
	p := cellText("Line")
	tbl := tableXML([]string{p})
	for _, tc := range []struct{ name, left, right string }{
		{"field in added row", tbl, tableXML([]string{p}, []string{fieldParagraph("Fee ", "10", "10", "1")})},
		{"drawing in removed table", tableXML([]string{`<w:p><w:r><w:drawing/></w:r></w:p>`}), ""},
		{"external reference", "", strings.Replace(tbl, "<w:tcPr>", `<w:tcPr><w:custom r:id="rId5"/>`, 1)},
		{"pending row", strings.Replace(tbl, "<w:trPr>", "<w:trPr><w:ins/>", 1), tableXML([]string{cellText("new")})},
		{"invalid nested row", tableXML([]string{"<w:tbl><w:tr/></w:tbl>" + p}), tableXML([]string{tbl + cellText("Line two")})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := testDocx(t, tc.left), testDocx(t, tc.right)
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			_, preview := Preview(cs)
			if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "table") || len(preview) != len(cs.Ops) {
				t.Fatalf("expected safe preview and warning: %v, %+v", err, preview)
			}
			path := filepath.Join(t.TempDir(), "saved.docx")
			if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := TrackedChanges(left, cs, path); err == nil || string(readBytes(t, path)) != "saved" {
				t.Fatal("unsafe write", err)
			}
		})
	}
}

func TestTableCellPreflight(t *testing.T) {
	field := fieldParagraph("Fee ", "$10", "$10", "1")
	doc := func(content string) *model.Document { return testDocx(t, tableXML([]string{"<w:p/>", content})) }
	cs := diff.Compare(doc(field), doc(strings.Replace(field, "REF Fee", "REF Tax", 1)), diff.StructuralStrategy{})
	if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), "row 1, column 2") || !strings.Contains(err.Error(), "fields") {
		t.Fatal(err)
	}
	linked := testDocxWithLinks(t, tableXML([]string{"<w:p/>", `<w:p><w:hyperlink r:id="rId5">` + textRun("Link") + `</w:hyperlink></w:p>`}),
		`<Relationships><Relationship Id="rId5" Type="http://example.org/hyperlink" Target="https://example.org/" TargetMode="External"/></Relationships>`)
	if err := CheckRedline(diff.Compare(doc(cellText("Link")), linked, diff.StructuralStrategy{})); err == nil || !strings.Contains(err.Error(), "hyperlink") {
		t.Fatal(err)
	}
}

// Independently project the table tree in each direction. Retain row,
// cell, paragraph and control boundaries, including empty paragraphs.
func readTables(t *testing.T, body string, accept bool) string {
	t.Helper()
	type element struct {
		XMLName  xml.Name
		Text     string    `xml:",chardata"`
		Value    string    `xml:"val,attr"`
		Children []element `xml:",any"`
	}
	var doc element
	if err := xml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatal(err)
	}
	skip := "ins"
	if accept {
		skip = "del"
	}
	var project func(element, bool) string
	project = func(n element, inside bool) string {
		tag := n.XMLName.Local
		switch tag {
		case skip:
			return ""
		case "tr":
			for _, child := range n.Children {
				if child.XMLName.Local == "trPr" && slices.ContainsFunc(child.Children, func(p element) bool {
					return p.XMLName.Local == skip
				}) {
					return ""
				}
			}
		case "tbl":
			inside = true
		case "p":
			if !inside {
				return ""
			}
		case "t", "delText":
			return n.Text
		case "id":
			return "#" + n.Value
		}
		var contents strings.Builder
		for _, c := range n.Children {
			contents.WriteString(project(c, inside))
		}
		switch tag {
		case "tbl":
			if contents.Len() == 0 {
				return ""
			}
			fallthrough
		case "tr", "tc", "p", "sdt", "sdtContent":
			return tag + "[" + contents.String() + "]"
		}
		return contents.String()
	}
	return project(doc, false)
}

func TestStructuralTableRevisions(t *testing.T) {
	p := cellText
	row := func(a, b string) []string { return []string{p(a), p(b)} }
	h, a, b := row("Item", "Amount"), row("Fee", "10"), row("Tax", "1")
	tbl := tableXML(h, a, b)
	merged := strings.Replace(tableXML([]string{p("Item")}, a, b), "<w:tcPr>", `<w:tcPr><w:gridSpan w:val="2"/>`, 1)
	merged = strings.Replace(merged, "</w:tblGrid>", `<w:gridCol w:w="3000"/></w:tblGrid>`, 1)
	nest := func(child string) string {
		return tableXML([]string{p("Before") + child + p("After"), p("Other")})
	}
	wrapped := func(child string) string {
		cell := wrapControl("12", "", "<w:tc>"+p("Before")+child+p("After")+"</w:tc>")
		return "<w:tbl>" + wrapControl("10", "", wrapControl("11", "", "<w:tr>"+cell+"</w:tr>")) + "</w:tbl>"
	}
	inner := tableXML(h, row("New", "5"), row("Fee", "11"), b)
	for _, tc := range []struct{ name, left, right string }{
		{"nested edit and insert", nest(tbl), nest(inner)},
		{"nested delete and edit", nest(inner), nest(tbl)},
		{"nested blank", nest(tbl), nest(tableXML(h, row("", ""), a, b))},
		{"three levels", nest(nest(tbl)), nest(nest(inner))},
		{"nested table before paragraph", tableXML([]string{p("")}), tableXML([]string{tbl + p("")})},
		{"add nested table", nest(""), nest(tbl)}, {"remove nested table", nest(tbl), nest("")},
		{"whole nested", "", nest(tbl)}, {"remove whole nested", nest(tbl), ""},
		{"nested column change", nest(tbl), nest(tableXML([]string{p("New")}))},
		{"nested merge", nest(tbl), nest(merged)},
		{"adjacent nested tables", nest(tbl + merged), nest(inner + merged)},
		{"wrapped edit", wrapped(tbl), wrapped(inner)},
		{"wrapped addition", wrapped(""), wrapped(tbl)},
		{"wrapped removal", wrapped(tbl), wrapped("")},
		{"insert whole", "", tbl}, {"delete whole", tbl, ""},
		{"new first row", tableXML(a, b), tbl}, {"delete first", tbl, tableXML(a, b)},
		{"insert middle and edit", tbl, tableXML(h, row("Cost", "5"), row("Fee", "11"), b)},
		{"delete middle", tbl, tableXML(h, b)}, {"append row", tbl, tableXML(h, a, b, row("Total", "11"))},
		{"blank row", tbl, tableXML(h, row("", ""), a, b)},
		{"insert paragraph", tbl, tableXML(h, []string{p("Fee"), p("10") + p("Monthly")}, b)},
		{"change columns", tbl, tableXML([]string{p("A"), p("B"), p("C")})},
		{"merge", tbl, merged}, {"split", merged, tbl},
		{"replace paragraph", p("Old"), tbl}, {"replace table", tbl, p("New")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := testDocx(t, tc.left), testDocx(t, tc.right)
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			plan, shown := Preview(cs)
			if err := CheckRedline(cs); err != nil {
				t.Fatal(err)
			}
			for _, item := range shown {
				var old, newText strings.Builder
				for _, r := range item.Runs {
					if r.Kind != "insert" {
						old.WriteString(r.Text)
					}
					if r.Kind != "delete" {
						newText.WriteString(r.Text)
					}
				}
				if item.LeftIndex >= 0 && left.Blocks[item.LeftIndex].Text != old.String() || item.RightIndex >= 0 && right.Blocks[item.RightIndex].Text != newText.String() {
					t.Fatalf("preview lost structure %q, %q, %+v", old.String(), newText.String(), item)
				}
			}
			if strings.HasPrefix(tc.name, "nested") || strings.HasPrefix(tc.name, "wrapped") {
				if len(shown) != 1 || !slices.Equal(shown[0].RowKinds, []string{"modify"}) {
					t.Fatalf("outer grid replaced: %+v", shown)
				}
			}
			if tc.name == "nested edit and insert" {
				nested := shown[0].Runs[2].Grid
				if nested == nil || !slices.Equal(nested.RowKinds, []string{"keep", "insert", "modify", "keep"}) {
					t.Fatalf("lost inner grid: %+v", shown)
				}
			}
			out := renderPair(t, left, right)
			for _, accept := range []bool{false, true} {
				src := tc.left
				if accept {
					src = tc.right
				}
				want := readTables(t, "<document><body>"+src+"</body></document>", accept)
				got := readTables(t, out, accept)
				if got != want {
					t.Fatalf("accept=%v got %q want %q\n%s", accept, got, want, out)
				}
			}
			z, err := zip.OpenReader(left.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			path := filepath.Join(t.TempDir(), "review.docx")
			if err := plan.Write(&z.Reader, path); err != nil {
				t.Fatal(err)
			}
			current, err := extract.ExtractDocx(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(current.Blocks) != len(right.Blocks) && (tc.name != "replace paragraph") {
				t.Fatalf("extra blocks: %+v", current.Blocks)
			}
			for _, block := range current.Blocks {
				if block.Table != nil && block.Text != right.Blocks[0].Text {
					t.Fatalf("wrong current text %q", block.Text)
				}
			}
			if tc.name == "insert middle and edit" {
				if !slices.Equal(shown[0].RowKinds, []string{"keep", "insert", "modify", "keep"}) || strings.Count(out, "<w:tr>") != 4 || !strings.Contains(out, "</w:cantSplit><w:ins ") {
					t.Fatal(shown, out)
				}
			}
			if tc.name == "merge" && !strings.Contains(out, `w:gridSpan w:val="2"`) {
				t.Fatal(out)
			}
		})
	}
}

func TestTableMergeGrid(t *testing.T) {
	top := []string{cellText("Fee"), cellText("Tax")}
	bottom := []string{cellText(""), cellText("Total")}
	old := tableXML(top, bottom)
	first := strings.Replace(old, "<w:tcPr>", `<w:tcPr><w:vMerge w:val="restart"/>`, 1)
	last := strings.LastIndex(first[:strings.Index(first, cellText(""))], "<w:tcPr>")
	next := first[:last] + strings.Replace(first[last:], "<w:tcPr>", "<w:tcPr><w:vMerge/>", 1)
	a, b := testDocx(t, old), testDocx(t, next)
	cs := diff.Compare(a, b, diff.StructuralStrategy{})
	_, shown := Preview(cs)
	if len(shown) != 2 || len(shown[1].Merges) != 2 ||
		shown[1].Merges[0].RowSpan != 2 || shown[1].Merges[1].RowSpan != -1 {
		t.Fatalf("vertical merge missing %+v", shown)
	}
	if xml := renderPair(t, a, b); strings.Count(xml, "<w:vMerge") != 2 {
		t.Fatal(xml)
	}
	// A continuation without a restart must never hide content.
	broken := strings.Replace(next, `<w:vMerge w:val="restart"/>`, "", 1)
	if err := CheckRedline(diff.Compare(a, testDocx(t, broken), diff.StructuralStrategy{})); err == nil {
		t.Fatal("unsafe vertical merge")
	}
}

func TestRowProjectionAndAlignment(t *testing.T) {
	makeDoc := func(labels ...string) *model.Document {
		var rows [][]string
		for _, label := range labels {
			rows = append(rows, []string{cellText(label)})
		}
		return testDocx(t, tableXML(rows...))
	}
	for _, strategy := range []diff.Strategy{diff.StructuralStrategy{}, diff.TextStrategy{}} {
		for _, tc := range []struct{ a, b []string }{
			{[]string{"A", "B", "C"}, []string{"X", "A", "B"}},
			{[]string{"B", "C"}, []string{"A", "B", "C"}},
			{[]string{"A", "B", "C"}, []string{"B", "C"}},
			{[]string{"Fee", "Tax"}, []string{"FEE", "Charge", "Tax"}},
			{[]string{"", "X", ""}, []string{"X", "", "", ""}},
		} {
			cs := diff.Compare(makeDoc(tc.a...), makeDoc(tc.b...), strategy)
			_, shown := Preview(cs)
			if len(shown) != 1 || !slices.Contains(shown[0].RowKinds, "insert") && !slices.Contains(shown[0].RowKinds, "delete") {
				t.Fatalf("missing row edits %+v", shown)
			}
			var old, now strings.Builder
			for _, r := range shown[0].Runs {
				if r.Kind != "insert" {
					old.WriteString(r.Text)
				}
				if r.Kind != "delete" {
					now.WriteString(r.Text)
				}
			}
			if old.String() != strings.Join(tc.a, "\n") || now.String() != strings.Join(tc.b, "\n") {
				t.Fatalf("wrong separators: %q vs %q", old.String(), now.String())
			}
		}
	}
}

func TestRowAndCellControls(t *testing.T) {
	cell := func(s string) string { return "<w:tc>" + s + "</w:tc>" }
	row := func(s string) string { return "<w:tr>" + s + "</w:tr>" }
	fixed := wrapControl("21", `<w:lock w:val="contentLocked"/>`, cell(cellText("Fixed")))
	regular := func(a, b string) string { return row(cell(cellText(a)) + cell(cellText(b))) }
	content := func(fee, prefix, suffix string) string {
		inner := tableXML([]string{fieldParagraph("Pay ", fee, fee, "8")})
		inner = wrapControl("25", "", inner)
		cells := fixed + wrapControl("22", "", wrapControl("23", "", cell(inner+cellText("Tail"))))
		return "<w:tbl>" + prefix + wrapControl("20", `<w:tag w:val="rates"/>`, row(cells)+regular("Total", "Due")) + suffix + "</w:tbl>"
	}
	before := content("100", "", "")
	after := content("200", regular("Start", "Here"), regular("End", "Here"))
	left, right := testDocx(t, before), testDocx(t, after)
	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	plan, shown := Preview(cs)
	if err := CheckRedline(cs); err != nil || len(shown) != 1 || !slices.Equal(shown[0].RowKinds, []string{"insert", "modify", "keep", "insert"}) {
		t.Fatalf("wrapped rows misaligned: %v, %+v", err, shown)
	}
	out := renderPair(t, left, right)
	for _, marker := range []string{`<w:tag w:val="rates"`, `<w:lock w:val="contentLocked"`, `<w:bookmarkStart w:id="8"`, `<w:fldSimple w:instr=" REF Fee "`} {
		if strings.Count(out, marker) != 1 {
			t.Fatalf("lost or duplicated %s in %s", marker, out)
		}
	}
	for _, accept := range []bool{false, true} {
		want := before
		if accept {
			want = after
		}
		if got := readTables(t, out, accept); got != readTables(t, want, accept) {
			t.Fatalf("accept=%v: %s", accept, got)
		}
	}
	z, err := zip.OpenReader(left.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	gui, cli := filepath.Join(t.TempDir(), "gui.docx"), filepath.Join(t.TempDir(), "cli.docx")
	if err := plan.Write(&z.Reader, gui); err != nil {
		t.Fatal(err)
	}
	if err := TrackedChanges(left, cs, cli); err != nil {
		t.Fatal(err)
	}
	var want []PreviewRun
	for _, run := range shown[0].Runs {
		if run.Separator == "" {
			want = append(want, run)
		}
	}
	for _, path := range []string{gui, cli} {
		var got []PreviewRun
		for _, p := range writtenRevisions(t, path) {
			got = append(got, p.Runs...)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("different text revisions in %s: %+v, want %+v", path, got, want)
		}
	}
}

func TestWrappedTablePreflight(t *testing.T) {
	fixed := `<w:lock w:val="contentLocked"/>`
	doc := func(row, cell, value string) string {
		tc := "<w:tc>" + tableXML([]string{cellText(value)}) + "<w:p/></w:tc>"
		if cell != "-" {
			tc = wrapControl("1", cell, tc)
		}
		tr := "<w:tr>" + tc + "</w:tr>"
		if row != "-" {
			tr = wrapControl("1", row, tr)
		}
		return "<w:tbl>" + tr + "</w:tbl>"
	}
	plain := doc("-", "-", "A")
	for _, tc := range []struct{ name, left, right, reason string }{
		{"fixed row", doc(fixed, "-", "A"), doc(fixed, "-", "B"), "protected"},
		{"bound cell", doc("-", "<w:dataBinding/>", "A"), doc("-", "<w:dataBinding/>", "B"), "protected"},
		{"changed row", doc("", "-", "A"), doc("<w:alias/>", "-", "A"), "control"},
		{"changed cell", doc("-", "", "A"), doc("-", "<w:tag/>", "A"), "control"},
		{"added", plain, doc("-", "", "A"), "control"},
		{"removed", doc("", "-", "A"), plain, "control"},
		{"different scope", doc("", "-", "A"), doc("-", "", "A"), "control"},
		{"missing content", strings.Replace(plain, "<w:tr>", "<w:sdt/><w:tr>", 1), doc("-", "-", "B"), "table"},
		{"pending inner row", strings.Replace(plain, "<w:trPr>", "<w:trPr><w:ins/>", 1), doc("-", "-", "B"), "resolve"},
		{"nested drawing", strings.Replace(plain, "<w:r>", "<w:r><w:drawing/>", 1), doc("-", "-", "B"), "drawing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := testDocx(t, tc.left), testDocx(t, tc.right)
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			_, shown := Preview(cs)
			if err := CheckRedline(cs); err == nil || !strings.Contains(err.Error(), tc.reason) || len(shown) == 0 {
				t.Fatalf("expected %s, got %v, %+v", tc.reason, err, shown)
			}
			if tc.reason == "control" && diff.Compare(left, right, diff.TextStrategy{}).Stats.Kept != 1 {
				t.Fatal("text mode counted a control definition change")
			}
		})
	}
}

func TestNestedTableIdentity(t *testing.T) {
	outer := func(s string) *model.Document { return testDocx(t, tableXML([]string{s + cellText("Tail")})) }
	nested := tableXML([]string{cellText("Fee")})
	plain, grid := outer(cellText("Fee")), outer(nested)
	bold := outer(strings.Replace(nested, "<w:r>", "<w:r><w:rPr><w:b/></w:rPr>", 1))
	if plain.Blocks[0].Text != grid.Blocks[0].Text {
		t.Fatal("fixture text differs")
	}
	for _, strategy := range []diff.Strategy{diff.TextStrategy{}, diff.StructuralStrategy{}} {
		if diff.Compare(plain, grid, strategy).Stats.Kept != 0 {
			t.Fatal("flattened a nested grid")
		}
		cs := diff.Compare(grid, bold, strategy)
		_, p := Preview(cs)
		if !p[0].Table || p[0].Runs[0].Grid == nil {
			t.Fatal("lost table in review")
		}
		if strategy.Name() == "text" {
			if cs.Stats.Kept != 1 {
				t.Fatal("text mode detected formatting")
			}
		} else if cs.Stats.Modified != 1 || !strings.Contains(renderPair(t, grid, bold), "<w:b>") {
			t.Fatal("ignored inner formatting")
		}
	}
}

func TestWrappedRowAnchor(t *testing.T) {
	row := func(value string) string { return "<w:tr><w:tc>" + cellText(value) + "</w:tc></w:tr>" }
	doc := func(extra, value string) *model.Document {
		return testDocx(t, "<w:tbl>"+extra+wrapControl("2", "", row(value))+"</w:tbl>")
	}
	left, right := doc("", "Fee"), doc(row("Fee"), "Amount")
	for _, strategy := range []diff.Strategy{diff.TextStrategy{}, diff.StructuralStrategy{}} {
		cs := diff.Compare(left, right, strategy)
		_, shown := Preview(cs)
		if err := CheckRedline(cs); err != nil || !slices.Equal(shown[0].RowKinds, []string{"insert", "modify"}) {
			t.Fatalf("new row displaced existing control in %s: %v %+v", strategy.Name(), err, shown)
		}
	}
}
