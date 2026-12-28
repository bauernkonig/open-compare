package service

import (
	"path/filepath"
	"testing"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/render"
)

// Separate parsing, alignment and span costs from the complete desktop
// and Word workflows. Only the latter writes a document to disk.
func BenchmarkAgreement(b *testing.B) {
	const left = "../../qa/edgar-purchase/original.docx"
	const right = "../../qa/edgar-purchase/revised.docx"
	cs, strategy, err := Compare(left, right, "structural")
	if err != nil {
		b.Fatal(err)
	}
	b.Run("Compare", func(b *testing.B) {
		for b.Loop() {
			if _, _, err := Compare(left, right, "structural"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Alignment", func(b *testing.B) {
		for b.Loop() {
			diff.Compare(cs.Left, cs.Right, strategy)
		}
	})
	b.Run("Preview", func(b *testing.B) {
		for b.Loop() {
			render.Preview(cs)
		}
	})
	b.Run("Desktop", func(b *testing.B) {
		for b.Loop() {
			var session PreviewSession
			report, err := session.Compare(left, right, "structural")
			if err != nil || report.RedlineError != "" {
				b.Fatalf("compare: %v, redline: %s", err, report.RedlineError)
			}
		}
	})
	b.Run("Word", func(b *testing.B) {
		out := filepath.Join(b.TempDir(), "redline.docx")
		for b.Loop() {
			if err := GenerateRedline(left, right, "structural", out); err != nil {
				b.Fatal(err)
			}
		}
	})
}
