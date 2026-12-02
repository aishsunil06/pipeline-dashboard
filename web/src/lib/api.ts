/**
 * Typed client for the pipeline API.
 *
 * This file is the CONTRACT between the UI and the Go service in server/.
 * Changing a shape here means changing internal/store/store.go to match.
 */

export type Master = "general" | "cloud" | "ml";

export interface GateScore {
  ats: number | null;
  human: number | null;
  total: number | null;
  reachable: boolean | null;
}

export interface PostingBrief {
  id: number;
  company: string;
  title: string;
  url: string;
  locations: string[];
  status: string;
  stage: string;
  master: Master | null;
  score: number | null;
  gate: GateScore | null;
  firstSeen: number;
}

export type KeywordStatus = "met" | "partial" | "missing";

export interface MatchItem {
  text: string;
  kind: "required" | "preferred" | string;
  status: KeywordStatus;
  quote?: string;
}

export interface PostingDetail extends PostingBrief {
  match: { summary: string | null; items: MatchItem[] };
  gateWhy: string | null;
  description: string;
}

export interface Stats {
  funnel: { stage: string; count: number }[];
  histogram: { bucket: number; count: number }[];
  byMaster: { master: Master; n: number; ats: number; human: number; total: number }[];
}

export interface Meta {
  masters: Master[];
  statuses: string[];
  total: number;
}

export interface PostingQuery {
  master?: Master | "";
  minScore?: number;
  status?: string;
  q?: string;
  gatedOnly?: boolean;
  sort?: "score" | "company" | "seen";
  dir?: "asc" | "desc";
  limit?: number;
  offset?: number;
}

export interface Page<T> {
  total: number;
  limit: number;
  offset: number;
  items: T[];
}

async function get<T>(path: string, params?: Record<string, unknown>): Promise<T> {
  const u = new URL(path, window.location.origin);
  for (const [k, v] of Object.entries(params ?? {})) {
    if (v === undefined || v === "" || v === false) continue;
    u.searchParams.set(k, v === true ? "1" : String(v));
  }
  const r = await fetch(u.pathname + u.search);
  if (!r.ok) throw new Error(`${r.status} ${r.statusText} for ${path}`);
  return (await r.json()) as T;
}

export const api = {
  meta: () => get<Meta>("/api/meta"),
  stats: () => get<Stats>("/api/stats"),
  postings: (q: PostingQuery) => get<Page<PostingBrief>>("/api/postings", { ...q }),
  posting: (id: number) => get<PostingDetail>(`/api/postings/${id}`),
};
