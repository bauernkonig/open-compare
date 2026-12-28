// GUI-side view of the comparison report produced by internal/service.
//
// The desktop binding adds a preview ID and export status to the shared
// comparison data. A CLI report alone cannot authorize desktop export.
//
// Document text is always rendered as JSX text nodes (React escapes
// it); nothing in the UI uses dangerouslySetInnerHTML. escapeHtml is
// the tested escaper for any future string-built HTML export.

export interface DocumentInfo {
  path: string;
  format: string;
  blocks: number;
}

export interface Stats {
  kept: number;
  inserted: number;
  deleted: number;
  modified: number;
  moves?: number;
  leftBlocks: number;
  rightBlocks: number;
  similarity: number;
}

export type ChangeKind = "keep" | "insert" | "delete" | "modify";

export interface RevisionRun {
  kind: "keep" | "insert" | "delete";
  moveId?: number;
  text: string;
  separator?: "cell" | "row" | "paragraph" | "tableStart" | "tableEnd";
  grid?: PreviewGrid;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
  font?: string;
  size?: number;
  color?: string;
}

interface CellMerge {
  row: number;
  column: number;
  columnSpan: number;
  rowSpan: number;
}

export interface PreviewGrid {
  merges?: CellMerge[];
  rowKinds?: ChangeKind[];
}

export interface RedlineParagraph extends PreviewGrid {
  layout?: ParagraphLayout;
  table?: boolean;
  leftIndex: number;
  rightIndex: number;
  style: string;
  styleChange: string;
  break: "" | "insert" | "delete";
  runs: RevisionRun[];
}

interface ParagraphLayout {
  align?: "left" | "right" | "center" | "start" | "end" | "justify";
  left?: number;
  right?: number;
  firstLine?: number;
  before?: number;
  after?: number;
}

export interface Change {
  paragraph: number; // Resolved from the two block indexes during validation.
  kind: ChangeKind;
  // A single block can contain both a move and ordinary edits.
  moveIds?: number[];
  moveOnly?: boolean;
  leftIndex: number;
  rightIndex: number;
  similarity: number;
  leftKind: string;
  rightKind: string;
  leftText: string;
  rightText: string;
}

export interface Report {
  previewId: string;
  redlineError: string;
  left: DocumentInfo;
  right: DocumentInfo;
  engine: string;
  differ: boolean;
  stats: Stats;
  changes: Change[];
  redline: RedlineParagraph[];
}

const CHANGE_KINDS: readonly ChangeKind[] = ["keep", "insert", "delete", "modify"];

/** Supported inputs for the GUI: .docx and .pdf only (case-insensitive). */
export function isSupportedDocument(path: string): boolean {
  const lower = path.toLowerCase();
  return lower.endsWith(".docx") || lower.endsWith(".pdf");
}

export function unsupportedMessage(path: string): string {
  return `Unsupported file type: "${path}". Only .docx and .pdf files can be compared.`;
}

/** Escape text for safe insertion into HTML markup. */
export function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

/** Format a 0..1 fraction as a percentage, e.g. 0.94 -> "94%" (0dp) or "94.0%" (1dp). */
export function formatPercent(fraction: number, decimals = 0): string {
  return `${(fraction * 100).toFixed(decimals)}%`;
}

export type ReviewFilter = "all" | "move" | Exclude<ChangeKind, "keep">;

/** Match literal wording. The capture keeps the original spelling when highlighting. */
export function reviewPattern(search: string): RegExp | null {
  const literal = search.trim().replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return literal ? new RegExp("(" + literal + ")", "iu") : null;
}

/** Filter the view without changing the ordered operations used for export. */
export function visibleChanges(report: Report, showKeeps: boolean, kind: ReviewFilter = "all", pattern: RegExp | null = null): Change[] {
  return report.changes.filter((c) => {
    if (c.kind === "keep" && !showKeeps) return false;
    if (kind === "move" && !c.moveIds?.length) return false;
    if (kind !== "all" && kind !== "move" && (c.moveOnly || c.kind !== kind)) return false;
    return !pattern || pattern.test(c.leftText) || pattern.test(c.rightText);
  });
}

