# Verification guide

Run commands from the root of the checkout under test. Record the commit,
dirty files, platform and tool versions. Start with the scope below. The
[CI workflow](.github/workflows/ci.yml) defines the checks GitHub runs.

| Change | Checks |
| --- | --- |
| Documentation | Check relative links, commands, examples and `git diff --check`. |
| Go or desktop code | Run the core checks with fixtures and focused regression tests. |
| Matching, extraction or rendering | Run the agreement audit and benchmarks on the base and candidate. Verify both redline readings. |
| Preview, UI or bindings | Run the desktop checks and exercise the affected [desktop cases](GUI_TESTING.md). |
| Word output | Verify the XML projections, then test actual Word saves on separate copies. |
| Integration | Review the combined diff, rerun affected checks on the combined code and confirm CI on the proposed head. |

## Core checks

Use Go as specified in [go.mod](go.mod), Python 3.9+ and Poppler's
`pdftotext`. The generated DOCX files are ignored. Running Go tests alone
in a new worktree can skip fixture coverage. Check for skipped tests.

```sh
go version
python3 --version
command -v pdftotext
make check
go test -race -count=1 -v ./...
```

Use a host with CGO and a C compiler for the race detector. The CLI itself
builds with CGO disabled. The CI build targets are Linux and macOS on
amd64 and arm64, plus Windows on amd64. Cross-compiling confirms a build,
not runtime behavior on that platform.

## Agreement audit

```sh
go build -o bin/opencompare ./cmd/opencompare
python3 -B qa/edgar-purchase/verify.py bin/opencompare
```

Expect four passes, each checking the same 500 edits. The audit compares
each document with itself, checks forward and reverse pairings and marked
characters, and reconstructs both readings of the DOCX. It also checks
structural emphasis, indents and shading. Text mode keeps 22 controls
that structural mode flags. Read the [fixture guide](qa/edgar-purchase/README.md)
before changing any expectation.

| Engine | Direction | Kept | Modified | Inserted | Deleted | Moves |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Structural | Forward | 75 | 192 | 27 | 14 | 6 |
| Structural | Reverse | 75 | 192 | 14 | 27 | 6 |
| Text | Forward | 97 | 170 | 27 | 14 | 6 |
| Text | Reverse | 97 | 170 | 14 | 27 | 6 |

These are JSON operation counts. The first four count columns sum to 308
blocks. Six moves link existing endpoints. On this fixture, subtract six
from both Inserted and Deleted to compare with human summaries.
An edit in the ledger may share a paragraph with many other edits.
CLI exit codes are 0 for equivalent, 1 for different, 2 for usage and 3
for input or output failure. The audit script itself returns 0 on success.

## Benchmarks

Run the same command on the base and candidate, with comparable machine
load and toolchain. Avoid concurrent builds or benchmarks. Save raw results
outside the tracked tree and compare the median of five runs for each case.

```sh
go test -p 1 -run '^$' -bench 'Agreement|ClauseAlignment|RewrittenClauses' \
  -benchmem -count=5 ./internal/service ./internal/diff
go test -count=1 -run '^TestSparseChangesAtMatrixLimit$' ./internal/diff
```

Report time per operation, bytes allocated per operation and allocation
count. The desktop benchmark ends before Wails transfer and React rendering.
The Word benchmark writes a file without launching Word. Confirm 4,998
kept blocks and two edits for the 5,000-clause case in both engines and
directions. An apparent speedup that drops matches is a regression.

## Desktop checks

Use macOS arm64 with Xcode Command Line Tools, Node 22, npm 11 and the
Wails v2 CLI. Install the CLI if needed with
`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4`.
Build the frontend first because the desktop entry point embeds its output.

```sh
(cd frontend && npm ci && npm test && npm run build)
CGO_ENABLED=1 go vet -tags wails .
CGO_ENABLED=1 go test -race -count=1 -tags wails .
CGO_ENABLED=1 "$HOME/go/bin/wails" build -tags wails -platform darwin/arm64 -nocolour
git diff -- frontend/wailsjs
```

Inspect regenerated types before staging. Wails may add tabs to blank
lines in `models.ts`. Preserve intentional binding changes and avoid
whitespace-only churn. For a macOS 27 SDK linker failure see the
[SDK workaround](README.md#gui). Run the [manual desktop checks](GUI_TESTING.md)
on the freshly built application.

### Agreement backend parity

After building the frontend, run the full matrix from the repository root.

```sh
CGO_ENABLED=1 go test -count=1 -v -tags wails -run '^TestAgreementBackendParity$' .
```

The macOS CI job includes this test in `go test -tags wails .`. It builds
the CGO-free CLI once, compares JSON v1 with the Wails Go methods, checks
both readings of all 308 preview blocks and six paired moves, then exports
by preview ID. All 19 uncompressed DOCX parts must match byte for byte
apart from generated revision timestamps. Missing inputs or filtered-out
directions fail the test. This covers the backend only. Native dialogs,
frontend interaction and Word saves require separate checks.

## Native Word verification

Follow the [Word procedure](qa/edgar-purchase/README.md#check-the-saved-results-in-microsoft-word)
on the structural forward desktop export. Use two separate redline copies
and two clean input copies saved with the same Word version. Never change
the tracked inputs. A repair prompt fails the test. With all reviewers
included, accept everything on one copy and reject everything on the other.
Save, close and compare the four files in this order.

```sh
python3 -B qa/edgar-purchase/verify_word.py \
  controls/Original-Word.docx controls/Revised-Word.docx \
  verified/Agreement-Accept-All.docx verified/Agreement-Reject-All.docx
```

Accept All must match the revised control. Reject All must match the original
control. Neither may have remaining revisions. Report the Word version,
export path used (CLI or desktop) and each result. Record native verification
as outstanding if you only ran the XML audit. Check pagination visually
when relevant.
