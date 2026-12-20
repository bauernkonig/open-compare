# STATUS REPORT — Phase 3 GUI built, PR pending CI

**For:** integrator / next worker. **Last updated:** 2026-12-20.
**Phase 1:** DONE — merged as PR #2 (`e838576`), CI green.
**Phase 2:** NOT STARTED — see § Phase 2 below. Recommended: JSON/HTML reports.
**Phase 3 (GUI):** BUILT, PR #4 open, CI green (run 50567460517:
`check`, `gui`, all 5 CLI matrix jobs pass). See § Phase 3 below.
Built without Phase 2: GUI consumes
`internal/service.Report` via Wails bindings; report view validation
in `frontend/src/report.ts` is the drop-in seam for a future JSON report.

## Phase 3 — GUI (Wails v2 + React)

- Service extraction: `internal/service` owns extract+diff+render
  (`Compare`, `GenerateRedline`, `ToReport`); CLI refactored onto it.
  CLI parity verified: stdout/stderr/exit codes identical to
  pre-refactor binary for structural/text/format-only/bad-engine/
  missing-file runs; redline `document.xml` identical modulo
  pre-existing `w:date` timestamps.
- GUI: `app.go`/`main.go` (build tag `wails`, CGO) + `frontend/`
  (React + Vite + TS, Vitest). Native file dialogs (.docx/.pdf only),
  engine selector, stats, change view (keeps hidden by default),
  tracked-changes generation with non-.docx left disabled + explained,
  loading/empty/error states surfacing Go errors verbatim. All
  document text rendered as JSX text nodes; no `dangerouslySetInnerHTML`.
- Gates (local, macOS arm64, Go 1.27.5, Node 22.17.0, Wails v2.17.4):
  `make check` green; `go vet -tags wails .` clean;
  `cd frontend && npm test` 10/10; `npm run build` clean;
  `wails build -tags wails -platform darwin/arm64` succeeds
  (with `SDKROOT=…/MacOSX26.sdk` — Go 1.27 / MacOSX27 SDK tapi
  workaround, see README). New CI job `gui` (macOS arm64, CGO on).
- Open assumptions (non-blocking, recorded not guessed): macOS arm64
  only for v1 GUI; GUI links packages directly (not CLI subprocess).
- Manual smoke: backend paths covered by `internal/service` tests
  (original vs modified, format-only engine difference, .docx vs
  .pdf, non-.docx redline error, missing file, .odt/.doc). Interactive
  GUI checklist (redline opens in Word/LibreOffice, accept/reject) to
  be run by owner against `build/bin/OpenCompare.app` — see PR.

## Phase 1 — what shipped

Character-level diff in modified paragraphs (`internal/render/tracked.go`):

- `charSpans` is now a **two-level diff**: token LCS first
  (word/whitespace/punctuation tokens, split at formatting boundaries),
  then character-level refinement (`charPairSpans`) only inside paired
  tokens with matching formatting and Levenshtein similarity ≥ 0.6.
- Dissimilar words replace whole — no interior-letter stitching
  (`January → February` was keeping `uary` under pure char LCS).
- Token DP cap 25M cells (`maxSpanDPCells`) → whole-run fallback
  (`runSpansCoarse`).
- Bug fixed: keep groups emitted only the last run; all runs now emitted.
- Tests: `internal/render/char_test.go` (reconstruction invariants,
  whole-token, char-refined typo, formatting, empty sides, XML fragments).

## Gates — all cleared

| Gate | Evidence |
|---|---|
| `make check` (gofmt, vet, fixtures, tests) | green locally, re-verified 2026-12-20 |
| CI `fmt / vet / test` | pass (run 50560917457) |
| CI build matrix: ubuntu amd64/arm64, macOS amd64/arm64, windows amd64 | all pass |
| PR + branch protection | PR #2 merged, merge commit `e838576` |
| Manual check | redline `w:delText` fragments are whole words (`January`, `thirty`, `30`); `textutil` round-trip reproduces right doc; CLI exit 1 on differing docs |

Local `main` is at `e838576`, tree clean. Stale local/remote branch
`core/char-level-diff` (`edc5290`) still exists post-merge; safe to
delete — `main` is source of truth.

## Project

Go document-compare tool for legal professionals. Compare .docx/.pdf
(any combination), report changes, emit tracked-changes .docx.
Backend-first; GUI later. Locked decisions:

- Diff engines: `structural` (default, formatting-aware) + `text`,
  pluggable via `diff.Strategy`.
- Hybrid extraction: pure Go for docx, LibreOffice headless sidecar
  for legacy `.doc` (deferred).
- Output priority: tracked changes (real `w:ins`/`w:del`).
- GUI: Wails v2 + React, **Phase 3** (see `.gitignore`).
- MVP lock: char-level diff ✓ + JSON/HTML reports + GUI;
  tables/`.odt`/`.doc` → v1.1.

