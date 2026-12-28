package report

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

func sampleComparison() *model.ChangeSet {
	doc := func(path, format string, lines ...string) *model.Document {
		d := &model.Document{Path: path, Format: format}
		for _, text := range lines {
			d.Blocks = append(d.Blocks, model.Block{Text: text})
		}
		return d
	}
	left := doc("old<script>.docx", "docx", "Removed", "Same clause", "Pay the fee now")
	right := doc("new&file.pdf", "pdf", "Same clause", "Pay the fee later", "A <script>alert(1)</script> & €")
	return diff.Compare(left, right, diff.StructuralStrategy{})
}

func TestJSONRoundTrip(t *testing.T) {
	cs := sampleComparison()
	var buf bytes.Buffer
	if err := JSON(&buf, cs); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version int `json:"version"`
		Data
	}
	dec := json.NewDecoder(&buf)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || !reflect.DeepEqual(got.Data, From(cs, "text")) ||
		len(got.Changes) != 4 || got.Changes[0].RightIndex != -1 || got.Changes[1].Kind != "keep" ||
		got.Changes[2].Similarity != .75 || got.Changes[3].LeftIndex != -1 {
		t.Fatalf("unexpected JSON report: %+v", got)
	}
}

func TestHTMLEscapesAndFilters(t *testing.T) {
	cs := sampleComparison()
	var buf bytes.Buffer
	if err := HTML(&buf, cs); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	if strings.Contains(body, "Same clause") || strings.Contains(body, "<script") || strings.Count(body, "<article>") != 3 {
		t.Fatalf("unexpected HTML: %s", body)
	}
	for _, fragment := range []string{"old&lt;script&gt;", "new&amp;file.pdf", "A &lt;script&gt;alert(1)&lt;/script&gt; &amp; €", "Removed", "Pay the fee now", "Pay the fee later", "75.0%", "text engine"} {
		if !strings.Contains(body, fragment) {
			t.Errorf("missing %q", fragment)
		}
	}
	buf.Reset()
	if err := HTML(&buf, diff.Compare(cs.Left, cs.Left, diff.TextStrategy{})); err != nil ||
		!strings.Contains(buf.String(), "No changes found") || strings.Contains(buf.String(), "<article>") {
		t.Fatalf("unchanged report: %v %s", err, buf.String())
	}
}

func TestHTMLPreservesOriginalFormatting(t *testing.T) {
	const before, after = "Payment is due Monday.", "Payment is due Friday."
	left := &model.Document{Format: "docx", Blocks: []model.Block{{
		Text: before, Runs: []model.Run{{Text: before, Font: "Aptos", Size: "27", Color: "203040", Bold: true}},
		Properties: []model.WordProperty{{Name: "pPr", Children: []model.WordProperty{
			{Name: "jc", Attrs: []xml.Attr{{Name: xml.Name{Local: "val"}, Value: "both"}}},
			{Name: "ind", Attrs: []xml.Attr{{Name: xml.Name{Local: "hanging"}, Value: "360"}}},
		}}},
	}}}
	right := &model.Document{Format: "docx", Blocks: []model.Block{{Text: after, Runs: []model.Run{{Text: after}}}}}
	var buf bytes.Buffer
	if err := HTML(&buf, diff.Compare(left, right, diff.StructuralStrategy{})); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	for _, fragment := range []string{"text-align:justify", "text-indent:-18pt", "font-family:'Aptos'", "font-weight:bold", "font-size:13.5pt", "color:#203040"} {
		if strings.Count(body, fragment) < 2 || strings.Contains(body, "ZgotmplZ") {
			t.Fatalf("missing %s in %s", fragment, body[strings.Index(body, "<article>"):])
		}
	}
}

func TestTableReports(t *testing.T) {
	doc := func(text string) *model.Document {
		cell := func(s string) model.Cell { return model.Cell{Blocks: []model.Block{{Text: s}}} }
		table := &model.Table{Rows: [][]model.Cell{{cell("Fee"), cell(text)}, {cell("Status"), cell("")}}}
		return &model.Document{Format: "docx", Blocks: []model.Block{{Kind: model.BlockTable, Text: "Fee\t" + text + "\nStatus\t", Table: table}}}
	}
	cs := diff.Compare(doc("<old>"), doc("new & final"), diff.StructuralStrategy{})
	text := Text(cs, cs.Engine)
	if !strings.Contains(text, "Row 1, column 2, paragraph 1") || !strings.Contains(text, "<old>") || strings.Contains(text, "Status") {
		t.Fatal(text)
	}
	var html, data bytes.Buffer
	if err := HTML(&html, cs); err != nil {
		t.Fatal(err)
	}
	if strings.Count(html.String(), "<table>") != 2 || strings.Count(html.String(), "<td>") != 8 ||
		!strings.Contains(html.String(), "&lt;old&gt;") || !strings.Contains(html.String(), "new &amp; final") {
		t.Fatal(html.String())
	}
	if err := JSON(&data, cs); err != nil {
		t.Fatal(err)
	}
	var report Data
	if err := json.Unmarshal(data.Bytes(), &report); err != nil || len(report.Changes) != 1 ||
		report.Changes[0].RightText != "Fee\tnew & final\nStatus\t" || report.Changes[0].RightKind != "table" {
		t.Fatal(data.String(), err)
	}
}

