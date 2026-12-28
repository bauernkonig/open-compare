import { Fragment, memo, type CSSProperties, type ReactNode } from "react";
import { projectText, type PreviewGrid, type RedlineParagraph, type RevisionRun } from "./report";

type View = "original" | "revised" | "redline";
type Range = [number, number];

// Search each complete reading first. Matches can cross run boundaries,
// including the interior of a word with a one-letter correction.
function matches(runs: RevisionRun[], view: View, pattern: RegExp) {
  const hits = new Map<number, Range[]>();
  for (const side of ["original", "revised"] as const) {
    if (view !== "redline" && view !== side) continue;
    const skip = side === "original" ? "insert" : "delete";
    const text = projectText(runs, side);
    const search = new RegExp(pattern.source, pattern.flags + "g");
    let hit = search.exec(text);
    let offset = 0;
    for (let i = 0; i < runs.length && hit; i++) {
      if (runs[i].kind === skip) continue;
      const end = offset + runs[i].text.length;
      while (hit && hit.index < end) {
        const stop = hit.index + hit[0].length;
        const ranges = hits.get(i) ?? [];
        ranges.push([Math.max(0, hit.index - offset), Math.min(end, stop) - offset]);
        hits.set(i, ranges);
        if (stop > end) break;
        hit = search.exec(text);
      }
      offset = end;
    }
  }
  return hits;
}

function formatted(run: RevisionRun, ranges?: Range[]) {
  let content: ReactNode = run.text;
  if (ranges) {
    const parts: ReactNode[] = [];
    let from = 0;
    for (const [start, end] of ranges.sort((a, b) => a[0] - b[0])) {
      // A kept segment may match in both readings.
      if (end <= from) continue;
      if (start > from) parts.push(run.text.slice(from, start));
      parts.push(<mark key={end}>{run.text.slice(Math.max(start, from), end)}</mark>);
      from = end;
    }
    parts.push(run.text.slice(from));
    content = parts;
  }
  if (run.bold) content = <strong>{content}</strong>;
  if (run.italic) content = <em>{content}</em>;
  if (run.underline) content = <u>{content}</u>;
  if (run.strike) content = <s>{content}</s>;
  // Revision colors are temporary overlays. Word keeps the actual font
  // color for both readings, including the destination of a move.
  const color = run.kind === "keep" && run.color ? "#" + run.color : undefined;
  if (run.font || run.size || color) {
    content = <span style={{
      fontFamily: run.font ? `"${run.font}", serif` : undefined,
      fontSize: run.size ? run.size + "pt" : undefined,
      color,
    }}>{content}</span>;
  }
  return content;
}

export function paragraphLayout({ layout }: RedlineParagraph): CSSProperties | undefined {
  if (!layout) return;
  // Bound the preview to the reading pane. The DOCX retains exact values.
  const inset = (pt?: number) => pt && pt > 0 ? `min(${pt}pt, 35%)` : undefined;
  const space = (pt?: number) => pt && pt > 0 ? Math.min(pt, 120) + "pt" : undefined;
  return {
    textAlign: layout.align,
    marginInlineStart: inset(layout.left),
    marginInlineEnd: inset(layout.right),
    textIndent: layout.firstLine && layout.firstLine < 0
      ? `max(${Math.max(layout.firstLine, -(layout.left ?? 0))}pt, -35%)` : inset(layout.firstLine),
    marginTop: space(layout.before),
    marginBottom: space(layout.after),
  };
}

interface RevisionProps {
  paragraph: RedlineParagraph;
  view: View;
  pattern: RegExp | null;
}

