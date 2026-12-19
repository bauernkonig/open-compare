package render

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", name)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("fixture %s missing (run: go run ./cmd/genfixtures)", name)
	}
	return path
}

// TestTrackedChangesRoundTrip renders a redline from the fixtures and
// verifies two properties:
//  1. the output is a valid zip with a parseable document.xml, and
//  2. re-extracting the redline (which ignores w:delText and keeps
//     w:ins content) yields the same paragraph texts as the right
//     document.
func TestTrackedChangesRoundTrip(t *testing.T) {
	origPath := fixture(t, "original.docx")
	modPath := fixture(t, "modified.docx")

	left, err := extract.Extract(origPath)
	if err != nil {
		t.Fatal(err)
	}
	right, err := extract.Extract(modPath)
	if err != nil {
		t.Fatal(err)
	}

	cs := diff.Compare(left, right, diff.StructuralStrategy{})
	if cs.Stats.Modified+cs.Stats.Inserted+cs.Stats.Deleted == 0 {
		t.Fatal("fixtures should differ")
	}

	out := filepath.Join(t.TempDir(), "redline.docx")
	if err := TrackedChanges(left, cs, out); err != nil {
		t.Fatal(err)
	}

	// Output must contain tracked-change markup.
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			docXML, err = io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			r.Close()
		}
	}
	s := string(docXML)
	if !strings.Contains(s, "<w:del ") || !strings.Contains(s, "<w:ins ") {
		t.Fatal("output missing w:del/w:ins markup")
	}
	if !strings.Contains(s, "w:delText") {
		t.Fatal("output missing w:delText")
	}

	// Re-extracting the redline should reproduce the right document's
	// visible text. Deleted paragraphs remain in the XML as empty
	// paragraphs (their runs are w:delText), so compare only non-empty
	// blocks.
	redline, err := extract.Extract(out)
	if err != nil {
		t.Fatal(err)
	}
	var visible []string
	for _, b := range redline.Blocks {
		if strings.TrimSpace(b.Text) != "" {
			visible = append(visible, b.Text)
		}
	}
	if len(visible) != len(right.Blocks) {
		t.Fatalf("redline has %d visible blocks, right doc has %d", len(visible), len(right.Blocks))
	}
	for i := range right.Blocks {
		if visible[i] != right.Blocks[i].Text {
			t.Errorf("block %d:\n redline: %q\n right:   %q", i, visible[i], right.Blocks[i].Text)
		}
	}
}

func TestTrackedChangesRejectsNonDocxLeft(t *testing.T) {
	cs := &model.ChangeSet{
		Left:  &model.Document{Format: "pdf"},
		Right: &model.Document{Format: "docx"},
	}
	err := TrackedChanges(cs.Left, cs, "out.docx")
	if err == nil {
		t.Fatal("expected error for non-docx left document")
	}
}
