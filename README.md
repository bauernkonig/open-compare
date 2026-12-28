# Open Compare

Open Compare compares DOCX files and text-bearing PDFs locally. The CLI
and macOS desktop app share a Go comparison engine. Both can produce a
tracked-changes document when the original is a DOCX.

For development, start with the [project status](STATUS.md) and
[roadmap](ROADMAP.md). See the [contribution workflow](CONTRIBUTING.md),
[agent instructions](AGENTS.md), [architecture](ARCHITECTURE.md),
[decisions](DECISIONS.md) and [test guide](TESTING.md).

## Status

| Feature                  | State |
|--------------------------|-------|
| `.docx` compare          | done  |
| `.pdf` compare (text)    | done  |
| Cross-format compare     | done  |
| Structural diff (formatting-aware) | done |
| Text diff engine         | done  |
| CLI reports              | text, JSON v1, standalone HTML |
| Tracked-changes `.docx` output | done (paragraph-level; token + character-level inside modified paragraphs) |
| `.odt`                   | planned (LibreOffice headless normalization) |
| Legacy `.doc`            | planned (LibreOffice headless `.doc` → `.docx`) |
| Word table redlining     | Cell edits, nested tables, row revisions and tracked grid replacements |
| Nested Word controls     | Edits inside matching inline, block, row and cell controls |
| Character-level diff within runs | done |
| Moved text | Phrases, sentences and body paragraphs of seven or more words |
| GUI                      | done (macOS arm64, Wails v2 + React) |

## Usage

```sh
# Build
go build -o bin/opencompare ./cmd/opencompare

# Compare (flags before positional args)
./bin/opencompare original.docx modified.docx
./bin/opencompare --engine=text original.docx modified.docx
./bin/opencompare original.docx amendment.pdf

# Write reports to separate files
./bin/opencompare --format=json original.docx modified.docx > comparison.json
./bin/opencompare --format=html original.docx modified.docx > comparison.html

# Save tracked changes to a separate document
./bin/opencompare --out redline.docx original.docx modified.docx

# Generate sample fixtures
go run ./cmd/genfixtures
```

| CLI exit code | Meaning |
|---|---|
| `0` | Equivalent under the effective engine |
| `1` | Successful comparison with differences |
| `2` | Invalid arguments, engine or report format |
| `3` | Input, extraction, unsupported comparison, report or redline output failure |

When comparing two DOCX files, both engines check referenced headers,
footers, footnotes and endnotes before reporting body changes. If their
stored wording differs or Open Compare cannot verify a reference, the
CLI exits with `3` without a report or redline. The desktop clears the
previous review and shows the error. Review the affected content in Word.

This check also covers first-page and even-page settings that change the
wording shown, and the position of a note within its paragraph. Editing
that paragraph or inserting an identical copy before it can stop comparison
even if the note itself is unchanged. The check uses stored field results
and does not compare page layout, formatting alone in these parts or
recalculated field values. Mixed-format comparisons still use body text.

Scripts that previously handled failures as `1` should check for `3`.
An output error takes precedence even if the CLI has printed a report.
When you request a redline, both interfaces check the input files again
before export. If either changed after comparison, compare again. The CLI
returns 3 and leaves any previous redline in place.

Choose a separate redline path. Both interfaces refuse to overwrite
either input, including hard links, and reject symbolic link destinations.
They write a private temporary file alongside the destination and replace
the previous result only after the new archive closes successfully.

### CLI reports

`--format` defaults to `text`. JSON and HTML write a single report to
standard output, including when `--out` also creates a DOCX.
`--quiet` suppresses standard output in every format. Errors still go
to standard error. Use a fresh path for shell redirection because
the shell opens that file before Open Compare starts.

- **JSON** has `version: 1`, `left` and `right` (path, format and block
  count), the effective `engine`, `differ`, `stats` and ordered `changes`.
  Each change includes its kind (`keep`, `modify`, `insert` or `delete`),
  zero-based `leftIndex` and `rightIndex` (`-1` for a missing side), block
  kinds, full text on both sides and `similarity` (word overlap for
  modifications, zero otherwise). The summary's `stats.similarity` is
  the unchanged block fraction. Both measures range from 0 to 1.
  When text moves, `stats.moves` counts each pair once. The affected
  changes carry `movedFrom` and/or `movedTo` arrays. Each range has a
  shared `id`, the counterpart's zero-based `otherBlock` index and
  UTF-8 byte offsets `start` (inclusive) and `end` (exclusive) in
  `leftText` or `rightText`, respectively. The existing block counts
  and operation kinds still describe both readings in order.