/** Put a search hit or the first differing word near the start of a short table cell. */
export function reviewExcerpt(change: Change, pattern: RegExp | null): string {
  const { leftText, rightText } = change;
  let text = rightText || leftText;
  let at = 0;
  if (pattern) {
    if (!pattern.test(text)) text = leftText;
    at = text.search(pattern);
  } else if (change.kind === "modify" && leftText !== rightText) {
    while (leftText[at] === rightText[at]) at++;
    if (at === rightText.length) text = leftText;
  }
  if (!text.trim()) return "Empty block";
  const start = Math.max(0, at - 14);
  const snippet = text.slice(start, start + 100);
  return start ? "…" + snippet.replace(/^\S{1,12}\s/, "") : snippet;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function requireString(obj: Record<string, unknown>, key: string, where: string): string {
  const value = obj[key];
  if (typeof value !== "string") {
    throw new Error(`Invalid report returned by backend: ${where}.${key} must be a string`);
  }
  return value;
}

function requireNumber(obj: Record<string, unknown>, key: string, where: string): number {
  const value = obj[key];
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new Error(`Invalid report returned by backend: ${where}.${key} must be a number`);
  }
  return value;
}

function validateDocumentInfo(raw: unknown, where: string): DocumentInfo {
  if (!isRecord(raw)) {
    throw new Error(`Invalid report returned by backend: ${where} must be an object`);
  }
  return {
    path: requireString(raw, "path", where),
    format: requireString(raw, "format", where),
    blocks: requireNumber(raw, "blocks", where),
  };
}

function validateStats(raw: unknown): Stats {
  if (!isRecord(raw)) {
    throw new Error("Invalid report returned by backend: stats must be an object");
  }
  return {
    kept: requireNumber(raw, "kept", "stats"),
    inserted: requireNumber(raw, "inserted", "stats"),
    deleted: requireNumber(raw, "deleted", "stats"),
    modified: requireNumber(raw, "modified", "stats"),
    moves: raw.moves === undefined ? undefined : requireNumber(raw, "moves", "stats"),
    leftBlocks: requireNumber(raw, "leftBlocks", "stats"),
    rightBlocks: requireNumber(raw, "rightBlocks", "stats"),
    similarity: requireNumber(raw, "similarity", "stats"),
  };
}

export function projectText(runs: RevisionRun[], side: "original" | "revised") {
  const skip = side === "original" ? "insert" : "delete";
  return runs.filter(r => r.kind !== skip).map(r => r.text).join("");
}

function validateGrid(raw: Record<string, unknown>, where: string): PreviewGrid {
  const rowKinds = raw.rowKinds;
  if (rowKinds !== undefined && (!Array.isArray(rowKinds) || rowKinds.some(k => !CHANGE_KINDS.includes(k)))) {
    throw new Error("Invalid table rows in " + where);
  }
  let merges: CellMerge[] | undefined;
  if (raw.merges !== undefined) {
    if (!Array.isArray(raw.merges)) throw new Error("Invalid cell merges in " + where);
    merges = raw.merges.map((m: unknown) => {
      if (!isRecord(m)) throw new Error("Invalid cell merge in " + where);
      const row = requireNumber(m, "row", where), column = requireNumber(m, "column", where);
      const columnSpan = requireNumber(m, "columnSpan", where), rowSpan = requireNumber(m, "rowSpan", where);
      if (![row, column, columnSpan, rowSpan].every(Number.isSafeInteger) ||
          row < 0 || column < 0 || columnSpan < 0 || columnSpan > 1000 || rowSpan < -1) {
        throw new Error("Invalid cell span in " + where);
      }
      return { row, column, columnSpan, rowSpan };
    });
  }
  return { rowKinds, merges };
}

