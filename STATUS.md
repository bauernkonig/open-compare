# Open Compare status

## 27 December 2026 · Word coverage, repeated moves and desktop parity

Base `4b67ba5` is the [PR #4 merge](https://github.com/bauernkonig/open-compare/pull/4).
The reviewed application on `core/word-review-integration` is `6c90c2e`.
The final documentation commit records the results below. Use the PR for
the final head, CI and merge identifiers.

| Line | Local source | Integrated commit | Result |
| --- | --- | --- | --- |
| C | `2c7198d` | `cfa6a1a` | The tagged macOS suite compares the Wails backend with the CLI in all four agreement cases. |
| A | `6a87a85` | `92a7df0` | DOCX pairs stop before an incomplete report when referenced header, footer or note wording differs. |
| B | `6ec21af` | `3d9fe10` | Repeated transfers compete for destinations in both directions. The seven-word threshold is unchanged. |

Independent review reproduced tied prefixes paired with the wrong amounts,
an unchanged note transferred to a different clause, first/even page
switches changing visible wording and a false difference from a tab stop.
`78aa808` and `6c90c2e` fix those cases. A separate review checked the fixes.
[Decision 08](DECISIONS.md) explains why editing the paragraph around an
unchanged note can also stop comparison.

### Integration checks

- `make check`, 131 top-level Go race tests without skips, 32 frontend
  tests, TypeScript, Vite, Wails vet and four tagged race tests passed.
  All five CGO-free CLI targets compiled. The macOS arm64 app packaged
  and passed signature verification with the same SDK workaround and
  macOS 13 object versus 11 link-target warning recorded below.
- Before and after integration, both engines passed all 500 edits forward
  and backward. Each case retained 308 ordered blocks and six paired moves.
  Structural had 192 modifications and text had 170. The desktop backend
  and CLI agreed on shared report data and all 19 package parts per case.
  Those parts also matched the PR #4 exports after normalizing generated
  revision timestamps. The sparse regression passed through 10,000 paragraphs.
- A separate XML check joined paragraphs across suppressed marks and
  reconstructed both readings in all eight exports of the two-amount
  and four-clause tied cases. The two-amount handoff reports Word for Mac
  16.100.1 Accept All and Reject All in both engines and directions.
- Rechecking the retained PR #4 forward structural agreement saves with
  `verify_word.py` again matched 294 revised and 281 original blocks with
  zero revisions. These are earlier native saves. Individual decisions,
  Windows and the interactive desktop workflow remain [open](ROADMAP.md).

### Paired measurements

Five serial runs per version on the same Mac using [TESTING.md](TESTING.md).
Values are median milliseconds per operation. Treat small differences as
run-to-run variation. Agreement comparison allocated 14.61 MB per operation,
up from 14.32 MB, with 123,927 allocations versus 121,479.

| Operation | Base | Integrated |
| --- | ---: | ---: |
| Agreement extraction and comparison | 13.930 | 13.662 |
| Alignment alone | 8.379 | 8.124 |
| Preview alone | 15.543 | 15.380 |
| Desktop backend | 29.801 | 30.119 |
| Through DOCX export | 44.316 | 43.077 |
| Rewritten clauses | 2.282 | 2.111 |
| Sparse ends, 4,999 / 5,000 | 1.674 / 1.780 | 1.663 / 1.659 |
| Scattered / dense rewrite | 0.883 / 15.987 | 0.813 / 15.682 |

## 27 December 2026 · PR #4 integration review

[PR #4](https://github.com/bauernkonig/open-compare/pull/4) merged into `main`
from `gui/wails-shell` at `4b67ba5`. Its application snapshot `2623efb` and workflow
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
