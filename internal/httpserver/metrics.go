package httpserver

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "voteserver_http_requests_total",
		Help: "Total HTTP requests, labelled by path and status code.",
	}, []string{"path", "code"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "voteserver_http_duration_seconds",
		Help:    "HTTP handler latency in seconds.",
		Buckets: prometheus.ExponentialBuckets(0.001, 2, 12),
	}, []string{"path"})
)

type statusRecorder struct {
	http.ResponseWriter
	code    int
	written bool
}

func (s *statusRecorder) WriteHeader(c int) {
	if !s.written {
		s.code = c
		s.written = true
	}
	s.ResponseWriter.WriteHeader(c)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.written {
		s.code = http.StatusOK
		s.written = true
	}
	return s.ResponseWriter.Write(b)
}

// 记录请求次数和耗时
// pathLabel 用作指标标签，避免标签数量爆炸
// 这里传路由模板（例如 "/api/vote"），不传完整 URL
func MetricsMiddleware(pathLabel string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		httpRequests.WithLabelValues(pathLabel, strconv.Itoa(rec.code)).Inc()
		httpDuration.WithLabelValues(pathLabel).Observe(time.Since(start).Seconds())
	})
}