function validateParagraph(raw: unknown, index: number): RedlineParagraph {
  const where = "redline[" + index + "]";
  if (!isRecord(raw) || !Array.isArray(raw.runs)) throw new Error("Invalid runs in " + where);
  const boundary = raw.break;
  if (boundary !== "" && boundary !== "delete" && boundary !== "insert") {
    throw new Error("Invalid paragraph break in " + where);
  }
  if (raw.table !== undefined && typeof raw.table !== "boolean") {
    throw new Error("Invalid table flag in " + where);
  }
  if (!raw.table && (raw.rowKinds !== undefined || raw.merges !== undefined)) {
    throw new Error("Unexpected table data in " + where);
  }
  const grid = validateGrid(raw, where);
  let layout: ParagraphLayout | undefined;
  if (raw.layout !== undefined) {
    if (!isRecord(raw.layout)) throw new Error("Invalid paragraph layout in " + where);
    layout = {};
    const align = raw.layout.align;
    if (align === "center" || align === "justify" || align === "left" || align === "right" || align === "start" || align === "end") {
      layout.align = align;
    }
    for (const name of ["left", "right", "firstLine", "before", "after"] as const) {
      if (raw.layout[name] !== undefined) layout[name] = requireNumber(raw.layout, name, where);
    }
  }
  // A row boundary belongs only to the innermost open table.
  const stack = [{ grid, rows: 1 }];
  function closeGrid() {
    const frame = stack.pop()!;
    if (frame.grid.rowKinds && frame.rows !== frame.grid.rowKinds.length) {
      throw new Error("Invalid table rows in " + where);
    }
  }
  const runs = raw.runs.map((r: unknown): RevisionRun => {
    if (!isRecord(r) || (r.kind !== "keep" && r.kind !== "insert" && r.kind !== "delete")) {
      throw new Error("Invalid revision kind in " + where);
    }
    const run: RevisionRun = { kind: r.kind, text: requireString(r, "text", where) };
    if (typeof r.font === "string" && /^[\p{L}\p{M}\p{N} ._-]+$/u.test(r.font)) run.font = r.font;
    if (typeof r.color === "string" && /^[a-f\d]{6}$/i.test(r.color)) run.color = r.color;
    if (typeof r.size === "number" && r.size > 0 && r.size <= 200) run.size = r.size;
    if (r.moveId !== undefined) {
      const id = requireNumber(r, "moveId", where);
      if (!Number.isSafeInteger(id) || id <= 0 || r.kind === "keep" || r.separator !== undefined) {
        throw new Error("Invalid move in " + where);
      }
      run.moveId = id;
    }
    if (r.grid !== undefined && r.separator !== "tableStart") {
      throw new Error("Unexpected nested table data in " + where);
    }
    if (r.separator !== undefined) {
      const separator = r.separator;
      const frame = stack[stack.length - 1];
      const invalid = () => new Error("Invalid table separator in " + where);
      if (!raw.table || typeof separator !== "string") throw invalid();
      switch (separator) {
        case "tableStart":
          if (run.text !== "" || !isRecord(r.grid) || !Array.isArray(r.grid.rowKinds)) throw invalid();
          run.grid = validateGrid(r.grid, where);
          stack.push({ grid: run.grid, rows: 1 });
          break;
        case "tableEnd":
          if (run.text !== "" || stack.length === 1) throw invalid();
          closeGrid();
          break;
        case "row":
          if (run.text !== "\n" && !(frame.grid.rowKinds && run.text === "")) throw invalid();
          frame.rows++;
          break;
        case "paragraph":
          if (run.text === "" && frame.grid.rowKinds) break;
          if (run.text !== "\n") throw invalid();
          break;
        case "cell":
          if (run.text !== "\t") throw invalid();
          break;
        default:
          throw invalid();
      }
      run.separator = separator;
    }
    for (const key of ["bold", "italic", "underline", "strike"] as const) {
      if (r[key] === undefined) continue;
      if (typeof r[key] !== "boolean") throw new Error("Invalid formatting in " + where);
      run[key] = r[key];
    }
    return run;
  });
  if (stack.length !== 1) throw new Error("Unclosed nested table in " + where);
  closeGrid();
  return {
    table: raw.table,
    layout,
    ...grid,
    leftIndex: requireNumber(raw, "leftIndex", where),
    rightIndex: requireNumber(raw, "rightIndex", where),
    style: requireString(raw, "style", where),
    styleChange: requireString(raw, "styleChange", where),
    break: boundary,
    runs,
  };
}