- **HTML** shows the summary and changed blocks only. The report
  includes its own styles, escapes document text and paths, and
  requires no external assets or scripts.

The desktop, HTML and console summaries count each move once. They
count an additional modification only when the paragraph also has a
separate edit, such as a changed word or paragraph style.

Each top-level Word table counts as one block. The console lists added
and removed rows and identifies edited cells by row, column and block
position, starting at one. Deleted rows use their original
positions. Insertions and edited cells use revised positions.
For a nested table, the console identifies its position in the parent
cell and indents the changes inside it. HTML preserves the nested grids.
JSON v1 keeps the block text fields, using tabs between cells and
newlines between rows and cell blocks. Text can also contain literal
tabs and line breaks.

Both formats contain input paths and document text. Treat the report
as confidential whenever the source documents are confidential.

## GUI

Native desktop shell (Wails v2 + React, `frontend/`). It is a thin
shell over the same `internal/*` packages as the CLI — shared
extract+compare+redline orchestration lives in `internal/service`,
and the Go bindings in `app.go` (build tag `wails`) only forward
calls and surface Go errors. Local only: no network, telemetry, or
accounts. Supported inputs: `.docx` and `.pdf`.

After **Compare**, the left table lists changes in document order.
Select a row to jump to its full text. Scrolling the details updates the
selected row. With a row focused, use ↑ and ↓ to step through results
or Home and End to jump to the first and last. The arrow buttons work
with the table hidden, too.

Switch between **Changes** and **Redline** above the table.

- **Changes** shows original and revised paragraphs separately. Deleted
  wording has a red strikethrough and inserted wording has a blue
  underline. A correction inside a word can mark a single letter.
- **Redline** shows the same edits inline with all unchanged paragraphs
  for context. Margin bars mark edited paragraphs and ¶ indicates a
  tracked paragraph break. Search and filters narrow the navigation
  targets while the full text stays visible. Hide the table for a wider
  reading area.

**Moved text** appears in classic green (`#008000`). A double
strikethrough marks its original position and a double underline marks
its destination. Choose **Moved** in the filter to find both ends by
their shared move number. The summary counts each move once. In the
HTML report, click either end to jump to the other.

Both views use the revision spans prepared for Word export. The desktop
preview and HTML report show direct font, size, color and emphasis.
Body paragraphs also show alignment, indents and spacing. Revision
colors take priority while reviewing. Select a
modified Word table in the index to review edits inside its cells.
Nested tables appear inside their parent cells in both views.
**Changes** shows each version with its own rows. **Redline** combines
both readings and labels inserted and deleted rows, including blank
ones. Wide tables scroll horizontally. The preview shows horizontal
grid spans and vertical merges. It uses locally available fonts and
approximates Word layout. Check style inheritance, exact widths, list
numbering and page breaks in Word.

Search matches literal text in either version, including deleted wording.
Filter by change type or use **Show kept blocks** to include unchanged
context. **Hide table** gives the text the full window width.
The review is read-only. **Export full redline** includes all changes
regardless of the current search or filter. Use **Files & engine** to
change the comparison settings.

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

The app retains one comparison in memory. Export uses the reviewed
change set and checks both files against their SHA-256 fingerprints.
If either file changes or disappears, compare again. Changing a file
selection or engine discards the preview. A failed save can be retried
without comparing again. Unsupported edits such as a changed field
instruction are explained alongside the disabled export button.

## Engines

- `structural` (default): block equality includes per-run formatting
  (bold, italic, underline, strike, font, size, color) and paragraph
  style, character style, hyperlink destination, field instructions and
  bookmark boundaries, plus inline and block content control settings. Splitting
  an otherwise identical text run has no effect.
- `text`: normalized plain-text equality; formatting changes ignored.

When the two documents have different formats (e.g. `.docx` vs `.pdf`),
matching automatically falls back to text-only equality, since
formatting is not comparable across formats. Reports show the engine used.

