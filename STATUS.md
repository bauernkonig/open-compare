# Status note — resume point

Last updated: 2026-12-19. Phase 1 (character-level diff) done on branch
`core/char-level-diff`: modified paragraphs now redline via a two-level
token + character diff in `render.charSpans` — token LCS first, then
char refinement only inside paired tokens with matching formatting and
Levenshtein similarity ≥ 0.6; dissimilar words replace whole (no
interior-letter stitching like `uary`). 25M-cell cap falls back to
whole-run diff.
Phase 0 (GitHub infra) done: public repo
`bauernkonig/open-compare` with branch protection on `main` (PR + green
CI required), module renamed to
`github.com/bauernkonig/open-compare`, binary `opencompare`,
CI + templates + Apache-2.0. Locked: Wails v2 + React, MVP = char-level
diff + JSON/HTML reports + GUI; tables/`.odt`/`.doc` → v1.1. Prior
session goal was backend-first scaffold; done
and committed (`18d897b`).

## Project

Go document-compare tool for legal professionals. Compare .docx/.pdf (any combination), report changes, emit tracked-changes .docx. Backend first, GUI later. Plan decisions locked in earlier conversation:

- Diff engines: `structural` (default, formatting-aware) + `text`, pluggable via `diff.Strategy`
- Hybrid extraction: pure Go for docx/odt-class, LibreOffice headless sidecar for legacy `.doc` + optional PDF fidelity
- Output priority: tracked changes (real `w:ins`/`w:del`), static redline deferred
- GUI later, likely Wails; do not block backend on it

## Current state

All tests pass, `go vet` clean, `gofmt` clean. Committed.

| Piece | State |
|---|---|
| `internal/model` | done — Document/Block/Run/ChangeSet/Op |
| `internal/extract/docx.go` | done — stdlib OOXML parser, runs+formatting+style, skips pre-existing w:del content |
| `internal/extract/pdf.go` | done — pdftotext sidecar, blank-line paragraph split + single-newline fallback |
| `internal/extract/odt.go`, `legacy.go` | stubs — `ErrNotImplemented`, need LibreOffice headless |
| `internal/diff` | done — prefix/suffix trim + LCS DP (25M-cell cap), greedy best-similarity modify pairing (Dice coefficient, threshold 0.35), ops emitted in right-doc order, cross-format auto-downgrade to text matching |
| `internal/report` | done — console text report |
| `internal/render/tracked.go` | done — stdlib XML DOM, w:del/w:ins/w:delText + paragraph-mark marks, runs copied verbatim except document.xml; modified paragraphs use char-level diff with formatting attribution |
| `cmd/opencompare` | done — flags before positional args (stdlib flag pkg), exit codes 0/1/2 |
| `cmd/genfixtures` | done — writes testdata/{original,modified,format-only}.docx |

## Environment notes

- Go 1.26.2 darwin/arm64. `pdftotext` present. **`soffice` NOT installed** — LibreOffice sidecar work needs `brew install --cask libreoffice` (or defer).
- Testdata fixtures are gitignored; regenerate with `go run ./cmd/genfixtures`.
- Redline verification trick: macOS `textutil -convert txt -stdout file.docx` parses output; python `zipfile`+`xml.dom.minidom` for XML validity. Round-trip test in `internal/render/tracked_test.go` is the real gate.

## Gotchas discovered (don't rediscover)

- `encoding/xml` strips xmlns declarations during parse — serializer re-declares used namespaces on root; original prefixes recovered by regex on raw document header (`xmlnsRe`).
- Deleted paragraphs remain in XML as empty `w:p` (runs are w:delText) — extractor keeps them, round-trip test filters empties.
- Op order = output document order. Renderer appends elements in op order, so any reordering in diff must preserve right-doc sequence.
- Diff DP memory: common prefix/suffix trimmed first; middle > 25M cells degrades to bulk delete+insert.

## Next steps (pick one)

1. **Table redlining** — tables compared as opaque blocks; render errors on table ops. Needs cell-aware OOXML mapping + `w:del` inside `w:tc`.
2. **LibreOffice sidecar** — `.odt` + `.doc` → docx via `soffice --headless --convert-to docx`. Needs install first.
3. **PDF fidelity** — layout-aware comparison (pdftotext -layout, or sidecar).
4. **JSON/HTML report export** — `report` package is console-only.
5. **GUI** — Wails shell over existing packages.

## Quick commands

```sh
go build -o bin/opencompare ./cmd/opencompare
go run ./cmd/genfixtures
go test ./...
./bin/opencompare --out testdata/redline.docx testdata/original.docx testdata/modified.docx  # exit 1 = docs differ, expected
```