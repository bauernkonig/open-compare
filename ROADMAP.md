# Open Compare roadmap

The lead updates this page when work is assigned, integrated or deferred.
Record completed checks in [STATUS.md](STATUS.md) and enduring choices in
[DECISIONS.md](DECISIONS.md). The candidate work below is unassigned.

## Integration base

[PR #4](https://github.com/bauernkonig/open-compare/pull/4) brings together the
application, workflow and independent review fixes. See [STATUS.md](STATUS.md)
for the tested commits and coverage. The lead verifies CI on the final PR head
and integrates through the PR. Use the merge commit on `main` as the base for
new work once it lands. Confirm the checkout contains the review fixes
(`git merge-base --is-ancestor cd56af1 main`) before creating a worktree.

## Candidate work after integration

Pick a user-visible outcome with a reproducible acceptance case before
opening a thread. These are options, without a delivery commitment.

| Area | Candidate | First evidence of success |
| --- | --- | --- |
| Quality assurance | Make the desktop agreement parity check repeatable in the repository. | All four cases compare the shared report and exported package against the CLI with only revision timestamps normalized. |
| Word compatibility | Check the agreement and nested controls on Word for Windows. | Record the Word build, repair behavior, native Accept All and Reject All results, and any differences from Mac controls. |
| Moves | Test repeated clauses competing for the same destination and individual Word move decisions. | Check pair identities in both directions and both readings after resolving one move at a time. |
| Engine | Measure dense replacement gaps beyond the current alignment budget. | A synthetic failure case, a paired benchmark and both reconstructed readings demonstrate whether a change is justified. |
| Desktop | Exercise review navigation and export with the full agreement. | Complete the [manual desktop checks](GUI_TESTING.md) and record any discrepancies with the CLI. |

## Deferred questions

- Which unsupported field, control or grid edits warrant finer Word revisions?
- Is there enough demand for a configurable move cutoff beyond the current
  seven-word minimum?
- What fidelity and installation requirements would justify adding legacy
  DOC or ODT conversion, OCR or PDF layout analysis?

For a new assignment, use the [feature brief](CONTRIBUTING.md#brief-for-a-feature-thread).
Record the owner, base commit, owned paths, dependencies and acceptance
checks in the handoff. Work with overlapping writes stays sequential.
