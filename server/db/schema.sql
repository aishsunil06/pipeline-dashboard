-- Pipeline dashboard schema.
--
-- The SQLite source keeps the scoring results as JSON blobs on the postings
-- row. Here they are split into real tables so the dashboard's aggregates are
-- ordinary SQL: keyword coverage is a GROUP BY over match_keywords rather than
-- a scan of JSON arrays.

create table if not exists postings (
    id          bigint primary key,
    company     text        not null,
    title       text        not null,
    url         text        not null default '',
    locations   text[]      not null default '{}',
    status      text        not null,
    stage       text        not null default '',
    apply_state text,
    description text        not null default '',
    first_seen  timestamptz,
    last_seen   timestamptz
);

-- One keyword-match result per posting: which master fitted best, and how well.
create table if not exists matches (
    posting_id bigint primary key references postings (id) on delete cascade,
    master     text    not null,
    score      integer not null check (score between 0 and 100),
    summary    text,
    model      text,
    scored_at  timestamptz
);

-- The frozen keyword list the reviewer scored against, one row per keyword.
create table if not exists match_keywords (
    id         bigserial primary key,
    posting_id bigint not null references postings (id) on delete cascade,
    keyword    text   not null,
    kind       text   not null,
    status     text   not null check (status in ('met', 'partial', 'missing')),
    quote      text
);

-- The independent reviewer's score, out of 50 per half, taken before tailoring.
create table if not exists gate_scores (
    posting_id bigint primary key references postings (id) on delete cascade,
    master     text          not null,
    ats        numeric(5, 2) not null check (ats between 0 and 50),
    human      numeric(5, 2) not null check (human between 0 and 50),
    total      numeric(6, 2) generated always as (ats + human) stored,
    reachable  boolean       not null,
    why        text,
    model      text,
    cost       numeric(10, 6)
);

create index if not exists matches_score      on matches (score desc);
create index if not exists matches_master     on matches (master, score desc);
create index if not exists postings_status    on postings (status);
create index if not exists postings_applied   on postings (apply_state) where apply_state is not null;
create index if not exists postings_company   on postings (lower(company));
create index if not exists postings_title     on postings (lower(title));
create index if not exists keywords_posting   on match_keywords (posting_id);
create index if not exists keywords_status    on match_keywords (status, keyword);
create index if not exists gate_master        on gate_scores (master);
