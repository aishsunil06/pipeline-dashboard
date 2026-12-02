import { useState } from "react";
import { api, type Master, type PostingQuery } from "../lib/api";
import { useAsync } from "../lib/useAsync";

const PAGE = 50;

export function Postings({ onOpen }: { onOpen: (id: number) => void }) {
  const [q, setQ] = useState<PostingQuery>({ sort: "score", dir: "desc", limit: PAGE, offset: 0 });
  const page = useAsync(() => api.postings(q), [JSON.stringify(q)]);
  const set = (patch: Partial<PostingQuery>) => setQ((p) => ({ ...p, offset: 0, ...patch }));
  const sortBy = (col: NonNullable<PostingQuery["sort"]>) =>
    setQ((p) => ({ ...p, sort: col, dir: p.sort === col && p.dir === "desc" ? "asc" : "desc", offset: 0 }));

  const total = page.data?.total ?? 0;
  const from = (q.offset ?? 0) + 1;
  const to = Math.min((q.offset ?? 0) + PAGE, total);

  return (
    <section className="card">
      <div className="filters">
        <input placeholder="Search company or title…" defaultValue={q.q ?? ""}
               onChange={(e) => set({ q: e.target.value })} style={{ minWidth: 220 }} />
        <select value={q.master ?? ""} onChange={(e) => set({ master: e.target.value as Master | "" })}>
          <option value="">All masters</option>
          <option value="general">general</option>
          <option value="cloud">cloud</option>
          <option value="ml">ml</option>
        </select>
        <select value={q.minScore ?? 0} onChange={(e) => set({ minScore: Number(e.target.value) })}>
          <option value={0}>Any score</option>
          <option value={40}>40+ (on target)</option>
          <option value={60}>60+</option>
          <option value={80}>80+</option>
        </select>
        <label style={{ fontSize: 13 }}>
          <input type="checkbox" checked={!!q.gatedOnly}
                 onChange={(e) => set({ gatedOnly: e.target.checked })} /> gated only
        </label>
        <span className="muted" style={{ marginLeft: "auto", fontSize: 12 }}>
          {total ? `${from}–${to} of ${total.toLocaleString()}` : ""}
        </span>
      </div>

      {page.error && <p className="muted">Could not load: {page.error}</p>}
      <table>
        <thead>
          <tr>
            <th onClick={() => sortBy("company")}>Company</th>
            <th>Title</th>
            <th>Master</th>
            <th className="num" onClick={() => sortBy("score")}>Match</th>
            <th className="num">Gate</th>
            <th>Status</th>
          </tr>
        </thead>
        <tbody>
          {(page.data?.items ?? []).map((p) => (
            <tr key={p.id} onClick={() => onOpen(p.id)} style={{ cursor: "pointer" }}>
              <td>{p.company}</td>
              <td title={p.title}>{p.title.length > 58 ? p.title.slice(0, 58) + "…" : p.title}</td>
              <td className="muted">{p.master ?? "—"}</td>
              <td className="num">{p.score ?? "—"}</td>
              <td className="num">{p.gate?.total ?? "—"}</td>
              <td className="muted">{p.status}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {page.loading && <p className="muted">Loading…</p>}

      <div className="toolbar" style={{ marginTop: 12 }}>
        <button className="link" disabled={(q.offset ?? 0) === 0}
                onClick={() => setQ((p) => ({ ...p, offset: Math.max(0, (p.offset ?? 0) - PAGE) }))}>
          ← Previous
        </button>
        <button className="link" disabled={to >= total}
                onClick={() => setQ((p) => ({ ...p, offset: (p.offset ?? 0) + PAGE }))}>
          Next →
        </button>
      </div>
    </section>
  );
}
