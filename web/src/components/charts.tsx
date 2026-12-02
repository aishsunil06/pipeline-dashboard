import { Tooltip, useTooltip } from "./Tooltip";

const fmt = (n: number) => n.toLocaleString();

/* ------------------------------------------------------------------ funnel */
/** Horizontal ordinal bars. One ordered measure -> one hue, light->dark. */
export function FunnelBars({ data }: { data: { stage: string; count: number }[] }) {
  const { tip, show, hide } = useTooltip();
  const max = Math.max(...data.map((d) => d.count), 1);
  const ramp = ["var(--ord-1)", "var(--ord-2)", "var(--ord-3)", "var(--ord-4)"];

  return (
    <>
      <div role="img" aria-label="Pipeline funnel: postings reaching each stage">
        {data.map((d, i) => {
          const pct = (d.count / max) * 100;
          const ofSeen = ((d.count / data[0].count) * 100).toFixed(1);
          return (
            <div key={d.stage} className="barrow"
                 onMouseMove={(e) => show(e, `${d.stage}: ${fmt(d.count)} (${ofSeen}% of seen)`)}
                 onMouseLeave={hide}>
              <div className="barrow-label">{d.stage}</div>
              <div className="barrow-track">
                <div className="barrow-fill"
                     style={{ width: `max(3px, ${pct}%)`, background: ramp[Math.min(i, ramp.length - 1)] }} />
                <span className="barrow-value">{fmt(d.count)}</span>
              </div>
            </div>
          );
        })}
      </div>
      <Tooltip tip={tip} />
    </>
  );
}

export function FunnelTable({ data }: { data: { stage: string; count: number }[] }) {
  return (
    <table>
      <thead><tr><th>Stage</th><th className="num">Postings</th><th className="num">% of seen</th></tr></thead>
      <tbody>
        {data.map((d) => (
          <tr key={d.stage}>
            <td>{d.stage}</td>
            <td className="num">{fmt(d.count)}</td>
            <td className="num">{((d.count / data[0].count) * 100).toFixed(1)}%</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/* --------------------------------------------------------------- histogram */
/** One series -> no legend; the title names it. */
export function Histogram({ data }: { data: { bucket: number; count: number }[] }) {
  const { tip, show, hide } = useTooltip();
  const max = Math.max(...data.map((d) => d.count), 1);
  const h = 170;
  const gap = 2; // 2px surface gap between adjacent bars
  const pct = 100 / data.length;

  return (
    <>
      <svg width="100%" height={h + 26} role="img" aria-label="Match score distribution">
        {[0.25, 0.5, 0.75, 1].map((g) => (
          <line key={g} x1="0" x2="100%" y1={h - g * h} y2={h - g * h} stroke="var(--grid)" strokeWidth="1" />
        ))}
        {data.map((d, i) => {
          const bh = (d.count / max) * h;
          return (
            <g key={d.bucket}
               onMouseMove={(e) => show(e, `${d.bucket}–${d.bucket + 9}: ${fmt(d.count)} postings`)}
               onMouseLeave={hide}>
              <rect x={`calc(${i * pct}% + ${gap / 2}px)`} y={h - bh}
                    width={`calc(${pct}% - ${gap}px)`} height={Math.max(bh, 2)}
                    rx={4} fill="var(--series-1)" />
              <text x={`calc(${i * pct + pct / 2}%)`} y={h + 16} fontSize="11"
                    textAnchor="middle" fill="var(--text-secondary)">{d.bucket}</text>
            </g>
          );
        })}
        <line x1="0" x2="100%" y1={h} y2={h} stroke="var(--axis)" strokeWidth="1" />
      </svg>
      <Tooltip tip={tip} />
    </>
  );
}

export function HistogramTable({ data }: { data: { bucket: number; count: number }[] }) {
  return (
    <table>
      <thead><tr><th>Score band</th><th className="num">Postings</th></tr></thead>
      <tbody>
        {data.map((d) => (
          <tr key={d.bucket}>
            <td>{d.bucket}–{d.bucket + 9}</td>
            <td className="num">{fmt(d.count)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/* --------------------------------------------------------------- gate bars */
export interface MasterScore { master: string; n: number; ats: number; human: number; total: number }

/**
 * ATS and Human are halves of the same 100-point total, so they stack on one
 * axis. Reference line marks the 80 gate. Two series -> legend + direct labels.
 */
export function GateBars({ data }: { data: MasterScore[] }) {
  const { tip, show, hide } = useTooltip();
  return (
    <>
      <div className="legend">
        <span><i className="dot" style={{ background: "var(--series-1)" }} /> ATS /50</span>
        <span><i className="dot" style={{ background: "var(--series-2)" }} /> Human /50</span>
        <span className="muted">dashed line = 80-point gate</span>
      </div>
      <div role="img" aria-label="Average gate score by master resume, ATS and Human halves">
        {data.map((d) => (
          <div key={d.master} className="barrow">
            <div className="barrow-label">
              {d.master}<br /><span className="muted" style={{ fontSize: 10 }}>n={d.n}</span>
            </div>
            <div className="barrow-track gate-track">
              <div className="barrow-fill"
                   style={{ width: `${d.ats}%`, background: "var(--series-1)" }}
                   onMouseMove={(e) => show(e, `${d.master} ATS ${d.ats}/50`)} onMouseLeave={hide} />
              {/* 2px surface gap between stacked segments */}
              <div className="barrow-fill"
                   style={{ width: `${d.human}%`, background: "var(--series-2)", marginLeft: 2 }}
                   onMouseMove={(e) => show(e, `${d.master} Human ${d.human}/50`)} onMouseLeave={hide} />
              <span className="barrow-value">{d.total}</span>
            </div>
          </div>
        ))}
      </div>
      <Tooltip tip={tip} />
    </>
  );
}

export function GateTable({ data }: { data: MasterScore[] }) {
  return (
    <table>
      <thead><tr><th>Master</th><th className="num">n</th><th className="num">ATS /50</th>
        <th className="num">Human /50</th><th className="num">Total</th></tr></thead>
      <tbody>
        {data.map((d) => (
          <tr key={d.master}>
            <td>{d.master}</td><td className="num">{d.n}</td><td className="num">{d.ats}</td>
            <td className="num">{d.human}</td><td className="num">{d.total}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
