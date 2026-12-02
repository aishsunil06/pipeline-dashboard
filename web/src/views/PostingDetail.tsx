import { api, type KeywordStatus } from "../lib/api";
import { useAsync } from "../lib/useAsync";

/* Status colours are reserved for state and always ship with a label, never hue alone. */
const STATUS: Record<KeywordStatus, { color: string; label: string }> = {
  met: { color: "var(--good)", label: "met" },
  partial: { color: "var(--warning)", label: "partial" },
  missing: { color: "var(--critical)", label: "missing" },
};

export function PostingDetail({ id, onBack }: { id: number; onBack: () => void }) {
  const { data, error, loading } = useAsync(() => api.posting(id), [id]);
  if (loading) return <p className="muted">Loading…</p>;
  if (error) return <p className="muted">Could not load posting: {error}</p>;
  if (!data) return null;

  const items = data.match.items;
  const counts = (["met", "partial", "missing"] as KeywordStatus[]).map((s) => ({
    s, n: items.filter((i) => i.status === s).length,
  }));

  return (
    <>
      <button className="link" onClick={onBack} style={{ marginBottom: 12 }}>← Back to postings</button>

      <section className="card">
        <h2>{data.company} — {data.title}</h2>
        <p className="hint">
          {data.locations.join("; ") || "location not given"} · master <strong>{data.master ?? "—"}</strong> ·
          match <strong>{data.score ?? "—"}</strong>
          {data.gate?.total != null && <> · gate <strong>{data.gate.total}</strong> (ATS {data.gate.ats}, human {data.gate.human})</>}
        </p>
        {data.url && <p><a href={data.url} target="_blank" rel="noreferrer">Open posting ↗</a></p>}
        {data.match.summary && <p>{data.match.summary}</p>}
        {data.gateWhy && <p className="muted"><strong>Gate reviewer:</strong> {data.gateWhy}</p>}
      </section>

      <section className="card">
        <h2>Keyword coverage</h2>
        <p className="hint">
          {counts.map((c) => `${c.n} ${STATUS[c.s].label}`).join(" · ")} — of {items.length} keywords the
          reviewer froze from this posting.
        </p>
        <div>
          {items.map((it, i) => (
            <span className="chip" key={i} title={it.quote ? `evidence: ${it.quote}` : STATUS[it.status].label}>
              <span className="dot" style={{ background: STATUS[it.status].color }} />
              {it.text}
              <span className="muted">· {STATUS[it.status].label}{it.kind === "preferred" ? " · pref" : ""}</span>
            </span>
          ))}
        </div>
      </section>

      <section className="card">
        <h2>Posting text</h2>
        <pre style={{ whiteSpace: "pre-wrap", font: "inherit", margin: 0, maxHeight: 420, overflow: "auto" }}>
          {data.description}
        </pre>
      </section>
    </>
  );
}
