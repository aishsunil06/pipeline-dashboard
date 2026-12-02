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
| **S1** ✓ | React + TypeScript front end | 195 (16%) | +195 |
| **S2** ✓ | Go API + PostgreSQL | 334 (27%) | +139 |
| **S3** ✓ | Kubernetes, Terraform, Prometheus/Grafana | 547 (44%) | **+213** |
| ~~S4~~ | ~~Kafka/Redis~~ — skipped, +14 reach for a lot of work | — | — |
| **S6** | GitHub Actions ✓, OSS PRs, docs | 731 (59%) | +52 |

**S1, S2 and S3 are done**, and CI covers all of it.

## Layout

```
server/                 Go service
  cmd/api/              the HTTP server
  cmd/loader/           one-shot ETL: SQLite -> PostgreSQL
  internal/store/       every SQL query lives here
  internal/httpapi/     routing, query parsing, JSON
  db/schema.sql         the schema the loader applies
web/                    React 19 + TypeScript + Vite
  src/lib/api.ts        the typed contract the service must satisfy
  src/components/       charts (hand-rolled SVG/HTML, no chart library)
  src/views/            Overview, Postings, PostingDetail
deploy/
  k8s/base/             kustomize base: StatefulSet, Deployments, load Job
  k8s/overlays/kind/    local cluster: NodePort, one replica, loader uid
  k8s/monitoring/       Prometheus and a provisioned Grafana dashboard
  terraform/            VPC, EKS, RDS, ECR (validated in CI, never applied)
scripts/kind-up.sh      build, create the cluster, deploy, load
compose.yaml            the same stack under Docker Compose
```

`web/src/lib/api.ts` and `server/internal/store/store.go` describe the same
shapes. Change one and you change the other.

## The data

The pipeline keeps its scoring results as JSON blobs on the posting row. The
loader splits them into real tables, so the dashboard's aggregates are ordinary
SQL rather than scans of JSON arrays:

| Table | Rows | What it holds |
|---|---|---|
| `postings` | 40,113 | company, title, locations, status, apply state |
| `matches` | 4,938 | best-fitting master and its 0-100 keyword score |
| `match_keywords` | 87,147 | one row per frozen keyword, met / partial / missing |
| `gate_scores` | 183 | reviewer's ATS and Human halves, with `total` a stored generated column |

A full reload takes about ten seconds.

## Running it

Needs Go 1.26+ and PostgreSQL 16. First time:

```bash
createdb pipeline                                   # or use your own DSN
cd server && go run ./cmd/loader -sqlite ~/.agent-hub/jobs/jobs.db
```

Then, from the repo root:

```bash
./run.sh          # API on :8787, web dev server on :5173
```

Or the two halves separately:

```bash
cd server && go run ./cmd/api      # :8787
cd web && npm install && npm run dev   # :5173, proxies /api to 8787
```

Then open http://localhost:5173. Routes are hash-based and shareable:
`#/overview`, `#/postings`, `#/posting/<id>`.

Both commands take `-dsn`, and honour `DATABASE_URL`:

```bash
DATABASE_URL=postgres://user:pass@host:5432/db go run ./cmd/api -addr 127.0.0.1:9000
```

Tests: `cd server && go test ./...`

## Running it in containers

```bash
docker compose up --build -d
JOBS_DIR=~/.agent-hub/jobs LOADER_UID=$(id -u) LOADER_GID=$(id -g) \
  docker compose run --rm loader
# http://localhost:8080
```

## Running it on Kubernetes

A local cluster, end to end, with one command:

```bash
JOBS_DIR=~/.agent-hub/jobs ./scripts/kind-up.sh
# dashboard  http://localhost:8081
```

Then the monitoring stack:

```bash
kubectl apply -k deploy/k8s/monitoring
kubectl -n pipeline port-forward svc/grafana 3000:3000   # Pipeline API dashboard
kubectl -n pipeline port-forward svc/prometheus 9090:9090
```

Prometheus finds the API through `prometheus.io/scrape` annotations rather than
a hard-coded target, so extra replicas are picked up as they appear.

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

- The API is read-only: it issues no INSERT, UPDATE or DELETE. Only the loader
  writes, and it reads its SQLite source with `mode=ro`.
- Filters are numbered placeholders and the sort key is an allow-list, so no
  request text reaches SQL.
- Listing is paged with `id` as a tie-break, so rows cannot shift between pages.
- The API binds to 127.0.0.1 outside the cluster. The posting data is personal;
  don't expose it.
- Containers run as non-root with all capabilities dropped; the API image is
  distroless and its root filesystem is read-only.
- The database is never published: in compose it is only on the internal
  network, in Kubernetes it is a headless Service, and in Terraform it sits in
  private subnets reachable only from the node security group.
- `jobs.db` is not in this repo and must not be committed.
