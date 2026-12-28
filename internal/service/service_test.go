package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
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

func TestEnginesSorted(t *testing.T) {
	got := Engines()
	if len(got) != 2 || got[0] != "structural" || got[1] != "text" {
		t.Fatalf("Engines() = %v, want [structural text]", got)
	}
}

func TestCompareOriginalVsModified(t *testing.T) {
	rep, err := compareReport(t, fixture(t, "original.docx"), fixture(t, "modified.docx"), "structural")
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Differ {
		t.Fatal("expected Differ=true for original vs modified")
	}
	if rep.Engine != "structural" {
		t.Fatalf("Engine = %q, want structural", rep.Engine)
	}
	st := rep.Stats
	if st.Kept != 1 || st.Modified != 5 || st.Inserted != 2 || st.Deleted != 0 {
		t.Fatalf("Stats = %+v, want kept=1 modified=5 inserted=2 deleted=0", st)
	}
	if st.LeftBlocks != 6 || st.RightBlocks != 8 {
		t.Fatalf("block counts = %d/%d, want 6/8", st.LeftBlocks, st.RightBlocks)
	}
	if st.Similarity != 2.0/14.0 {
		t.Fatalf("Similarity = %v, want 2/14 unchanged blocks", st.Similarity)
	}
	// Changes resolve block texts; keeps are included for the toggle.
	if len(rep.Changes) != 8 {
		t.Fatalf("len(Changes) = %d, want 8 (one per op)", len(rep.Changes))
	}
	var sawModify, sawDateEdit bool
	for _, ch := range rep.Changes {
		if ch.Kind == "modify" {
			sawModify = true
			if ch.Similarity <= 0 || ch.Similarity > 1 {
				t.Fatalf("modify similarity out of range: %v", ch.Similarity)
			}
			if strings.Contains(ch.LeftText, "January") {
				sawDateEdit = strings.Contains(ch.RightText, "February")
			}
		}
	}
	if !sawModify || !sawDateEdit {
		t.Fatalf("expected January->February modify, sawModify=%v sawDateEdit=%v", sawModify, sawDateEdit)
	}
}

func TestStructuralVsTextFormatOnly(t *testing.T) {
	left, right := fixture(t, "original.docx"), fixture(t, "format-only.docx")

	structural, err := compareReport(t, left, right, "structural")
	if err != nil {
		t.Fatal(err)
	}
	if !structural.Differ || structural.Stats.Modified != 1 {
		t.Fatalf("structural format-only: Differ=%v Modified=%d, want true/1", structural.Differ, structural.Stats.Modified)
	}

	text, err := compareReport(t, left, right, "text")
	if err != nil {
		t.Fatal(err)
	}
	if text.Differ || text.Stats.Modified != 0 {
		t.Fatalf("text format-only: Differ=%v Modified=%d, want false/0", text.Differ, text.Stats.Modified)
	}
}

func TestCompareDocxVsPDF(t *testing.T) {
	pdf := samplePDF(t, textPage)
	if _, err := exec.LookPath("pdftotext"); err != nil {
		// Missing pdftotext must surface, not silently pass.
		_, _, err := Compare(fixture(t, "original.docx"), pdf, "structural")
		if err == nil || !strings.Contains(err.Error(), "pdftotext") {
			t.Fatalf("missing pdftotext: err = %v, want pdftotext error", err)
		}
		return
	}
	rep, err := compareReport(t, fixture(t, "original.docx"), pdf, "structural")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Engine != "text" {
		t.Fatalf("cross-format engine = %q, want text", rep.Engine)
	}
	if rep.Right.Format != "pdf" || rep.Right.Blocks < 3 {
		t.Fatalf("right side = %+v, want pdf with >=3 blocks", rep.Right)
	}
}

func TestCompareMissingFile(t *testing.T) {
	_, _, err := Compare("no-such-file.docx", fixture(t, "modified.docx"), "structural")
	if err == nil {
		t.Fatal("expected error for missing left file")
	}
	_, _, err = Compare(fixture(t, "original.docx"), "no-such-file.docx", "structural")
	if err == nil {
		t.Fatal("expected error for missing right file")
	}
}

