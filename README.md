# Open Compare

Local document comparison tool for legal professionals. Compare word
processor documents against previous versions or PDFs, get a change
report, and produce a tracked-changes document showing exactly what
was modified.

Backend-first: a Go library + CLI today, GUI later.

## Status

| Feature                  | State |
|--------------------------|-------|
| `.docx` compare          | done  |
| `.pdf` compare (text)    | done  |
| Cross-format compare     | done  |
| Structural diff (formatting-aware) | done |
| Text diff engine         | done  |
| Tracked-changes `.docx` output | done (paragraph-level; token + character-level inside modified paragraphs) |
| `.odt`                   | planned (LibreOffice headless normalization) |
| Legacy `.doc`            | planned (LibreOffice headless `.doc` → `.docx`) |
| Table change redlining   | planned |
| Character-level diff within runs | done |
| GUI                      | planned |

## Usage

```sh
# Build
go build -o bin/opencompare ./cmd/opencompare

# Compare (flags before positional args)
./bin/opencompare original.docx modified.docx
./bin/opencompare --engine=text original.docx modified.docx
./bin/opencompare original.docx scanned-amendment.pdf

# Produce a tracked-changes document (opens in Word/LibreOffice as
# real tracked changes: accept/reject works)
./bin/opencompare --out redline.docx original.docx modified.docx

# Generate sample fixtures
go run ./cmd/genfixtures
```

Exit codes: `0` documents equivalent, `1` documents differ, `2` usage error.

## Engines

- `structural` (default): block equality includes per-run formatting
  (bold, italic, underline, strike, font, size, color) and paragraph
  style, so format-only changes register.
- `text`: normalized plain-text equality; formatting changes ignored.

When the two documents have different formats (e.g. `.docx` vs `.pdf`),
matching automatically falls back to text-only equality, since
formatting is not comparable across formats.

## Architecture

```
cmd/opencompare/     CLI
cmd/genfixtures/    sample .docx fixture generator
internal/
  model/            shared types: Document, Block, Run, ChangeSet, Op
  extract/          format -> Document
    docx.go         pure Go OOXML parser (zip + document.xml)
    pdf.go          pdftotext sidecar
    odt.go          stub (LibreOffice headless planned)
    legacy.go       stub (.doc planned)
  diff/             Document -> ChangeSet (LCS + modify pairing)
  report/           ChangeSet -> console text report
  render/           ChangeSet -> tracked-changes .docx
```

The diff runs once; both the report and the renderer consume the same
`ChangeSet`.

### Tracked-changes rendering

The renderer parses the original `word/document.xml` with a minimal
stdlib XML DOM, then:

- deleted paragraphs: runs wrapped in `<w:del>`, text converted to
  `<w:delText>`, paragraph mark marked deleted
- inserted paragraphs: new `<w:p>` with `<w:ins>` content and paragraph
  mark
- modified paragraphs: two-level diff — token LCS first, then
  character-level refinement inside paired tokens with matching
  formatting and similarity ≥ 0.6 (dissimilar words replace whole,
  whole-run fallback for very large paragraphs) — produces keep/
  `<w:del>`/`<w:ins>` spans; paragraph properties preserved

All other package parts (styles, fonts, relationships) are copied
verbatim, so the output inherits the original document's look.

Known v1 limitations:

- Tables are compared as opaque blocks; redlining table changes errors
  out instead of producing wrong output.
- Exotic run content (hyperlinks, bookmarks, fields) inside a modified
  paragraph is reconstructed from the extracted model and may be lost.
  Unchanged paragraphs keep their original XML untouched.
- PDF comparison is text-only; layout and page structure are not
  compared yet.

## Dependencies

None (Go stdlib only). External tools:

- `pdftotext` (Poppler) for PDF extraction — required for `.pdf` inputs
- LibreOffice (`soffice`) — required later for `.odt` and legacy `.doc`

## Testing

```sh
make check    # fmt check, vet, regenerate fixtures, test
```

## License

Apache-2.0. See [LICENSE](LICENSE). Repo is public.
Branch protection on `main` requires PR + green CI.