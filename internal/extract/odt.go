package extract

import (
	"fmt"

	"github.com/bauernkonig/open-compare/internal/model"
)

// ExtractODT is a stub. OpenDocument text files will be supported
// either by a pure-Go content.xml parser or, more robustly, by
// normalizing through LibreOffice headless (soffice --convert-to docx)
// like legacy .doc files.
func ExtractODT(path string) (*model.Document, error) {
	return nil, fmt.Errorf("%s: %w (planned: LibreOffice headless normalization)", path, ErrNotImplemented)
}