function validateChange(raw: unknown, index: number, redline: RedlineParagraph[],
                        left: Map<number, number>, right: Map<number, number>): Change {
  const where = `changes[${index}]`;
  if (!isRecord(raw)) {
    throw new Error(`Invalid report returned by backend: ${where} must be an object`);
  }
  const kind = requireString(raw, "kind", where);
  if (!(CHANGE_KINDS as readonly string[]).includes(kind)) {
    throw new Error(`Invalid report returned by backend: ${where}.kind is unknown: "${kind}"`);
  }
  const leftIndex = requireNumber(raw, "leftIndex", where);
  const rightIndex = requireNumber(raw, "rightIndex", where);
  const leftText = requireString(raw, "leftText", where);
  const rightText = requireString(raw, "rightText", where);
  const paragraph = leftIndex >= 0 ? left.get(leftIndex) : right.get(rightIndex);
  if (paragraph === undefined || (rightIndex >= 0 && right.get(rightIndex) !== paragraph)) {
    throw new Error("Invalid redline mapping for " + where);
  }
  const { runs } = redline[paragraph];
  // Text-only matches may intentionally ignore case or whitespace on
  // the right. A kept Word paragraph uses the original document's text.
  if ((leftIndex >= 0 && projectText(runs, "original") !== leftText) ||
      (rightIndex >= 0 && kind !== "keep" && projectText(runs, "revised") !== rightText)) {
    throw new Error("Redline text differs from " + where);
  }
  const change: Change = {
    paragraph, kind: kind as ChangeKind, leftIndex, rightIndex, leftText, rightText,
    similarity: requireNumber(raw, "similarity", where),
    leftKind: requireString(raw, "leftKind", where),
    rightKind: requireString(raw, "rightKind", where),
  };
  // A trailing replacement can put two separate changes in one paragraph.
  const ids = new Set<number>();
  let otherEdits = !!redline[paragraph].styleChange;
  for (const run of runs) {
    if (run.kind === "keep" || (kind !== "modify" && run.kind !== kind)) continue;
    if (run.moveId) ids.add(run.moveId);
    else if (run.text.trim()) otherEdits = true;
  }
  if (ids.size) {
    change.moveIds = [...ids];
    change.moveOnly = !otherEdits;
  }
  return change;
}

/** Validate a raw backend payload into a Report, or throw a clear error. */
export function validateReport(raw: unknown): Report {
  if (!isRecord(raw)) {
    throw new Error("Invalid report returned by backend: expected an object");
  }
  if (typeof raw.differ !== "boolean") {
    throw new Error("Invalid report returned by backend: differ must be a boolean");
  }
  if (!Array.isArray(raw.changes)) {
    throw new Error("Invalid report returned by backend: changes must be an array");
  }
  const previewId = requireString(raw, "previewId", "report");
  if (!previewId.trim()) throw new Error("Invalid report returned by backend: missing previewId");
  if (!Array.isArray(raw.redline)) throw new Error("Invalid report returned by backend: missing redline");
  const redline = raw.redline.map(validateParagraph);
  const stats = validateStats(raw.stats);
  const sources = new Set<number>(), destinations = new Set<number>();
  // Word sometimes shares the last paragraph between two report rows.
  const left = new Map<number, number>();
  const right = new Map<number, number>();
  redline.forEach((p, i) => {
    if (p.leftIndex >= 0) left.set(p.leftIndex, i);
    if (p.rightIndex >= 0) right.set(p.rightIndex, i);
    for (const run of p.runs) {
      if (run.moveId) (run.kind === "delete" ? sources : destinations).add(run.moveId);
    }
  });
  if (sources.size !== (stats.moves ?? 0) || destinations.size !== sources.size ||
      [...sources].some(id => !destinations.has(id))) {
    throw new Error("Invalid move pairing in redline");
  }
  return {
    previewId,
    redline,
    redlineError: requireString(raw, "redlineError", "report"),
    left: validateDocumentInfo(raw.left, "left"),
    right: validateDocumentInfo(raw.right, "right"),
    engine: requireString(raw, "engine", "report"),
    differ: raw.differ,
    stats,
    changes: raw.changes.map((c, i) => validateChange(c, i, redline, left, right)),
  };
}
