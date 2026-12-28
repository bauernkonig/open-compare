package render

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
)

func testDocx(t *testing.T, body string) *model.Document {
	t.Helper()
	return testDocxWithLinks(t, body, "")
}

func testDocxWithLinks(t *testing.T, body, rels string) *model.Document {
	t.Helper()
	return testPackage(t, `<w:document xmlns:w="`+wordNS+`" xmlns:r="`+relNS+`"><w:body>`+body+`<w:sectPr/></w:body></w:document>`, rels)
}

func testPackage(t *testing.T, document, rels string) *model.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.docx")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(document)); err != nil {
		t.Fatal(err)
	}
	if rels != "" {
		w, err := z.Create("word/_rels/document.xml.rels")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(rels)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := extract.Extract(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestExportKeepsCompatibilityNamespaces(t *testing.T) {
	const mc = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	const w14 = "http://schemas.microsoft.com/office/word/2010/wordml"
	const wp14 = "http://schemas.microsoft.com/office/word/2010/wordprocessingDrawing"
	// These prefixes appear only in attribute values. XML parsers alone
	// accept unbound names there, but Word resolves them on open.
	src := `<w:document xmlns:w="` + wordNS + `" xmlns:mc="` + mc + `"
		xmlns:w14="` + w14 + `" xmlns:wp14='` + wp14 + `' mc:Ignorable="w14 wp14">
		<w:body><w:p><w:r><w:t>Price 10</w:t></w:r></w:p>
		<mc:AlternateContent><mc:Choice xmlns:alt="` + w14 + `" Requires="alt"/>
		<mc:Fallback/></mc:AlternateContent><w:sectPr/></w:body></w:document>`
	left := testPackage(t, src, "")
	right := testPackage(t, strings.Replace(src, "Price 10", "Price 11", 1), "")
	data := renderPair(t, left, right)
	if !strings.Contains(data, "<w:ins ") {
		t.Fatal("expected an edited document")
	}
	doc, err := parseXML([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	check := func(n *node, a xml.Name, want string) {
		t.Helper()
		if n != nil {
			for _, attr := range n.attrs {
				if attr.Name == a && attr.Value == want {
					return
				}
			}
		}
		t.Errorf("missing %v=%q", a, want)
	}
	check(doc, xml.Name{Space: mc, Local: "Ignorable"}, "w14 wp14")
	check(doc, xml.Name{Space: "xmlns", Local: "w14"}, w14)
	check(doc, xml.Name{Space: "xmlns", Local: "wp14"}, wp14)
	choice := findChild(findChild(findChild(doc, "body"), "AlternateContent"), "Choice")
	check(choice, xml.Name{Local: "Requires"}, "alt")
	check(choice, xml.Name{Space: "xmlns", Local: "alt"}, w14)
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRedlineProtectsInputs(t *testing.T) {
	for _, tc := range []string{"left", "right", "symlink", "hardlink"} {
		t.Run(tc, func(t *testing.T) {
			left := testDocx(t, "<w:p/>")
			right := testDocx(t, "<w:p/><w:p/>")
			a, b := readBytes(t, left.Path), readBytes(t, right.Path)
			out := filepath.Join(t.TempDir(), "alias.docx")
			switch tc {
			case "left":
				out = left.Path
			case "right":
				out = right.Path
			case "symlink":
				if err := os.Symlink(left.Path, out); err != nil {
					t.Skip(err)
				}
			case "hardlink":
				if err := os.Link(right.Path, out); err != nil {
					t.Skip(err)
				}
			}
			cs := diff.Compare(left, right, diff.StructuralStrategy{})
			if err := TrackedChanges(left, cs, out); err == nil {
				t.Error("accepted output that aliases an input")
			}
			if !bytes.Equal(a, readBytes(t, left.Path)) || !bytes.Equal(b, readBytes(t, right.Path)) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestZipFailurePreservesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "existing.docx")
	if err := os.WriteFile(out, []byte("previous redline"), 0600); err != nil {
		t.Fatal(err)
	}
	// A closed source simulates a read failure partway through writing.
	z, err := zip.OpenReader(testDocx(t, "<w:p/>").Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := createZip(out, z.File, nil); err == nil {
		t.Fatal("expected copy error")
	}
	if got := readBytes(t, out); string(got) != "previous redline" {
		t.Fatal("failed save replaced the previous redline")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("temporary file left behind: %v, %v", files, err)
	}
	if err := createZip(out, nil, []byte("<document/>")); err != nil {
		t.Fatal(err)
	}
	if _, err := extract.Extract(out); err != nil {
		t.Fatalf("replacement is not a readable document: %v", err)
	}
}

func TestStoredPackagePart(t *testing.T) {
	// A stored input has a known size. Streamed output must be readable
	// even by consumers that cannot handle a descriptor on a stored file.
	const name = "[Content_Types].xml"
	const contents = "<Types/>"
	var src, dst bytes.Buffer
	z := zip.NewWriter(&src)
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	input, err := zip.NewReader(bytes.NewReader(src.Bytes()), int64(src.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeZip(&dst, input.File, []byte("<document/>")); err != nil {
		t.Fatal(err)
	}
	output, err := zip.NewReader(bytes.NewReader(dst.Bytes()), int64(dst.Len()))
	if err != nil {
		t.Fatal(err)
	}
	part := output.File[0]
	if part.Name != name || part.Method == zip.Store && part.Flags&8 != 0 {
		t.Fatalf("incompatible ZIP header for %s", part.Name)
	}
	data, err := fs.ReadFile(output, name)
	if err != nil || string(data) != contents {
		t.Fatalf("part changed: %q, %v", data, err)
	}
}
