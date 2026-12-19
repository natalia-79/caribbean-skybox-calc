// Package api exposes the LandedTT rate engine over HTTP.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/calculator"
)

// Config controls HTTP behaviour.
type Config struct {
	AllowedOrigins []string
	Version        string
	QuoteStore     QuoteStore
	Logger         *slog.Logger
}

// QuoteStore optionally persists comparison requests and their best quote.
type QuoteStore interface {
	SaveQuote(ctx context.Context, rec QuoteRecord) error
	Ping(ctx context.Context) error
}

// QuoteRecord is a persisted comparison.
type QuoteRecord struct {
	ItemValueUSD  float64
	WeightLb      float64
	Category      string
	Destination   string
	FXRate        float64
	BestCourierID string
	BestTotalTTD  *float64
}

// Server wires routes, metrics and middleware.
type Server struct {
	engine  *calculator.Engine
	cfg     Config
	log     *slog.Logger
	started time.Time
	ready   atomic.Bool

	mu       sync.Mutex
	requests map[string]uint64
	errors   map[string]uint64
	duration map[string]float64
	quotes   atomic.Uint64
	stored   atomic.Uint64
}

// NewServer builds a server.
func NewServer(engine *calculator.Engine, cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	s := &Server{engine: engine, cfg: cfg, log: cfg.Logger, started: time.Now(),
		requests: map[string]uint64{}, errors: map[string]uint64{}, duration: map[string]float64{}}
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
	mux.HandleFunc("GET /api/v1/couriers", s.couriers)
	mux.HandleFunc("GET /api/v1/categories", s.categories)
	mux.HandleFunc("GET /api/v1/calculate", s.calculate)
	mux.HandleFunc("POST /api/v1/calculate", s.calculate)
	mux.HandleFunc("GET /api/v1/compare", s.compare)
	mux.HandleFunc("POST /api/v1/compare", s.compare)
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
	switch p {
	case "/healthz", "/readyz", "/metrics", "/api/v1/couriers", "/api/v1/categories", "/api/v1/calculate", "/api/v1/compare":
		return p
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
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": s.cfg.Version})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if !s.ready.Load() {
		writeError(w, http.StatusServiceUnavailable, "shutting down")
		return
	}
	if s.cfg.QuoteStore != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.cfg.QuoteStore.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready", "dataset_verified": s.engine.Dataset().LastVerifiedDate})
}

func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder
	b.WriteString("# HELP landedtt_build_info Build information.\n# TYPE landedtt_build_info gauge\n")
	fmt.Fprintf(&b, "landedtt_build_info{version=%q} 1\n", s.cfg.Version)
	b.WriteString("# HELP landedtt_uptime_seconds Seconds since the process started.\n# TYPE landedtt_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "landedtt_uptime_seconds %.3f\n", time.Since(s.started).Seconds())
	b.WriteString("# HELP landedtt_http_requests_total HTTP requests by method and route.\n# TYPE landedtt_http_requests_total counter\n")
	for k, v := range s.requests {
		method, route, _ := strings.Cut(k, " ")
		fmt.Fprintf(&b, "landedtt_http_requests_total{method=%q,route=%q} %d\n", method, route, v)
	}
	b.WriteString("# HELP landedtt_http_errors_total HTTP responses with status >= 400.\n# TYPE landedtt_http_errors_total counter\n")
	for k, v := range s.errors {
		method, route, _ := strings.Cut(k, " ")
		fmt.Fprintf(&b, "landedtt_http_errors_total{method=%q,route=%q} %d\n", method, route, v)
	}
	b.WriteString("# HELP landedtt_http_request_duration_seconds_sum Cumulative request duration by route.\n# TYPE landedtt_http_request_duration_seconds_sum counter\n")
	for k, v := range s.duration {
		fmt.Fprintf(&b, "landedtt_http_request_duration_seconds_sum{route=%q} %.6f\n", k, v)
	}
	b.WriteString("# HELP landedtt_comparisons_total Courier comparisons computed.\n# TYPE landedtt_comparisons_total counter\n")
	fmt.Fprintf(&b, "landedtt_comparisons_total %d\n", s.quotes.Load())
	b.WriteString("# HELP landedtt_quotes_persisted_total Comparison records written to the quote store.\n# TYPE landedtt_quotes_persisted_total counter\n")
	fmt.Fprintf(&b, "landedtt_quotes_persisted_total %d\n", s.stored.Load())
	_, _ = io.WriteString(w, b.String())
}