func TestNestedTableReports(t *testing.T) {
	doc := func(value string) *model.Document {
		cell := func(blocks ...model.Block) model.Cell { return model.Cell{Blocks: blocks} }
		table := func(text string, cells ...model.Cell) model.Block {
			return model.Block{Kind: model.BlockTable, Text: text, Table: &model.Table{Rows: [][]model.Cell{cells}}}
		}
		child := table("Amount\t"+value, cell(model.Block{Text: "Amount"}), cell(model.Block{Text: value}))
		parent := table("Terms\n"+child.Text+"\n", cell(model.Block{Text: "Terms"}, child, model.Block{}))
		return &model.Document{Format: "docx", Blocks: []model.Block{parent}}
	}
	cs := diff.Compare(doc("10"), doc("<20>"), diff.StructuralStrategy{})
	text := Text(cs, cs.Engine)
	if !strings.Contains(text, "Row 1, column 1, nested table at block 2\n      Row 1, column 2, paragraph 1") || !strings.Contains(text, "<20>") {
		t.Fatal(text)
	}
	var html, data bytes.Buffer
	if err := HTML(&html, cs); err != nil {
		t.Fatal(err)
	}
	if strings.Count(html.String(), "<table>") != 4 || !strings.Contains(html.String(), "&lt;20&gt;") || strings.Contains(html.String(), "<20>") {
		t.Fatal(html.String())
	}
	if err := JSON(&data, cs); err != nil {
		t.Fatal(err)
	}
	var report Data
	if err := json.Unmarshal(data.Bytes(), &report); err != nil || len(report.Changes) != 1 || report.Changes[0].RightText != "Terms\nAmount\t<20>\n" {
		t.Fatal(data.String(), err)
	}
}

func TestHTMLFormatsMovedTextWithoutOverridingMoveColors(t *testing.T) {
	const clause = "Payment is due within thirty calendar days."
	left := &model.Document{Blocks: []model.Block{{
		Text: clause + " Other terms remain.", Runs: []model.Run{
			{Text: "Payment is ", Font: "Aptos", Color: "203040"},
			{Text: "due within", Bold: true},
			{Text: " thirty calendar days. Other terms remain.", Font: "x';background:url(unwanted)", Color: "invalid"},
		},
	}}}
	right := &model.Document{Blocks: []model.Block{{Text: "Other terms remain. " + clause}}}
	var buf bytes.Buffer
	if err := HTML(&buf, diff.Compare(left, right, diff.StructuralStrategy{})); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	if strings.Count(body, "font-family:'Aptos'") != 2 || strings.Count(body, "font-weight:bold;") != 2 ||
		strings.Count(body, "<a id=") != 2 || strings.Contains(body, "203040") || strings.Contains(body, "unwanted") {
		t.Fatal(body)
	}
}

func TestMoveReports(t *testing.T) {
	doc := func(text string) *model.Document {
		return &model.Document{Blocks: []model.Block{{Text: text}}}
	}
	const clause = "Send the buyer <script> & the revised agreement tomorrow."
	cs := diff.Compare(doc("Start. "+clause+" End."), doc("Start. End. "+clause), diff.StructuralStrategy{})
	var data, html bytes.Buffer
	if err := JSON(&data, cs); err != nil {
		t.Fatal(err)
	}
	var report Data
	if err := json.Unmarshal(data.Bytes(), &report); err != nil || report.Stats.Moves != 1 || len(report.Changes) != 1 {
		t.Fatal(data.String(), err)
	}
	change := report.Changes[0]
	if len(change.MovedFrom) != 1 || len(change.MovedTo) != 1 {
		t.Fatal(data.String())
	}
	from, to := change.MovedFrom[0], change.MovedTo[0]
	if from.ID != to.ID || change.LeftText[from.Start:from.End] != clause || change.RightText[to.Start:to.End] != clause {
		t.Fatal(data.String())
	}
	if err := HTML(&html, cs); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"#008000", `href="#from-1"`, `href="#to-1"`, "Send the buyer &lt;script&gt; &amp;"} {
		if !strings.Contains(html.String(), fragment) || strings.Contains(html.String(), "<script>") {
			t.Errorf("unsafe or missing %q in %s", fragment, html.String())
		}
	}
	if text := Text(cs, cs.Engine); !strings.Contains(text, "Move 1") || !strings.Contains(text, clause) {
		t.Error(text)
	}
}

func TestMoveOnlySummaries(t *testing.T) {
	const clause = "The buyer will pay within thirty days."
	doc := func(paras ...string) *model.Document {
		d := &model.Document{}
		for _, p := range paras {
			d.Blocks = append(d.Blocks, model.Block{Text: p})
		}
		return d
	}
	for _, tc := range []struct {
		name        string
		left, right *model.Document
		modified    string
		raw         int
	}{
		{"within paragraph", doc(clause + " Intro."), doc("Intro. " + clause), "0", 1},
		{"paragraph transfer", doc("Intro. "+clause, "Terms."), doc("Intro.", "Terms. "+clause), "0", 2},
		{"move plus edit", doc(clause + " Intro."), doc("New Intro. " + clause), "1", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cs := diff.Compare(tc.left, tc.right, diff.StructuralStrategy{})
			var html bytes.Buffer
			if err := HTML(&html, cs); err != nil {
				t.Fatal(err)
			}
			text := Text(cs, cs.Engine)
			if !strings.Contains(text, "modified: "+tc.modified) || !strings.Contains(text, "Move 1") || !strings.Contains(html.String(), "<dt>Modified</dt><dd>"+tc.modified+"</dd>") {
				t.Error(text)
			}
			if tc.modified == "0" && strings.Contains(text, "[~]") {
				t.Error("duplicate modification")
			}
			if d := From(cs, cs.Engine); d.Stats.Moves != 1 || d.Stats.Modified != tc.raw {
				t.Fatal(d.Stats)
			}
		})
	}
}

func TestConsoleTruncatesAtCharacterBoundary(t *testing.T) {
	prefix := strings.Repeat("a", 199) + "€"
	if got := oneLine(prefix + "0"); got != prefix+"..." {
		t.Fatal(got)
	}
}
