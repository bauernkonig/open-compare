package extract

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExtractDocxFixtures runs against the generated testdata fixtures.
// Run `go run ./cmd/genfixtures` first if testdata is missing.
func TestExtractDocxFixtures(t *testing.T) {
	for _, name := range []string{"original.docx", "modified.docx", "format-only.docx"} {
		path := filepath.Join("..", "..", "testdata", name)
		if _, err := os.Stat(path); err != nil {
			t.Skipf("fixture %s missing (run: go run ./cmd/genfixtures)", name)
		}
		doc, err := ExtractDocx(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(doc.Blocks) == 0 {
			t.Fatalf("%s: no blocks extracted", name)
		}
		for i, b := range doc.Blocks {
			if b.Text == "" {
				t.Errorf("%s block %d: empty text", name, i)
			}
			if b.ElemIndex != i {
				t.Errorf("%s block %d: ElemIndex = %d", name, i, b.ElemIndex)
			}
		}
	}
}

func TestExtractDocxBoldFixture(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "format-only.docx")
	if _, err := os.Stat(path); err != nil {
		t.Skip("fixture missing")
	}
	doc, err := ExtractDocx(path)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Blocks[0].Runs[0].Bold {
		t.Fatal("expected bold title in format-only.docx")
	}
}
