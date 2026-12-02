import { Overview } from "./views/Overview";
import { Postings } from "./views/Postings";
import { PostingDetail } from "./views/PostingDetail";
import { useHashRoute } from "./lib/useHashRoute";

export default function App() {
  const [route, go] = useHashRoute();
  const onPostings = route.name === "postings" || route.name === "posting";

  return (
    <div className="app">
      <header className="top">
        <h1>Pipeline Dashboard</h1>
        <span className="sub">resume pipeline · read-only view of jobs.db</span>
      </header>

      <nav className="tabs">
        <button aria-current={route.name === "overview"} onClick={() => go({ name: "overview" })}>
          Overview
        </button>
        <button aria-current={onPostings} onClick={() => go({ name: "postings" })}>
          Postings
        </button>
      </nav>

      {route.name === "posting" ? (
        <PostingDetail id={route.id} onBack={() => go({ name: "postings" })} />
      ) : route.name === "postings" ? (
        <Postings onOpen={(id) => go({ name: "posting", id })} />
      ) : (
        <Overview />
      )}
    </div>
  );
}
