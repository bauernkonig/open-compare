import { describe, expect, it, vi } from "vitest";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { discardPreview, generateRedline } from "./api";
import ChangeReview from "./ChangeReview";
import {
  escapeHtml,
  formatPercent,
  isSupportedDocument,
  reviewExcerpt,
  reviewPattern,
  unsupportedMessage,
  validateReport,
  visibleChanges,
  type Report,
} from "./report";

const sampleReport = (): Report => ({
  previewId: "42",
  redlineError: "",
  left: { path: "original.docx", format: "docx", blocks: 6 },
  right: { path: "modified.docx", format: "docx", blocks: 8 },
  engine: "structural",
  differ: true,
  stats: { kept: 1, inserted: 2, deleted: 0, modified: 5, leftBlocks: 6, rightBlocks: 8, similarity: 2 / 14 },
  redline: [
    { leftIndex: 0, rightIndex: 0, style: "Title", styleChange: "", break: "", runs: [{ kind: "keep", text: "Title" }] },
    { leftIndex: 1, rightIndex: 1, style: "", styleChange: "", break: "", runs: [
      { kind: "delete", text: "January" }, { kind: "insert", text: "February" },
    ] },
    { leftIndex: -1, rightIndex: 3, style: "", styleChange: "", break: "insert", runs: [{ kind: "insert", text: "New clause" }] },
    { leftIndex: 3, rightIndex: -1, style: "", styleChange: "", break: "delete", runs: [{ kind: "delete", text: "Old clause" }] },
  ],
  changes: [
    { paragraph: 0, kind: "keep", leftIndex: 0, rightIndex: 0, similarity: 0, leftKind: "paragraph", rightKind: "paragraph", leftText: "Title", rightText: "Title" },
    { paragraph: 1, kind: "modify", leftIndex: 1, rightIndex: 1, similarity: 0.94, leftKind: "paragraph", rightKind: "paragraph", leftText: "January", rightText: "February" },
    { paragraph: 2, kind: "insert", leftIndex: -1, rightIndex: 3, similarity: 0, leftKind: "", rightKind: "paragraph", leftText: "", rightText: "New clause" },
    { paragraph: 3, kind: "delete", leftIndex: 3, rightIndex: -1, similarity: 0, leftKind: "paragraph", rightKind: "", leftText: "Old clause", rightText: "" },
  ],
});

