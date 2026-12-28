import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { DocumentParagraph, RevisionText } from "./RevisionText";
import { reviewPattern, type RedlineParagraph, type RevisionRun } from "./report";

const paragraph = (runs: RevisionRun[]): RedlineParagraph => ({
  leftIndex: 0, rightIndex: 0, style: "", styleChange: "", break: "", runs,
});

const correction = paragraph([
  { kind: "keep", text: "A sep" },
  { kind: "delete", text: "e" },
  { kind: "insert", text: "a" },
  { kind: "keep", text: "rate fee." },
]);

describe("Word revision spans", () => {
  it("marks only the corrected letter in each reading and preserves the combined order", () => {
    const render = (view: "original" | "revised" | "redline") => renderToStaticMarkup(
      <RevisionText paragraph={correction} view={view} pattern={null} />,
    );
    expect(render("original")).toBe("A sep<del>e</del>rate fee.");
    expect(render("revised")).toBe("A sep<ins>a</ins>rate fee.");
    expect(render("redline")).toBe("A sep<del>e</del><ins>a</ins>rate fee.");
  });

  it("finds whole phrases across a revision while keeping inserted and deleted text distinct", () => {
    const render = (term: string) => renderToStaticMarkup(
      <RevisionText paragraph={correction} view="redline" pattern={reviewPattern(term)} />,
    );
    expect(render("separate fee")).toBe("A <mark>sep</mark><del>e</del><ins><mark>a</mark></ins><mark>rate fee</mark>.");
    expect(render("seperate fee")).toContain("<del><mark>e</mark></del><ins>a</ins>");
    expect(render("fee")).toContain("<mark>fee</mark>.");
    expect(render("fee").match(/<mark>/g)).toHaveLength(1);
  });

  it("keeps formatting, whitespace and literal document text in the continuous view", () => {
    const p = paragraph([{ kind: "insert", text: "  <script>& €", bold: true }]);
    p.styleChange = "Normal → Title";
    p.break = "insert";
    const markup = renderToStaticMarkup(
      <DocumentParagraph paragraph={p} index={4} pattern={null} current={false} />,
    );
    expect(markup).toContain('id="paragraph-4"');
    expect(markup).toContain("Normal → Title");
    expect(markup).toContain("<ins><strong>  &lt;script&gt;&amp; €</strong></ins>");
    expect(markup).toContain("Inserted paragraph break");
    expect(markup).not.toContain("<script>");
  });

  it("renders actual cells in every reading, with blank cells and separate paragraphs", () => {
    const p = paragraph([
      {kind:"keep", text:"Fee", bold:true},
      {kind:"keep", text:"\t", separator:"cell"},
      {kind:"delete", text:"ten"},
      {kind:"insert", text:"five"},
      {kind:"keep", text:" days"},
      {kind:"keep", text:"\n", separator:"row"},
      {kind:"keep", text:"\t", separator:"cell"},
      {kind:"keep", text:"<script>\t"},
      {kind:"keep", text:"\n", separator:"paragraph"},
      {kind:"keep", text:"due"},
    ]);
    p.table = true;
    const render = (view: "original" | "revised" | "redline") => renderToStaticMarkup(
      <RevisionText paragraph={p} view={view} pattern={reviewPattern("five days")} />,
    );
    const markup = render("redline");
    expect(markup.match(/<tr>/g)).toHaveLength(2);
    expect(markup.match(/<td /g)).toHaveLength(4);
    expect(markup).toContain('<td dir="auto"></td>');
    expect(markup).toContain("<del>ten</del><ins><mark>five</mark></ins><mark> days</mark>");
    expect(markup).toContain("&lt;script&gt;\t<br/>due");
    expect(render("original")).not.toContain("<ins>");
    expect(render("revised")).not.toContain("<del>");
    const document = renderToStaticMarkup(<DocumentParagraph paragraph={p} index={1} current pattern={null} />);
    expect(document).toContain('<table aria-label="Document table">');
    expect(document).not.toContain("<p ");
  });

  it("leaves unchanged context readable and unmarked", () => {
    const p = paragraph([{ kind: "keep", text: "Agreement", italic: true }]);
    const markup = renderToStaticMarkup(
      <DocumentParagraph paragraph={p} index={0} pattern={null} current={false} />,
    );
    expect(markup).toContain("<em>Agreement</em>");
    expect(markup).not.toMatch(/<ins|<del|edited/);
  });
});

