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
| GUI                      | done (macOS arm64, Wails v2 + React) |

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

## GUI

Native desktop shell (Wails v2 + React, `frontend/`). It is a thin
shell over the same `internal/*` packages as the CLI — shared
extract+compare+redline orchestration lives in `internal/service`,
and the Go bindings in `app.go` (build tag `wails`) only forward
calls and surface Go errors. Local only: no network, telemetry, or
accounts. Supported inputs: `.docx` and `.pdf`.

Build and run (macOS arm64 verified):

```sh
# Prerequisites: Go, Node 22, Xcode Command Line Tools, and the Wails
# v2 CLI. Brew's `wails` formula is v3 — install v2 with go install:
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4

# Frontend tests + production GUI build (needs CGO; do not use
# CGO_ENABLED=0 for the GUI):
make gui
# → build/bin/OpenCompare.app
# Or run in development mode:
CGO_ENABLED=1 ~/go/bin/wails dev -tags wails
```

`make check` and the CLI build matrix stay CGO-free and pure Go;
the GUI files carry a `//go:build wails` tag so they are excluded
from `go vet ./...` / `go test ./...`. The GUI CI job runs
`npm ci && npm test` and `wails build -tags wails -platform darwin/arm64`.

If linking fails with a `tapi error: malformed file` from the
`MacOSX27.0.sdk`, pin an older SDK (local Go 1.27 / Xcode 26.2 quirk):

```sh
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.sdk make gui
```

Note: Phase 2 (JSON/HTML reports) is not merged, so the GUI consumes
`internal/service.Report` directly. The report view validates that
payload in `frontend/src/report.ts`; swapping in a Phase 2 JSON
report later is a drop-in change there.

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
  service/          shared extract+diff+render orchestration (CLI + GUI)
frontend/            React UI for the Wails GUI (Phase 3)
app.go, main.go      Wails v2 bindings + entry point (build tag `wails`)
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

CLI/backend: Go stdlib only. The GUI adds Wails v2 (plus transitive
deps) and npm frontend dependencies (pinned in
`frontend/package-lock.json`) — no other Go dependencies. External tools:

- `pdftotext` (Poppler) for PDF extraction — required for `.pdf` inputs
- LibreOffice (`soffice`) — required later for `.odt` and legacy `.doc`

## Testing

```sh
make check    # fmt check, vet, regenerate fixtures, test
```

## License

Apache-2.0. See [LICENSE](LICENSE). Repo is public.
Branch protection on `main` requires PR + green CI.