func (s *Server) couriers(w http.ResponseWriter, _ *http.Request) {
	d := s.engine.Dataset()
	type courierView struct {
		ID                string   `json:"id"`
		OfficialName      string   `json:"official_name"`
		WebsiteURL        string   `json:"website_url"`
		RatesPageURL      string   `json:"rates_page_url"`
		Currency          string   `json:"currency"`
		RateType          string   `json:"rate_type"`
		TransitTime       *string  `json:"transit_time"`
		DimensionalWeight bool     `json:"bills_dimensional_weight"`
		Ranked            bool     `json:"ranked"`
		DateVerified      string   `json:"date_verified"`
		Sources           []string `json:"sources"`
	}
	out := make([]courierView, 0, len(d.Couriers))
	for _, c := range d.Couriers {
		out = append(out, courierView{ID: c.ID, OfficialName: c.OfficialName, WebsiteURL: c.WebsiteURL, RatesPageURL: c.RatesPageURL,
			Currency: c.Currency, RateType: c.RateStructure.Type, TransitTime: c.TransitTime,
			DimensionalWeight: calculator.UsesDimensionalWeight(c.ID), Ranked: c.ID != "ezone", DateVerified: c.DateVerified, Sources: c.Sources})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "dataset_verified": d.LastVerifiedDate, "couriers": out,
		"fx": map[string]any{"pair": d.FXRate.Pair, "usd_selling_rate": d.FXRate.USDSellingRate, "source": d.FXRate.Source, "date": d.FXRate.LatestDateOnPage}})
}

func (s *Server) categories(w http.ResponseWriter, _ *http.Request) {
	d := s.engine.Dataset()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(d.Categories), "categories": d.Categories,
		"defaults": map[string]float64{"vat_pct": d.TaxRules.VAT.RatePct, "opt_pct": d.TaxRules.OnlinePurchaseTax.RatePct}})
}

