// GUI-side view of the comparison report produced by internal/service.
//
// Phase 2 is not merged, so the backend has no JSON report yet: the
// Wails binding returns service.Report and this module is the single
// seam between that payload and the UI. When a Phase 2 JSON report
// lands, swapping the payload source means changing validateReport /
// the API call — ReportView keeps consuming the same `Report` shape.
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
  leftBlocks: number;
  rightBlocks: number;
  similarity: number;
}

export type ChangeKind = "keep" | "insert" | "delete" | "modify";

export interface Change {
  kind: ChangeKind;
  leftIndex: number;
  rightIndex: number;
  similarity: number;
  leftKind: string;
  rightKind: string;
  leftText: string;
  rightText: string;
}

export interface Report {
  left: DocumentInfo;
  right: DocumentInfo;
  engine: string;
  differ: boolean;
  stats: Stats;
  changes: Change[];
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

/** Changes to display: kept blocks are hidden unless showKeeps is set. */
export function visibleChanges(report: Report, showKeeps: boolean): Change[] {
  return showKeeps ? report.changes : report.changes.filter((c) => c.kind !== "keep");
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
    leftBlocks: requireNumber(raw, "leftBlocks", "stats"),
    rightBlocks: requireNumber(raw, "rightBlocks", "stats"),
    similarity: requireNumber(raw, "similarity", "stats"),
  };
}

function validateChange(raw: unknown, index: number): Change {
  const where = `changes[${index}]`;
  if (!isRecord(raw)) {
    throw new Error(`Invalid report returned by backend: ${where} must be an object`);
  }
  const kind = requireString(raw, "kind", where);
  if (!(CHANGE_KINDS as readonly string[]).includes(kind)) {
    throw new Error(`Invalid report returned by backend: ${where}.kind is unknown: "${kind}"`);
  }
  return {
    kind: kind as ChangeKind,
    leftIndex: requireNumber(raw, "leftIndex", where),
    rightIndex: requireNumber(raw, "rightIndex", where),
    similarity: requireNumber(raw, "similarity", where),
    leftKind: requireString(raw, "leftKind", where),
    rightKind: requireString(raw, "rightKind", where),
    leftText: requireString(raw, "leftText", where),
    rightText: requireString(raw, "rightText", where),
  };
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
  return {
    left: validateDocumentInfo(raw.left, "left"),
    right: validateDocumentInfo(raw.right, "right"),
    engine: requireString(raw, "engine", "report"),
    differ: raw.differ,
    stats: validateStats(raw.stats),
    changes: raw.changes.map((c, i) => validateChange(c, i)),
  };
}
