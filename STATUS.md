# Open Compare status

## 27 December 2026 · Local baseline

The tested application snapshot is `2b499a7`, based on `5c4f925` on
`gui/wails-shell`. The workflow documentation follows it in a separate
commit. At the time of verification, [PR #4](https://github.com/bauernkonig/open-compare/pull/4)
was open at `5c4f925` against `main` at `fff5d96`. The new snapshot has
local evidence only. Earlier CI runs do not cover it.

**Integration owner** is the Open Compare project lead thread. Use the
[workflow](CONTRIBUTING.md) to start independent work and the
[roadmap](ROADMAP.md) for priorities. Until integration, use the commit
containing these instructions as the base for dependent changes. Verify
the actual checkout before starting a feature.

## What works

- The CLI and macOS desktop app compare DOCX and text-bearing PDF inputs
  locally. They share structural and text comparison. Mixed formats use text.
- Word output supports tracked text, formatting, paragraph breaks, linked
  moves, nested tables and edits inside compatible controls. Body text moves
  require at least seven words. Review shows moves in green.
- The desktop can search, filter, navigate and export the full reviewed
  comparison. The CLI produces text, JSON v1 and standalone HTML reports.

## Evidence for the baseline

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

## Reference performance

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