// parseInputs reads inputs from a JSON body (POST) or query string (GET).
func (s *Server) parseInputs(r *http.Request) (calculator.Inputs, string, error) {
	in := calculator.Inputs{}
	courierID := ""
	if r.Method == http.MethodPost {
		body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 64<<10))
		if err != nil {
			return in, "", errors.New("request body too large")
		}
		var raw map[string]json.RawMessage
		if len(strings.TrimSpace(string(body))) > 0 {
			if err := json.Unmarshal(body, &raw); err != nil {
				return in, "", errors.New("invalid JSON body")
			}
		}
		// Accept both snake_case and the browser engine's camelCase keys.
		get := func(keys ...string) (json.RawMessage, bool) {
			for _, k := range keys {
				if v, ok := raw[k]; ok && string(v) != "null" {
					return v, true
				}
			}
			return nil, false
		}
		num := func(keys ...string) (*float64, error) {
			v, ok := get(keys...)
			if !ok {
				return nil, nil
			}
			var f float64
			if err := json.Unmarshal(v, &f); err != nil {
				return nil, fmt.Errorf("%s must be a number", keys[0])
			}
			return &f, nil
		}
		var perr error
		if v, err2 := num("item_value_usd", "itemValueUsd", "value"); err2 != nil {
			return in, "", err2
		} else if v != nil {
			in.ItemValueUSD = *v
		}
		if v, err2 := num("weight_lb", "weightLb", "weight"); err2 != nil {
			return in, "", err2
		} else if v != nil {
			in.WeightLb = *v
		}
		if v, ok := get("category"); ok {
			if perr = json.Unmarshal(v, &in.Category); perr != nil {
				return in, "", errors.New("category must be a string")
			}
		}
		if v, ok := get("destination", "dest"); ok {
			if perr = json.Unmarshal(v, &in.Destination); perr != nil {
				return in, "", errors.New("destination must be a string")
			}
		}
		if v, ok := get("pre_alerted", "preAlerted"); ok {
			var b bool
			if perr = json.Unmarshal(v, &b); perr != nil {
				return in, "", errors.New("pre_alerted must be a boolean")
			}
			in.PreAlerted = &b
		}
		for _, f := range []struct {
			keys []string
			dst  **float64
		}{
			{[]string{"custom_duty_pct", "customDutyPct"}, &in.CustomDutyPct},
			{[]string{"custom_opt_pct", "customOptPct"}, &in.CustomOptPct},
			{[]string{"custom_vat_pct", "customVatPct"}, &in.CustomVatPct},
			{[]string{"fx_rate", "fxRate", "fx"}, &in.FXRate},
		} {
			v, err2 := num(f.keys...)
			if err2 != nil {
				return in, "", err2
			}
			*f.dst = v
		}
		if v, ok := get("dimensions"); ok {
			var d calculator.Dimensions
			if perr = json.Unmarshal(v, &d); perr != nil {
				return in, "", errors.New("dimensions must be an object with length_in, width_in and height_in")
			}
			in.Dimensions = &d
		} else {
			l, _ := num("length_in")
			wd, _ := num("width_in")
			h, _ := num("height_in")
			if l != nil || wd != nil || h != nil {
				d := calculator.Dimensions{}
				if l != nil {
					d.LengthIn = *l
				}
				if wd != nil {
					d.WidthIn = *wd
				}
				if h != nil {
					d.HeightIn = *h
				}
				in.Dimensions = &d
			}
		}
		if v, ok := get("courier_id", "courierId", "courier"); ok {
			_ = json.Unmarshal(v, &courierID)
		}
		return s.normalize(in, courierID)
	}

	q := r.URL.Query()
	pf := func(keys ...string) (*float64, error) {
		for _, k := range keys {
			if v := q.Get(k); v != "" {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return nil, fmt.Errorf("%s must be a number", k)
				}
				return &f, nil
			}
		}
		return nil, nil
	}
	var err error
	if v, e := pf("item_value_usd", "value"); e != nil {
		err = e
	} else if v != nil {
		in.ItemValueUSD = *v
	}
	if v, e := pf("weight_lb", "weight"); e != nil {
		err = e
	} else if v != nil {
		in.WeightLb = *v
	}
	if err != nil {
		return in, "", err
	}
	in.Category = q.Get("category")
	in.Destination = q.Get("destination")
	if in.Destination == "" {
		in.Destination = q.Get("dest")
	}
	if v := q.Get("pre_alerted"); v != "" {
		b := v == "1" || strings.EqualFold(v, "true")
		in.PreAlerted = &b
	} else if v := q.Get("prealert"); v != "" {
		b := v != "0"
		in.PreAlerted = &b
	}
	for _, f := range []struct {
		keys []string
		dst  **float64
	}{
		{[]string{"custom_duty_pct", "duty"}, &in.CustomDutyPct},
		{[]string{"custom_opt_pct", "opt"}, &in.CustomOptPct},
		{[]string{"custom_vat_pct", "vat"}, &in.CustomVatPct},
		{[]string{"fx_rate", "fx"}, &in.FXRate},
	} {
		v, e := pf(f.keys...)
		if e != nil {
			return in, "", e
		}
		*f.dst = v
	}
	l, e1 := pf("length_in")
	wd, e2 := pf("width_in")
	h, e3 := pf("height_in")
	if e1 != nil || e2 != nil || e3 != nil {
		return in, "", errors.New("dimensions must be numbers")
	}
	if l != nil || wd != nil || h != nil {
		d := calculator.Dimensions{}
		if l != nil {
			d.LengthIn = *l
		}
		if wd != nil {
			d.WidthIn = *wd
		}
		if h != nil {
			d.HeightIn = *h
		}
		in.Dimensions = &d
	}
	courierID = q.Get("courier_id")
	if courierID == "" {
		courierID = q.Get("courier")
	}
	return s.normalize(in, courierID)
}

