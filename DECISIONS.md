# Project decisions

The first entry records the workflow adopted on 27 December 2026. The
remaining entries document choices already implemented in the baseline.
For future decisions, record the date, outcome, reason, tradeoff and the
evidence that would justify revisiting it. Link a replacement decision
when one supersedes an earlier entry.

## 01 · One integration owner and isolated feature worktrees

The designated project lead thread owns cross-feature contracts, review
and integration. Give independent changes separate short-lived branches
and worktrees. Use subagents inside a task for bounded research, checks,
review or explicitly disjoint edits. A thread separates discussion while
a worktree separates files. Parallel work still needs coordination when
it changes a shared interface. Keep the [handoff](CONTRIBUTING.md) with
the change so decisions survive the end of a chat.

## 02 · A common Go comparison backend

Both frontends consume an ordered `model.ChangeSet`. Keep the CLI pure Go
and isolate the macOS Wails shell behind its build tag. Shared semantics
reduce discrepancies between reports, preview and export. A model change
can have several consumers. Trace them using the [architecture](ARCHITECTURE.md)
before changing a contract.

## 03 · Preserve document fidelity and local processing

Derive the tracked DOCX from the original package. Keep supported revision
semantics reversible and block edits that would discard unsupported content.
Check that exports still refer to the compared inputs. Keep client
data local and use the attributed public agreement for regression testing.
Expand export support when a fixture proves both readings survive in Word.

## 04 · Keep move metadata separate from block order

Represent a move with paired ranges on existing operations. This preserves
JSON v1 ordering while allowing human summaries to count each pair once.
The current cutoff is strictly more than six words. The preview uses
classic green and Word controls its own revision colors. Before changing
the threshold, test six and seven words, copies, repeated phrases,
punctuation, both directions and both engines.

## 05 · Bound alignment memory and measure accuracy

Keep the 25-million-cell limit per alignment table. Use ordered or bounded
search when it preserves the alignment. Dense gaps may produce coarse
replacements. Revisit that cost with paired measurements and an example
that demonstrates improved alignment. Preserve the 5,000-clause case and
the [500-edit audit](TESTING.md#agreement-audit).

## 06 · Treat saved Word results as a separate check

XML projections give quick regression coverage. Native Word saves also
exercise Word's interpretation of moves, paragraph marks and table
properties. Compare with unedited controls saved in the same Word version
to account for save-time normalization. Record the version and any gaps.

## 07 · Isolate the new redline from earlier revisions

On 27 December 2026, [PR #4](https://github.com/bauernkonig/open-compare/pull/4)
review reproduced a deleted obligation surviving inside an earlier tracked
move. Resolve existing body content and structural revisions in both inputs
before export. Comparison remains available. Use current character properties
throughout the exported body so Reject All cannot restore old run formatting.
Keep the input files intact. Revisit this restriction when tests show how to
handle earlier revisions while preserving both readings, including deleted
paragraph marks, moves and nested tables.

## 08 · Stop incomplete Word comparisons before reporting

A changed footer or a footnote transferred to another obligation can
change a contract while every body paragraph still matches. Until the
report and renderer can represent these changes, both engines check
referenced Word parts before returning any result for a DOCX pair.
Compare stored wording and paragraph anchors independent of relationship
IDs, run splits and package paths. Never follow external references.

The note check uses paragraph text, occurrence and byte offset. This can
refuse a comparison after an unrelated edit in that paragraph. Relax the
check only with evidence that a note still qualifies the same text in
both readings. Keep the body-only report schema and mixed-format behavior
unchanged. Pending revisions in parts copied verbatim can affect Accept
All and Reject All, so they also prevent export.
