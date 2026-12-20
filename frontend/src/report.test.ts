import { describe, expect, it } from "vitest";
import {
  escapeHtml,
  formatPercent,
  isSupportedDocument,
  unsupportedMessage,
  validateReport,
  visibleChanges,
  type Report,
} from "./report";

const sampleReport = (): Report => ({
  left: { path: "original.docx", format: "docx", blocks: 6 },
  right: { path: "modified.docx", format: "docx", blocks: 8 },
  engine: "structural",
  differ: true,
  stats: { kept: 1, inserted: 2, deleted: 0, modified: 5, leftBlocks: 6, rightBlocks: 8, similarity: 1 },
  changes: [
    { kind: "keep", leftIndex: 0, rightIndex: 0, similarity: 0, leftKind: "paragraph", rightKind: "paragraph", leftText: "Title", rightText: "Title" },
    { kind: "modify", leftIndex: 1, rightIndex: 1, similarity: 0.94, leftKind: "paragraph", rightKind: "paragraph", leftText: "January", rightText: "February" },
    { kind: "insert", leftIndex: -1, rightIndex: 3, similarity: 0, leftKind: "", rightKind: "paragraph", leftText: "", rightText: "New clause" },
    { kind: "delete", leftIndex: 3, rightIndex: -1, similarity: 0, leftKind: "paragraph", rightKind: "", leftText: "Old clause", rightText: "" },
  ],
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
  it("accepts a well-formed report", () => {
    expect(validateReport(sampleReport())).toEqual(sampleReport());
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
  it("hides kept blocks by default and shows them on request", () => {
    const report = sampleReport();
    expect(visibleChanges(report, false).map((c) => c.kind)).toEqual(["modify", "insert", "delete"]);
    expect(visibleChanges(report, true)).toHaveLength(4);
  });
});