func TestCompareUnsupportedFormatsSurfaceErrNotImplemented(t *testing.T) {
	for _, ext := range []string{".odt", ".doc"} {
		p := filepath.Join(t.TempDir(), "sample"+ext)
		if err := os.WriteFile(p, []byte("not a real document"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := Compare(p, fixture(t, "modified.docx"), "structural")
		if !errors.Is(err, extract.ErrNotImplemented) {
			t.Fatalf("%s: err = %v, want errors.Is ErrNotImplemented", ext, err)
		}
	}
}

func TestCompareUnknownEngine(t *testing.T) {
	_, _, err := Compare(fixture(t, "original.docx"), fixture(t, "modified.docx"), "bogus")
	if !errors.Is(err, ErrUnknownEngine) {
		t.Fatalf("err = %v, want errors.Is ErrUnknownEngine", err)
	}
}

func TestGenerateRedlineNonDocxLeftErrors(t *testing.T) {
	pdf := samplePDF(t, textPage)
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	err := GenerateRedline(pdf, fixture(t, "modified.docx"), "structural", filepath.Join(t.TempDir(), "redline.docx"))
	if err == nil || !strings.Contains(err.Error(), "requires a .docx left document") {
		t.Fatalf("err = %v, want non-.docx left redline error", err)
	}
}

func TestGenerateRedlineHappyPath(t *testing.T) {
	out := filepath.Join(t.TempDir(), "redline.docx")
	if err := GenerateRedline(fixture(t, "original.docx"), fixture(t, "modified.docx"), "structural", out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("redline output missing/empty: info=%v err=%v", info, err)
	}
}

func compareReport(t *testing.T, left, right, engine string) (Report, error) {
	t.Helper()
	cs, strategy, err := Compare(left, right, engine)
	if err != nil {
		return Report{}, err
	}
	return ToReport(cs, strategy.Name()), nil
}

func TestReportMissingSide(t *testing.T) {
	empty := &model.Document{Format: "docx"}
	one := &model.Document{Format: "docx", Blocks: []model.Block{{Text: "first"}}}
	for _, pair := range [][2]*model.Document{{empty, one}, {one, empty}} {
		rep := ToReport(diff.Compare(pair[0], pair[1], diff.TextStrategy{}), "text")
		if len(rep.Changes) != 1 || !rep.Differ {
			t.Fatalf("unexpected report: %+v", rep)
		}
		ch := rep.Changes[0]
		if pair[0] == empty && (ch.LeftIndex != -1 || ch.LeftKind != "" || ch.LeftText != "" || ch.RightText != "first") ||
			pair[1] == empty && (ch.RightIndex != -1 || ch.RightKind != "" || ch.RightText != "" || ch.LeftText != "first") {
			t.Fatalf("invalid one-sided change: %+v", ch)
		}
	}
}

const textPage = "BT /F1 12 Tf 50 720 Td (SERVICES AGREEMENT) Tj 0 -50 Td (Term) Tj 0 -50 Td (Fees) Tj ET"

// Build a single-page PDF in the test directory. No private or untracked
// file is required for cross-format tests on a clean checkout.
func samplePDF(t *testing.T, content string) string {
	t.Helper()
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}
	var pdf, xref strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	fmt.Fprintf(&xref, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i, obj := range objects {
		fmt.Fprintf(&xref, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := pdf.Len()
	pdf.WriteString(xref.String())
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	path := filepath.Join(t.TempDir(), "sample.pdf")
	if err := os.WriteFile(path, []byte(pdf.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImageOnlyPDFIsNotComparable(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	image := samplePDF(t, "q 128 0 0 128 15 15 cm BI /W 1 /H 1 /CS /RGB /BPC 8 ID \xff\x00\x00 EI Q")
	text := samplePDF(t, textPage)
	for _, pair := range [][2]string{{image, image}, {image, text}, {text, image}} {
		_, _, err := Compare(pair[0], pair[1], "structural")
		if err == nil || !strings.Contains(err.Error(), "no extractable text") || !strings.Contains(err.Error(), image) {
			t.Errorf("expected no-text error identifying %s, got %v", image, err)
		}
	}
}