export const RevisionText = memo(function RevisionText({ paragraph, view, pattern }: RevisionProps) {
  const { runs } = paragraph;
  const hits = pattern ? matches(runs, view, pattern) : null;
  const skip = view === "original" ? "insert" : view === "revised" ? "delete" : null;
  function renderRun(run: RevisionRun, i: number) {
    if (run.kind === skip) return null;
    const text = formatted(run, hits?.get(i));
    if (run.moveId) {
      const Tag = run.kind === "delete" ? "del" : "ins";
      const label = "Move " + run.moveId + (Tag === "del" ? " · Original position" : " · New position");
      return <Tag key={i} className="move" title={label} aria-description={label}>{text}</Tag>;
    }
    if (run.kind === "delete") return <del key={i}>{text}</del>;
    if (run.kind === "insert") return <ins key={i}>{text}</ins>;
    return <Fragment key={i}>{text}</Fragment>;
  }
  if (!paragraph.table) {
    if (view !== "redline" && runs.every(r => r.kind === skip)) return <em>Empty block</em>;
    return <>{runs.map(renderRun)}</>;
  }

  // Use a single cursor across all grids so search highlights keep the
  // original run indexes. Nested rows never split their enclosing cell.
  let cursor = 0;
  function renderGrid(grid: PreviewGrid, label: string, key: number): ReactNode {
    const rows: ReactNode[][][] = [[[]]];
    let afterTable = false;
    while (cursor < runs.length) {
      const i = cursor++;
      const run = runs[i];
      const row = rows[rows.length - 1];
      const cell = row[row.length - 1];
      if (run.separator === "tableEnd") break;
      if (run.separator === "tableStart" && run.grid) {
        const nested = renderGrid(run.grid, "Nested table", i);
        if (run.kind !== skip) {
          cell.push(nested);
          afterTable = true;
        }
      } else if (run.separator === "row") {
        rows.push([[]]);
        afterTable = false;
      } else if (run.separator === "cell") {
        row.push([]);
        afterTable = false;
      } else if (run.separator === "paragraph") {
        // A visible table supplies its own line breaks. Hiding a
        // revision must still leave surrounding paragraphs separate.
        if (run.kind === skip) continue;
        if (!afterTable && runs[cursor]?.separator !== "tableStart") cell.push(<br key={i} />);
        afterTable = false;
      } else {
        cell.push(renderRun(run, i));
      }
    }
    const merges = new Map(grid.merges?.map(m => [m.row + "/" + m.column, m]));
    return (
      <div key={key} className="doc-table">
        <table aria-label={label}>
          <tbody>
            {rows.map((row, i) => {
              const kind = grid.rowKinds?.[i];
              if (kind === skip) return null;
              const revision = kind === "insert" ? "Inserted row" : kind === "delete" ? "Deleted row" : "";
              return (
                <tr key={i} className={revision ? "row-" + kind : undefined} aria-label={revision || undefined}>
                  {row.map((cell, j) => {
                    const merge = merges.get(i + "/" + j);
                    if (merge?.rowSpan === -1) return null;
                    return (
                      <td key={j} dir="auto" colSpan={merge?.columnSpan || undefined} rowSpan={merge?.rowSpan || undefined}>
                        {revision && j === 0 && <span className="row-revision">{revision}</span>}
                        {cell}
                      </td>
                    );
                  })}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    );
  }
  const label = paragraph.leftIndex < 0 ? "Inserted table" : paragraph.rightIndex < 0 ? "Deleted table" : "Document table";
  return renderGrid(paragraph, label, -1);
});

function paragraphStyle(style: string) {
  if (/^title$/i.test(style)) return "doc-title";
  if (/^heading\s*1$/i.test(style)) return "doc-heading";
  if (/^heading\s*\d+$/i.test(style)) return "doc-subheading";
  return "";
}

export function DocumentParagraph({ paragraph, index, current, pattern, onSelect }: {
  paragraph: RedlineParagraph;
  index: number;
  current: boolean;
  pattern: RegExp | null;
  onSelect?: () => void;
}) {
  const Content = paragraph.table ? "div" : "p";
  const moved = paragraph.runs.some(r => r.moveId);
  const movedBreak = moved && (paragraph.leftIndex < 0 || paragraph.rightIndex < 0);
  const changed = paragraph.leftIndex < 0 || paragraph.rightIndex < 0 || paragraph.break || paragraph.styleChange || paragraph.runs.some(r => r.kind !== "keep");
  return (
    <div id={"paragraph-" + index} className={"doc-block" + (changed ? " edited" : "") + (moved ? " moved" : "") + (current ? " current" : "")}
      onClick={onSelect}>
      {paragraph.styleChange && <div className="style-note">Paragraph style · {paragraph.styleChange}</div>}
      <Content className={paragraphStyle(paragraph.style)} style={paragraphLayout(paragraph)} dir="auto">
        <RevisionText paragraph={paragraph} view="redline" pattern={pattern} />
        {paragraph.break === "delete" && <del className={movedBreak ? "break move" : "break"} title="Deleted paragraph break">¶</del>}
        {paragraph.break === "insert" && <ins className={movedBreak ? "break move" : "break"} title="Inserted paragraph break">¶</ins>}
        {!paragraph.table && !paragraph.runs.length && !paragraph.break && <br />}
      </Content>
    </div>
  );
}
