// Package api exposes the import-compliance checker over HTTP.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/check"
)

// MaxBodyBytes limits request bodies.
const MaxBodyBytes = 1 << 20

// Config controls HTTP behaviour.
type Config struct {
	AllowedOrigins []string
	Version        string
	Logger         *slog.Logger
}

// Server wires routes, metrics and middleware.
type Server struct {
	checker *check.Checker
	cfg     Config
	log     *slog.Logger
	started time.Time
	ready   atomic.Bool

	mu       sync.Mutex
	requests map[string]uint64
	errors   map[string]uint64
	duration map[string]float64
	checks   atomic.Uint64
	outcomes map[string]uint64
}

// NewServer builds a server.
func NewServer(checker *check.Checker, cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	s := &Server{checker: checker, cfg: cfg, log: cfg.Logger, started: time.Now(),
		requests: map[string]uint64{}, errors: map[string]uint64{}, duration: map[string]float64{}, outcomes: map[string]uint64{}}
	s.ready.Store(true)
	return s
}

// SetReady toggles readiness, e.g. during shutdown.
func (s *Server) SetReady(v bool) { s.ready.Store(v) }

// Handler returns the root HTTP handler with middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /metrics", s.metrics)
	mux.HandleFunc("GET /api/v1/compliance/rules", s.rules)
	mux.HandleFunc("GET /api/v1/compliance/rules/{id}", s.rule)
	mux.HandleFunc("POST /api/v1/compliance/check", s.checkCart)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return s.recoverer(s.cors(s.observe(mux)))
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func routeName(p string) string {
	switch {
	case p == "/healthz", p == "/readyz", p == "/metrics", p == "/api/v1/compliance/rules", p == "/api/v1/compliance/check":
		return p
	case strings.HasPrefix(p, "/api/v1/compliance/rules/"):
		return "/api/v1/compliance/rules/{id}"
	}
	return "other"
}

func (s *Server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		route := routeName(r.URL.Path)
		elapsed := time.Since(start)
		s.mu.Lock()
		s.requests[r.Method+" "+route]++
		if sw.status >= 400 {
			s.errors[r.Method+" "+route]++
		}
		s.duration[route] += elapsed.Seconds()
		s.mu.Unlock()
		if route != "/metrics" && route != "/healthz" && route != "/readyz" {
			s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "duration_ms", float64(elapsed.Microseconds())/1000)
		}
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.originAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originAllowed(origin string) bool {
	for _, o := range s.cfg.AllowedOrigins {
		if o == "*" || strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "error", fmt.Sprint(rec), "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string, details ...string) {
	body := map[string]any{"error": msg}
	if len(details) > 0 {
		body["details"] = details
	}
	writeJSON(w, status, body)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	rs := s.checker.Ruleset()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "service": "import-compliance", "version": s.cfg.Version,
		"ruleset": rs.ID, "ruleset_version": rs.Version, "ruleset_status": rs.Status,
		"uptime_seconds": int(time.Since(s.started).Seconds()),
	})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if !s.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	rs := s.checker.Ruleset()
	writeJSON(w, http.StatusOK, rs)
}

func (s *Server) rule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rule := s.checker.Ruleset().Find(id)
	if rule == nil {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) checkCart(w http.ResponseWriter, r *http.Request) {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	body := http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	var req check.Request
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid JSON body", err.Error())
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body", "unexpected data after JSON object")
		return
	}
	res, err := s.checker.Check(req)
	if err != nil {
		var ve *check.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "invalid request", ve.Problems...)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.checks.Add(1)
	s.mu.Lock()
	s.outcomes[string(res.Outcome)]++
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	b.WriteString("# HELP import_compliance_requests_total HTTP requests by method and route.\n")
	b.WriteString("# TYPE import_compliance_requests_total counter\n")
	for _, k := range sortedKeys(s.requests) {
		method, route, _ := strings.Cut(k, " ")
		fmt.Fprintf(&b, "import_compliance_requests_total{method=%q,route=%q} %d\n", method, route, s.requests[k])
	}
	b.WriteString("# HELP import_compliance_errors_total HTTP responses with status >= 400.\n")
	b.WriteString("# TYPE import_compliance_errors_total counter\n")
	for _, k := range sortedKeys(s.errors) {
		method, route, _ := strings.Cut(k, " ")
		fmt.Fprintf(&b, "import_compliance_errors_total{method=%q,route=%q} %d\n", method, route, s.errors[k])
	}
	b.WriteString("# HELP import_compliance_request_duration_seconds_sum Cumulative request duration by route.\n")
	b.WriteString("# TYPE import_compliance_request_duration_seconds_sum counter\n")
	for _, k := range sortedKeys(s.duration) {
		fmt.Fprintf(&b, "import_compliance_request_duration_seconds_sum{route=%q} %g\n", k, s.duration[k])
	}
	b.WriteString("# HELP import_compliance_checks_total Carts screened.\n")
	b.WriteString("# TYPE import_compliance_checks_total counter\n")
	fmt.Fprintf(&b, "import_compliance_checks_total %d\n", s.checks.Load())
	b.WriteString("# HELP import_compliance_outcomes_total Screened carts by overall outcome.\n")
	b.WriteString("# TYPE import_compliance_outcomes_total counter\n")
	for _, k := range sortedKeys(s.outcomes) {
		fmt.Fprintf(&b, "import_compliance_outcomes_total{outcome=%q} %d\n", k, s.outcomes[k])
	}
	fmt.Fprintf(&b, "# HELP import_compliance_rules Number of rules in the loaded ruleset.\n# TYPE import_compliance_rules gauge\nimport_compliance_rules %d\n", len(s.checker.Ruleset().Rules))
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = io.WriteString(w, b.String())
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
