package quotes

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var (
	alice = strings.Repeat("a", 64)
	bob   = strings.Repeat("b", 64)
)

func validSnapshot() Snapshot {
	return Snapshot{
		Inputs: Inputs{
			ItemValueUsd: 80, WeightLb: 2, Category: "Clothing / apparel",
			CustomDutyPct: 20, CustomOptPct: 7, CustomVatPct: 12.5,
			Destination: "trinidad", PreAlerted: true, FxRate: 6.7716,
		},
		Estimate:    &Estimate{CourierID: "dexpress", CourierName: "DExpress", TotalTTD: 700.25, Source: "browser"},
		Description: "cotton shirt",
	}
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func createBody(t *testing.T, name string) string {
	s := validSnapshot()
	return marshal(t, CreateRequest{Name: name, Notes: "For the family", Snapshot: &s})
}

type fixture struct {
	store *Store
	api   *API
}

// Each test uses a fresh database so it can verify migrations from an empty state.
func setup(t *testing.T, migrate bool) *fixture {
	t.Helper()
	dsn := os.Getenv("SAVED_QUOTES_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set SAVED_QUOTES_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	id, err := newID()
	if err != nil {
		t.Fatal(err)
	}
	name := "sq_test_" + strings.ReplaceAll(id, "-", "")
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		admin.Close()
	})
	store := &Store{DB: db}
	if migrate {
		if _, err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return &fixture{store: store, api: NewAPI(store)}
}

func (f *fixture) call(t *testing.T, method, path, token, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, status, rec.Body.String())
	}
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func (f *fixture) create(t *testing.T, token, name string) Quote {
	t.Helper()
	return decode[Quote](t, expect(t, f.call(t, "POST", "/v1/saved-quotes", token, createBody(t, name)), 201))
}

func TestMigrationsAreConcurrentAndIdempotent(t *testing.T) {
	f := setup(t, false)
	expect(t, f.call(t, "GET", "/healthz", "", ""), 200)
	expect(t, f.call(t, "GET", "/readyz", "", ""), 503)

	var wg sync.WaitGroup
	counts := make(chan int, 5)
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := f.store.Migrate(context.Background())
			counts <- n
			errs <- err
		}()
	}
	wg.Wait()
	close(counts)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	total := 0
	for n := range counts {
		total += n
	}
	if total != 2 {
		t.Fatalf("applied %d migrations, want 2", total)
	}
	q := f.create(t, alice, "Preserved")
	n, err := f.store.Migrate(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("rerun = %d, %v", n, err)
	}
	expect(t, f.call(t, "GET", "/v1/saved-quotes/"+q.ID, alice, ""), 200)
	expect(t, f.call(t, "GET", "/readyz", "", ""), 200)

	if _, err := f.store.DB.Exec(`UPDATE saved_quotes.schema_migrations SET checksum = 'changed' WHERE version = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Migrate(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
	expect(t, f.call(t, "GET", "/readyz", "", ""), 503)
}

func TestUpgradeFromFirstMigrationPreservesData(t *testing.T) {
	f := setup(t, false)
	list, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	db := f.store.DB
	if _, err := db.Exec(`CREATE SCHEMA saved_quotes;
CREATE TABLE saved_quotes.schema_migrations (
version integer PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now());`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(list[0].sql); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO saved_quotes.schema_migrations (version, checksum) VALUES (1, $1)`, list[0].checksum); err != nil {
		t.Fatal(err)
	}
	owner := hash([]byte(alice))
	id := "11111111-1111-4111-8111-111111111111"
	if _, err := db.Exec(`INSERT INTO saved_quotes.workspaces (owner_hash) VALUES ($1)`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO saved_quotes.quotes (id, owner_hash, name) VALUES ($1, $2, 'Existing quote')`, id, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO saved_quotes.revisions (quote_id, revision, snapshot) VALUES ($1, 1, $2::jsonb)`, id, marshal(t, validSnapshot())); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Ready(context.Background()); err == nil {
		t.Fatal("expected pending migration to make service unready")
	}
	n, err := f.store.Migrate(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("upgrade = %d, %v", n, err)
	}
	q := decode[Quote](t, expect(t, f.call(t, "GET", "/v1/saved-quotes/"+id, alice, ""), 200))
	if q.Name != "Existing quote" || q.Current.Snapshot.Inputs.ItemValueUsd != 80 {
		t.Fatalf("unexpected quote after upgrade: %+v", q)
	}
}

