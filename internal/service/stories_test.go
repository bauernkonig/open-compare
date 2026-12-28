package service

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	relNS  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	fee    = "<w:r><w:t>Fee due</w:t></w:r>"
	waiver = "<w:r><w:t>Fee waived</w:t></w:r>"
	body   = "<w:p><w:r><w:t>Terms</w:t></w:r></w:p>"
)

func storyDocument(t *testing.T, content, relationships string, parts map[string]string) string {
	t.Helper()
	return storyPackage(t, wordNS, relNS, content, relationships, parts)
}

func storyPackage(t *testing.T, wordNS, relNS, content, relationships string, parts map[string]string) string {
	t.Helper()
	files := fstest.MapFS{
		"word/document.xml":            {Data: []byte(`<w:document xmlns:w="` + wordNS + `" xmlns:r="` + relNS + `"><w:body>` + content + `</w:body></w:document>`)},
		"word/_rels/document.xml.rels": {Data: []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + relationships + `</Relationships>`)},
	}
	for name, xml := range parts {
		files[name] = &fstest.MapFile{Data: []byte(xml)}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if err := z.AddFS(files); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "test.docx")
	if err := os.WriteFile(file, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

func storyRel(kind, id, target string) string {
	return fmt.Sprintf(`<Relationship Id="%s" Type="%s/%s" Target="%s"/>`, id, relNS, kind, target)
}

// The relationship, part name, reference ID and run boundaries can all
// change without changing the words Word displays.
func withStory(t *testing.T, kind, runs string, renamed bool) string {
	t.Helper()
	id, name, target := "7", "word/custom/clause.xml", "custom/clause.xml"
	if renamed {
		id, name, target = "42", "other/text.xml", "/other/text.xml"
	}
	var refs, section string
	root := map[string]string{"header": "hdr", "footer": "ftr"}[kind]
	text := "<w:p>" + runs + "</w:p>"
	if root == "" {
		refs = `<w:r><w:` + kind + `Reference w:id="` + id + `"/></w:r>`
		text = `<w:` + kind + ` w:id="` + id + `">` + text + `</w:` + kind + `>`
		kind += "s"
		root = kind
	} else {
		section = `<w:` + kind + `Reference w:type="default" r:id="rel` + id + `"/>`
	}
	parts := map[string]string{name: `<w:` + root + ` xmlns:w="` + wordNS + `">` + text + `</w:` + root + `>`}
	if renamed {
		parts["word/header1.xml"] = `<w:hdr xmlns:w="` + wordNS + `"><w:p>` + waiver + `</w:p></w:hdr>`
	}
	content := "<w:p>" + fee + refs + "</w:p><w:sectPr>" + section + "</w:sectPr>"
	return storyDocument(t, content, storyRel(kind, "rel"+id, target), parts)
}

func requireUnsupported(t *testing.T, kind, a, b string) {
	t.Helper()
	for _, engine := range Engines() {
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			left, right := pair[0], pair[1]
			cs, strategy, err := Compare(left, right, engine)
			if err == nil || !strings.Contains(err.Error(), kind) || !strings.Contains(err.Error(), "unsupported") || cs != nil || strategy != nil {
				t.Fatalf("%s %s comparison returned a result or wrong error: %v", engine, kind, err)
			}
			cs, export, err := CompareForExport(left, right, engine)
			if err == nil || !strings.Contains(err.Error(), kind) || cs != nil || export != nil {
				t.Fatalf("%s %s export comparison: %v", engine, kind, err)
			}
			var session PreviewSession
			if rep, err := session.Compare(left, right, engine); err == nil || !strings.Contains(err.Error(), kind) || rep.PreviewID != "" || rep.Changes != nil {
				t.Fatalf("%s %s preview: %v", engine, kind, err)
			}
		}
	}
}

