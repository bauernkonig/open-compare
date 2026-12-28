package extract

import (
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// ExtractPDF extracts text from a PDF via the pdftotext sidecar
// (part of Poppler). Paragraphs are split on blank lines.
//
// v1 limitation: PDF has no reliable formatting information, so runs
// are plain text. Layout-aware comparison via LibreOffice or visual
// diffing is a later milestone.
func ExtractPDF(path string) (*model.Document, error) {
	return ReadPDF(path, nil)
}

// ReadPDF accepts a stream so the preview can fingerprint the exact bytes
// sent to Poppler. A nil stream asks Poppler to open the file directly.
func ReadPDF(path string, source io.Reader) (*model.Document, error) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, fmt.Errorf("pdftotext not found in PATH (install poppler): %w", err)
	}

	input := path
	if source != nil {
		input = "-"
	}
	cmd := exec.Command(bin, "-enc", "UTF-8", input, "-")
	cmd.Stdin = source
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("pdftotext %s: %w", path, err)
	}

	doc := &model.Document{Path: path, Format: "pdf"}
	text := string(out)
	// Poppler can succeed with only page separators for a scan.
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("%s: PDF has no extractable text. Run OCR before comparing", path)
	}

	// Preferred: paragraphs separated by blank lines or form feeds.
	// Fallback: if that yields at most one non-empty paragraph but the
	// text clearly has multiple lines (some producers emit only single
	// newlines), treat each non-empty line as a paragraph.
	paras := splitParagraphs(text)
	nonEmpty := 0
	for _, p := range paras {
		if strings.TrimSpace(p) != "" {
			nonEmpty++
		}
	}
	if nonEmpty <= 1 && strings.Contains(text, "\n") {
		paras = strings.Split(text, "\n")
	}

	for _, para := range paras {
		// Collapse internal newlines and whitespace runs into spaces so
		// that line-wrapping in the PDF does not create fake paragraph
		// boundaries.
		text := strings.Join(strings.Fields(para), " ")
		if text == "" {
			continue
		}
		doc.Blocks = append(doc.Blocks, model.Block{
			Kind: model.BlockParagraph,
			Text: text,
			Runs: []model.Run{{Text: text}},
		})
	}
	return doc, nil
}

// splitParagraphs splits on blank lines and form feeds.
func splitParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\f", "\n\n")
	return strings.Split(text, "\n\n")
}
