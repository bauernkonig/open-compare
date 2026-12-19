// Package extract converts documents on disk into the neutral
// model.Document representation used by the diff engine.
//
// Pure Go handles .docx directly. PDF goes through the pdftotext
// sidecar. Legacy .doc and OpenDocument .odt are planned to be
// normalized through LibreOffice headless; until that lands they
// return ErrNotImplemented.
package extract

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// ErrNotImplemented is returned by formats whose extractor is a stub.
var ErrNotImplemented = errors.New("format not supported yet")

// Extract dispatches on file extension and returns the parsed document.
func Extract(path string) (*model.Document, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".docx", ".docm":
		return ExtractDocx(path)
	case ".pdf":
		return ExtractPDF(path)
	case ".odt":
		return ExtractODT(path)
	case ".doc":
		return ExtractLegacyDoc(path)
	default:
		return nil, fmt.Errorf("unknown file extension %q", ext)
	}
}