describe("structural revisions in Word tables", () => {
  it("shows inserted and deleted rows only in the right reading, including empty rows", () => {
    const p = paragraph([
      { kind: "delete", text: "Old" },
      { kind: "keep", separator: "row", text: "" },
      { kind: "insert", text: "New" },
      { kind: "insert", separator: "row", text: "\n" },
      { kind: "keep", separator: "row", text: "\n" },
      { kind: "keep", text: "Terms" },
    ]);
    p.table = true;
    p.rowKinds = ["delete", "insert", "insert", "keep"];
    const render = (view: "original" | "revised" | "redline") => renderToStaticMarkup(
      <RevisionText paragraph={p} view={view} pattern={reviewPattern("New")} />,
    );
    expect(render("original").match(/<tr[ >]/g)).toHaveLength(2);
    expect(render("original")).not.toContain("Inserted row");
    expect(render("revised").match(/<tr[ >]/g)).toHaveLength(3);
    expect(render("revised")).not.toContain("Deleted row");
    expect(render("redline").match(/<tr[ >]/g)).toHaveLength(4);
    expect(render("redline")).toContain("<ins><mark>New</mark></ins>");
  });

  it("renders nested rows, merges and search highlights inside their own cell", () => {
    const p = paragraph([
      { kind: "keep", text: "Rates" },
      { kind: "keep", separator: "paragraph", text: "\n" },
      { kind: "keep", separator: "tableStart", text: "", grid: {
        rowKinds: ["modify", "insert"],
        merges: [{ row: 0, column: 0, columnSpan: 2, rowSpan: 0 }],
      } },
      { kind: "delete", text: "ten" },
      { kind: "insert", text: "five" },
      { kind: "keep", text: " days" },
      { kind: "insert", separator: "row", text: "\n" },
      { kind: "insert", text: "Tax" },
      { kind: "insert", separator: "cell", text: "\t" },
      { kind: "insert", text: "1" },
      { kind: "keep", separator: "tableEnd", text: "" },
      { kind: "keep", separator: "paragraph", text: "\n" },
      { kind: "keep", text: "After" },
      { kind: "keep", separator: "cell", text: "\t" },
      { kind: "keep", text: "Outer cell" },
    ]);
    p.table = true;
    p.rowKinds = ["modify"];
    const render = (view: "original" | "revised" | "redline") => renderToStaticMarkup(
      <RevisionText paragraph={p} view={view} pattern={reviewPattern("five days")} />,
    );
    const html = render("redline");
    expect(html).toContain('Rates<div class="doc-table"><table aria-label="Nested table">');
    expect(html).toContain('</table></div>After</td><td dir="auto">Outer cell</td>');
    expect(html.match(/<tr[ >]/g)).toHaveLength(3);
    expect(html.toLowerCase()).toContain('colspan="2"');
    expect(html).toContain("<del>ten</del><ins><mark>five</mark></ins><mark> days</mark>");
    expect(render("original")).not.toContain("Tax");
    expect(render("revised")).toContain("Tax");
    expect(render("revised")).not.toContain("<del>");
  });

  it("keeps neighboring paragraphs separate when a nested table is hidden", () => {
    const p = paragraph([
      { kind: "keep", text: "Before" },
      { kind: "insert", separator: "paragraph", text: "\n" },
      { kind: "insert", separator: "tableStart", text: "", grid: { rowKinds: ["insert"] } },
      { kind: "insert", text: "Added" },
      { kind: "insert", separator: "tableEnd", text: "" },
      { kind: "keep", separator: "paragraph", text: "\n" },
      { kind: "keep", text: "After" },
    ]);
    p.table = true;
    const old = renderToStaticMarkup(<RevisionText paragraph={p} view="original" pattern={null} />);
    expect(old).toContain("Before<br/>After");
    expect(old).not.toContain("Nested table");
    const next = renderToStaticMarkup(<RevisionText paragraph={p} view="revised" pattern={null} />);
    expect(next).toContain("Nested table");
    expect(next).not.toContain("<br");
  });

  it("keeps merged rectangles without emitting placeholder cells", () => {
    const p = paragraph([
      { kind: "keep", text: "Fee" },
      { kind: "keep", separator: "row", text: "\n" },
    ]);
    p.table = true;
    p.merges = [
      { row: 0, column: 0, columnSpan: 2, rowSpan: 2 },
      { row: 1, column: 0, columnSpan: 2, rowSpan: -1 },
    ];
    const html = renderToStaticMarkup(<RevisionText paragraph={p} view="redline" pattern={null} />);
    expect(html.match(/<td /g)).toHaveLength(1);
    expect(html.toLowerCase()).toContain('colspan="2" rowspan="2"');
  });
});
