# Desktop acceptance checks

Run the [desktop build and tests](TESTING.md#desktop-checks) and
`make build` in the same worktree, then launch
`open build/bin/OpenCompare.app`. Use the generated files in `testdata/`
and the [public agreement](qa/edgar-purchase/README.md). Keep any exports
and scratch copies separate from inputs. Never use client material.

## Reference results

Choose `testdata/original.docx` on the left. Compare the app summary
with the CLI text summary for the same engine. The unchanged percentage
counts both sides of each kept pair across all input blocks.

| Right file | Engine | Kept | Modified | Inserted | Deleted | Unchanged |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| modified.docx | Either | 1 | 5 | 2 | 0 | 14.3% |
| format-only.docx | Structural | 5 | 1 | 0 | 0 | 83.3% |
| format-only.docx | Text | 6 | 0 | 0 | 0 | 100.0% |
| original.docx | Either | 6 | 0 | 0 | 0 | 100.0% |

## Selection and review

- **T01** Launch without inputs. Compare stays disabled until both are set.
- **T02** Cancel the picker. The path and previous review remain unchanged.
- **T03** Compare the modified agreement. Check the January to February
  edit, payment language, 30 to 60 days, IP ownership and entire-agreement
  clause. Confirm the subcontracting and witness paragraphs were inserted.
  Show kept blocks to include the unchanged title. Expect eight total blocks.
- **T04** Compare the original with itself. Confirm zero changes and six
  kept blocks. Check both review views.
- **T05** Compare the format-only pair. Check the bold title in structural
  mode. Switch to text through **Files & engine**, compare again and check
  the table above. Switch back and confirm the title edit returns.

## Formats and export

- **T06** Compare a generated text-bearing PDF with a DOCX in both orders.
  Check the effective engine is text. Compare counts to the CLI with the
  same files. The fixture generator supplies only DOCX files. If no PDF
  is available, report the GUI case as skipped and run the extraction tests.
- **T07** With Poppler absent from the test process's PATH, check that a PDF
  reports the missing tool. An input failure returns CLI exit code 3.
- **T08** In T03 filter to insertions, then choose **Export full redline**.
  Confirm the saved path and check that all seven changes are included.
  Compare the exported document XML with the CLI result, allowing for
  revision timestamps. In separate Word copies, accept and reject all
  revisions and compare with the modified and original documents.
- **T09** A PDF on the left must block export with a reason. A DOCX on the
  left permits export when the edits are supported.
- **T10** Export the format-only pair from each engine after comparing.
  Check the structural redline tracks the title formatting and the text
  redline has no tracked changes.

## Failure handling

- **T11** Select a disposable copy, remove the copy, then compare. Confirm
  an error and no stale result. Repeat by changing a copy after comparison
  and before export. Export must require a fresh comparison.
- **T12** Verify the picker restricts inputs to DOCX and PDF. CLI attempts
  to compare DOC or ODT should report an unsupported format and exit 3.
- **T13** A TXT input must return an unknown extension error and CLI exit 3.
- **T14** Changing an input or engine clears the old report. Cancelling a
  save or choosing an invalid output must allow another save attempt.
  Verify neither input can be overwritten.
- **T15** During a longer comparison, check the busy indication and disabled
  controls. If the run is too quick to see, record that observation.
- **T16** Compare a generated paragraph with markup-like text. The review
  must display the literal text and never interpret it as HTML.

## Full agreement and moves

- **T17** Compare the QA agreement in both engines and directions. Use
  [the audit totals](TESTING.md#agreement-audit) to reconcile the 308
  operations, six paired moves and human summary. In **Moved**, link each
  number to its green double strike and double underline. Word chooses its
  own revision colors.
- **T18** Check arrow keys, Home and End with a row focused, table visibility,
  selection while scrolling, search in both versions and the two schedule
  grids. In **Redline**, filters change navigation while context stays visible.
- **T19** Export the structural forward comparison. Complete the
  [native Word verification](TESTING.md#native-word-verification).

Record the tested commit, OS, app and Word versions, case IDs, pass/fail or
skipped, and any reproduction steps in the handoff. Keep UI observations
separate from backend tests and XML comparisons.