**Unchanged blocks** is the percentage of all blocks across both inputs
that belong to an unchanged pair. Each pair contributes two blocks.
For example, one unchanged pair in documents with six and eight blocks
gives 2/14, or 14.3%. Two empty documents score 100%. Individual modified
paragraphs still show their word overlap.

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
  report/           shared report data, console text, JSON and HTML
  render/           ChangeSet -> tracked-changes .docx
  service/          shared extract+diff+render orchestration (CLI + GUI)
frontend/            React UI for the Wails GUI (Phase 3)
app.go, main.go      Wails v2 bindings + entry point (build tag `wails`)
```

The report and the renderer share a single `ChangeSet`. After trimming
equal ends, the engine checks whether it can match the remaining blocks
in order without a full matrix. For large replacement gaps it indexes
word frequencies to score candidate paragraphs. Repeated words still
contribute the smaller of their two counts.

For formatting-aware alignment, tokens share an integer ID only when
their text and formatting agree. The renderer can search a narrow band
of the alignment matrix when edits are sparse. It uses the full weighted
comparison if a path outside the band could win or tie.

### Tracked-changes rendering

The renderer parses the original `word/document.xml` with a minimal
stdlib XML DOM, then:

- deleted paragraphs: runs wrapped in `<w:del>`, text converted to
  `<w:delText>`, paragraph mark marked deleted
- inserted paragraphs: new `<w:p>` with `<w:ins>` content and paragraph
  mark
- Modified paragraphs use token alignment followed by character comparison
  within similarly spelled words (similarity ≥ 0.6) and digit groups with
  matching formatting. Equal-length numbers compare digit by digit.
  In `$1,025` → `$1,000`, only `25` and `00` are marked. In `45th` → `30th`,
  the suffix stays unchanged. The preview and Word output show the whole
  deleted phrase before its replacement, including internal spaces. For
  example, `in accordance with` is deleted before `pursuant to` is inserted.
  Unchanged words, punctuation, tabs and line breaks separate edits. Very large
  paragraphs can fall back to whole runs. Paragraph style changes retain
  the prior properties in `<w:pPrChange>` for rejection.

Word export reuses the original run properties in edited passages,
including theme fonts, highlighting, language, superscripts and custom
underlines. In text mode, replacement text inherits the formatting of
the text it replaces. Structural mode also uses this fallback when a
formatted passage is rewritten as plain text. Explicit formatting edits
and formatting-only changes remain visible in structural mode.

Paragraph pairing preserves the order of both documents. The comparison
looks for matching passages within and between changed body paragraphs.
More than six words must travel together. Each whitespace-separated
word counts once, including a hyphenated word. Punctuation alone does
not count. To change the cutoff, edit `moveWordThreshold` in
[`internal/diff/moves.go`](internal/diff/moves.go). Text mode ignores
case and whitespace differences. Copies and changes to the formatting
alone keep their ordinary classifications. Table cells, fields,
bookmarks and content controls retain their existing revision handling.

DOCX exports link the original and revised text with Word's native
`w:moveFrom` and `w:moveTo` ranges. Moved text keeps its original
character formatting. A whole paragraph also brings its style, list
numbering, tabs, indents and spacing to the new location. Section
boundaries stay in place. Paragraph breaks are tracked separately.
Word controls the revision colors in its own view. Accepting the move
leaves the document's font colors intact.

When the field instructions and bookmark names and order match, the
renderer keeps the original paragraph-level markers. This includes
simple fields, complex field controls with separate instruction runs
and bookmarks spanning multiple paragraphs. Changes to displayed results
and bookmarked text stay inside their boundaries. Open Compare uses the
stored field results. Word may recalculate unlocked fields.

Cell edits use the same revision logic as body paragraphs. In a uniform
grid, matching rows and unchanged cells help align edits. Inserting a row leaves the
following rows aligned. Export preserves the original table properties
and untouched paragraphs. It marks added and removed rows and their
contents separately, following the [Word row revision format](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.wordprocessing.inserted?view=openxml-3.0.1).

Each nested table has its own row comparison. For example, adding
a line item to an inner price list leaves the surrounding paragraphs
and the rest of the outer row in place. Inserting, removing or replacing
an inner table marks its rows when the surrounding paragraphs align.

If the paragraph count in a cell changes, Open Compare replaces the
affected row. Changes to columns, merges or an irregular grid use a
tracked deletion of the old table and insertion of the new one.
Top-level table replacements appear as two entries in the change index.
Accept or reject the pair together in Word to recover the intended grid.

Matching editable controls can enclose other controls, fields, bookmarks,
paragraphs, tables, whole rows or cells. The renderer keeps the
original wrappers and places text revisions inside the corresponding
control. New rows outside an existing row control stay outside it.
A locked cell can remain unchanged while its neighbor is edited.
Tabs and manual line breaks remain Word run elements.

Alignment tables are limited to 25 million cells each. A document with
5,000 paragraphs and edits at both ends can keep all 4,998 intervening
paragraphs. If blocks move, the engine can restrict the search to a band
that contains every optimal alignment. Unresolved gaps that still exceed
the limit appear as deletions and insertions. Oversized words are replaced
as a unit. Large paragraphs fall back to whole runs and then whole regions.
Total memory also depends on the source documents and decompressed XML.

All other package parts (styles, fonts, relationships) are copied
verbatim, so the output inherits the original document's look.

Known v1 limitations:

- Resolve existing tracked changes on copies of both inputs before
  exporting a new redline. Pending revisions in referenced headers,
  footers and note parts can block export even when both readings look
  alike. Ambiguous paragraph and cell revisions in these parts can
  prevent comparison as well. Pending text,
  move, paragraph and table revisions in either document body can make
  the two readings unsafe, even in unchanged content. For character
  formatting, the new redline uses the current properties and omits
  earlier run formatting history. Keep the originals for that history.
- Structural table export requires two DOCX files. Unsupported table
  layouts still have a text-only preview. Export can stop for pending
  row revisions and when a new or removed row contains fields,
  bookmarks, controls or unsupported dependencies such as numbering.
  Width, border, shading and table style changes
  alone are outside the comparison.
- Hyperlink text participates in both engines. Redlines support bookmark
  anchors and external destinations already present in the original's
  relationships. Export stops if rebuilding a link would require a new
  external destination or an unresolved relationship.
- Added, removed or changed control definitions, structural changes
  inside block controls and mixed controls in a single run can prevent
  export. The text engine ignores definition-only differences. Export
  also stops for edits inside protected controls and for paragraphs
  with unsupported elements such as drawings or footnote references.
- Newly added text with no matching source can use only the run
  formatting and styles supported by the comparison model. Export
  keeps the original document's style definitions and themes.
- Use Word for documents that depend on nested control structure.
  Word for Mac can split a table around a control spanning multiple
  rows on save, including when the table has no revisions. In local
  tests, LibreOffice flattened some nested controls, added a zero-width
  character to a blank row and left an empty outer row when removing
  an entire table that contained a nested table.
- PDF comparison covers extractable text only. A PDF without extractable
  text requires OCR before comparison. Images, layout and scanned portions
  of mixed PDFs are outside the comparison.

## Dependencies

CLI/backend: Go stdlib only. The GUI adds Wails v2 (plus transitive
deps) and npm frontend dependencies (pinned in
`frontend/package-lock.json`) — no other Go dependencies. External tools:

- `pdftotext` (Poppler) for PDF extraction — required for `.pdf` inputs
- LibreOffice (`soffice`) — required later for `.odt` and legacy `.doc`

## Testing

```sh
make check    # fmt check, vet, regenerate fixtures, test
# Audit all 500 agreement edits in both engines and directions
go build -o bin/opencompare ./cmd/opencompare
python3 -B qa/edgar-purchase/verify.py bin/opencompare
# Measure agreement review, Word export, sparse edits and rewritten clauses
go test -run '^$' -bench 'Agreement|ClauseAlignment|RewrittenClauses' -benchmem -count=5 ./internal/service ./internal/diff
# On macOS with the GUI dependencies
(cd frontend && npm ci && npm test && npm run build)
go test -tags wails .
```

PDF integration tests generate their own temporary inputs. Install
`pdftotext` to run all of them locally. CI installs Poppler.

## License

Apache-2.0. See [LICENSE](LICENSE). Repo is public.
Branch protection on `main` requires PR + green CI.
