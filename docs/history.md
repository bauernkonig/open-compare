# Earlier Open Compare engineering notes

This archive preserves the status record from before the project lead
workflow. References to the current tree, environment, test counts and PR
state describe earlier builds. For the present baseline and open work see
[project status](../STATUS.md) and the [test guide](../TESTING.md).

## Application checks before the baseline

- The 500-edit structural desktop export opened without recovery in
  Microsoft Word for Mac 16.100.1. Accept All matched a Word save of
  the revised agreement and Reject All matched a Word save of the
  original, including both schedule grids and all 48 cells. Neither
  result had pending revisions. The exporter preserves compatibility
  namespace declarations, inserted clause indents and the original
  table properties needed to reject shifted row shading.
  See the [Word verification procedure](../qa/edgar-purchase/README.md#check-the-saved-results-in-microsoft-word).
- The 500-edit agreement now has 308 preview blocks per run. The comparison
  pairs four edited paragraphs across the section 2.3 move, and keeps the
  Schedule A fee in its own row between a deletion and an insertion.
  The fixture checks all 500 edit IDs in both engines and directions.
  All 1,232 production GUI blocks matched the CLI, including revision
  boundaries, formatting, paragraph marks and the two schedules.
- Nested tables retain their own grids in both desktop views and HTML.
  Word export tracks inner rows and table replacements independently
  when the surrounding cell paragraphs align. CLI text reports include
  the parent cell location. JSON v1 keeps one block per outer table.
- Matching editable controls can wrap rows or cells, including cells
  that contain another table. Export preserves the original control
  definitions. Edits to protected controls, changed definitions and
  row replacements that would discard controls block export.
- In Word for Mac, Accept All and Reject All on a 12-case sample
  restored all expected rows, cells and text. Both files retained
  the five control IDs and had no remaining revision markers. Word
  split a table around a control spanning two rows. The same split
  occurred on save in a baseline with that table unchanged. A separate
  single-row control stayed in one table with new rows on either side.
- LibreOffice passed 22 of 24 checks on the same cases. Rejecting a
  whole outer table insertion or accepting its deletion left an empty
  row when that table contained a nested grid. Word removed it cleanly.
- Both comparison engines passed a separate desktop integration check
  on the 12 examples. The original and revised views matched the source
  table, row and cell counts. The combined redline displayed all 24
  tables, 48 rows and 60 cells present in the exported Word XML.
  Desktop and CLI exports matched apart from revision timestamps.
- Word redlines now track added and removed rows and whole tables.
  Column and merge changes use table replacements. A change to the
  number of paragraphs in a cell replaces the affected row. The GUI
  distinguishes the two readings and labels row edits. HTML shows
  the grids and JSON v1 keeps one block per outer table.
  See [redline limits](../README.md#tracked-changes-rendering).
- Nested inline and block controls retain their Word wrappers, including
  fields and bookmarks inside editable controls. Changes to protected
  control values or definitions block export. Tabs and manual line
  breaks survive edits. Unsupported elements such as drawings and
  footnote references in an edited paragraph trigger a warning.
- In Word for Mac, Accept All and Reject All on separate copies of a
  three-table sample restored the expected row and column counts, cell
  text and both nested content controls. Neither saved file contained
  remaining insertions or deletions. The desktop export matched the
  CLI XML apart from timestamps, including all 29 revision markers.
- In LibreOffice, 21 synthetic pairs restored the expected text and
  cell positions in both directions. LibreOffice flattened some nested
  controls when saving, even on unmodified inputs. A separate fully
  blank row case gained a zero-width character on acceptance.
- The desktop **Changes** and **Redline** views share word and character
  revisions with DOCX export. Redline shows the full extracted text with
  unchanged context, basic run formatting and tracked paragraph breaks.
  Tests compare displayed spans against the exported XML, including
  edits within fields and the final shared paragraph.
- The desktop review now has an optional left table with linked changes,
  keyboard navigation, search across both versions and change-type
  filters. The review is read-only. Filtering the generated agreement
  down to two insertions produced the same seven-change redline XML as
  a full CLI export after excluding revision timestamps.
- Edited paragraphs preserve compatible Word bookmarks, simple fields,
  complex field instructions and displayed results. Export stops when
  the edited paragraph would lose unsupported field or bookmark markup.
- The desktop app retains one comparison. Saving uses that change set
  and verifies both source fingerprints. Changing an input or engine
  invalidates the preview. A failed save can be retried.
- The CLI supports `--format text|json|html` and `--quiet`. JSON v1
  includes unchanged operations. HTML is self-contained and shows
  only changed blocks. See [CLI reports](../README.md#cli-reports).
- The 25-million-cell limit covers block, token, character and whole-run
  tables. The 500-clause rewrite benchmark on an M4 Max dropped from
  about 220 MB to 1.9 MB allocated per comparison after reusing sorted
  word lists. These figures measure allocation volume, not peak memory.
- Clean local checks passed with freshly generated fixtures, 82 Go tests
  and two Wails tests under the race detector, 29 frontend tests,
  a production macOS arm64 app build and all five CLI build targets.
  The macOS build still warns that the Go object targets macOS 13
  while the linker targets macOS 11.
- The rebuilt app exported a two-paragraph comparison with a bookmark
  and complex REF field. Both revision views matched the preview in
  LibreOffice. Four additional field cases passed in both directions.
  In Word for Mac, rejecting the simple-field case and accepting the
  complex-field case preserved the expected text, REF and bookmark with
  no remaining revisions. The fixtures used locked fields.
- Remaining gaps include revisions to control and field definitions,
  structural changes that add or remove controls, PDF layout, legacy
  formats and testing in Word for Windows.
  Large documents still require memory for XML and the compared blocks.

## Comparison performance · 27 December 2026

The block matcher can keep ordered paragraphs without filling the LCS
matrix. For sparse moves beyond the matrix limit, a lower bound on the
number of unchanged blocks limits the search to the possible alignments.
Large replacement gaps use indexed word counts. The renderer uses compact
token IDs and falls back to full weighted alignment if the narrower search
cannot rule out a tie.

Five paired runs on an Apple M4 Max with Go 1.27.5 alternated the original
and updated binaries. Times are median milliseconds per operation. The
agreement rows use structural mode. The desktop measurement ends when the
Go report is ready, before Wails transfer and React rendering. The clause
rows measure comparison of already parsed documents.

| Workload | Before (ms) | After (ms) |
| --- | ---: | ---: |
| Agreement extraction and block comparison | 9.38 | 9.60 |
| Agreement detailed preview alone | 41.57 | 15.60 |
| Agreement desktop backend | 51.08 | 25.51 |
| Agreement comparison through Word export | 66.82 | 38.24 |
| 4,999 clauses, first and last changed | 74.01 | 1.68 |
| 5,000 clauses, first and last changed | 1.66¹ | 1.69 |
| 2,000 clauses, every 25th and last changed | 11.97 | 0.74 |
| 2,000 clauses, all rewritten | 111.81 | 14.58 |

¹ The previous 5,000-clause result discarded all alignments. The new
result keeps 4,998 paragraphs and isolates the two edits. DOCX projections
recovered both readings in both engines and directions. Dense gaps that
still exceed the table budget can appear as deletions and insertions.

The [agreement audit](../qa/edgar-purchase/README.md) passed all 500 edits
in each engine and direction before and after the changes. Desktop JSON
matched byte for byte. Word package contents matched after excluding
revision timestamps. Desktop allocation volume fell from 67.5 MB to
43.5 MB per comparison. See [testing](../README.md#testing) to rerun the
benchmarks and agreement audit.

## Other document preservation and comparison fixes

- Redline output protects both input files and publishes a completed ZIP
  through a same-directory rename.
- Comparison preserves block order in both directions and handles empty
  sides. A PDF without extractable text returns an error. The PDF integration
  tests now create temporary fixtures and CI installs Poppler.
- The structural engine includes hyperlink targets and character styles.
  Both engines include link text. See [redline limits](../README.md#tracked-changes-rendering)
  for unsupported destinations and other document features.
- The summary now measures unchanged blocks across both documents. Scripts
  should handle exit code 3 for input or output errors. Code 1 indicates
  a successful comparison with changes.
- Local verification used 13 synthetic pairs in headless LibreOffice.
  Accept All and Reject All restored the expected paragraph text for every
  pair. Paragraph style acceptance and rejection were checked separately.
  See the current working tree section for additional application checks.

## Earlier milestones

The run numbers and parity checks below describe the earlier commits.

**For:** integrator / next worker. **Last updated:** 2026-12-20.
**Phase 1:** DONE — merged as PR #2 (`e838576`), CI green.
**Phase 2:** JSON and HTML reports were added in the current working tree.
**Phase 3 (GUI):** BUILT, PR #4 open, CI green (run 50567460517:
`check`, `gui`, all 5 CLI matrix jobs pass). See § Phase 3 below.
The original GUI milestone preceded the JSON and HTML reports.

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

## Project

Go document-compare tool for legal professionals. Compare .docx/.pdf
(any combination), report changes, emit tracked-changes .docx.
The CLI and GUI share a Go backend.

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
| `internal/diff` | done — prefix/suffix trim + LCS DP (25M-cell cap), order-preserving modify pairing (Dice, threshold 0.35), operations follow both input orders, cross-format auto-downgrade to text matching |
| `internal/report` | console text, versioned JSON, standalone HTML and shared GUI data |
| `internal/render/tracked.go` | done — stdlib XML DOM, w:del/w:ins/w:delText + paragraph-mark marks; modified paragraphs use two-level token+char diff |
| `cmd/opencompare` | done — flags before positional args, exit codes 0/1/2/3 |
| `cmd/genfixtures` | done — writes testdata/{original,modified,format-only}.docx |

## Phase 2 — reports

`report.JSON` and `report.HTML` consume the same comparison as the
redline renderer. The desktop binding and report writers resolve
operation indexes through `report.From`. Desktop preview IDs and internal
XML positions are excluded from the public JSON. CLI tests cover format
selection, clean stdout with `--out`, quiet mode and write errors. Report
tests cover JSON round trips, effective engine, escaped text and paths,
unchanged blocks, and no-change reports.

### Deferred alternatives (with reasons)

- **Individual column and merge revisions** could make review more
  granular than the current tracked table replacements.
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
- Both input index sequences must remain in order. The renderer consumes
  original blocks sequentially, including deletions.
- The 25-million-cell limit applies to each alignment table. Ordered
  matches and narrow bands can resolve larger inputs before the engine
  resorts to bulk deletion and insertion.
- Tokenizer splits `(30)` into `(`, `30`, `)` — parentheses stay
  kept tokens across word/number changes.
- `emitTokenPair` checks formatting before refining a replacement.
  `charRefineThreshold` (0.6) applies to words. Digit groups are
  independent tokens and equal-width groups compare by position.
  `charSpans` groups replacements across shared interword spaces. Each
  reading keeps its own internal spaces and formatting. Unchanged words,
  tabs, line breaks and inline region boundaries end a replacement.

## Quick commands

```sh
go build -o bin/opencompare ./cmd/opencompare
go run ./cmd/genfixtures
go test ./...
./bin/opencompare --out testdata/redline.docx testdata/original.docx testdata/modified.docx  # exit 1 = docs differ, expected
make check   # CI parity: fmt, vet, fixtures, tests
```