func TestWordStoryChanges(t *testing.T) {
	plain := storyDocument(t, "<w:p>"+fee+"</w:p><w:sectPr/>", "", nil)
	for _, kind := range []string{"header", "footer", "footnote", "endnote"} {
		t.Run(kind, func(t *testing.T) {
			a := withStory(t, kind, fee, false)
			requireUnsupported(t, kind, a, withStory(t, kind, waiver, false))
			requireUnsupported(t, kind, a, plain)
			requireUnsupported(t, kind, a, withStory(t, kind, "<w:ins>"+waiver+"</w:ins>", false))
			split := withStory(t, kind, `<w:r><w:t xml:space="preserve">Fee </w:t></w:r><w:r><w:t>due</w:t></w:r>`, true)
			for _, engine := range Engines() {
				for _, pair := range [][2]string{{a, split}, {split, a}} {
					cs, export, err := CompareForExport(pair[0], pair[1], engine)
					if err != nil || cs.Stats.Kept != 1 || len(cs.Ops) != 1 {
						t.Fatal(engine, err)
					}
					if err := export(filepath.Join(t.TempDir(), "out.docx")); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestWordSectionReferences(t *testing.T) {
	parts := map[string]string{
		"word/a.xml": `<w:hdr xmlns:w="` + wordNS + `"><w:p>` + fee + `</w:p></w:hdr>`,
		"word/b.xml": `<w:hdr xmlns:w="` + wordNS + `"><w:p>` + waiver + `</w:p></w:hdr>`,
	}
	rels := storyRel("header", "a", "./a.xml") + storyRel("header", "b", "b.xml")
	ref := func(id string) string { return `<w:headerReference w:type="default" r:id="` + id + `"/>` }
	makeDoc := func(first, last, text string) string {
		return storyDocument(t, "<w:p><w:pPr><w:sectPr>"+first+"</w:sectPr></w:pPr>"+text+"</w:p><w:sectPr>"+last+"</w:sectPr>", rels, parts)
	}
	a, b := ref("a"), ref("b")
	left := makeDoc(a, b, fee)
	first := strings.Replace(a, "default", "first", 1)
	even := strings.Replace(b, "default", "even", 1)
	requireUnsupported(t, "header", makeDoc(first+even, "", fee), makeDoc(strings.Replace(b, "default", "first", 1)+strings.Replace(a, "default", "even", 1), "", fee))
	if _, _, err := Compare(makeDoc(first+even, "", fee), makeDoc(even+first, "", fee), "structural"); err != nil {
		t.Fatal("reference order changed the comparison", err)
	}
	requireUnsupported(t, "header", left, makeDoc(b, a, fee))
	requireUnsupported(t, "header", left, makeDoc(b, b, waiver))
	requireUnsupported(t, "header", left, makeDoc(a, "", fee))
	requireUnsupported(t, "header", left, makeDoc(ref("missing"), b, fee))
	single := storyDocument(t, "<w:p>"+fee+"</w:p><w:sectPr>"+a+"</w:sectPr>", rels, parts)
	if _, _, err := Compare(single, makeDoc(a, "", fee), "structural"); err != nil {
		t.Fatal("extra section with inherited header", err)
	}
	if err := GenerateRedline(makeDoc(a, "", fee), makeDoc(a, a, fee), "structural", filepath.Join(t.TempDir(), "out.docx")); err != nil {
		t.Fatal("repeating the inherited header changed the comparison", err)
	}
}

func TestWordStrictHeader(t *testing.T) {
	const w = "http://purl.oclc.org/ooxml/wordprocessingml/main"
	const r = "http://purl.oclc.org/ooxml/officeDocument/relationships"
	makeDoc := func(text string) string {
		ref := `<w:sectPr><w:headerReference xmlns:x="urn:extension" x:id="other" w:type="default" r:id="actual"/></w:sectPr>`
		rels := storyRel("header", "actual", "real.xml") + storyRel("header", "other", "unused.xml")
		header := func(runs string) string { return `<w:hdr xmlns:w="` + w + `"><w:p>` + runs + `</w:p></w:hdr>` }
		return storyPackage(t, w, r, body+ref, strings.ReplaceAll(rels, relNS, r), map[string]string{"word/real.xml": header(text), "word/unused.xml": header(fee)})
	}
	left := makeDoc(fee)
	if _, _, err := Compare(left, left, "structural"); err != nil {
		t.Fatal(err)
	}
	requireUnsupported(t, "header", left, makeDoc(waiver))
}

func TestPendingWordStoryRevisions(t *testing.T) {
	for _, kind := range []string{"header", "footer", "footnote", "endnote"} {
		a := withStory(t, kind, fee, false)
		for _, runs := range []string{
			"<w:del><w:r><w:delText>old</w:delText></w:r></w:del><w:ins>" + fee + "</w:ins>",
			"<w:moveFrom>" + waiver + "</w:moveFrom><w:moveTo>" + fee + "</w:moveTo>",
			"<w:r><w:rPr><w:rPrChange><w:rPr><w:b/></w:rPr></w:rPrChange></w:rPr><w:t>Fee due</w:t></w:r>",
		} {
			pending := withStory(t, kind, runs, false)
			checkReviewOnly(t, a, pending)
		}
	}
	// Pending body revisions must remain reviewable.
	checkReviewOnly(t, storyDocument(t, body, "", nil), storyDocument(t, "<w:p><w:ins>"+fee+"</w:ins></w:p>", "", nil))
}

func checkReviewOnly(t *testing.T, a, b string) {
	t.Helper()
	for _, engine := range Engines() {
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			left, right := pair[0], pair[1]
			var session PreviewSession
			rep, err := session.Compare(left, right, engine)
			if err != nil || rep.PreviewID == "" || len(rep.Changes) == 0 || !strings.Contains(rep.RedlineError, "resolve") {
				t.Fatalf("expected review only: %v, %s", err, rep.RedlineError)
			}
			out := filepath.Join(t.TempDir(), "out.docx")
			if err := session.Export(rep.PreviewID, out); !errors.Is(err, ErrStalePreview) {
				t.Fatal(err)
			}
			if err := GenerateRedline(left, right, engine, out); err == nil || !strings.Contains(err.Error(), "resolve") {
				t.Fatal(err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("unexpected output", err)
			}
		}
	}
}

func TestWordStoryControls(t *testing.T) {
	plain := storyDocument(t, "<w:p>"+fee+"</w:p>", "", nil)
	blank := withStory(t, "footer", "", false)
	if _, _, err := Compare(plain, blank, "structural"); err != nil {
		t.Fatal("an empty footer added no wording", err)
	}

	// Removing a paragraph mark can join words. A comparison of w:t
	// nodes alone would miss the difference in the current reading.
	joined := withStory(t, "header", "<w:pPr><w:rPr><w:del/></w:rPr></w:pPr>"+fee+"</w:p><w:p>"+waiver, false)
	separate := withStory(t, "header", fee+"</w:p><w:p>"+waiver, false)
	requireUnsupported(t, "header", joined, separate)

	// A deleted row and old section properties are body history. Their
	// references need not exist in the current package.
	history := `<w:tbl><w:tr><w:trPr><w:del/></w:trPr><w:tc><w:p><w:r><w:footnoteReference w:id="1"/></w:r></w:p></w:tc></w:tr></w:tbl>
	<w:sectPr><w:sectPrChange><w:sectPr><w:headerReference w:type="default" r:id="old"/></w:sectPr></w:sectPrChange></w:sectPr>`
	checkReviewOnly(t, plain, storyDocument(t, body+history, "", nil))
}

func TestWordNoteReferences(t *testing.T) {
	ref := func(id string) string { return `<w:r><w:footnoteReference w:id="` + id + `"/></w:r>` }
	makeDoc := func(ids, entries string) string {
		return storyDocument(t, "<w:p>"+fee+ids+"</w:p>", storyRel("footnotes", "notes", "../other/notes.xml"),
			map[string]string{"other/notes.xml": `<w:footnotes xmlns:w="` + wordNS + `">` + entries + `</w:footnotes>`})
	}
	a := `<w:footnote w:id="1"><w:p>` + fee + `</w:p></w:footnote>`
	b := `<w:footnote w:id="2"><w:p>` + waiver + `</w:p></w:footnote>`
	ids := ref("1") + ref("2")
	left := makeDoc(ids, a+b)
	requireUnsupported(t, "footnote", left, makeDoc(ref("2")+ref("1"), a+b))
	requireUnsupported(t, "footnote", left, makeDoc(ids, a))
	if err := GenerateRedline(left, makeDoc(ids, b+a), "structural", filepath.Join(t.TempDir(), "out.docx")); err != nil {
		t.Fatal("reordering the note definitions changed the comparison", err)
	}
}

func TestWordNotePlacement(t *testing.T) {
	for _, kind := range []string{"footnote", "endnote"} {
		t.Run(kind, func(t *testing.T) {
			ref := "<w:r><w:" + kind + `Reference w:id="1"/></w:r>`
			makeDoc := func(content string) string {
				notes := fmt.Sprintf(`<w:%[1]ss xmlns:w="%[2]s"><w:%[1]s w:id="1"><w:p>%[3]s</w:p></w:%[1]s></w:%[1]ss>`, kind, wordNS, waiver)
				return storyDocument(t, content, storyRel(kind+"s", "notes", "notes.xml"), map[string]string{"word/notes.xml": notes})
			}
			p := func(runs string) string { return "<w:p>" + runs + "</w:p>" }
			left := makeDoc(p(fee+ref) + p(waiver))
			requireUnsupported(t, kind, left, makeDoc(p(fee)+p(waiver+ref)))
			requireUnsupported(t, kind, left, makeDoc(p(ref+fee)+p(waiver)))
			requireUnsupported(t, kind, makeDoc(p(fee+ref)+p(fee)), makeDoc(p(fee)+p(fee+ref)))

			// A new paragraph and run boundaries before the same reference
			// do not change the clause that the note qualifies.
			split := `<w:r><w:t xml:space="preserve">Fee </w:t></w:r><w:r><w:t>due</w:t></w:r>`
			right := makeDoc(body + p(split+ref) + p(waiver))
			for _, engine := range Engines() {
				if err := GenerateRedline(left, right, engine, filepath.Join(t.TempDir(), "out.docx")); err != nil {
					t.Fatal(engine, err)
				}
			}
		})
	}
}

func TestWordPageVariants(t *testing.T) {
	for _, tc := range []struct{ kind, root, variant string }{
		{"header", "hdr", "first"},
		{"footer", "ftr", "even"},
	} {
		t.Run(tc.variant, func(t *testing.T) {
			makeDoc := func(setting, variantText string) string {
				part := func(text string) string {
					return "<w:" + tc.root + ` xmlns:w="` + wordNS + `"><w:p>` + text + "</w:p></w:" + tc.root + ">"
				}
				refs := "<w:" + tc.kind + `Reference w:type="default" r:id="a"/>`
				rels := storyRel(tc.kind, "a", "a.xml")
				parts := map[string]string{"word/a.xml": part(fee)}
				if variantText != "" {
					refs += "<w:" + tc.kind + `Reference w:type="` + tc.variant + `" r:id="b"/>`
					rels += storyRel(tc.kind, "b", "b.xml")
					parts["word/b.xml"] = part(variantText)
				}
				if setting != "" {
					if setting == "present" {
						setting = ""
					} else {
						setting = ` w:val="` + setting + `"`
					}
					if tc.variant == "first" {
						refs += "<w:titlePg" + setting + "/>"
					} else {
						rels += storyRel("settings", "config", "custom/options.xml")
						parts["word/custom/options.xml"] = `<w:settings xmlns:w="` + wordNS + `"><w:evenAndOddHeaders` + setting + "/></w:settings>"
					}
				}
				return storyDocument(t, body+"<w:sectPr>"+refs+"</w:sectPr>", rels, parts)
			}
			for _, text := range []string{waiver, ""} {
				requireUnsupported(t, tc.kind, makeDoc("", text), makeDoc("present", text))
			}
			for _, pair := range [][2]string{
				{makeDoc("", waiver), makeDoc("off", waiver)},
				{makeDoc("", fee), makeDoc("true", fee)},
			} {
				if err := GenerateRedline(pair[0], pair[1], "structural", filepath.Join(t.TempDir(), "out.docx")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestStoryTabStops(t *testing.T) {
	a := withStory(t, "header", fee, false)
	b := withStory(t, "header", `<w:pPr><w:tabs><w:tab w:val="right" w:pos="9000"/></w:tabs></w:pPr>`+fee, false)
	for _, engine := range Engines() {
		if _, _, err := Compare(a, b, engine); err != nil {
			t.Errorf("%s: tab stop changed header text: %v", engine, err)
		}
	}
	requireUnsupported(t, "header", a, withStory(t, "header", "<w:r><w:tab/></w:r>"+fee, false))
}
