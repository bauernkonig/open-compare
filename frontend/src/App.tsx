import { useEffect, useState } from "react";
import {
  compare,
  discardPreview,
  errorMessage,
  generateRedline,
  loadEngines,
  pickDocument,
  pickRedlineOutput,
} from "./api";
import { formatPercent, isSupportedDocument, unsupportedMessage, type Report } from "./report";
import ChangeReview from "./ChangeReview";
import "./App.css";

function Summary({ report }: { report: Report }) {
  const { left, right, stats, engine } = report;
  // The ordered block script has two endpoints per paragraph move.
  // Count the linked passage once, alongside any independent edits.
  const edits = { modify: stats.modified, insert: stats.inserted, delete: stats.deleted };
  for (const change of report.changes) {
    if (change.moveOnly && change.kind !== "keep") edits[change.kind]--;
  }
  const count = edits.modify + edits.insert + edits.delete + (stats.moves ?? 0);
  return (
    <section className="summary" aria-label="Summary">
      <div className="files">
        <span title={left.path}>{left.path.split(/[\\/]/).pop()}</span>
        <small>{left.blocks} blocks</small>
        <span aria-hidden="true">→</span>
        <span title={right.path}>{right.path.split(/[\\/]/).pop()}</span>
        <small>{right.blocks} blocks</small>
        <small className="engine-name">{engine} engine</small>
      </div>
      <div className="counts">
        <h2>{count} {count === 1 ? "change" : "changes"}</h2>
        <span className="modify">Modified <strong>{edits.modify}</strong></span>
        <span className="insert">Inserted <strong>{edits.insert}</strong></span>
        <span className="delete">Deleted <strong>{edits.delete}</strong></span>
        <span className="move">Moves <strong>{stats.moves ?? 0}</strong></span>
        <span className="keep">Kept <strong>{stats.kept}</strong></span>
        <small>{formatPercent(stats.similarity, 1)} unchanged blocks</small>
      </div>
    </section>
  );
}

export default function App() {
  const [left, setLeft] = useState("");
  const [right, setRight] = useState("");
  const [engines, setEngines] = useState<string[]>(["structural", "text"]);
  const [engine, setEngine] = useState("structural");
  const [report, setReport] = useState<Report | null>(null);
  const [editing, setEditing] = useState(false);
  const [picking, setPicking] = useState(false);
  const [loading, setLoading] = useState(false);
  const [redlining, setRedlining] = useState(false);
  const [error, setError] = useState("");
  const [redlineMessage, setRedlineMessage] = useState("");

  useEffect(() => {
    loadEngines()
      .then(setEngines)
      .catch((err: unknown) => setError(errorMessage(err)));
  }, []);

  const busy = loading || redlining || picking;

  function dismissReport() {
    if (report) {
      discardPreview(report.previewId).catch((err: unknown) => setError(errorMessage(err)));
    }
    setReport(null);
    setRedlineMessage("");
  }

  async function pick(side: "left" | "right") {
    if (busy) return;
    setPicking(true);
    try {
      const path = await pickDocument();
      if (!path) return; // dialog cancelled
      if (!isSupportedDocument(path)) {
        setError(unsupportedMessage(path));
        return;
      }
      setError("");
      dismissReport();
      if (side === "left") setLeft(path);
      else setRight(path);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPicking(false);
    }
  }

  async function runCompare() {
    if (!left || !right || busy) return;
    if (!isSupportedDocument(left)) {
      setError(unsupportedMessage(left));
      return;
    }
    if (!isSupportedDocument(right)) {
      setError(unsupportedMessage(right));
      return;
    }
    setReport(null);
    setLoading(true);
    setError("");
    setRedlineMessage("");
    try {
      setReport(await compare(left, right, engine));
      setEditing(false);
    } catch (err) {
      setReport(null);
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  async function runRedline() {
    if (!report || busy || report.redlineError) return;
    setRedlineMessage("");
    setRedlining(true);
    setError("");
    try {
      const outPath = await pickRedlineOutput();
      if (!outPath) return; // dialog cancelled
      const result = await generateRedline(report, outPath);
      if (result.staleReason) {
        setReport(null);
        setError(result.staleReason);
        return;
      }
      setRedlineMessage(`Tracked-changes document written to ${outPath}`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRedlining(false);
    }
  }

  return (
    <main className={report ? "app reviewing" : "app"}>
      <header className="app-header">
        <h1>Open Compare</h1>
        {report && (
          <div className="actions">
            <button type="button" aria-expanded={editing} disabled={busy} onClick={() => setEditing(!editing)}>
              {editing ? "Hide settings" : "Files & engine"}
            </button>
            <button type="button" className="primary" disabled={busy || !!report.redlineError}
              title="Generate a tracked-changes .docx with all changes, including hidden results" onClick={() => void runRedline()}>
              {redlining ? "Generating…" : "Export full redline…"}
            </button>
          </div>
        )}
      </header>

      {(!report || editing) && (
        <div className="setup">
          <p className="sub">Compare .docx and .pdf documents locally. Nothing leaves this machine.</p>
          <section className="pickers">
            <div>
              <label htmlFor="left-path">Left document</label>
              <button id="left-path" type="button" disabled={busy} onClick={() => void pick("left")}>
                Choose left…
              </button>
              <p className="path">{left || "—"}</p>
            </div>
            <div>
              <label htmlFor="right-path">Right document</label>
              <button id="right-path" type="button" disabled={busy} onClick={() => void pick("right")}>
                Choose right…
              </button>
              <p className="path">{right || "—"}</p>
            </div>
            <div>
              <label htmlFor="engine">Engine</label>
              <select
                id="engine"
                disabled={busy}
                value={engine}
                onChange={(e) => {
                  setEngine(e.target.value);
                  dismissReport();
                }}
              >
                {engines.map((name) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </select>
              <p className="path">Structural includes formatting. Text compares wording only.</p>
            </div>
          </section>

          <button
            type="button"
            className="primary"
            disabled={!left || !right || busy}
            onClick={() => void runCompare()}
          >
            {loading ? "Comparing…" : "Compare"}
          </button>
        </div>
      )}
      {loading && <p role="status">Comparing documents…</p>}

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {!report && !loading && !error && (
        <p className="empty">Pick a left and a right document, then Compare.</p>
      )}

      {report && (
        <>
          <Summary report={report} />
          {report.redlineError && <p className="hint">Export unavailable. {report.redlineError}</p>}
          {redlineMessage && <p className="hint" role="status">{redlineMessage}</p>}
          <ChangeReview key={report.previewId} report={report} />
        </>
      )}
    </main>
  );
}