func TestQuoteLifecycleAndIsolation(t *testing.T) {
	f := setup(t, true)
	rec := expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, createBody(t, "  Birthday gift  ")), 201)
	q := decode[Quote](t, rec)
	path := "/v1/saved-quotes/" + q.ID
	if q.Name != "Birthday gift" || q.Version != 1 || q.Current.Revision != 1 || rec.Header().Get("Location") != path {
		t.Fatalf("unexpected created quote: %+v", q)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private responses must not be cached")
	}
	var stored string
	if err := f.store.DB.QueryRow(`SELECT owner_hash FROM saved_quotes.workspaces`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != hash([]byte(alice)) || stored == alice {
		t.Fatal("access key must only be stored as a hash")
	}

	expect(t, f.call(t, "GET", path, bob, ""), 404)
	expect(t, f.call(t, "GET", path+"/history", bob, ""), 404)
	expect(t, f.call(t, "PATCH", path, bob, `{"version":1,"name":"Changed"}`), 404)
	expect(t, f.call(t, "DELETE", path, bob, ""), 404)
	other := decode[Page](t, expect(t, f.call(t, "GET", "/v1/saved-quotes", bob, ""), 200))
	if other.Total != 0 || len(other.Quotes) != 0 || other.Quotes == nil {
		t.Fatalf("other workspace leaked data: %+v", other)
	}

	q = decode[Quote](t, expect(t, f.call(t, "PATCH", path, alice, `{"version":1,"name":"Tobago gift","notes":""}`), 200))
	if q.Name != "Tobago gift" || q.Notes != "" || q.Version != 2 || q.Current.Revision != 1 {
		t.Fatalf("rename should not add a revision: %+v", q)
	}
	next := validSnapshot()
	next.Inputs.Destination = "tobago"
	next.Inputs.PreAlerted = false
	next.Estimate.TotalTTD = 750
	q = decode[Quote](t, expect(t, f.call(t, "PATCH", path, alice, marshal(t, PatchRequest{Version: 2, Snapshot: &next})), 200))
	if q.Version != 3 || q.Current.Revision != 2 || q.Current.Snapshot.Inputs.Destination != "tobago" {
		t.Fatalf("unexpected revision: %+v", q)
	}
	expect(t, f.call(t, "PATCH", path, alice, `{"version":2,"name":"Stale"}`), 409)
	expect(t, f.call(t, "DELETE", path+"?version=2", alice, ""), 409)

	history := decode[struct {
		Revisions []Revision `json:"revisions"`
	}](t, expect(t, f.call(t, "GET", path+"/history", alice, ""), 200))
	if len(history.Revisions) != 2 || history.Revisions[0].Revision != 2 ||
		history.Revisions[1].Snapshot.Estimate.TotalTTD != 700.25 {
		t.Fatalf("unexpected history: %+v", history)
	}

	expect(t, f.call(t, "DELETE", path+"?version=3", alice, ""), 204)
	expect(t, f.call(t, "GET", path, alice, ""), 404)
	var revisions, workspaces int
	if err := f.store.DB.QueryRow(`SELECT (SELECT count(*) FROM saved_quotes.revisions), (SELECT count(*) FROM saved_quotes.workspaces)`).Scan(&revisions, &workspaces); err != nil {
		t.Fatal(err)
	}
	if revisions != 0 || workspaces != 0 {
		t.Fatalf("delete left %d revisions and %d workspaces", revisions, workspaces)
	}
	f.create(t, alice, "Saved again")
}

