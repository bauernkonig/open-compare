//go:build wails

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bauernkonig/open-compare/internal/extract"
)

func TestDesktopPreviewExport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, bookmark, value string) string {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, err := z.Create("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintf(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
			<w:body><w:p><w:bookmarkStart w:id="1" w:name="%s"/><w:r><w:t>%s</w:t></w:r>
			<w:bookmarkEnd w:id="1"/></w:p><w:p><w:fldSimple w:instr=" REF %s ">
			<w:r><w:t>%s</w:t></w:r></w:fldSimple></w:p></w:body></w:document>`, bookmark, value, bookmark, value); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	left := write("left.docx", "Fee", "$100")
	right := write("right.docx", "Fee", "$200")
	out := filepath.Join(dir, "out.docx")
	app := NewApp()
	rep, err := app.Compare(left, right, "structural")
	if err != nil || rep.RedlineError != "" || rep.Stats.Modified != 2 {
		t.Fatalf("unexpected report %+v, %v", rep, err)
	}
	if len(rep.Redline) != 2 {
		t.Fatalf("expected both the bookmark and its field in the preview: %+v", rep.Redline)
	}
	for _, p := range rep.Redline {
		var deleted, inserted strings.Builder
		for _, r := range p.Runs {
			switch r.Kind {
			case "delete":
				deleted.WriteString(r.Text)
			case "insert":
				inserted.WriteString(r.Text)
			}
		}
		if deleted.String() != "1" || inserted.String() != "2" {
			t.Fatalf("expected only the corrected digit to be highlighted: %+v", p.Runs)
		}
	}
	if _, err := app.GenerateRedline(rep.PreviewID, left); err == nil {
		t.Fatal("expected a retryable error for input overwrite")
	}
	if result, err := app.GenerateRedline(rep.PreviewID, out); err != nil || result.StaleReason != "" {
		t.Fatalf("save failed %+v, %v", result, err)
	}
	doc, err := extract.ExtractDocx(out)
	if err != nil || len(doc.Blocks) != 2 {
		t.Fatal("invalid export", err)
	}
	for i, b := range doc.Blocks {
		if b.Text != rep.Changes[i].RightText || len(b.Inline) != 2-i {
			t.Fatalf("export differs from preview at block %d: %+v", i, b)
		}
	}
	write("right.docx", "Tax", "$200")
	if result, err := app.GenerateRedline(rep.PreviewID, out); err != nil || result.StaleReason == "" {
		t.Fatalf("missing invalidation %+v, %v", result, err)
	}
	rep, err = app.Compare(left, right, "structural")
	if err != nil || !strings.Contains(rep.RedlineError, "bookmark") {
		t.Fatalf("expected an export warning before saving %+v, %v", rep, err)
	}
}

func TestDesktopTableAndNestedControls(t *testing.T) {
	dir := t.TempDir()
	row := func(content string) string {
		return "<w:tr><w:tc><w:p>" + content + "</w:p></w:tc></w:tr>"
	}
	write := func(name, newRow, value string, nested bool) string {
		path := filepath.Join(dir, name+".docx")
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		f, err := z.Create("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		control := `<w:sdt><w:sdtPr><w:id w:val="1"/></w:sdtPr><w:sdtContent><w:sdt><w:sdtPr><w:id w:val="2"/><w:text/></w:sdtPr><w:sdtContent><w:r><w:t>` + value + `</w:t></w:r></w:sdtContent></w:sdt></w:sdtContent></w:sdt>`
		table := `<w:tbl><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid>` + newRow + row(control) + `</w:tbl>`
		if nested {
			table = `<w:tbl><w:sdt><w:sdtPr><w:id w:val="3"/></w:sdtPr><w:sdtContent><w:tr><w:sdt><w:sdtPr><w:id w:val="4"/></w:sdtPr><w:sdtContent><w:tc>` + table + `<w:p/></w:tc></w:sdtContent></w:sdt></w:tr></w:sdtContent></w:sdt></w:tbl>`
		}
		_, err = fmt.Fprint(f, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+table+`</w:body></w:document>`)
		if err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("old", "", "Fee 100", false)
	b := write("new", row("<w:r><w:t>Terms</w:t></w:r>"), "Fee 200", false)
	app := NewApp()
	rep, err := app.Compare(a, b, "structural")
	if err != nil || rep.RedlineError != "" || len(rep.Redline) != 1 || strings.Join(rep.Redline[0].RowKinds, ",") != "insert,modify" {
		t.Fatalf("preview %+v, %v", rep, err)
	}
	out := filepath.Join(dir, "out.docx")
	if result, err := app.GenerateRedline(rep.PreviewID, out); err != nil || result.StaleReason != "" {
		t.Fatal(result, err)
	}
	doc, err := extract.ExtractDocx(out)
	if err != nil || len(doc.Blocks) != 1 || doc.Blocks[0].Text != "Terms\nFee 200" || len(doc.Blocks[0].Table.Rows[1][0].Blocks[0].Inline) != 4 {
		t.Fatalf("changed rows or lost controls: %+v, %v", doc, err)
	}

	t.Run("inside wrapped row and cell", func(t *testing.T) {
		a := write("nested-old", "", "Fee 100", true)
		b := write("nested-new", row("<w:r><w:t>Terms</w:t></w:r>"), "Fee 200", true)
		rep, err := app.Compare(a, b, "structural")
		if err != nil || rep.RedlineError != "" || len(rep.Redline) != 1 || strings.Join(rep.Redline[0].RowKinds, ",") != "modify" {
			t.Fatalf("unexpected preview %+v %v", rep, err)
		}
		start := rep.Redline[0].Runs[0]
		if start.Separator != "tableStart" || start.Grid == nil || strings.Join(start.Grid.RowKinds, ",") != "insert,modify" {
			t.Fatalf("missing nested rows %+v", start)
		}
		out := filepath.Join(dir, "nested.docx")
		if result, err := app.GenerateRedline(rep.PreviewID, out); err != nil || result.StaleReason != "" {
			t.Fatal(result, err)
		}
		doc, err := extract.ExtractDocx(out)
		if err != nil || len(doc.Blocks) != 1 || doc.Blocks[0].Text != "Terms\nFee 200\n" || doc.Blocks[0].Text != rep.Changes[0].RightText {
			t.Fatal("nested export differs from preview", doc, err)
		}
		cell := doc.Blocks[0].Table.Rows[0][0]
		if cell.Container == "" || len(cell.Blocks) != 2 || len(cell.Blocks[0].Table.Rows[1][0].Blocks[0].Inline) != 4 {
			t.Fatal("lost control or nested table")
		}
	})
}

func TestDesktopFooterChangeInvalidatesReview(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
		const r = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
		files := fstest.MapFS{
			"word/document.xml": {Data: []byte(`<w:document xmlns:w="` + w + `" xmlns:r="` + r + `"><w:body><w:p><w:r><w:t>Terms</w:t></w:r></w:p>
				<w:sectPr><w:footerReference w:type="default" r:id="bottom"/></w:sectPr></w:body></w:document>`)},
			"word/_rels/document.xml.rels": {Data: []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
				<Relationship Id="bottom" Type="` + r + `/footer" Target="terms.xml"/></Relationships>`)},
			"word/terms.xml": {Data: []byte(`<w:ftr xmlns:w="` + w + `"><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p></w:ftr>`)},
		}
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		if err := z.AddFS(files); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a, b := write("left.docx", "Draft"), write("right.docx", "Final")
	app := NewApp()
	out := filepath.Join(dir, "out.docx")
	for _, engine := range []string{"structural", "text"} {
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			previous, err := app.Compare(a, a, engine)
			if err != nil || previous.PreviewID == "" || previous.RedlineError != "" {
				t.Fatal("expected an exportable preview", err)
			}
			rep, err := app.Compare(pair[0], pair[1], engine)
			if err == nil || !strings.Contains(err.Error(), "footer") || rep.PreviewID != "" || rep.Changes != nil || rep.Redline != nil {
				t.Fatalf("unexpected preview %+v, error %v", rep, err)
			}
			if result, err := app.GenerateRedline(previous.PreviewID, out); err != nil || result.StaleReason == "" {
				t.Fatalf("retained stale review: %+v, %v", result, err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("unexpected output", err)
			}
		}
	}
}
