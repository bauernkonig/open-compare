# Architecture

Open Compare has two entry points and one comparison pipeline. A change to
matching belongs in the Go backend so the desktop preview, CLI reports and
Word export can agree. See [decisions](DECISIONS.md) for the tradeoffs and
[tests](TESTING.md) for ways to check the contracts.

## From files to revisions

```mermaid
flowchart TD
    CLI["CLI"] --> S["Comparison service"]
    UI["React and Wails"] --> P["Preview session"]
    P --> S
    S --> E["Extract documents"]
    E --> D["Align blocks, moves and rows"]
    D --> C["Ordered ChangeSet"]
    C --> F["Report data"]
    F --> T["Text and JSON"]
    F --> H["HTML and desktop review"]
    C --> R["Revision spans"]
    R --> H
    R --> W["Tracked DOCX"]
```

| Responsibility | Entry points | Contract |
| --- | --- | --- |
| Command line | [main.go](cmd/opencompare/main.go) | Parse flags, call the service, separate reports from errors and map exit codes. |
| Desktop | [app.go](app.go), [React app](frontend/src/App.tsx) | Pick files, manage review and export. Wails calls Go directly. |
| Orchestration | [service.go](internal/service/service.go), [preview.go](internal/service/preview.go) | Select the engine, extract both inputs, compare once and expose the effective engine. |
| Input model | [extract](internal/extract/), [model.go](internal/model/model.go) | Read DOCX parts in Go or PDF text through Poppler. Retain ordered blocks, formatted runs, inline boundaries and nested grids. |
| Matching | [diff](internal/diff/) | Compute ordered operations, annotate paired moves and align table rows and cells recursively. |
| Reporting | [report](internal/report/) | Resolve block indexes once for JSON and desktop data. Build text and self-contained HTML reports. |
| Revisions | [render](internal/render/) | Plan preview spans, preserve supported source XML and write a tracked document derived from the original DOCX. |

## Contracts to preserve

**Inputs and equality.** The left input is the original. Structural matching
compares text, formatting transitions, styles and supported inline metadata.
Splitting a run with unchanged properties should have no effect. Text
matching lowercases and collapses whitespace. Mixed formats select text
matching automatically. PDF extraction needs selectable text. Legacy DOC
and ODT extractors are stubs.

**Word coverage.** [Story extraction](internal/extract/stories.go) follows
local package references and records current wording, section variants
and note anchors in private document metadata. For DOCX pairs the service
checks that metadata before alignment. An unresolved reference or a
difference stops the comparison. Reports, JSON v1 indexes and desktop
navigation still describe body blocks only. See [decision 08](DECISIONS.md).

**Ordering.** A `model.ChangeSet` retains both input documents. Reading the
nonnegative left indexes of its operations must reconstruct the original
block sequence. Doing the same on the right must reconstruct the revision.
A missing side is `-1`. A top-level table remains one block. Preserve the
row, cell and nested block coordinates behind it.

**Alignment.** Trim equal ends, use ordered matches where possible, then
resolve remaining gaps with bounded alignment and word-overlap pairing.
Each dynamic programming table is limited to 25 million cells. Sparse
changes can use a narrower search. Unresolved dense gaps can become
deletions and insertions. Rendering separately aligns formatted tokens
and refines eligible replacements at character level.

**Movement.** [Move detection](internal/diff/moves.go) links eligible
passages of more than six words. IDs pair the source with its destination.
Ranges use half-open UTF-8 byte offsets in the corresponding block text.
Do not use those values as JavaScript string indexes. Whole paragraph
moves retain both endpoints in JSON v1. Human summaries count a move once.
The [renderer](internal/render/moves.go) reserves moved spans before
ordinary token alignment and emits native Word move ranges.

**Review and export.** A desktop `PreviewSession` retains one reviewed
plan, its ID and fingerprints of both inputs. Replacing an input or
engine dismisses the review. Export verifies the ID and source contents.
Filters affect navigation only. A stale preview requires a new comparison.
An ordinary save failure can be retried. The CLI uses `CompareForExport`
for `--out`. Both entry points fingerprint the bytes they compare and
render from the verified original package. CLI JSON excludes desktop state.

**Word fidelity.** Rejecting revisions must recover the original reading.
Accepting them must recover the revised reading for supported structural
edits. Text mode deliberately retains ignored differences from the original.
Preserve compatible fields, controls, package relationships and table
properties. Block unsupported edits that could lose content. The
[output writer](internal/render/output.go) protects both source files and
publishes only a complete archive by a same-directory rename.

For CLI fields, exit codes, review controls and format limits see the
[product guide](README.md). For cross-package changes, review the model,
report schema and Wails types together before assigning parallel edits.
