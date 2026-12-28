# Working on Open Compare

The project lead coordinates independent features and owns integration.
Start with [current status](STATUS.md) and the [roadmap](ROADMAP.md).
[AGENTS.md](AGENTS.md) describes how Codex shares work within a task.

## Assign a feature

Keep one thread per independently reviewable change. The lead gives the
feature thread a brief that can stand on its own. For one change spanning
several packages, settle the shared contract first, then assign ownership
of the implementation and tests. Keep dependent changes in sequence.

| Area | Branch prefix | Typical ownership |
| --- | --- | --- |
| Engine and Word output | `core/` | `internal/{model,extract,diff,render,report}/` |
| Service and CLI | `service/` | `internal/service` and `cmd/` |
| Desktop | `gui/` | `app.go`, `main.go`, Wails bindings and `frontend/` |
| Build and CI | `infra/` | `.github/`, Makefile, packaging and release checks |
| Documentation | `docs/` | Guides and project records |

Tests follow the owning change. Name one owner for the shared agreement
fixture. The [code owners](.github/CODEOWNERS) identify the integrator.

### Brief for a feature thread

```text
Goal and user-visible result
Starting commit and branch name
Owned files and any files shared with another task
Interfaces, dependencies and exclusions
Acceptance cases and checks to run before and after
Return the commit IDs, evidence and outstanding risks to the project lead.
```

## Start an isolated checkout

Use the reviewed commit named in the brief. Default to the integrated
`main` once the feature's dependencies have landed. For dependent work,
record the parent feature and base commit. Verify the base contains the
required code and project instructions before starting.

In Codex, choose **Worktree** for a new feature chat, choose the starting
branch, then create the task branch there if the checkout is detached.
Alternatively, use Git from a checkout at the assigned base. The example
uses its current commit. Compare the printed hash with the brief first,
then substitute the task branch and a new sibling directory. Use one method.

```sh
git status -sb
git worktree list
base=$(git rev-parse --verify 'HEAD^{commit}')
git show -s --oneline "$base"
git cat-file -e "${base}:AGENTS.md"
```

Once the base is confirmed, continue in the same shell.

```sh
git worktree add -b core/paragraph-alignment ../oc-paragraph-alignment "$base"
cd ../oc-paragraph-alignment
git status -sb
git rev-parse HEAD
```

The Git command uses committed files. Verify the printed commit matches
the brief. Start the feature thread in that checkout. Generate its fixtures
and install its own frontend dependencies as needed in [TESTING.md](TESTING.md).
Do not share output directories or switch branches under another writer.

## Review and integrate

1. Review `git status --short`, the complete diff and new files. Stage only
   the intended paths. Use Conventional Commits such as `fix:`, `feat:`,
   `test:`, `docs:`, `chore:` or `refactor:`.
2. Compare the finished branch with its recorded base. Run the applicable
   checks and use the [PR template](.github/pull_request_template.md) for
   the handoff, even for work that is still local. Include skipped tests
   and explain any changed expectations.
3. The lead reviews the combined changes, resolves contract dependencies
   first, and retests after combining branches. Update the shared records
   once. A separate review should challenge correctness and coverage.
4. Integrate through a reviewed PR with green CI. Never push directly to
   `main`. Verify checks against the exact proposed commit. After integration,
   retire only clean worktrees whose work is preserved. Use `git worktree list`
   to confirm the checkout before removing it.

## Documents and licensing

Never commit client documents or derivatives. Keep generated fixtures in
ignored `testdata/`. The [public agreement](qa/edgar-purchase/README.md)
is a versioned, attributed regression pair with synthetic revisions. Keep
its provenance with it. Use generated or fully anonymized samples for other
reproductions. Contributions are under [Apache-2.0](LICENSE).
