import { memo, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import {
  formatPercent,
  reviewExcerpt,
  reviewPattern,
  visibleChanges,
  type Change,
  type Report,
  type RedlineParagraph,
  type ReviewFilter,
} from "./report";
import { DocumentParagraph, RevisionText, paragraphLayout } from "./RevisionText";
import "./ChangeReview.css";

const labels = { modify: "Modified", insert: "Inserted", delete: "Deleted", keep: "Kept", move: "Moved" };

function badge(change: Change) {
  const kind = change.moveOnly ? "move" : change.kind;
  return <span className={"badge " + kind}>{labels[kind]}</span>;
}

function blockNumbers({ leftIndex, rightIndex }: Change) {
  if (leftIndex < 0) return "#" + rightIndex;
  if (rightIndex < 0 || leftIndex === rightIndex) return "#" + leftIndex;
  return "#" + leftIndex + " → #" + rightIndex;
}

function location(change: Change) {
  return (change.leftKind || change.rightKind) + " " + blockNumbers(change);
}

function Text({ text, pattern }: { text: string; pattern: RegExp | null }) {
  if (!text) return <em>Empty block</em>;
  if (!pattern) return <>{text}</>;
  return <>{text.split(pattern).map((part, i) => i % 2 ? <mark key={i}>{part}</mark> : part)}</>;
}

type ChangeTextProps = { change: Change; pattern: RegExp | null };

// Scrolling changes the active row frequently. Reuse the text and search
// matches for all the other rows.
const Excerpt = memo(function Excerpt({ change, pattern }: ChangeTextProps) {
  return <span><Text text={reviewExcerpt(change, pattern)} pattern={pattern} /></span>;
});

const ChangeCard = memo(function ChangeCard({ change, pattern, paragraph }: ChangeTextProps & { paragraph: RedlineParagraph }) {
  const { kind, leftText, rightText } = change;
  const Content = paragraph.table ? "div" : "p";
  const layout = paragraphLayout(paragraph);
  return (
    <>
      <header>
        {badge(change)}
        <span className="location">{location(change)}</span>
        {change.moveIds?.map(id => <span className="move-ref" key={id}>Move {id}</span>)}
        {kind === "modify" && !change.moveOnly && <span className="overlap">{formatPercent(change.similarity)} word overlap</span>}
      </header>
      {paragraph.styleChange && <p className="same-text">Paragraph style · {paragraph.styleChange}</p>}
      {kind === "modify" && leftText === rightText && !paragraph.styleChange && (
        <p className="same-text">The text is identical. Formatting or document structure changed.</p>
      )}
      {kind === "keep" ? (
        <Content className="side" style={layout}><RevisionText paragraph={paragraph} view="original" pattern={pattern} /></Content>
      ) : (
        <>
          {kind !== "insert" && (
            <div className="side old">
              <span className="side-label">Original</span>
              <Content style={layout}><RevisionText paragraph={paragraph} view="original" pattern={pattern} /></Content>
            </div>
          )}
          {kind !== "delete" && (
            <div className="side new">
              <span className="side-label">Revised</span>
              <Content style={layout}><RevisionText paragraph={paragraph} view="revised" pattern={pattern} /></Content>
            </div>
          )}
        </>
      )}
    </>
  );
});

export default function ChangeReview({ report }: { report: Report }) {
  const [redline, setRedline] = useState(false);
  const [showTable, setShowTable] = useState(true);
  const [showKeeps, setShowKeeps] = useState(false);
  const [filter, setFilter] = useState<ReviewFilter>("all");
  const [search, setSearch] = useState("");
  const pattern = useMemo(() => reviewPattern(search), [search]);
  const rows = useMemo(() => {
    // The document always includes unchanged context. Filters and search
    // narrow its index and jump targets without cutting text out of the page.
    const items = visibleChanges(report, redline ? !!pattern : showKeeps, filter, pattern);
    return redline ? items.sort((a, b) => a.paragraph - b.paragraph) : items;
  }, [report, showKeeps, filter, pattern, redline]);
  const byParagraph = useMemo(() => new Map(rows.map(c => [c.paragraph, c])), [rows]);
  const hasDocument = redline && report.redline.length > 0;
  const [selected, setSelected] = useState<Change | undefined>();
  const active = Math.max(0, selected ? rows.indexOf(selected) : 0);
  const details = useRef<HTMLDivElement>(null);
  const table = useRef<HTMLTableElement>(null);
  const jumpTop = useRef<number | null>(null);

  function blockAt(pane: HTMLDivElement, index: number) {
    return (redline
      ? pane.firstElementChild?.children[rows[index]?.paragraph]
      : pane.children[index]) as HTMLElement | undefined;
  }

  function alignCard(index: number) {
    const pane = details.current;
    if (!pane) return;
    const card = blockAt(pane, index);
    if (!card) return;
    const context = redline ? Math.min(100, pane.clientHeight / 4) : (pane.children[0] as HTMLElement).offsetTop;
    pane.scrollTop = Math.max(0, card.offsetTop - context);
    // The last few cards may share a clamped scroll position. Keep the
    // explicit selection until the reader actually scrolls away from it.
    jumpTop.current = pane.scrollTop;
  }

  function jump(index: number, focusRow = false) {
    if (!rows[index]) return;
    setSelected(rows[index]);
    alignCard(index);
    if (focusRow) table.current?.tBodies[0].rows[index]?.querySelector("button")?.focus({ preventScroll: true });
  }

  useLayoutEffect(() => {
    // Keep the same operation across filtering and layout changes, even
    // when showing unchanged blocks changes its ordinal in the list.
    const index = Math.max(0, selected ? rows.indexOf(selected) : 0);
    setSelected(rows[index]);
    alignCard(index);
  }, [rows, showTable]);

  useLayoutEffect(() => {
    const grid = table.current;
    const pane = grid?.parentElement;
    const row = grid?.tBodies[0].rows[active];
    if (!pane || !row) return;
    const top = row.offsetTop - (grid.tHead?.offsetHeight ?? 0);
    const bottom = row.offsetTop + row.offsetHeight;
    if (top < pane.scrollTop) pane.scrollTop = top;
    else if (bottom > pane.scrollTop + pane.clientHeight) pane.scrollTop = bottom - pane.clientHeight;
  }, [rows, active, showTable]);

  function followReading() {
    const pane = details.current;
    if (!pane || pane.scrollTop === jumpTop.current || !rows.length) return;
    jumpTop.current = null;
    // Locate the leading card without scanning every item on each scroll.
    let low = 0;
    let high = rows.length - 1;
    if (pane.scrollTop + pane.clientHeight >= pane.scrollHeight - 1) low = high;
    while (low < high) {
      const mid = Math.ceil((low + high) / 2);
      if ((blockAt(pane, mid)?.offsetTop ?? Infinity) <= pane.scrollTop + (redline ? 100 : 12)) low = mid;
      else high = mid - 1;
    }
    setSelected(rows[low]);
  }

  function navigate(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const targets: Record<string, number> = { ArrowUp: index - 1, ArrowDown: index + 1, Home: 0, End: rows.length - 1 };
    if (!(event.key in targets) || event.altKey || event.ctrlKey || event.metaKey) return;
    event.preventDefault();
    jump(targets[event.key], true);
  }

  function clearFilters() {
    setSearch("");
    setFilter("all");
    setShowKeeps(false);
  }

  return (
    <section className="review" aria-label="Change review">
      <div className="review-toolbar">
        <div className="view-switch" role="group" aria-label="Review view">
          <button type="button" aria-pressed={!redline} onClick={() => setRedline(false)}>Changes</button>
          <button type="button" aria-pressed={redline} onClick={() => setRedline(true)}>Redline</button>
        </div>
        <button type="button" className="toggle-table" aria-expanded={showTable && (!!rows.length || hasDocument)}
          disabled={!rows.length && !hasDocument} aria-controls={showTable && (rows.length || hasDocument) ? "change-index" : undefined} onClick={() => setShowTable(!showTable)}>
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
            <rect x="1.5" y="2" width="13" height="12" rx="2" fill="none" stroke="currentColor" strokeWidth="1.4" />
            <path d="M6 2v12" stroke="currentColor" strokeWidth="1.4" />
          </svg>
          {showTable ? "Hide table" : "Show table"}
        </button>
        <div className="search">
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.5">
            <circle cx="6.7" cy="6.7" r="4.8" /><path d="m10.4 10.4 4 4" />
          </svg>
          <input type="search" placeholder="Search both versions" aria-label="Search both versions"
            value={search} onChange={e => setSearch(e.target.value)} />
        </div>
        <select aria-label="Filter by change type" value={filter}
          onChange={e => {
            setFilter(e.target.value as ReviewFilter);
            setShowKeeps(false);
          }}>
          <option value="all">{(redline ? !!pattern : showKeeps) ? "All blocks" : "All changes"}</option>
          <option value="modify">Modified</option>
          <option value="move">Moved</option>
          <option value="insert">Inserted</option>
          <option value="delete">Deleted</option>
        </select>
        {!redline && <label className="kept-toggle">
          <input type="checkbox" checked={showKeeps} onChange={e => {
            setFilter("all");
            setShowKeeps(e.target.checked);
          }} />
          Show kept blocks
        </label>}
        <div className="stepper">
          <span role="status">{rows.length ? (active + 1) + " of " + rows.length : "0 results"}</span>
          <button type="button" aria-label="Previous change" title="Previous change" disabled={!active}
            onClick={() => jump(active - 1)}>
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="m3 10 5-5 5 5" /></svg>
          </button>
          <button type="button" aria-label="Next change" title="Next change" disabled={active + 1 >= rows.length}
            onClick={() => jump(active + 1)}>
            <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="m3 6 5 5 5-5" /></svg>
          </button>
        </div>
      </div>

      {redline && (
        <div className="redline-key">
          <span><del>Deleted</del> <ins>Inserted</ins> <del className="move">Moved from</del> <ins className="move">Moved to</ins></span>
          <span>{pattern || filter !== "all" ? "Filters apply to navigation. All paragraphs remain visible." : "Full document · Read-only"}</span>
        </div>
      )}
      {!rows.length && (
        <div className={hasDocument ? "empty-index" : "empty-review"}>
          {pattern || filter !== "all" ? (
            <><span>No matching results.</span> <button type="button" onClick={clearFilters}>Clear filters</button></>
          ) : <span>No changes found. The documents are equivalent under this engine.</span>}
        </div>
      )}
      {(rows.length > 0 || hasDocument) && (
        <div className={showTable ? "review-body with-table" : "review-body"}>
          {showTable && (
            <div className="change-index" id="change-index">
              <table ref={table} aria-label="Change index">
                <thead><tr><th scope="col">Change</th><th scope="col">Preview</th></tr></thead>
                <tbody>
                  {rows.map((change, i) => (
                    <tr key={change.leftIndex + "/" + change.rightIndex} className={active === i ? "current" : ""}
                      onClick={() => jump(i, true)}>
                      <th scope="row">
                        <button type="button" aria-current={active === i ? "true" : undefined}
                          aria-controls={redline ? "paragraph-" + change.paragraph : "change-" + i} tabIndex={active === i ? 0 : -1}
                          aria-label={labels[change.moveOnly ? "move" : change.kind] + " " + location(change)}
                          onKeyDown={e => navigate(e, i)}>
                          {badge(change)}
                          <span className="block-ref">{blockNumbers(change)}</span>
                          {change.moveIds && <span className="move-ref">Move {change.moveIds.join(", ")}</span>}
                        </button>
                      </th>
                      <td><Excerpt change={change} pattern={pattern} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <div className={redline ? "review-details document" : "review-details"} ref={details} onScroll={followReading}
            role="region" tabIndex={0} aria-label={redline ? "Document redline" : "Change details"}>
            {redline ? (
              <div className="paper">
                {report.redline.map((paragraph, i) => {
                  const change = byParagraph.get(i);
                  return <DocumentParagraph key={i} paragraph={paragraph} index={i} pattern={pattern}
                    current={rows[active]?.paragraph === i} onSelect={change && (() => setSelected(change))} />;
                })}
              </div>
            ) : rows.map((change, i) => (
              <article id={"change-" + i} key={change.leftIndex + "/" + change.rightIndex}
                className={active === i ? "change current" : "change"}
                onClick={() => setSelected(change)}>
                <ChangeCard change={change} pattern={pattern} paragraph={report.redline[change.paragraph]} />
              </article>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