func TestSearchAndPagination(t *testing.T) {
	f := setup(t, true)
	for i := 0; i < 5; i++ {
		f.create(t, alice, fmt.Sprintf("Shipment %d", i))
	}
	literal := f.create(t, alice, "100% cotton")
	// Force equal timestamps to verify that the ID breaks ties.
	if _, err := f.store.DB.Exec(`UPDATE saved_quotes.quotes SET updated_at = '2027-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	path := "/v1/saved-quotes?limit=2"
	pages := 0
	for {
		page := decode[Page](t, expect(t, f.call(t, "GET", path, alice, ""), 200))
		pages++
		if page.Total != 6 {
			t.Fatalf("total = %d", page.Total)
		}
		for _, q := range page.Quotes {
			if seen[q.ID] {
				t.Fatalf("duplicate quote %s", q.ID)
			}
			seen[q.ID] = true
		}
		if page.NextCursor == nil {
			break
		}
		if pages > 5 {
			t.Fatal("pagination did not terminate")
		}
		path = "/v1/saved-quotes?limit=2&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	if len(seen) != 6 || pages != 3 {
		t.Fatalf("got %d quotes in %d pages", len(seen), pages)
	}
	for search, want := range map[string]int{"SHIPMENT": 5, "%": 1, "' OR 1=1 --": 0, "family": 6, "_": 0} {
		page := decode[Page](t, expect(t, f.call(t, "GET", "/v1/saved-quotes?q="+url.QueryEscape(search), alice, ""), 200))
		if page.Total != want || len(page.Quotes) != want {
			t.Errorf("search %q: total %d, want %d", search, page.Total, want)
		}
		if search == "%" && (len(page.Quotes) != 1 || page.Quotes[0].ID != literal.ID) {
			t.Error("search should match percent signs literally")
		}
	}
	for _, query := range []string{"limit=0", "limit=51", "limit=x", "limit=1&limit=2", "cursor=bad", "cursor=", "unknown=1", "q=%ZZ"} {
		expect(t, f.call(t, "GET", "/v1/saved-quotes?"+query, alice, ""), 400)
	}
}

func TestIdempotentConcurrentCreates(t *testing.T) {
	f := setup(t, true)
	body := createBody(t, "Retryable")
	const n = 6
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/v1/saved-quotes", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+alice)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "request-1")
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, req)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	created := 0
	for code := range codes {
		if code == 201 {
			created++
		} else if code != 200 {
			t.Errorf("unexpected status %d", code)
		}
	}
	if created != 1 {
		t.Fatalf("created %d quotes, want 1", created)
	}
	expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, createBody(t, "Different"), "Idempotency-Key", "request-1"), 409)
	expect(t, f.call(t, "POST", "/v1/saved-quotes", bob, body, "Idempotency-Key", "request-1"), 201)
	expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, body, "Idempotency-Key", "bad key"), 400)
}

func TestConcurrentUpdatesAndLimits(t *testing.T) {
	f := setup(t, true)
	q := f.create(t, alice, "Shared across devices")
	owner := hash([]byte(alice))
	ctx := context.Background()

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("Edit %d", i)
			_, err := f.store.Update(ctx, owner, q.ID, PatchRequest{Version: 1, Name: &name})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if e, ok := err.(*APIError); ok && e.Status == 409 {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("success=%d conflicts=%d", success, conflicts)
	}

	path := "/v1/saved-quotes/" + q.ID
	if _, err := f.store.DB.Exec(`INSERT INTO saved_quotes.revisions (quote_id, revision, snapshot)
SELECT quote_id, 50, snapshot FROM saved_quotes.revisions WHERE quote_id = $1 AND revision = 1`, q.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.DB.Exec(`UPDATE saved_quotes.quotes SET current_revision = 50 WHERE id = $1`, q.ID); err != nil {
		t.Fatal(err)
	}
	s := validSnapshot()
	expect(t, f.call(t, "PATCH", path, alice, marshal(t, PatchRequest{Version: 2, Snapshot: &s})), 409)
	expect(t, f.call(t, "PATCH", path, alice, `{"version":2,"name":"Still editable"}`), 200)

	if _, err := f.store.DB.Exec(`INSERT INTO saved_quotes.quotes (id, owner_hash, name)
SELECT gen_random_uuid(), $1, 'Quote ' || n FROM generate_series(1, $2::int) n`, owner, MaxQuotes-1); err != nil {
		t.Fatal(err)
	}
	expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, createBody(t, "Over limit")), 409)
	f.create(t, bob, "Independent limit")
}

func TestRejectsUnauthorizedAndInvalidRequests(t *testing.T) {
	// Validation must happen before any database access.
	f := &fixture{api: NewAPI(&Store{})}
	for _, token := range []string{"", "short", strings.Repeat("A", 64), strings.Repeat("z", 64)} {
		expect(t, f.call(t, "GET", "/v1/saved-quotes", token, ""), 401)
	}
	base := createBody(t, "Valid")
	cases := map[string]string{
		"empty":           `{}`,
		"array":           `[]`,
		"null":            `null`,
		"trailing":        base + ` {}`,
		"unknown field":   strings.Replace(base, `"name":`, `"owner":"x","name":`, 1),
		"duplicate":       strings.Replace(base, `"name":`, `"name":"other","name":`, 1),
		"case variant":    strings.Replace(base, `"name":`, `"Name":`, 1),
		"blank name":      createBody(t, "   "),
		"long name":       createBody(t, strings.Repeat("x", 101)),
		"control name":    createBody(t, "bad\u0000name"),
		"negative value":  strings.Replace(base, `"itemValueUsd":80`, `"itemValueUsd":-1`, 1),
		"zero weight":     strings.Replace(base, `"weightLb":2`, `"weightLb":0`, 1),
		"bad destination": strings.Replace(base, `"trinidad"`, `"mars"`, 1),
		"missing field":   strings.Replace(base, `"preAlerted":true,`, "", 1),
		"null field":      strings.Replace(base, `"preAlerted":true`, `"preAlerted":null`, 1),
		"bad source":      strings.Replace(base, `"source":"browser"`, `"source":"other"`, 1),
		"zero fx":         strings.Replace(base, `"fxRate":6.7716`, `"fxRate":0`, 1),
		"invalid utf8":    string([]byte{0xff}),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, body), 400)
		})
	}
	expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, base, "Content-Type", "text/plain"), 415)
	expect(t, f.call(t, "POST", "/v1/saved-quotes", alice, string(bytes.Repeat([]byte("x"), MaxBody+1))), 413)
	path := "/v1/saved-quotes/11111111-1111-4111-8111-111111111111"
	for _, body := range []string{`{"version":1}`, `{"version":0,"name":"x"}`, `{"name":"x"}`, `{"version":1,"snapshot":null}`} {
		expect(t, f.call(t, "PATCH", path, alice, body), 400)
	}
	rec := expect(t, f.call(t, "PUT", path, alice, base), 405)
	if rec.Header().Get("Allow") != "GET, PATCH, DELETE" {
		t.Fatalf("Allow = %q", rec.Header().Get("Allow"))
	}
	expect(t, f.call(t, "GET", "/v1/saved-quotes/not-a-uuid", alice, ""), 404)
	expect(t, f.call(t, "DELETE", path+"/history", alice, ""), 405)
	expect(t, f.call(t, "GET", "/unknown", alice, ""), 404)
}

func TestHealthAndMetrics(t *testing.T) {
	server := httptest.NewServer(NewAPI(&Store{}))
	defer server.Close()
	resp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "saved-quotes") {
		t.Fatalf("health: %d %s", resp.StatusCode, body)
	}
	time.Sleep(10 * time.Millisecond)
	resp, err = http.Get(server.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "saved_quotes_requests_total 1") {
		t.Fatalf("metrics: %s", body)
	}
}