describe("desktop redline bindings", () => {
  it("exports only by reviewed ID and destination and returns invalidation to the UI", async () => {
    const GenerateRedline = vi.fn().mockResolvedValue({ staleReason: "Compare again" });
    const DiscardPreview = vi.fn();
    vi.stubGlobal("window", { go: { main: { App: { GenerateRedline, DiscardPreview } } } });
    try {
      const report = sampleReport();
      const result = await generateRedline(report, "output.docx");
      expect(GenerateRedline).toHaveBeenCalledWith("42", "output.docx");
      expect(result.staleReason).toBe("Compare again");
      await discardPreview(report.previewId);
      expect(DiscardPreview).toHaveBeenCalledWith("42");

      report.redlineError = "Cannot redline changed bookmarks";
      await expect(generateRedline(report, "output.docx")).rejects.toThrow(/bookmarks/);
      expect(GenerateRedline).toHaveBeenCalledTimes(1);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe("escapeHtml", () => {
  it("escapes markup, quotes and ampersands (ampersand first)", () => {
    expect(escapeHtml(`<script>alert("x")</script> & 'y'`)).toBe(
      "&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt; &amp; &#39;y&#39;",
    );
    expect(escapeHtml("&lt;already&gt;")).toBe("&amp;lt;already&amp;gt;");
  });

  it("leaves ordinary legal text untouched", () => {
    expect(escapeHtml("Thirty (30) days notice — $100")).toBe("Thirty (30) days notice — $100");
    expect(escapeHtml("days' notice")).toBe("days&#39; notice");
  });
});

describe("isSupportedDocument / unsupportedMessage", () => {
  it("accepts .docx and .pdf case-insensitively", () => {
    expect(isSupportedDocument("a.docx")).toBe(true);
    expect(isSupportedDocument("B.PDF")).toBe(true);
    expect(isSupportedDocument("c.Docx")).toBe(true);
  });

  it("rejects other extensions and empty paths", () => {
    expect(isSupportedDocument("a.odt")).toBe(false);
    expect(isSupportedDocument("a.doc")).toBe(false);
    expect(isSupportedDocument("a.txt")).toBe(false);
    expect(isSupportedDocument("docx")).toBe(false);
    expect(isSupportedDocument("")).toBe(false);
  });

  it("explains the rejection", () => {
    expect(unsupportedMessage("a.odt")).toContain("Only .docx and .pdf");
  });
});

describe("formatPercent", () => {
  it("formats 0..1 fractions", () => {
    expect(formatPercent(0.94)).toBe("94%");
    expect(formatPercent(1)).toBe("100%");
    expect(formatPercent(0.875, 1)).toBe("87.5%");
  });
});

describe("validateReport", () => {
  it("renders original font and layout while preserving revision colors", () => {
    const sample = sampleReport();
    const p = sample.redline[1];
    p.layout = { align: "justify", left: 36, firstLine: -18, before: 6 };
    const format = { font: "Aptos", size: 13.5, color: "203040" };
    p.runs.unshift({ kind: "keep", text: "Due in ", ...format });
    Object.assign(p.runs[1], { ...format, color: "FF00AA" });
    Object.assign(p.runs[2], { font: "Name; background: red", size: 1e8 });
    sample.changes[1].leftText = "Due in January";
    sample.changes[1].rightText = "Due in February";
    const report = validateReport(sample);
    const markup = renderToStaticMarkup(createElement(ChangeReview, { report }));
    expect(markup).toContain("text-align:justify");
    expect(markup).toContain("text-indent:max(-18pt, -35%)");
    expect(markup).toContain("font-size:13.5pt");
    expect(markup).toContain("Aptos");
    expect(markup).toContain("color:#203040");
    expect(markup).not.toMatch(/FF00AA|background: red|100000000pt/);
  });

  it("accepts a well-formed report", () => {
    expect(validateReport(sampleReport())).toEqual(sampleReport());
  });

  it("requires a preview identity and an explicit export status", () => {
    for (const previewId of ["", " ", 7, undefined]) {
      expect(() => validateReport({ ...sampleReport(), previewId })).toThrow(/previewId/);
    }
    expect(() => validateReport({ ...sampleReport(), redlineError: null })).toThrow(/redlineError/);
  });

  it("rejects inconsistent text and unsupported revision kinds before display", () => {
    const report = sampleReport();
    report.redline[1].runs[0].text = "August";
    expect(() => validateReport(report)).toThrow(/Redline text differs/);
    report.redline[1].runs[0].kind = "invalid" as never;
    expect(() => validateReport(report)).toThrow(/revision kind/);
    expect(() => validateReport({ ...report, redline: [] })).toThrow(/redline mapping/);
  });

  it("keeps the cell boundaries and verifies text on both sides of table edits", () => {
    const report = sampleReport();
    const change = report.changes[1];
    change.leftKind = change.rightKind = "table";
    change.leftText = "Month\tJanuary";
    change.rightText = "Month\tFebruary";
    const table = report.redline[1];
    table.table = true;
    table.runs.unshift({kind:"keep", text:"Month"}, {kind:"keep", text:"\t", separator:"cell"});
    const checked = validateReport(report);
    expect(checked.redline[1]).toEqual(table);
    const html = renderToStaticMarkup(createElement(ChangeReview, { report: checked }));
    expect(html.match(/<table aria-label="Document table">/g)).toHaveLength(2);
    expect(html).toContain('<td dir="auto"><del>January</del></td>');
    expect(html).toContain('<td dir="auto"><ins>February</ins></td>');
    table.table = false;
    expect(() => validateReport(report)).toThrow(/table separator/);
    table.table = true;
    table.runs[1].separator = "row";
    expect(() => validateReport(report)).toThrow(/table separator/);
  });

  it("validates row counts independently at each nesting level", () => {
    const report = sampleReport();
    const t = report.redline[1];
    t.table = true;
    t.rowKinds = ["modify"];
    t.runs.unshift({kind:"keep", text:"", separator:"tableStart", grid:{rowKinds:["modify", "keep"]}});
    t.runs.push({kind:"keep", text:"\n", separator:"row"}, {kind:"keep", text:"", separator:"tableEnd"});
    report.changes[1].leftText += "\n";
    report.changes[1].rightText += "\n";
    expect(validateReport(report).redline[1]).toEqual(t);
    t.runs[0].grid!.rowKinds = ["modify"];
    expect(() => validateReport(report)).toThrow(/table rows/);
    t.runs.pop();
    expect(() => validateReport(report)).toThrow(/Unclosed nested table/);
    t.runs[0] = {kind:"keep", text:"", separator:"tableEnd"};
    expect(() => validateReport(report)).toThrow(/table separator/);
  });

  it("resolves a final deletion and insertion onto the same Word paragraph", () => {
    const report = sampleReport();
    const removed = report.redline.pop()!;
    report.redline[2].leftIndex = removed.leftIndex;
    report.redline[2].runs.unshift(...removed.runs);
    const validated = validateReport(report);
    expect(validated.changes.map(c => c.paragraph)).toEqual([0, 1, 2, 2]);
  });

  it("rejects non-objects and missing fields", () => {
    expect(() => validateReport(null)).toThrow(/expected an object/);
    expect(() => validateReport("nope")).toThrow(/expected an object/);
    const bad = { ...sampleReport(), differ: "yes" };
    expect(() => validateReport(bad)).toThrow(/differ must be a boolean/);
    const noStats = { ...sampleReport() } as Record<string, unknown>;
    delete noStats.stats;
    expect(() => validateReport(noStats)).toThrow(/stats must be an object/);
  });

  it("rejects unknown change kinds and non-string text", () => {
    const badKind = sampleReport();
    badKind.changes[0] = { ...badKind.changes[0], kind: "explode" as never };
    expect(() => validateReport(badKind)).toThrow(/kind is unknown/);

    const badText = sampleReport();
    badText.changes[1] = { ...badText.changes[1], leftText: 42 as never };
    expect(() => validateReport(badText)).toThrow(/leftText must be a string/);
  });
});

describe("visibleChanges", () => {
  it("links move endpoints across formatting and leaves them searchable in both readings", () => {
    const report = sampleReport();
    const phrase = "The buyer must pay within thirty days.";
    report.stats.moves = 1;
    report.changes[2].rightText = report.changes[3].leftText = phrase;
    report.redline[2].runs = [{ kind: "insert", text: phrase, moveId: 1 }];
    report.redline[3].runs = [
      { kind: "delete", text: "The buyer ", moveId: 1, bold: true },
      { kind: "delete", text: "must pay within thirty days.", moveId: 1 },
    ];
    const checked = validateReport(report);
    const moved = visibleChanges(checked, false, "move", reviewPattern("buyer must"));
    expect(moved.map(c => c.moveIds)).toEqual([[1], [1]]);
    expect(visibleChanges(checked, false, "insert")).toHaveLength(0);
    expect(visibleChanges(checked, false, "delete")).toHaveLength(0);
    const html = renderToStaticMarkup(createElement(ChangeReview, { report: checked }));
    expect(html).toContain('<ins class="move" title="Move 1 · New position"');
    expect(html).toContain('<del class="move" title="Move 1 · Original position"');
    expect(html).toContain("<strong>The buyer </strong>");
    expect(html).toContain('<option value="move">Moved</option>');
    report.redline[2].runs[0].moveId = 2;
    expect(() => validateReport(report)).toThrow(/move pairing/);
  });

  it("keeps a paragraph with both a move and a replacement in both filters", () => {
    const report = sampleReport();
    const text = "All parties agree to the revised terms. ";
    report.stats.moves = 1;
    const change = report.changes[1];
    change.leftText = text + change.leftText;
    change.rightText += text;
    report.redline[1].runs.unshift({ kind: "delete", text, moveId: 1 });
    report.redline[1].runs.push({ kind: "insert", text, moveId: 1 });
    const checked = validateReport(report);
    expect(visibleChanges(checked, false, "move")).toEqual([checked.changes[1]]);
    expect(visibleChanges(checked, false, "modify")).toEqual([checked.changes[1]]);
  });

  it("hides kept blocks by default and shows them on request", () => {
    const report = sampleReport();
    expect(visibleChanges(report, false).map((c) => c.kind)).toEqual(["modify", "insert", "delete"]);
    expect(visibleChanges(report, true)).toHaveLength(4);
  });

  it("searches either version and filters by type without altering export data", () => {
    const report = sampleReport();
    const rows = visibleChanges(report, false, "all", reviewPattern("  CLAUSE "));
    expect(rows.map(c => c.kind)).toEqual(["insert", "delete"]);
    expect(visibleChanges(report, false, "delete", reviewPattern("clause"))).toEqual([rows[1]]);
    expect(visibleChanges(report, false, "modify", reviewPattern("jan"))[0]).toBe(report.changes[1]);
    expect(visibleChanges(report, false, "modify", reviewPattern("FEB"))[0]).toBe(report.changes[1]);
    expect(visibleChanges(report, false, "all", reviewPattern("Title"))).toHaveLength(0);
    expect(visibleChanges(report, true, "all", reviewPattern("Title"))).toHaveLength(1);
    expect(report).toEqual(sampleReport());
  });

  it("shows the matching side and locates the edit after a long shared prefix", () => {
    const prefix = "An unchanged sentence. ".repeat(30);
    const change = {
      ...sampleReport().changes[1],
      leftText: prefix + "Pay $200 (USD).",
      rightText: prefix + "Pay $300 (USD).",
    };
    expect(reviewExcerpt(change, null)).toContain("$300");
    expect(reviewExcerpt(change, reviewPattern("$200 (usd)."))).toContain("$200");
    expect(reviewPattern(".*")?.test(change.leftText)).toBe(false);
    expect(reviewPattern("  ")).toBeNull();
  });
});

describe("ChangeReview", () => {
  it("links one index row to each visible change and renders document content as text", () => {
    const report = sampleReport();
    report.changes[2].rightText = "<script>untrusted</script>";
    report.redline[2].runs[0].text = report.changes[2].rightText;
    const markup = renderToStaticMarkup(createElement(ChangeReview, { report }));
    expect(markup).toContain('aria-label="Change index"');
    expect(markup.match(/aria-current="true"/g)).toHaveLength(1);
    expect(markup.match(/<article /g)).toHaveLength(3);
    for (const id of ["change-0", "change-1", "change-2"]) {
      expect(markup).toContain('aria-controls="' + id + '"');
      expect(markup).toContain('id="' + id + '"');
    }
    expect(markup).not.toContain("Kept paragraph");
    expect(markup).not.toContain("<script>");
    expect(markup.match(/&lt;script&gt;untrusted/g)).toHaveLength(2);
    expect(markup).not.toMatch(/accept|reject|#-1/i);
  });

  it("explains format-only changes and an unchanged comparison", () => {
    const report = sampleReport();
    report.changes[1].rightText = report.changes[1].leftText;
    const render = () => renderToStaticMarkup(createElement(ChangeReview, { report }));
    expect(render()).toContain("Formatting or document structure changed");
    report.changes = [report.changes[0]];
    expect(render()).toContain("No changes found");
    expect(render()).not.toContain("<article ");
  });
});
