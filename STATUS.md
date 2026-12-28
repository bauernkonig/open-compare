# Open Compare status

## 27 December 2026 · Integration review

[PR #4](https://github.com/bauernkonig/open-compare/pull/4) targets `main`
from `gui/wails-shell`. Its application snapshot `2623efb` and workflow
commit `921718d` have the same Git trees as local `2b499a7` and `714570f`,
respectively. Both histories start from `5c4f925`. The reviewed code is
`cd56af1`. The remaining commit updates documentation. See the PR for
[checks](https://github.com/bauernkonig/open-compare/pull/4/checks) and
the merge commit. Use the integrated `main` for new work as described in
[CONTRIBUTING.md](CONTRIBUTING.md).

Three independent reviews covered matching, Word output and the desktop
and CLI paths. The fixes protect paragraph marks inside locked controls,
prevent pending revisions from changing the two readings, and verify both
CLI inputs before export. Moves beside unrelated edits remain paired in
the regression cases. Desktop, console and HTML summaries count pure
moves once while JSON v1 retains the ordered block operations.

### Verification of the reviewed code

- `make check`, 120 top-level Go race tests with no skips, 32 frontend
  tests, TypeScript, Vite, Wails vet and two tagged race tests passed.
  The arm64 app packaged and passed signature verification with the
  same SDK workaround and linker warning recorded below.
- All four 500-edit audits passed before and after the fixes. Each had
  308 operations and six moves. The structural runs had 192 modifications
  and the text runs had 170. The sparse edit regression passed through
  10,000 paragraphs. Repeated or ambiguous clauses can still produce
  different pairings when reversed.
- The Wails Go methods and CLI agreed on shared report fields and all
  19 DOCX parts in each case. The parts also matched the previous baseline
  after normalizing revision timestamps. This check bypassed native dialogs.
- Word for Mac opened two fresh copies of the forward structural desktop
  backend export without repair. With the full document selected, Accept
  matched the revised control (294 blocks) and Reject matched the original
  (281 blocks). `verify_word.py` found no remaining revisions. The other
  three cases have XML checks only. Windows, individual move decisions
  and visual pagination remain open.

### Performance across the review fixes

Five serial runs per version on the same Mac, using [TESTING.md](TESTING.md).
The first series showed slower comparison, alignment and desktop medians.
Six additional runs per version alternating which binary went first reduced
those differences to 0.5%, 0.2% and 0.5%. Export allocations rose from
55.25 to 55.56 MB per operation with input verification.

| Workload | Before, ms | After, ms | Alternating runs, before → after, ms |
| --- | ---: | ---: | ---: |
| Agreement comparison | 12.87 | 13.67 | 15.48 → 15.56 |
| Alignment | 7.91 | 8.98 | 9.41 → 9.43 |
| Preview | 16.27 | 16.15 | — |
| Desktop backend | 28.86 | 30.75 | 33.58 → 33.73 |
| Through DOCX export | 43.55 | 42.10 | — |
| 5,000 clauses, edits at both ends | 1.81 | 1.77 | — |
| 2,000 clauses, full rewrite | 16.82 | 15.92 | — |

## What works

- The CLI and macOS desktop app compare DOCX and text-bearing PDF inputs
  locally. They share structural and text comparison. Mixed formats use text.
- Word output supports tracked text, formatting, paragraph breaks, linked
  moves, nested tables and edits inside compatible controls. Body text moves
  require at least seven words. Review shows moves in green.
- The desktop can search, filter, navigate and export the full reviewed
  comparison. The CLI produces text, JSON v1 and standalone HTML reports.

## Earlier evidence for the local baseline

Tests used a separate checkout with the same 98 project files, an Apple
M4 Max, macOS 27.0.1, Go 1.27.5, Node 22.17.0, npm 11.6.2, Wails 2.17.4,
Poppler and Python 3.14.6. See [reproduction steps](TESTING.md).

| Check | Result |
| --- | --- |
| Go | `make check` passed. 115 top-level tests passed under the race detector, with no skipped test cases. |
| Desktop | 32 frontend tests, TypeScript and Vite build, Wails vet and two tagged top-level tests under the race detector passed. |
| Production builds | All five CLI targets compiled. The macOS arm64 app built, packaged and passed local signature verification. |
| Agreement | All 500 edits passed in both engines and directions. Each run contained 308 operations and six paired moves. |
| Desktop backend parity | A temporary test invoked the Wails Go methods directly on all four runs. Shared report fields and every exported DOCX part matched the CLI after ignoring revision timestamps. |
| Microsoft Word for Mac 16.100.1 | The forward structural desktop backend export opened without repair. Accept All matched the revised control (294 blocks). Reject All matched the original control (281 blocks). Both passed `verify_word.py` with no remaining revisions. |

The Word checks used separate copies and clean controls saved in the same
compatibility mode. They cover the verifier's text, formatting and structure
checks. This run did not exercise the native Open Compare pickers, visual
pagination or Word for Windows.

The desktop build used the macOS 26 SDK and a temporary adapter that read
the OS and build versions via `sw_vers` because Wails could not read them
via `sysctl` in the test environment. The linker warned about a macOS 13
Go object and a macOS 11 link target. Older macOS versions remain unverified.

## Local baseline reference performance

Medians of five serial runs per benchmark. MB means decimal megabytes
allocated per operation. The figures give a local comparison point, not
a release threshold. Measure the base and candidate on the same host.

| Workload | ms/op | MB/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Agreement comparison including extraction | 13.77 | 14.32 | 121,480 |
| Agreement alignment only | 8.25 | 8.99 | 58,924 |
| Agreement preview only | 15.92 | 36.09 | 95,613 |
| Desktop backend through report | 30.06 | 50.62 | 217,109 |
| Comparison through DOCX export | 41.67 | 55.24 | 273,064 |
| 500 rewritten clauses | 2.18 | 2.95 | 20,173 |
| 4,999 clauses, edits at both ends | 1.71 | 4.29 | 80,036 |
| 5,000 clauses, edits at both ends | 1.69 | 4.29 | 80,052 |
| 2,000 clauses, scattered edits | 0.90 | 1.89 | 33,810 |
| 2,000 clauses, full rewrite | 17.46 | 11.27 | 78,207 |

The 5,000-clause regression kept 4,998 blocks and isolated both edits.
Very dense changes can still exceed the alignment budget. PDF layout,
scans without OCR, DOC and ODT remain outside current support. See
[Word limitations](README.md#tracked-changes-rendering) and the
[earlier engineering notes](docs/history.md) for compatibility history.
