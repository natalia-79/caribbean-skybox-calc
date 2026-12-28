package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/check"
	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/rules"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	rs, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(check.New(rs), Config{AllowedOrigins: []string{"https://landedtt.example", "*x"}, Version: "test"})
	return s, s.Handler()
}

func do(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndReady(t *testing.T) {
	s, h := newTestServer(t)
	rec := do(h, "GET", "/healthz", "", nil)
	if rec.Code != 200 {
		t.Fatalf("healthz = %d", rec.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["service"] != "import-compliance" || body["ruleset_status"] != "sample" || body["version"] != "test" {
		t.Fatalf("healthz body = %v", body)
	}
	if rec := do(h, "GET", "/readyz", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ready") {
		t.Fatalf("readyz = %d %s", rec.Code, rec.Body)
	}
	s.SetReady(false)
	if rec := do(h, "GET", "/readyz", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz after drain = %d", rec.Code)
	}
}

func TestRulesEndpoints(t *testing.T) {
	_, h := newTestServer(t)
	rec := do(h, "GET", "/api/v1/compliance/rules", "", nil)
	if rec.Code != 200 {
		t.Fatalf("rules = %d", rec.Code)
	}
	var rs rules.Ruleset
	if err := json.Unmarshal(rec.Body.Bytes(), &rs); err != nil {
		t.Fatal(err)
	}
	if rs.Status != "sample" || len(rs.Rules) == 0 {
		t.Fatalf("rules body = %+v", rs)
	}
	if rec := do(h, "GET", "/api/v1/compliance/rules/alcohol", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Alcoholic") {
		t.Fatalf("rule alcohol = %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/v1/compliance/rules/missing", "", nil); rec.Code != 404 {
		t.Fatalf("missing rule = %d", rec.Code)
	}
	if rec := do(h, "GET", "/nope", "", nil); rec.Code != 404 || !strings.Contains(rec.Body.String(), "not found") {
		t.Fatalf("unknown path = %d %s", rec.Code, rec.Body)
	}
}

func TestCheckEndpoint(t *testing.T) {
	_, h := newTestServer(t)
	jsonHdr := map[string]string{"Content-Type": "application/json"}
	cases := []struct {
		name    string
		body    string
		headers map[string]string
		status  int
		want    string
	}{
		{"restricted", `{"items":[{"description":"wifi router","hs_code":"8517.62"}]}`, jsonHdr, 200, `"outcome":"restricted"`},
		{"prohibited", `{"items":[{"description":"counterfeit shoes"}]}`, jsonHdr, 200, `"outcome":"prohibited"`},
		{"no content type", `{"items":[{"description":"rum"}]}`, nil, 200, `"required_permits"`},
		{"charset", `{"items":[{"description":"rum"}]}`, map[string]string{"Content-Type": "application/json; charset=utf-8"}, 200, `"checklist"`},
		{"empty items", `{"items":[]}`, jsonHdr, 400, "at least one item"},
		{"invalid item", `{"items":[{"quantity":2}]}`, jsonHdr, 400, "description, hs_code or category is required"},
		{"bad hs", `{"items":[{"hs_code":"zz"}]}`, jsonHdr, 400, "hs_code must contain"},
		{"malformed json", `{"items":[`, jsonHdr, 400, "invalid JSON body"},
		{"unknown field", `{"items":[{"description":"rum"}],"colour":"red"}`, jsonHdr, 400, "unknown field"},
		{"trailing data", `{"items":[{"description":"rum"}]} {}`, jsonHdr, 400, "unexpected data"},
		{"wrong content type", `{"items":[]}`, map[string]string{"Content-Type": "text/plain"}, 415, "application/json"},
		{"too large", `{"items":[{"description":"` + strings.Repeat("a", MaxBodyBytes) + `"}]}`, jsonHdr, 413, "too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(h, "POST", "/api/v1/compliance/check", tc.body, tc.headers)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("body %s does not contain %q", rec.Body, tc.want)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("content type = %q", ct)
			}
		})
	}
	if rec := do(h, "GET", "/api/v1/compliance/check", "", nil); rec.Code != 404 && rec.Code != 405 {
		t.Fatalf("GET check = %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	rs, _ := rules.Load()
	s := NewServer(check.New(rs), Config{AllowedOrigins: []string{"https://landedtt.example"}})
	h := s.Handler()
	rec := do(h, "OPTIONS", "/api/v1/compliance/check", "", map[string]string{"Origin": "https://landedtt.example"})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "https://landedtt.example" {
		t.Fatalf("preflight = %d %v", rec.Code, rec.Header())
	}
	rec = do(h, "GET", "/healthz", "", map[string]string{"Origin": "https://evil.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("disallowed origin received CORS header")
	}
	s2 := NewServer(check.New(rs), Config{})
	if rec := do(s2.Handler(), "GET", "/healthz", "", nil); rec.Code != 200 {
		t.Fatalf("defaults: %d", rec.Code)
	}
}

func TestMetricsAndConcurrency(t *testing.T) {
	_, h := newTestServer(t)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := fmt.Sprintf(`{"items":[{"description":"item %d rum"}]}`, i)
			if rec := do(h, "POST", "/api/v1/compliance/check", body, nil); rec.Code != 200 {
				t.Errorf("check = %d", rec.Code)
			}
			do(h, "GET", "/api/v1/compliance/rules/x"+fmt.Sprint(i), "", nil)
			do(h, "POST", "/api/v1/compliance/check", "{}", nil)
		}(i)
	}
	wg.Wait()
	rec := do(h, "GET", "/metrics", "", nil)
	if rec.Code != 200 {
		t.Fatalf("metrics = %d", rec.Code)
	}
	out := rec.Body.String()
	for _, want := range []string{
		"import_compliance_checks_total 32",
		`import_compliance_outcomes_total{outcome="restricted"} 32`,
		`route="/api/v1/compliance/rules/{id}"`,
		"import_compliance_rules 18",
		"import_compliance_errors_total",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics missing %q:\n%s", want, out)
		}
	}
}
