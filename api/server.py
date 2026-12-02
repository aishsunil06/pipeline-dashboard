#!/usr/bin/env python3
"""
Read-only JSON API over the agent-hub jobs.db.

STAGE 1 PLACEHOLDER. This exists so the React app has a real contract to build
against. Stage 2 replaces it with a Go service backed by PostgreSQL; the routes
and response shapes below are the contract that service must honour, so the
front end should not need to change.

Opens the SQLite file read-only (mode=ro) and never writes.

    python3 api/server.py [--db PATH] [--port 8787]
"""
import argparse, json, os, re, sqlite3, urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DEFAULT_DB = os.path.expanduser("~/.agent-hub/jobs/jobs.db")
MASTERS = ("general", "cloud", "ml")


def connect(path):
    con = sqlite3.connect(f"file:{urllib.parse.quote(path)}?mode=ro", uri=True, check_same_thread=False)
    con.row_factory = sqlite3.Row
    return con


def jloads(s):
    try:
        return json.loads(s) if s else None
    except Exception:
        return None


def score_of(row):
    m = jloads(row["match"])
    return (m or {}).get("score")


def posting_brief(row):
    m = jloads(row["match"]) or {}
    g = jloads(row["gate_pass"]) or {}
    before = g.get("before") or {}
    return {
        "id": row["id"],
        "company": row["company"],
        "title": row["title"],
        "url": row["url"],
        "locations": jloads(row["locations"]) or [],
        "status": row["status"],
        "stage": row["stage"],
        "master": m.get("master"),
        "score": m.get("score"),
        "gate": {"ats": before.get("ats"), "human": before.get("human"), "total": before.get("total"),
                 "reachable": g.get("reachable")} if before else None,
        "firstSeen": row["first_seen"],
    }


class Api:
    def __init__(self, con):
        self.con = con

    def meta(self, _q):
        statuses = [r[0] for r in self.con.execute("select distinct status from postings order by 1")]
        return {"masters": list(MASTERS), "statuses": statuses,
                "total": self.con.execute("select count(*) from postings").fetchone()[0]}

    def stats(self, _q):
        c = self.con
        total = c.execute("select count(*) from postings").fetchone()[0]
        scored = c.execute("select count(*) from postings where match is not null and match<>''").fetchone()[0]
        gated = c.execute("select count(*) from postings where gate_pass is not null and gate_pass<>''").fetchone()[0]
        applied = c.execute("select count(*) from postings where apply_state is not null and apply_state<>''").fetchone()[0]

        # match-score histogram, 10-point buckets
        hist = [{"bucket": b * 10, "count": 0} for b in range(10)]
        for b, n in c.execute(
            "select cast(json_extract(match,'$.score')/10 as int) b, count(*) "
            "from postings where match is not null and match<>'' group by b"):
            if b is not None and 0 <= b <= 9:
                hist[b]["count"] = n

        # gate totals by master
        by_master = []
        for m in MASTERS:
            r = c.execute(
                "select count(*) n, avg(json_extract(gate_pass,'$.before.ats')) ats, "
                "avg(json_extract(gate_pass,'$.before.human')) human "
                "from postings where gate_pass is not null and gate_pass<>'' "
                "and json_extract(gate_pass,'$.master')=?", (m,)).fetchone()
            if r["n"]:
                by_master.append({"master": m, "n": r["n"],
                                  "ats": round(r["ats"], 1), "human": round(r["human"], 1),
                                  "total": round(r["ats"] + r["human"], 1)})

        funnel = [{"stage": "Seen", "count": total},
                  {"stage": "Scored", "count": scored},
                  {"stage": "Gated", "count": gated},
                  {"stage": "Applied", "count": applied}]
        return {"funnel": funnel, "histogram": hist, "byMaster": by_master}

    def postings(self, q):
        where, args = ["1=1"], []
        if q.get("master"):
            where.append("json_extract(match,'$.master')=?"); args.append(q["master"][0])
        if q.get("minScore"):
            where.append("json_extract(match,'$.score')>=?"); args.append(int(q["minScore"][0]))
        if q.get("status"):
            where.append("status=?"); args.append(q["status"][0])
        if q.get("q"):
            where.append("(company like ? or title like ?)")
            args += [f"%{q['q'][0]}%"] * 2
        if q.get("gatedOnly", ["0"])[0] == "1":
            where.append("gate_pass is not null and gate_pass<>''")
        limit = min(int(q.get("limit", ["50"])[0]), 500)
        offset = int(q.get("offset", ["0"])[0])
        sort = {"score": "json_extract(match,'$.score')", "company": "company",
                "seen": "first_seen"}.get(q.get("sort", ["score"])[0], "json_extract(match,'$.score')")
        order = "asc" if q.get("dir", ["desc"])[0] == "asc" else "desc"
        sql = f"select * from postings where {' and '.join(where)} order by {sort} {order} nulls last limit ? offset ?"
        rows = self.con.execute(sql, (*args, limit, offset)).fetchall()
        n = self.con.execute(f"select count(*) from postings where {' and '.join(where)}", args).fetchone()[0]
        return {"total": n, "limit": limit, "offset": offset, "items": [posting_brief(r) for r in rows]}

    def posting(self, pid):
        r = self.con.execute("select * from postings where id=?", (pid,)).fetchone()
        if not r:
            return None
        out = posting_brief(r)
        m = jloads(r["match"]) or {}
        g = jloads(r["gate_pass"]) or {}
        out["match"] = {"summary": m.get("summary"), "items": m.get("items") or []}
        out["gateWhy"] = g.get("why")
        out["description"] = (r["description"] or "")[:20000]
        return out


class Handler(BaseHTTPRequestHandler):
    api: Api = None

    def _send(self, code, payload):
        body = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        u = urllib.parse.urlparse(self.path)
        q = urllib.parse.parse_qs(u.query)
        try:
            if u.path == "/api/meta":
                return self._send(200, self.api.meta(q))
            if u.path == "/api/stats":
                return self._send(200, self.api.stats(q))
            if u.path == "/api/postings":
                return self._send(200, self.api.postings(q))
            m = re.fullmatch(r"/api/postings/(\d+)", u.path)
            if m:
                p = self.api.posting(int(m.group(1)))
                return self._send(200, p) if p else self._send(404, {"error": "not found"})
            self._send(404, {"error": "no such route"})
        except Exception as e:
            self._send(500, {"error": f"{type(e).__name__}: {e}"})

    def log_message(self, *a):
        pass


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--db", default=DEFAULT_DB)
    ap.add_argument("--port", type=int, default=8787)
    a = ap.parse_args()
    Handler.api = Api(connect(a.db))
    print(f"read-only api on http://127.0.0.1:{a.port}  (db: {a.db})", flush=True)
    ThreadingHTTPServer(("127.0.0.1", a.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
