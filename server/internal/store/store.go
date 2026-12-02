// Package store holds every query the dashboard makes against PostgreSQL.
package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Ping backs the readiness probe.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// ---------------------------------------------------------------- the shapes
// These mirror web/src/lib/api.ts exactly. Changing one means changing both.

type Gate struct {
	ATS       *float64 `json:"ats"`
	Human     *float64 `json:"human"`
	Total     *float64 `json:"total"`
	Reachable *bool    `json:"reachable"`
}

type PostingBrief struct {
	ID        int64    `json:"id"`
	Company   string   `json:"company"`
	Title     string   `json:"title"`
	URL       string   `json:"url"`
	Locations []string `json:"locations"`
	Status    string   `json:"status"`
	Stage     string   `json:"stage"`
	Master    *string  `json:"master"`
	Score     *int     `json:"score"`
	Gate      *Gate    `json:"gate"`
	FirstSeen *int64   `json:"firstSeen"`
}

type MatchItem struct {
	Text   string `json:"text"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Quote  string `json:"quote,omitempty"`
}

type PostingDetail struct {
	PostingBrief
	Match struct {
		Summary *string     `json:"summary"`
		Items   []MatchItem `json:"items"`
	} `json:"match"`
	GateWhy     *string `json:"gateWhy"`
	Description string  `json:"description"`
}

type Meta struct {
	Masters  []string `json:"masters"`
	Statuses []string `json:"statuses"`
	Total    int      `json:"total"`
}

type FunnelStep struct {
	Stage string `json:"stage"`
	Count int    `json:"count"`
}

type HistBucket struct {
	Bucket int `json:"bucket"`
	Count  int `json:"count"`
}

type MasterScore struct {
	Master string  `json:"master"`
	N      int     `json:"n"`
	ATS    float64 `json:"ats"`
	Human  float64 `json:"human"`
	Total  float64 `json:"total"`
}

type Stats struct {
	Funnel    []FunnelStep  `json:"funnel"`
	Histogram []HistBucket  `json:"histogram"`
	ByMaster  []MasterScore `json:"byMaster"`
}

type Page[T any] struct {
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Items  []T `json:"items"`
}

type Query struct {
	Master    string
	MinScore  int
	Status    string
	Text      string
	GatedOnly bool
	Sort      string
	Dir       string
	Limit     int
	Offset    int
}

// ------------------------------------------------------------------ queries

func (s *Store) Meta(ctx context.Context) (*Meta, error) {
	m := &Meta{Masters: []string{}, Statuses: []string{}}
	// The pipeline's own master order, not alphabetical.
	rows, err := s.pool.Query(ctx, `
		select master from matches group by master
		order by array_position(array['general','cloud','ml'], master) nulls last, master`)
	if err != nil {
		return nil, err
	}
	m.Masters, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `select status from postings group by status order by 1`)
	if err != nil {
		return nil, err
	}
	if m.Statuses, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	return m, s.pool.QueryRow(ctx, `select count(*) from postings`).Scan(&m.Total)
}

func (s *Store) Stats(ctx context.Context) (*Stats, error) {
	st := &Stats{}
	var seen, scored, gated, applied int
	err := s.pool.QueryRow(ctx, `
		select (select count(*) from postings),
		       (select count(*) from matches),
		       (select count(*) from gate_scores),
		       (select count(*) from postings where coalesce(apply_state, '') <> '')
	`).Scan(&seen, &scored, &gated, &applied)
	if err != nil {
		return nil, err
	}
	st.Funnel = []FunnelStep{
		{"Seen", seen}, {"Scored", scored}, {"Gated", gated}, {"Applied", applied},
	}

	// Ten-point buckets, with empty bands kept so the chart keeps its x axis.
	st.Histogram = make([]HistBucket, 10)
	for i := range st.Histogram {
		st.Histogram[i] = HistBucket{Bucket: i * 10}
	}
	rows, err := s.pool.Query(ctx, `
		select least(score / 10, 9) as band, count(*)
		from matches group by band order by band`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var band, n int
		if err := rows.Scan(&band, &n); err != nil {
			return nil, err
		}
		if band >= 0 && band < 10 {
			st.Histogram[band].Count = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	mrows, err := s.pool.Query(ctx, `
		select master, count(*)::int,
		       round(avg(ats), 1)::float8,
		       round(avg(human), 1)::float8,
		       round(avg(total), 1)::float8
		from gate_scores group by master
		order by array_position(array['general','cloud','ml'], master) nulls last, master`)
	if err != nil {
		return nil, err
	}
	st.ByMaster, err = pgx.CollectRows(mrows, pgx.RowToStructByPos[MasterScore])
	if err != nil {
		return nil, err
	}
	if st.ByMaster == nil {
		st.ByMaster = []MasterScore{}
	}
	return st, nil
}

// sortColumns is an allow-list: the sort key never reaches SQL as free text.
var sortColumns = map[string]string{
	"score":   "m.score",
	"company": "p.company",
	"seen":    "p.first_seen",
}

// where builds the filter clause with numbered placeholders, so no user input
// is ever interpolated into SQL.
func (q Query) where() (string, []any) {
	var conds []string
	var args []any
	next := func() string { return fmt.Sprintf("$%d", len(args)+1) }

	if q.Master != "" {
		conds = append(conds, "m.master = "+next())
		args = append(args, q.Master)
	}
	if q.MinScore > 0 {
		conds = append(conds, "m.score >= "+next())
		args = append(args, q.MinScore)
	}
	if q.Status != "" {
		conds = append(conds, "p.status = "+next())
		args = append(args, q.Status)
	}
	if q.Text != "" {
		c := next()
		conds = append(conds, "(p.company ilike "+c+" or p.title ilike "+c+")")
		args = append(args, "%"+q.Text+"%")
	}
	if q.GatedOnly {
		conds = append(conds, "g.posting_id is not null")
	}
	if len(conds) == 0 {
		return "true", args
	}
	return strings.Join(conds, " and "), args
}

const briefSelect = `
	select p.id, p.company, p.title, p.url, p.locations, p.status, p.stage,
	       m.master, m.score,
	       g.ats, g.human, g.total, g.reachable,
	       extract(epoch from p.first_seen) * 1000
	from postings p
	left join matches m on m.posting_id = p.id
	left join gate_scores g on g.posting_id = p.id`

func scanBrief(rows pgx.Rows) ([]PostingBrief, error) {
	var out []PostingBrief
	for rows.Next() {
		var b PostingBrief
		var ats, human, total, seen *float64
		var reachable *bool
		if err := rows.Scan(&b.ID, &b.Company, &b.Title, &b.URL, &b.Locations, &b.Status,
			&b.Stage, &b.Master, &b.Score, &ats, &human, &total, &reachable, &seen); err != nil {
			return nil, err
		}
		if ats != nil || human != nil {
			b.Gate = &Gate{ATS: ats, Human: human, Total: total, Reachable: reachable}
		}
		if seen != nil {
			ms := int64(*seen)
			b.FirstSeen = &ms
		}
		if b.Locations == nil {
			b.Locations = []string{}
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Postings(ctx context.Context, q Query) (*Page[PostingBrief], error) {
	col, ok := sortColumns[q.Sort]
	if !ok {
		col = sortColumns["score"]
	}
	dir := "desc"
	if q.Dir == "asc" {
		dir = "asc"
	}
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 50
	}

	where, args := q.where()
	page := &Page[PostingBrief]{Limit: q.Limit, Offset: q.Offset, Items: []PostingBrief{}}

	countSQL := `select count(*) from postings p
		left join matches m on m.posting_id = p.id
		left join gate_scores g on g.posting_id = p.id
		where ` + where
	if err := s.pool.QueryRow(ctx, countSQL, args...).Scan(&page.Total); err != nil {
		return nil, err
	}

	// p.id is the tie-break: without it, rows that share a sort value can shift
	// between pages and the same posting is skipped or shown twice.
	sql := fmt.Sprintf("%s where %s order by %s %s nulls last, p.id asc limit $%d offset $%d",
		briefSelect, where, col, dir, len(args)+1, len(args)+2)
	rows, err := s.pool.Query(ctx, sql, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanBrief(rows)
	if err != nil {
		return nil, err
	}
	if items != nil {
		page.Items = items
	}
	return page, nil
}

// ErrNotFound is returned when no posting carries the requested id.
var ErrNotFound = fmt.Errorf("posting not found")

func (s *Store) Posting(ctx context.Context, id int64) (*PostingDetail, error) {
	rows, err := s.pool.Query(ctx, briefSelect+" where p.id = $1", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	briefs, err := scanBrief(rows)
	if err != nil {
		return nil, err
	}
	if len(briefs) == 0 {
		return nil, ErrNotFound
	}

	d := &PostingDetail{PostingBrief: briefs[0]}
	d.Match.Items = []MatchItem{}
	if err := s.pool.QueryRow(ctx,
		`select description from postings where id = $1`, id).Scan(&d.Description); err != nil {
		return nil, err
	}
	_ = s.pool.QueryRow(ctx, `select summary from matches where posting_id = $1`, id).Scan(&d.Match.Summary)
	_ = s.pool.QueryRow(ctx, `select why from gate_scores where posting_id = $1`, id).Scan(&d.GateWhy)

	krows, err := s.pool.Query(ctx,
		`select keyword, kind, status, coalesce(quote, '')
		 from match_keywords where posting_id = $1 order by id`, id)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(krows, pgx.RowToStructByPos[MatchItem])
	if err != nil {
		return nil, err
	}
	if items != nil {
		d.Match.Items = items
	}
	return d, nil
}
