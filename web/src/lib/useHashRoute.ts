import { useEffect, useState } from "react";

export type Route =
  | { name: "overview" }
  | { name: "postings" }
  | { name: "posting"; id: number };

export function parseHash(hash: string): Route {
  const h = hash.replace(/^#\/?/, "");
  const m = /^posting\/(\d+)$/.exec(h);
  if (m) return { name: "posting", id: Number(m[1]) };
  if (h === "postings") return { name: "postings" };
  return { name: "overview" };
}

export function hrefFor(r: Route): string {
  if (r.name === "posting") return `#/posting/${r.id}`;
  return r.name === "postings" ? "#/postings" : "#/overview";
}

/** Hash routing: no dependency, and every view gets a shareable URL. */
export function useHashRoute(): [Route, (r: Route) => void] {
  const [route, setRoute] = useState<Route>(() => parseHash(window.location.hash));
  useEffect(() => {
    const on = () => setRoute(parseHash(window.location.hash));
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);
  const go = (r: Route) => {
    window.location.hash = hrefFor(r);
  };
  return [route, go];
}
