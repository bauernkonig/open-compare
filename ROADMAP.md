# Open Compare roadmap

The lead updates this page when work is assigned, integrated or deferred.
Record completed checks in [STATUS.md](STATUS.md) and enduring choices in
[DECISIONS.md](DECISIONS.md).

## Integration base

[PR #4](https://github.com/bauernkonig/open-compare/pull/4) landed at
`4b67ba5`. The A–C integration adds Word coverage checks, repeated-clause
pairing and a permanent four-case desktop backend parity test. See
[STATUS.md](STATUS.md) for the tested code. Start new work from the
merged `main` containing `6c90c2e`. Keep feature worktrees separate.

## Next checks

| Priority | Work | Acceptance |
| --- | --- | --- |
| 1 | Individual native Word move decisions | Resolve the two amounts independently as described below. |
| 1 | Desktop navigation and export | Complete the [manual desktop checks](GUI_TESTING.md) with the agreement, including native file selection, search, filtering and full export. |
| 2 | Word for Windows | Record the build, repair behavior and saved Accept All and Reject All readings for the agreement, nested controls and moved amounts. |
| 2 | Dense edits | Measure replacement gaps beyond the alignment budget with a paired benchmark and both reconstructed readings. |

Desktop and native Word checks can run independently on separate copies.
Run timing work alone on an idle host.

### Individual move decisions

Use the “amounts distinguish repeated prefixes” case in
[moves_test.go](internal/diff/moves_test.go). A is “The buyer pays all
outstanding fees today. $10.” and B ends in “$20.” instead. Compare
`[A, B, X, Y, Z]` with `[X, Y, Z, B, A]`, one paragraph per entry.

On fresh structural exports, accept only A on one copy and reject only A
on another. Identify the move by amount. Check both ends of A resolve,
B stays paired and pending, then save, close and reopen. Record any
separate paragraph-mark decisions. Finish on copies and check for repair
prompts, stray paragraphs, missing or duplicated amounts and remaining
revisions. Accepting A and rejecting B must yield `[B, X, Y, Z, A]`.
Rejecting A and accepting B must yield `[A, X, Y, Z, B]`.

## Deferred questions

- Which unsupported field, control or grid edits warrant finer Word revisions?
- Is there enough demand for a configurable move cutoff beyond the current
  seven-word minimum?
- What fidelity and installation requirements would justify adding legacy
  DOC or ODT conversion, OCR or PDF layout analysis?

For a new assignment, use the [feature brief](CONTRIBUTING.md#brief-for-a-feature-thread).
Record the owner, base commit, owned paths, dependencies and acceptance
checks in the handoff. Work with overlapping writes stays sequential.
