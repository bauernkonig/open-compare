# Securities purchase agreement stress test

Compare **original.docx** against **revised.docx**. Both are clean Word inputs with no pending revisions. The baseline has about 17,000 words. The revision contains 500 intentional edits. Use these files for testing only. The changes can conflict with each other and with the defined terms.

## Run from the repository root

```sh
go build -o bin/opencompare ./cmd/opencompare
python3 -B qa/edgar-purchase/verify.py bin/opencompare
```

The Python 3.9+ script uses only the standard library. It runs both engines, checks each input against itself, compares both directions, and writes temporary redlines. It checks ordered JSON text and projects the Word XML with insertions or deletions removed to verify paragraph text, table rows and cells. Structural mode also checks body bold, italic and underline spans. Text mode retains the source readings of the case and space controls. The script does not automate Word or test pagination.

The [presentation audit](presentation.py) checks every edit ID against the Word revisions in each run. It uses the recorded offsets to check which words, punctuation, digits and spaces stay unchanged. It checks both ends of all six moves, the changed paragraph breaks and the schedule rows and cells. A shared space can attach to either end of a one-sided word change when both readings retain the correct spacing.

To keep a redline and a report for review, run the following from the same directory. Exit code 1 means the CLI found differences.

```sh
pair=qa/edgar-purchase
bin/opencompare --format=html --out review.docx "$pair/original.docx" "$pair/revised.docx" > review.html
```

## Run through the production desktop app

Open `build/bin/OpenCompare.app`. Choose the two DOCX files with the native pickers, select an engine, and click **Compare**. Check the summary below and the **Redline** view, which includes 308 blocks. Use **Export full redline** and confirm the output path in the success message. Use **Files & engine** to reverse the inputs and repeat with each engine. Give each export a separate name so the two directions can be checked independently.

If **Open** stays disabled with a DOCX selected or **Save** stays disabled with a valid filename, bring OpenCompare to the front and leave the entire sheet visible. Dismiss any Go to Folder overlay, allow the sheet to settle, and check the button again with the same selection. During macOS automation the accessibility view can show the selected file while AppKit still considers the sheet obscured. In Console, look for `OpenSavePanels` events from `com.apple.appkit.xpc.openAndSavePanelService`. If the button stays disabled after `Did become unoccluded`, check the file type, destination and permissions separately.

## Check the saved results in Microsoft Word

1. Export the **structural** comparison from original to revised. Make two identical copies of the redline. Open both in Word. A recovery prompt is a failure, even if Word can repair the file.
2. In **Review**, use **Accept All Changes** on one copy and **Reject All Changes** on the other. Save and close both. Use the full commands with no reviewer filters.
3. In the same version of Word, save unedited copies of the two clean inputs as DOCX with the same compatibility setting. Keep the source files untouched. Word for Mac 16.100.1 added one empty paragraph after the final table in both control saves.
4. Run the following command from the repository root, substituting the directories containing the four Word saves.

```sh
python3 -B qa/edgar-purchase/verify_word.py \
  controls/Original-Word.docx controls/Revised-Word.docx \
  verified/Agreement-Accept-All.docx verified/Agreement-Reject-All.docx
```

The check requires the saved results to match their controls, including character formatting, paragraph indents, table grids, row properties, cell shading, section settings and header and footer text. It checks the Word XML parts for unresolved revisions. It ignores run splits and cached page breaks. It does not test visual pagination.

The automated fixture test also checks namespace bindings referenced by `mc:Ignorable`, direct paragraph indentation and the shading of shifted rows. Word needs the original grid, row and cell properties when rejecting a change to explicit row shading.

## Reading the results

One edit in [edits.csv](edits.csv) is a deliberate change to a span, paragraph, cell or row. A move counts once. Several edits can share a block, and a table counts as one block. Both engines should report six moves in either direction. The audit checks each paired range in JSON and Word.

The counts below describe the ordered JSON block script. The desktop, HTML and console summaries count each whole paragraph move separately, so subtract six from both Inserted and Deleted in those views.

| Engine and direction | Kept | Modified | Inserted | Deleted |
|---|---:|---:|---:|---:|
| Structural, original to revised | 75 | 192 | 27 | 14 |
| Structural, revised to original | 75 | 192 | 14 | 27 |
| Text, original to revised | 97 | 170 | 27 | 14 |
| Text, revised to original | 97 | 170 | 14 | 27 |

The 308 blocks include 306 paragraphs and two tables. The move at E163 previously hid four paired modifications in section 2.3. Showing that move as a deletion and an insertion lets E154–E162 stay in four paragraphs and reduces the previous 311-block preview by three. In Schedule A, E490 and E492 are independent row changes. E491 changes only the fee in the intervening row.

**Reversal regression.** Section 1.1 moves the definitions of DTC and Short Sales across nearby edits. Both directions should match Effective Date and Trading Day in place. Matching the moved definitions instead previously split 13 modifications into deletions and insertions. The script checks the counts above and verifies that every retained or modified block has the same counterpart when the inputs are reversed. It also checks that the same characters are marked in both directions in every modified paragraph and table cell, including spaces.

**Controls.** Text mode keeps the 12 formatting-only, six case-only and four nonbreaking-space changes that structural mode flags. Some unchanged paragraphs are deliberately split into different Word runs. They should remain unchanged in both modes.

## Spot checks

| Location | Expected result |
|---|---|
| Section 1.1, E115 | Warrant exercise price changes from $0.337 to $0.373. |
| Section 2.4(b) | Fourteen changes share a 5,144-character paragraph. Check repeated quantities and percentages. |
| Section 3.2, E332 | The ownership threshold drops from 9.99% to 4.99%. |
| Section 5.2, E436 and Schedule A, E489 | The fee changes from $40,000.00 to $40,000.01 in prose and in a table. |
| Schedule B, E497–E500 | A deadline shifts by one minute, a row is inserted, and two cells in the last row change. |

The CSV uses zero-based JSON block indexes and Unicode character offsets in the original paragraph. A blank index indicates an absent block. Table coordinates in the details column start at one. Apply multiple span edits from the largest offset to the smallest. The ledger covers six preamble edits, 112 in Article 1, 81 in Article 2, 138 in Article 3, 93 in Article 4, 56 in Article 5 and 14 in the schedules.

## Source and adaptations

The precedent is Cell Therapeutics, Inc.’s February 17, 2011 securities purchase agreement, Exhibit 10.1 to its [Form 8-K on EDGAR](https://www.sec.gov/Archives/edgar/data/891293/000119312511045421/d8k.htm). The text came from [FieldBench, corpus record edgar_contract_079](https://huggingface.co/datasets/fieldbench/corpus), distributed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

The conversion retains the opening and all 40 sections across five articles. It normalizes spacing, removes original page numbers, rebuilds headings and paragraph breaks, and omits the signature pages and exhibits. The two supplemental schedules are synthetic in both documents. All revisions are synthetic.
