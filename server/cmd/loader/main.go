// Command loader copies the pipeline's SQLite database into PostgreSQL,
// splitting the JSON scoring blobs into the relational tables in db/schema.sql.
//
//	go run ./cmd/loader -sqlite ~/.agent-hub/jobs/jobs.db
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

type matchBlob struct {
	Score   int    `json:"score"`
	Master  string `json:"master"`
	Summary string `json:"summary"`
	Model   string `json:"model"`
	At      int64  `json:"at"`
	Items   []struct {
		Text   string `json:"text"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
		Quote  string `json:"quote"`
	} `json:"items"`
}

type gateBlob struct {
	Before struct {
		ATS   float64 `json:"ats"`
		Human float64 `json:"human"`
	} `json:"before"`
	Reachable bool    `json:"reachable"`
	Why       string  `json:"why"`
	Master    string  `json:"master"`
	Model     string  `json:"model"`
	Cost      float64 `json:"cost"`
}

func main() {
	sqlitePath := flag.String("sqlite", filepath.Join(os.Getenv("HOME"), ".agent-hub/jobs/jobs.db"),
		"source SQLite database")
	dsn := flag.String("dsn", envOr("DATABASE_URL",
		"postgres://pipeline:pipeline@127.0.0.1:5432/pipeline"), "PostgreSQL connection string")
	schema := flag.String("schema", "db/schema.sql", "schema to apply before loading")
	snapshot := flag.Bool("snapshot", true,
		"copy the SQLite files to a scratch directory before reading them")
	flag.Parse()

	ctx := context.Background()
	start := time.Now()

	readPath := *sqlitePath
	if *snapshot {
		dir, err := os.MkdirTemp("", "pipeline-snapshot-")
		must(err)
		defer os.RemoveAll(dir)
		readPath, err = copyDatabase(*sqlitePath, dir)
		must(err)
	}

	src, err := sql.Open("sqlite", "file:"+readPath+"?mode=ro")
	must(err)
	defer src.Close()

	pool, err := pgxpool.New(ctx, *dsn)
	must(err)
	defer pool.Close()
	must(pool.Ping(ctx))

	if ddl, err := os.ReadFile(*schema); err == nil {
		_, err = pool.Exec(ctx, string(ddl))
		must(err)
	} else {
		log.Printf("skipping schema (%v)", err)
	}

	// A full reload each time: the source is the system of record.
	_, err = pool.Exec(ctx, `truncate postings, matches, match_keywords, gate_scores restart identity cascade`)
	must(err)

	rows, err := src.QueryContext(ctx, `
		select id, company, title, coalesce(url,''), coalesce(locations,'[]'),
		       status, coalesce(stage,''), coalesce(apply_state,''), coalesce(description,''),
		       first_seen, last_seen, coalesce(match,''), coalesce(gate_pass,'')
		from postings`)
	must(err)
	defer rows.Close()

	var postings [][]any
	var matches [][]any
	var keywords [][]any
	var gates [][]any

	for rows.Next() {
		var id int64
		var company, title, url, locs, status, stage, applyState, desc, matchJSON, gateJSON string
		var firstSeen, lastSeen *int64
		must(rows.Scan(&id, &company, &title, &url, &locs, &status, &stage, &applyState, &desc,
			&firstSeen, &lastSeen, &matchJSON, &gateJSON))

		var locations []string
		if err := json.Unmarshal([]byte(locs), &locations); err != nil || locations == nil {
			locations = []string{}
		}
		postings = append(postings, []any{id, company, title, url, locations, status, stage,
			nullIfEmpty(applyState), desc, msToTime(firstSeen), msToTime(lastSeen)})

		if m := parseMatch(matchJSON); m != nil && m.Master != "" {
			matches = append(matches, []any{id, m.Master, clamp(m.Score), nullIfEmpty(m.Summary),
				nullIfEmpty(m.Model), msToTime(&m.At)})
			for _, it := range m.Items {
				if !validStatus(it.Status) || strings.TrimSpace(it.Text) == "" {
					continue
				}
				keywords = append(keywords, []any{id, it.Text, it.Kind, it.Status, nullIfEmpty(it.Quote)})
			}
		}
		if g := parseGate(gateJSON); g != nil && g.Master != "" {
			gates = append(gates, []any{id, g.Master, round2(g.Before.ATS), round2(g.Before.Human),
				g.Reachable, nullIfEmpty(g.Why), nullIfEmpty(g.Model), g.Cost})
		}
	}
	must(rows.Err())

	copyIn(ctx, pool, "postings",
		[]string{"id", "company", "title", "url", "locations", "status", "stage",
			"apply_state", "description", "first_seen", "last_seen"}, postings)
	copyIn(ctx, pool, "matches",
		[]string{"posting_id", "master", "score", "summary", "model", "scored_at"}, matches)
	copyIn(ctx, pool, "match_keywords",
		[]string{"posting_id", "keyword", "kind", "status", "quote"}, keywords)
	copyIn(ctx, pool, "gate_scores",
		[]string{"posting_id", "master", "ats", "human", "reachable", "why", "model", "cost"}, gates)

	_, err = pool.Exec(ctx, `analyze`)
	must(err)

	fmt.Printf("loaded %d postings, %d matches, %d keywords, %d gate scores in %s\n",
		len(postings), len(matches), len(keywords), len(gates), time.Since(start).Round(time.Millisecond))
}

// copyDatabase copies the SQLite database and its write-ahead log sidecars into
// dir. Opening a live WAL database read-only fails, because SQLite still needs
// to create the -shm file; copying also keeps the loader off the file the
// pipeline is writing to.
func copyDatabase(srcPath, dir string) (string, error) {
	dst := filepath.Join(dir, filepath.Base(srcPath))
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(srcPath+suffix, dst+suffix); err != nil {
			if suffix != "" && os.IsNotExist(err) {
				continue // no WAL in use; nothing to copy
			}
			return "", err
		}
	}
	return dst, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyIn(ctx context.Context, pool *pgxpool.Pool, table string, cols []string, rows [][]any) {
	if len(rows) == 0 {
		return
	}
	n, err := pool.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(rows))
	must(err)
	if int(n) != len(rows) {
		log.Fatalf("%s: copied %d of %d rows", table, n, len(rows))
	}
}

func parseMatch(s string) *matchBlob {
	if s == "" {
		return nil
	}
	var m matchBlob
	if json.Unmarshal([]byte(s), &m) != nil {
		return nil
	}
	return &m
}

func parseGate(s string) *gateBlob {
	if s == "" {
		return nil
	}
	var g gateBlob
	if json.Unmarshal([]byte(s), &g) != nil {
		return nil
	}
	return &g
}

func validStatus(s string) bool {
	return s == "met" || s == "partial" || s == "missing"
}

func clamp(n int) int {
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

func msToTime(ms *int64) *time.Time {
	if ms == nil || *ms <= 0 {
		return nil
	}
	t := time.UnixMilli(*ms).UTC()
	return &t
}

func nullIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
