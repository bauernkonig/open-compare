// Thin wrapper over the generated Wails bindings (wailsjs/go/main/App).
// All logic lives in Go (internal/service); this module only forwards
// calls and validates the report payload before the UI renders it.
import {
  Compare,
  DiscardPreview,
  Engines,
  GenerateRedline,
  PickDocument,
  PickRedlineOutput,
} from "../wailsjs/go/main/App";
import { validateReport, type Report } from "./report";

/** Extract a readable message from a rejected Wails binding call. */
export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return String(err);
}

export async function pickDocument(): Promise<string> {
  return PickDocument();
}

export async function pickRedlineOutput(): Promise<string> {
  return PickRedlineOutput();
}

export async function loadEngines(): Promise<string[]> {
  return Engines();
}

export async function compare(left: string, right: string, engine: string): Promise<Report> {
  // Bound methods run off the UI thread in Wails; the caller shows a
  // loading state while this promise is pending.
  return validateReport(await Compare(left, right, engine));
}

export async function discardPreview(previewId: string): Promise<void> {
  await DiscardPreview(previewId);
}

export async function generateRedline(report: Report, outPath: string) {
  if (report.redlineError) throw new Error(report.redlineError);
  return GenerateRedline(report.previewId, outPath);
}
