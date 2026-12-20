import { useEffect, useState } from "react";
import {
  compare,
  errorMessage,
  generateRedline,
  loadEngines,
  pickDocument,
  pickRedlineOutput,
} from "./api";
import {
  formatPercent,
  isSupportedDocument,
  unsupportedMessage,
  visibleChanges,
  type Change,
  type Report,
} from "./report";
import "./App.css";

// Document text is rendered only as JSX text nodes below ({text}), so
// React escapes it. Never use dangerouslySetInnerHTML for document
// content. The Go error from a failed binding is shown verbatim.

function DocText({ text }: { text: string }) {
  return <>{text}</>;
}

function ChangeCard({ change }: { change: Change }) {
  if (change.kind === "modify") {
    return (
      <article className="change modify">
        <header>
          <span className="badge modified">Modified</span>
          <span>
            {change.leftKind} #{change.leftIndex} → #{change.rightIndex} · similarity {formatPercent(change.similarity)}
          </span>
        </header>
        <p className="side old">
          <span className="side-label">− Left:</span> <DocText text={change.leftText} />
        </p>
        <p className="side new">
          <span className="side-label">+ Right:</span> <DocText text={change.rightText} />
        </p>
      </article>
    );
  }
  if (change.kind === "insert") {
    return (
      <article className="change insert">
        <header>
          <span className="badge inserted">Inserted</span>
          <span>
            {change.rightKind} #{change.rightIndex}
          </span>
        </header>
        <p className="side new">
          <span className="side-label">+ Right:</span> <DocText text={change.rightText} />
        </p>
      </article>
    );
  }
  if (change.kind === "delete") {
    return (
      <article className="change delete">
        <header>
          <span className="badge deleted">Deleted</span>
          <span>
            {change.leftKind} #{change.leftIndex}
          </span>
        </header>
        <p className="side old">
          <span className="side-label">− Left:</span> <DocText text={change.leftText} />
        </p>
      </article>
    );
  }
  return (
    <article className="change keep">
      <header>
        <span className="badge kept">Kept</span>
        <span>
          {change.leftKind} #{change.leftIndex}
        </span>
      </header>
      <p className="side">
        <DocText text={change.leftText} />
      </p>
    </article>
  );
}

function StatsGrid({ report }: { report: Report }) {
  const s = report.stats;
  const cells: Array<[string, string]> = [
    ["Kept", String(s.kept)],
    ["Modified", String(s.modified)],
    ["Inserted", String(s.inserted)],
    ["Deleted", String(s.deleted)],
    ["Similarity", formatPercent(s.similarity, 1)],
    ["Left blocks", String(s.leftBlocks)],
    ["Right blocks", String(s.rightBlocks)],
    ["Engine", report.engine],
  ];
  return (
    <dl className="stats">
      {cells.map(([label, value]) => (
        <div key={label} className="stat">
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export default function App() {
  const [left, setLeft] = useState("");
  const [right, setRight] = useState("");
  const [engines, setEngines] = useState<string[]>(["structural", "text"]);
  const [engine, setEngine] = useState("structural");
  const [report, setReport] = useState<Report | null>(null);
  const [showKeeps, setShowKeeps] = useState(false);
  const [loading, setLoading] = useState(false);
  const [redlining, setRedlining] = useState(false);
  const [error, setError] = useState("");
  const [redlineMessage, setRedlineMessage] = useState("");

  useEffect(() => {
    loadEngines()
      .then(setEngines)
      .catch((err: unknown) => setError(errorMessage(err)));
  }, []);

  async function pick(side: "left" | "right") {
    try {
      const path = await pickDocument();
      if (!path) return; // dialog cancelled
      if (!isSupportedDocument(path)) {
        setError(unsupportedMessage(path));
        return;
      }
      setError("");
      setReport(null);
      setRedlineMessage("");
      if (side === "left") setLeft(path);
      else setRight(path);
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  async function runCompare() {
    if (!left || !right || loading) return;
    if (!isSupportedDocument(left)) {
      setError(unsupportedMessage(left));
      return;
    }
    if (!isSupportedDocument(right)) {
      setError(unsupportedMessage(right));
      return;
    }
    setLoading(true);
    setError("");
    setRedlineMessage("");
    try {
      setReport(await compare(left, right, engine));
    } catch (err) {
      setReport(null);
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  async function runRedline() {
    if (!report || redlining) return;
    setRedlining(true);
    setError("");
    try {
      const outPath = await pickRedlineOutput();
      if (!outPath) return; // dialog cancelled
      await generateRedline(left, right, engine, outPath);
      setRedlineMessage(`Tracked-changes document written to ${outPath}`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRedlining(false);
    }
  }

  const leftIsDocx = left.toLowerCase().endsWith(".docx");

  return (
    <main className="app">
      <h1>Open Compare</h1>
      <p className="sub">Compare .docx and .pdf documents locally. Nothing leaves this machine.</p>

      <section className="pickers">
        <div>
          <label htmlFor="left-path">Left document</label>
          <button type="button" onClick={() => void pick("left")}>
            Choose left…
          </button>
          <p className="path">{left || "—"}</p>
        </div>
        <div>
          <label htmlFor="right-path">Right document</label>
          <button type="button" onClick={() => void pick("right")}>
            Choose right…
          </button>
          <p className="path">{right || "—"}</p>
        </div>
        <div>
          <label htmlFor="engine">Engine</label>
          <select
            id="engine"
            value={engine}
            onChange={(e) => {
              setEngine(e.target.value);
              setReport(null);
            }}
          >
            {engines.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </select>
          <p className="path">structural (default) is formatting-aware; text ignores formatting</p>
        </div>
      </section>

      <button
        type="button"
        className="primary"
        disabled={!left || !right || loading}
        onClick={() => void runCompare()}
      >
        {loading ? "Comparing…" : "Compare"}
      </button>
      {loading && <p role="status">Comparing documents…</p>}

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {!report && !loading && (
        <p className="empty">Pick a left and a right document, then Compare.</p>
      )}

      {report && (
        <section>
          <h2>Summary</h2>
          <p className="paths">
            Left: {report.left.path} ({report.left.format}, {report.left.blocks} blocks) · Right:{" "}
            {report.right.path} ({report.right.format}, {report.right.blocks} blocks)
          </p>
          {report.differ ? (
            <p className="verdict differ">Documents differ.</p>
          ) : (
            <p className="verdict same">No changes found. The documents are equivalent under this engine.</p>
          )}
          <StatsGrid report={report} />

          <div className="redline-row">
            <button
              type="button"
              disabled={!leftIsDocx || redlining}
              onClick={() => void runRedline()}
            >
              {redlining ? "Generating…" : "Generate tracked-changes .docx…"}
            </button>
            {!leftIsDocx && (
              <p className="hint">
                Redline generation is disabled: the left document must be .docx (render.TrackedChanges
                requires it). Choose a .docx left document to enable it.
              </p>
            )}
          </div>
          {redlineMessage && <p className="hint">{redlineMessage}</p>}

          <div className="changes-head">
            <h2>Changes</h2>
            <label>
              <input
                type="checkbox"
                checked={showKeeps}
                onChange={(e) => setShowKeeps(e.target.checked)}
              />{" "}
              Show kept blocks
            </label>
          </div>
          {visibleChanges(report, showKeeps).length === 0 ? (
            <p className="empty">No changes to show.</p>
          ) : (
            visibleChanges(report, showKeeps).map((change, i) => (
              <ChangeCard key={`${change.kind}-${change.leftIndex}-${change.rightIndex}-${i}`} change={change} />
            ))
          )}
        </section>
      )}
    </main>
  );
}
