package extract

import (
	"fmt"

	"github.com/bauernkonig/open-compare/internal/model"
)

// ExtractLegacyDoc is a stub. Binary .doc files will be normalized to
// .docx through LibreOffice headless:
//
//	soffice --headless --convert-to docx --outdir <tmp> <file.doc>
//
// then parsed by the pure-Go docx extractor.
func ExtractLegacyDoc(path string) (*model.Document, error) {
	return nil, fmt.Errorf("%s: %w (planned: LibreOffice headless .doc -> .docx conversion)", path, ErrNotImplemented)
}
