// Command api serves the dashboard's JSON API from PostgreSQL.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aishsunil06/pipeline-dashboard/server/internal/httpapi"
	"github.com/aishsunil06/pipeline-dashboard/server/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	healthcheck := flag.Bool("healthcheck", false, "probe the local server and exit; for container health checks")
	dsn := flag.String("dsn", envOr("DATABASE_URL",
		"postgres://pipeline:pipeline@127.0.0.1:5432/pipeline"), "PostgreSQL connection string")
	flag.Parse()

	if *healthcheck {
		os.Exit(probe(*addr))
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		log.Error("connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// A database that is not up yet is not a reason to exit: /readyz keeps the
	// instance out of service until the first successful ping, which avoids a
	// restart loop while the database is still starting.
	if err := pool.Ping(ctx); err != nil {
		log.Warn("database not reachable yet; staying out of service", "err", err)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(store.New(pool), log).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}

// probe is the container health check: the image has no shell or curl, so the
// binary checks itself.
func probe(addr string) int {
	if h, p, err := net.SplitHostPort(addr); err == nil && (h == "" || h == "0.0.0.0" || h == "::") {
		addr = net.JoinHostPort("127.0.0.1", p)
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + addr + "/readyz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
