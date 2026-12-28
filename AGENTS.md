# Open Compare

Open Compare compares legal documents locally. Preserve both readings of a
redline. Fidelity takes priority over speed and visual polish.

## Starting a task

1. Read [STATUS.md](STATUS.md) and [ROADMAP.md](ROADMAP.md). Check
   `git status -sb`, `git rev-parse HEAD` and `git worktree list`. Identify
   the task, starting commit, owned files and acceptance checks.
2. Use the [architecture](ARCHITECTURE.md) and [decisions](DECISIONS.md)
   to trace shared contracts before editing. Preserve unrelated work.
3. Follow [CONTRIBUTING.md](CONTRIBUTING.md) for branches, worktrees and
   handoffs. One independent feature gets one thread, one worktree and one
   short-lived branch. A read-only review can use the existing checkout.

## Coordination

The designated **Open Compare project lead** thread owns architecture,
assignment, shared contracts, integration and release readiness. Feature
threads own their implementation, regression tests and evidence. They
return a handoff to the lead. A new chat has no implied knowledge of other
chats. Put decisions and reproducible evidence in the repository or PR.

- For substantial tasks, proactively use subagents for independent research,
  test investigation and review when parallel work helps. For small, serial
  changes, work directly. Give each agent a specific question or deliverable.
- Default to read-only delegation. For parallel implementation assign
  disjoint files explicitly. Give one writer ownership of generated bindings,
  shared fixtures and build outputs. Run benchmarks serially on an idle host.
- The primary agent owns the combined diff. Review subagent results, resolve
  conflicts, and run checks on the integrated result. For nontrivial code,
  request a separate read-only review before integration.
- Coordinate changes to `model.ChangeSet`, JSON v1, Wails types and shared
  test expectations with the lead before parallel consumers start. The lead
  reconciles [STATUS.md](STATUS.md), [ROADMAP.md](ROADMAP.md) and
  [DECISIONS.md](DECISIONS.md) at integration. Keep feature-specific
  documentation with the code.

## Implementation rules

- Use generated inputs or the documented public QA pair. Never commit or
  upload client documents, derived reports, private paths or credentials.
  Keep processing local. Render document text as data.
- Keep comparison and export logic in Go behind `internal/service`. Keep
  the CLI CGO-free and isolate Wails behind its build tag. Regenerate
  bindings with Wails v2 when the Go interface changes.
- Preserve input order, effective engine reporting, move pairing, original
  files and the reviewed preview. Surface unsupported edits explicitly.
  Do not silently discard Word content to produce an export.

## Completion

Use [TESTING.md](TESTING.md) to choose checks. Run `make check` for code
changes. For comparison or rendering work, capture benchmarks and the
500-edit audit before and after, in both engines and directions for the
audit. Verify Accept All and Reject All. Distinguish XML projections from
actual Word saves. Report missing coverage and any regression.

Review the diff and return the branch, base, commits, checks, risks and
integration order. Use a PR with passing CI for `main`. Never push directly
to `main`. Publishing and merging are separate from making a local commit.