func (s *Server) normalize(in calculator.Inputs, courierID string) (calculator.Inputs, string, error) {
	if in.Category == "" {
		in.Category = "Clothing / apparel"
	}
	if in.WeightLb == 0 {
		in.WeightLb = 2
	}
	if in.Destination == "" {
		in.Destination = "trinidad"
	}
	in.Destination = strings.ToLower(in.Destination)
	if in.PreAlerted == nil {
		t := true
		in.PreAlerted = &t
	}
	if in.FXRate == nil {
		fx := s.engine.Dataset().FXRate.USDSellingRate
		in.FXRate = &fx
	}
	switch {
	case in.ItemValueUSD < 0:
		return in, "", errors.New("item_value_usd must be zero or greater")
	case in.ItemValueUSD > 1_000_000:
		return in, "", errors.New("item_value_usd exceeds the supported maximum of 1,000,000")
	case in.WeightLb <= 0:
		return in, "", errors.New("weight_lb must be greater than zero")
	case in.WeightLb > 1000:
		return in, "", errors.New("weight_lb exceeds the supported maximum of 1000")
	case in.Destination != "trinidad" && in.Destination != "tobago":
		return in, "", errors.New("destination must be trinidad or tobago")
	case *in.FXRate <= 0 || *in.FXRate > 100:
		return in, "", errors.New("fx_rate must be between 0 and 100")
	}
	for _, p := range []*float64{in.CustomDutyPct, in.CustomOptPct, in.CustomVatPct} {
		if p != nil && (*p < 0 || *p > 100) {
			return in, "", errors.New("custom tax percentages must be between 0 and 100")
		}
	}
	if in.Category != "custom" {
		if _, ok := s.engine.Dataset().CategoryByName(in.Category); !ok {
			return in, "", fmt.Errorf("unknown category %q", in.Category)
		}
	}
	if d := in.Dimensions; d != nil {
		if d.LengthIn < 0 || d.WidthIn < 0 || d.HeightIn < 0 || d.LengthIn > 200 || d.WidthIn > 200 || d.HeightIn > 200 {
			return in, "", errors.New("dimensions must be between 0 and 200 inches")
		}
		if !d.Complete() {
			return in, "", errors.New("dimensions require positive length_in, width_in and height_in")
		}
	}
	return in, courierID, nil
}

func (s *Server) calculate(w http.ResponseWriter, r *http.Request) {
	in, courierID, err := s.parseInputs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if courierID == "" {
		writeError(w, http.StatusBadRequest, "courier_id is required")
		return
	}
	q, err := s.engine.QuoteCourier(courierID, in)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.quotes.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"inputs": in, "quote": q, "engine": "landedtt-rate-engine", "version": s.cfg.Version})
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	in, _, err := s.parseInputs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res := s.engine.Compare(in)
	s.quotes.Add(1)
	if s.cfg.QuoteStore != nil {
		rec := QuoteRecord{ItemValueUSD: in.ItemValueUSD, WeightLb: in.WeightLb, Category: in.Category, Destination: in.Destination, FXRate: *in.FXRate}
		if res.Best != nil {
			rec.BestCourierID = res.Best.CourierID
			rec.BestTotalTTD = res.Best.GrandTotalTTD
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		if err := s.cfg.QuoteStore.SaveQuote(ctx, rec); err != nil {
			s.log.Warn("quote store write failed", "error", err)
		} else {
			s.stored.Add(1)
		}
		cancel()
	}
	writeJSON(w, http.StatusOK, res)
}
