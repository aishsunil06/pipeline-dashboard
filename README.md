# Pipeline Dashboard

A dashboard over the resume pipeline's own data: 40k scraped postings, their
keyword-match scores, the independent gate reviewer's ATS/Human scores, and what
was actually applied to.

It is a real tool built on real data, and it is also deliberately staged to close
the biggest keyword gaps in the resumes it reports on.

## Why this project exists

Mining 1,232 on-target postings for keywords that are genuinely missing (as
opposed to merely worded differently) produced this build order. "Reach" is the
number of on-target postings that name at least one keyword the stage adds.

| Stage | Adds | Cumulative reach | Gain |
|---|---|---|---|
| **S1** | React + TypeScript front end | 195 (16%) | +195 |
| **S2** | Go API + PostgreSQL | 334 (27%) | +139 |
| **S3** | Kubernetes, Terraform, Prometheus/Grafana | 547 (44%) | **+213** |
| ~~S4~~ | ~~Kafka/Redis~~ — skipped, +14 reach for a lot of work | — | — |
| **S6** | GitHub Actions, OSS PRs, docs | 731 (59%) | +52 |

**S1 is done.** S2 replaces `api/server.py` with a Go service over PostgreSQL.

## Layout

```
api/server.py     read-only JSON API over jobs.db   (S1 placeholder; Go replaces it in S2)
web/              React 19 + TypeScript + Vite
  src/lib/api.ts  the typed contract both back ends must satisfy
  src/components/ charts (hand-rolled SVG/HTML, no chart library)
  src/views/      Overview, Postings, PostingDetail
```

`src/lib/api.ts` is the contract. If the Go service in S2 returns these shapes,
no front-end code changes.

## Running it

Two processes. From the repo root:

```bash
python3 api/server.py            # :8787, opens jobs.db read-only (mode=ro)
cd web && npm install && npm run dev   # :5173, proxies /api to 8787
```

Then open http://localhost:5173. Routes are hash-based and shareable:
`#/overview`, `#/postings`, `#/posting/<id>`.

Point it at a different database with `--db`:

```bash
python3 api/server.py --db /path/to/jobs.db --port 8787
```

## Views

- **Overview** — funnel (seen → scored → gated → applied), match-score
  distribution, and average gate score per master with the 80-point bar marked.
- **Postings** — filter by master, score band, gate status and free text; sortable,
  paged.
- **Posting detail** — the gate reviewer's reasoning plus every frozen keyword
  tagged met / partial / missing, with the evidence quote on hover.

## Charts

Hand-rolled; no chart library. Colours come from a validated palette — categorical
slots 1–3 clear the all-pairs colour-vision checks (CVD ΔE 12.6, normal-vision
ΔE 23.0 on the light surface). Two of those slots sit below 3:1 contrast on white,
so the relief rule applies: **every chart ships direct labels and a table view**
(the "Show table" toggle). Status colours (met/partial/missing) are reserved and
always paired with a text label, never hue alone. Dark mode is a selected set of
steps, not an automatic flip.

If you add a fourth categorical hue, re-run the palette validator first.

## Notes

- The API never writes. It opens SQLite with `mode=ro` and serves JSON only.
- It binds to 127.0.0.1. The posting data is personal; don't expose it.
- `jobs.db` is not in this repo and must not be committed.
