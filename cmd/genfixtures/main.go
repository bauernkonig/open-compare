// Command genfixtures writes sample .docx files into testdata/ for
// manual and automated testing:
//
//	original.docx    baseline contract-style document
//	modified.docx    text changes: insertions, deletions, edits
//	format-only.docx identical text to original, title in bold
package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

const rels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

var originalParas = []string{
	"SERVICES AGREEMENT",
	"This Agreement is entered into as of January 1, 2025, by and between Acme Corp and the Client.",
	"The Consultant shall provide software development services on a hourly basis at a rate of Two Hundred Dollars per hour.",
	"The Client may terminate this Agreement with thirty (30) days written notice.",
	"All intellectual property created under this Agreement shall remain the property of the Consultant.",
	"This Agreement constitutes the entire agreement between the parties.",
}

var modifiedParas = []string{
	"SERVICES AGREEMENT",
	"This Agreement is entered into as of February 1, 2025, by and between Acme Corp and the Client.",
	"The Consultant shall provide software development services on a fixed-fee basis at a rate of Two Hundred Fifty Dollars per milestone.",
	"The Consultant may subcontract portions of the work with prior written consent.",
	"The Client may terminate this Agreement with sixty (60) days written notice.",
	"All intellectual property created under this Agreement shall remain the property of the Client upon full payment.",
	"This Agreement constitutes the entire agreement between the parties and supersedes all prior discussions.",
	"IN WITNESS WHEREOF, the parties have executed this Agreement as of the date first written above.",
}

func para(text string, bold bool) string {
	rPr := ""
	if bold {
		rPr = "<w:rPr><w:b/></w:rPr>"
	}
	return `<w:p><w:pPr><w:pStyle w:val="Normal"/></w:pPr>` +
		`<w:r>` + rPr + `<w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

func bodyXML(paras []string, boldTitle bool) string {
	var b strings.Builder
	for i, p := range paras {
		b.WriteString(para(p, boldTitle && i == 0))
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>` + b.String() + `
<w:sectPr><w:pgSz w:w="12240" w:h="15840"/></w:sectPr>
</w:body>
</w:document>`
}

func main() {
	dir := "testdata"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
	}

	fixtures := []struct {
		name  string
		paras []string
		bold  bool
	}{
		{"original.docx", originalParas, false},
		{"modified.docx", modifiedParas, false},
		{"format-only.docx", originalParas, true},
	}
	for _, fx := range fixtures {
		path := filepath.Join(dir, fx.name)
		if err := writeDocx(path, bodyXML(fx.paras, fx.bold)); err != nil {
			fail(err)
		}
		fmt.Println("wrote", path)
	}
}

func writeDocx(path, documentXML string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", rels},
		{"word/document.xml", documentXML},
	}
	for _, p := range parts {
		w, err := zw.Create(p.name)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(p.content)); err != nil {
			return err
		}
	}
	return nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
