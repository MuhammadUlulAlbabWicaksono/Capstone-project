package metrics

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	HTTPRequestsTotal    *prometheus.CounterVec
	HTTPRequestDuration  *prometheus.HistogramVec
	CacheOperationsTotal *prometheus.CounterVec
	QueueDepth           prometheus.Gauge
	DBOperationDuration  *prometheus.HistogramVec
}

func New(reg *prometheus.Registry) *Metrics {
	m := &Metrics{
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bank",
			Subsystem: "api",
			Name:      "http_requests_total",
			Help:      "Total HTTP requests by method, path, and status.",
		}, []string{"method", "path", "status"}),
		HTTPRequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bank",
			Subsystem: "api",
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request duration in seconds.",
			Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		}, []string{"method", "path"}),
		CacheOperationsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bank",
			Subsystem: "cache",
			Name:      "operations_total",
			Help:      "Cache operation count by result and key type.",
		}, []string{"result", "key_type"}),
		QueueDepth: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bank",
			Subsystem: "queue",
			Name:      "depth",
			Help:      "Current RabbitMQ queue depth.",
		}),
		DBOperationDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bank",
			Subsystem: "db",
			Name:      "operation_duration_seconds",
			Help:      "Database operation duration by operation and status.",
			Buckets:   []float64{0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5},
		}, []string{"operation", "status"}),
	}

	reg.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDuration,
		m.CacheOperationsTotal,
		m.QueueDepth,
		m.DBOperationDuration,
	)

	return m
}

func Handler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func Middleware(m *Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)

			status := strconv.Itoa(sw.status)
			path := normalizePath(r.URL.Path)
			method := r.Method

			m.HTTPRequestsTotal.WithLabelValues(method, path, status).Inc()
			m.HTTPRequestDuration.WithLabelValues(method, path).Observe(time.Since(start).Seconds())
		})
	}
}

func ObserveDB(m *Metrics, op string, started time.Time, err error) {
	status := "ok"
	if err != nil {
		status = "error"
	}
	m.DBOperationDuration.WithLabelValues(op, status).Observe(time.Since(started).Seconds())
}

func normalizePath(path string) string {
	if strings.HasPrefix(path, "/transactions/") {
		return "/transactions/:id"
	}
	if strings.HasPrefix(path, "/users/") && strings.HasSuffix(path, "/balance") {
		return "/users/:id/balance"
	}
	return path
}