## Current state

All tests pass, `go vet` clean, `gofmt` clean.

| Piece | State |
|---|---|
| `internal/model` | done — Document/Block/Run/ChangeSet/Op |
| `internal/extract/docx.go` | done — stdlib OOXML parser, runs+formatting+style, skips pre-existing w:del content |
| `internal/extract/pdf.go` | done — pdftotext sidecar, blank-line paragraph split + single-newline fallback |
| `internal/extract/odt.go`, `legacy.go` | stubs — `ErrNotImplemented`, need LibreOffice headless |
| `internal/diff` | done — prefix/suffix trim + LCS DP (25M-cell cap), greedy best-similarity modify pairing (Dice, threshold 0.35), ops emitted in right-doc order, cross-format auto-downgrade to text matching |
| `internal/report` | **console text only** — Phase 2 target |
| `internal/render/tracked.go` | done — stdlib XML DOM, w:del/w:ins/w:delText + paragraph-mark marks; modified paragraphs use two-level token+char diff |
| `cmd/opencompare` | done — flags before positional args, exit codes 0/1/2 |
| `cmd/genfixtures` | done — writes testdata/{original,modified,format-only}.docx |

## Phase 2 — recommended scope: JSON/HTML reports

Why this next: only remaining MVP backend piece before the Phase 3
GUI; stdlib-only; no `soffice`/`pdftotext` dependency; the GUI will
consume the same JSON later.

### Decisions needed before coding (ask owner, don't guess)

1. CLI shape: `--format text|json|html` to stdout, or file flags
   (`--json`, `--html`)? Does `--quiet` still suppress?
2. JSON schema: stable contract? Include block texts + op kind +
   similarity + stats + engine + paths. Decide on `ElemIndex`
   (renderer-internal) and a schema `version` field.
3. HTML: inline CSS only (stdlib, no external assets)? Include
   keep blocks or changes-only, like the text report?

### Acceptance (propose, then lock)

- `report.JSON` and `report.HTML` beside `report.Text`, all consuming
  the same `ChangeSet` (diff runs once).
- HTML escapes all document text; JSON is valid and round-trippable
  (`encoding/json`).
- New `internal/report/*_test.go` — package currently has no tests.
  Prefer golden files for both formats.
- Exit codes unchanged (0 equivalent, 1 differ, 2 usage).
- `make check` green; PR + green CI; update this file + README.

### Non-goals for Phase 2

- Tables/`.odt`/`.doc` (v1.1), PDF fidelity, GUI (Phase 3).
- Char-level detail inside JSON/HTML ops unless owner asks — block
  level matches `report.Text` today.
- No new dependencies (Go stdlib only).

### Deferred alternatives (with reasons)

- **Table redlining** — needs cell-aware OOXML mapping + model
  change (cross-silo, `CONTRIBUTING.md`); heavier than reports.
- **LibreOffice sidecar** — `soffice` not installed; external
  dependency, blocked on install.
- **PDF fidelity** — text-only is accepted v1 limitation.

## Environment notes

- Go 1.26.2 darwin/arm64. `pdftotext` present. **`soffice` NOT
  installed** — LibreOffice sidecar work needs
  `brew install --cask libreoffice` (or defer).
- `testdata/` is gitignored; regenerate with `go run ./cmd/genfixtures`.
  Tests skip silently without fixtures — `make check` regenerates first.
- Redline verification trick: macOS `textutil -convert txt -stdout
  file.docx` parses output; python `zipfile`+`xml.dom.minidom` for
  XML validity. Round-trip test in `internal/render/tracked_test.go`
  is the real gate.

## Gotchas discovered (don't rediscover)

- `encoding/xml` strips xmlns declarations during parse — serializer
  re-declares used namespaces on root; original prefixes recovered by
  regex on raw document header (`xmlnsRe`).
- Deleted paragraphs remain in XML as empty `w:p` (runs are w:delText)
  — extractor keeps them, round-trip test filters empties.
- Op order = output document order. Renderer appends elements in op
  order, so any reordering in diff must preserve right-doc sequence.
- Diff DP memory: common prefix/suffix trimmed first; middle > 25M
  cells degrades to bulk delete+insert.
- Tokenizer splits `(30)` into `(`, `30`, `)` — parentheses stay
  kept tokens across word/number changes.
- `charPairSpans` assumes `sameFormat(a, b)`; caller checks it.
  Raising/lowering `charRefineThreshold` (0.6) changes word-vs-char
  granularity — keep tests for both sides of the threshold.

## Quick commands

```sh
go build -o bin/opencompare ./cmd/opencompare
go run ./cmd/genfixtures
go test ./...
./bin/opencompare --out testdata/redline.docx testdata/original.docx testdata/modified.docx  # exit 1 = docs differ, expected
make check   # CI parity: fmt, vet, fixtures, tests
```
