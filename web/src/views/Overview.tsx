import { api } from "../lib/api";
import { useAsync } from "../lib/useAsync";
import { TableToggle } from "../components/TableToggle";
import { FunnelBars, FunnelTable, GateBars, GateTable, Histogram, HistogramTable } from "../components/charts";

const fmt = (n: number) => n.toLocaleString();

export function Overview() {
  const { data, error, loading } = useAsync(() => api.stats(), []);
  if (loading) return <p className="muted">Loading…</p>;
  if (error) return <p className="muted">Could not load stats: {error}</p>;
  if (!data) return null;

  const seen = data.funnel[0]?.count ?? 0;
  const scored = data.funnel[1]?.count ?? 0;
  const gated = data.funnel[2]?.count ?? 0;
  const applied = data.funnel[3]?.count ?? 0;
  const onTarget = data.histogram.filter((h) => h.bucket >= 40).reduce((a, b) => a + b.count, 0);

  return (
    <>
      <div className="tiles">
        <Tile label="Postings seen" value={fmt(seen)} note="all time" />
        <Tile label="Scored" value={fmt(scored)} note={`${((scored / seen) * 100).toFixed(1)}% of seen`} />
        <Tile label="On target" value={fmt(onTarget)} note="match score 40+" />
        <Tile label="Reached the gate" value={fmt(gated)} note={`${applied} applied`} />
      </div>

      <section className="card">
        <h2>Pipeline funnel</h2>
        <p className="hint">How far postings get, from first seen to submitted.</p>
        <TableToggle table={<FunnelTable data={data.funnel} />}>
          <FunnelBars data={data.funnel} />
        </TableToggle>
      </section>

      <section className="card">
        <h2>Match score distribution</h2>
        <p className="hint">
          Keyword match of the best-fitting master against each scored posting. The long low tail is
          the breadth of the scrape, not the resumes.
        </p>
        <TableToggle table={<HistogramTable data={data.histogram} />}>
          <Histogram data={data.histogram} />
        </TableToggle>
      </section>

      {data.byMaster.length > 0 && (
        <section className="card">
          <h2>Average gate score by master</h2>
          <p className="hint">Independent reviewer, scored before tailoring. 80 is the bar to clear.</p>
          <TableToggle table={<GateTable data={data.byMaster} />}>
            <GateBars data={data.byMaster} />
          </TableToggle>
        </section>
      )}
    </>
  );
}

function Tile({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="tile">
      <div className="label">{label}</div>
      <div className="value">{value}</div>
      {note && <div className="note">{note}</div>}
    </div>
  );
}
