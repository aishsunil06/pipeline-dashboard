package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics the service publishes on /metrics. Route is the matched pattern, not
// the raw path, so a per-posting request does not create a new series per id.
var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "pipeline_http_requests_total",
		Help: "HTTP requests by route and status code.",
	}, []string{"route", "method", "status"})

	duration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "pipeline_http_request_duration_seconds",
		Help:    "HTTP request duration by route.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
	}, []string{"route"})

	inFlight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "pipeline_http_requests_in_flight",
		Help: "Requests currently being served.",
	})
)

// statusRecorder captures the code so the counter can label by it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// observe wraps a handler with the three metrics above.
func observe(route string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		inFlight.Inc()
		defer inFlight.Dec()

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next(rec, r)

		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		duration.WithLabelValues(route).Observe(time.Since(start).Seconds())
		requests.WithLabelValues(route, r.Method, strconv.Itoa(rec.status)).Inc()
	}
}
