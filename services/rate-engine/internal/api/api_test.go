package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/calculator"
	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/tariff"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	d, err := tariff.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(calculator.New(d), Config{AllowedOrigins: []string{"https://landedtt.example"}, Version: "test",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return s, s.Handler()
}

func do(h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndReady(t *testing.T) {
	s, h := newTestServer(t)
	for _, p := range []string{"/healthz", "/readyz"} {
		rec := do(h, http.MethodGet, p, "", nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", p, rec.Code)
		}
	}
	s.SetReady(false)
	if rec := do(h, http.MethodGet, "/readyz", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz during shutdown: status %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/healthz", "", nil); rec.Code != http.StatusOK {
		t.Errorf("healthz should stay healthy during shutdown: status %d", rec.Code)
	}
}

func TestCouriersAndCategories(t *testing.T) {
	_, h := newTestServer(t)
	rec := do(h, http.MethodGet, "/api/v1/couriers", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("couriers status %d", rec.Code)
	}
	var body struct {
		Count    int `json:"count"`
		Couriers []struct {
			ID string `json:"id"`
		} `json:"couriers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 13 || len(body.Couriers) != 13 {
		t.Errorf("expected 13 couriers, got %d", body.Count)
	}
	rec = do(h, http.MethodGet, "/api/v1/categories", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Jewellery / watches") {
		t.Errorf("categories: %d %s", rec.Code, rec.Body.String())
	}
}

func TestComparePostAndGet(t *testing.T) {
	_, h := newTestServer(t)
	rec := do(h, http.MethodPost, "/api/v1/compare", `{"item_value_usd":80,"weight_lb":2,"category":"Clothing / apparel","destination":"trinidad"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare status %d: %s", rec.Code, rec.Body.String())
	}
	var res calculator.Comparison
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Ranked) != 12 || res.Best == nil {
		t.Errorf("ranked=%d best=%v", len(res.Ranked), res.Best)
	}
	if res.DutyPct != 20 || res.OptPct != 7 || res.VatPct != 12.5 {
		t.Errorf("tax rates %v %v %v", res.DutyPct, res.OptPct, res.VatPct)
	}

	get := do(h, http.MethodGet, "/api/v1/compare?value=80&weight=2&category=Clothing%20%2F%20apparel&dest=trinidad&fx=6.7716&prealert=1", "", nil)
	if get.Code != http.StatusOK {
		t.Fatalf("GET compare status %d: %s", get.Code, get.Body.String())
	}
	camel := do(h, http.MethodPost, "/api/v1/compare", `{"itemValueUsd":80,"weightLb":2,"category":"Clothing / apparel","destination":"trinidad","fxRate":6.7716,"preAlerted":true}`, nil)
	var a, b calculator.Comparison
	_ = json.Unmarshal(get.Body.Bytes(), &a)
	_ = json.Unmarshal(camel.Body.Bytes(), &b)
	if *a.Best.GrandTotalTTD != *b.Best.GrandTotalTTD || *a.Best.GrandTotalTTD != *res.Best.GrandTotalTTD {
		t.Errorf("GET/camelCase/snake_case results differ: %v %v %v", *a.Best.GrandTotalTTD, *b.Best.GrandTotalTTD, *res.Best.GrandTotalTTD)
	}
}

func TestCalculate(t *testing.T) {
	_, h := newTestServer(t)
	rec := do(h, http.MethodPost, "/api/v1/calculate", `{"courier_id":"jetpak","item_value_usd":80,"weight_lb":3}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("calculate status %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Quote calculator.CourierQuote `json:"quote"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Quote.CourierID != "jetpak" || body.Quote.GrandTotalTTD == nil {
		t.Errorf("unexpected quote %+v", body.Quote)
	}
	if rec := do(h, http.MethodGet, "/api/v1/calculate?courier_id=swiftbox&weight_lb=2&item_value_usd=50", "", nil); rec.Code != http.StatusOK {
		t.Errorf("GET calculate status %d", rec.Code)
	}
	if rec := do(h, http.MethodPost, "/api/v1/calculate", `{"weight_lb":2}`, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("missing courier should be 400, got %d", rec.Code)
	}
	if rec := do(h, http.MethodPost, "/api/v1/calculate", `{"courier_id":"nope","weight_lb":2}`, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown courier should be 404, got %d", rec.Code)
	}
}

func TestValidationErrors(t *testing.T) {
	_, h := newTestServer(t)
	cases := []struct {
		body string
	}{
		{`{"weight_lb":-1}`},
		{`{"item_value_usd":-5,"weight_lb":2}`},
		{`{"weight_lb":2,"destination":"grenada"}`},
		{`{"weight_lb":2,"category":"Spaceships"}`},
		{`{"weight_lb":2,"fx_rate":-1}`},
		{`{"weight_lb":2,"category":"custom","custom_duty_pct":150}`},
		{`{"weight_lb":2,"dimensions":{"length_in":10,"width_in":0,"height_in":5}}`},
		{`{"weight_lb":"heavy"}`},
		{`{not json`},
	}
	for _, c := range cases {
		rec := do(h, http.MethodPost, "/api/v1/compare", c.body, nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d (%s)", c.body, rec.Code, rec.Body.String())
		}
	}
	if rec := do(h, http.MethodGet, "/api/v1/compare?weight=abc", "", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad query number should be 400, got %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/api/v1/compare", "", nil); rec.Code != http.StatusOK {
		t.Errorf("empty query should use defaults, got %d", rec.Code)
	}
}

func TestMetricsAndNotFound(t *testing.T) {
	_, h := newTestServer(t)
	do(h, http.MethodPost, "/api/v1/compare", `{"weight_lb":2}`, nil)
	rec := do(h, http.MethodGet, "/metrics", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status %d", rec.Code)
	}
	text := rec.Body.String()
	for _, want := range []string{"landedtt_http_requests_total", "landedtt_comparisons_total 1", "# TYPE landedtt_uptime_seconds gauge"} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics missing %q:\n%s", want, text)
		}
	}
	if rec := do(h, http.MethodGet, "/nope", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown path should be 404, got %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	_, h := newTestServer(t)
	rec := do(h, http.MethodGet, "/api/v1/couriers", "", map[string]string{"Origin": "https://landedtt.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://landedtt.example" {
		t.Errorf("allowed origin not echoed: %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	rec = do(h, http.MethodGet, "/api/v1/couriers", "", map[string]string{"Origin": "https://evil.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("disallowed origin should not be echoed")
	}
	rec = do(h, http.MethodOptions, "/api/v1/compare", "", map[string]string{"Origin": "https://landedtt.example"})
	if rec.Code != http.StatusNoContent {
		t.Errorf("preflight status %d", rec.Code)
	}
}
