package quotes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type API struct {
	store    *Store
	requests atomic.Uint64
	failures atomic.Uint64
}

func NewAPI(store *Store) *API { return &API{store: store} }

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{ResponseWriter: w, status: 200}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if err := a.route(sw, r); err != nil {
		var ae *APIError
		if !errors.As(err, &ae) {
			slog.Error("saved quotes request failed", "method", r.Method, "error", err)
			ae = fail(503, "saved quotes are temporarily unavailable")
		}
		writeJSON(sw, ae.Status, map[string]string{"error": ae.Message})
	}
	a.requests.Add(1)
	if sw.status >= 400 {
		a.failures.Add(1)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		http.Error(w, "encoding error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

func methodError(w http.ResponseWriter, allowed string) error {
	w.Header().Set("Allow", allowed)
	return fail(405, "method not allowed")
}

func parseCursorQuery(q url.Values) (*cursor, error) {
	values, ok := q["cursor"]
	if !ok {
		return nil, nil
	}
	return decodeCursor(values[0])
}

func checkQuery(r *http.Request, allowed ...string) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, fail(400, "invalid query string")
	}
	for k, v := range q {
		if !contains(allowed, k) {
			return nil, fail(400, "unknown query parameter %q", k)
		}
		if len(v) != 1 {
			return nil, fail(400, "query parameter %q must appear once", k)
		}
	}
	return q, nil
}

func positiveInt(value, name string, max int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > max {
		return 0, fail(400, "%s must be an integer between 1 and %d", name, max)
	}
	return n, nil
}

func readBody(w http.ResponseWriter, r *http.Request, kind string, dst any) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return fail(415, "Content-Type must be application/json")
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return fail(413, "request body too large")
		}
		return fail(400, "could not read request body")
	}
	if err := decodeStrict(data, dst); err != nil {
		return err
	}
	return checkFields(data, kind)
}

func (a *API) route(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	path := r.URL.Path
	method := r.Method
	switch path {
	case "/healthz":
		if method != http.MethodGet {
			return methodError(w, "GET")
		}
		writeJSON(w, 200, map[string]string{"status": "ok", "service": "saved-quotes"})
		return nil
	case "/readyz":
		if method != http.MethodGet {
			return methodError(w, "GET")
		}
		if err := a.store.Ready(ctx); err != nil {
			return fail(503, "database is unavailable or migrations are pending")
		}
		writeJSON(w, 200, map[string]string{"status": "ready", "service": "saved-quotes"})
		return nil
	case "/metrics":
		if method != http.MethodGet {
			return methodError(w, "GET")
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = fmt.Fprintf(w, "# HELP saved_quotes_requests_total HTTP requests handled.\n# TYPE saved_quotes_requests_total counter\nsaved_quotes_requests_total %d\n# HELP saved_quotes_errors_total HTTP requests returning an error.\n# TYPE saved_quotes_errors_total counter\nsaved_quotes_errors_total %d\n",
			a.requests.Load(), a.failures.Load())
		return nil
	}

	const base = "/v1/saved-quotes"
	if path != base && !strings.HasPrefix(path, base+"/") {
		return fail(404, "not found")
	}
	var id string
	history := false
	allowed := "GET, POST"
	if path != base {
		parts := strings.Split(strings.TrimPrefix(path, base+"/"), "/")
		if len(parts) > 2 || !uuidPattern.MatchString(parts[0]) || (len(parts) == 2 && parts[1] != "history") {
			return fail(404, "not found")
		}
		id = parts[0]
		history = len(parts) == 2
		allowed = "GET, PATCH, DELETE"
		if history {
			allowed = "GET"
		}
	}
	if !contains(strings.Split(allowed, ", "), method) {
		return methodError(w, allowed)
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || !tokenPattern.MatchString(strings.TrimPrefix(auth[0], "Bearer ")) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		return fail(401, "a private saved-quotes access key is required")
	}
	owner := hash([]byte(strings.TrimPrefix(auth[0], "Bearer ")))

	if id == "" && method == http.MethodGet {
		q, err := checkQuery(r, "limit", "cursor", "q")
		if err != nil {
			return err
		}
		limit := 10
		if q.Has("limit") {
			if limit, err = positiveInt(q.Get("limit"), "limit", 50); err != nil {
				return err
			}
		}
		after, err := parseCursorQuery(q)
		if err != nil {
			return err
		}
		search := strings.TrimSpace(q.Get("q"))
		if !validText(search, 0, 100, false) {
			return fail(400, "q must be at most 100 characters")
		}
		page, err := a.store.List(ctx, owner, limit, after, search)
		if err != nil {
			return err
		}
		writeJSON(w, 200, page)
		return nil
	}
	if id == "" && method == http.MethodPost {
		if _, err := checkQuery(r); err != nil {
			return err
		}
		keys := r.Header.Values("Idempotency-Key")
		key := ""
		if len(keys) > 0 {
			if len(keys) != 1 || !idempotencyPattern.MatchString(keys[0]) {
				return fail(400, "Idempotency-Key must contain 1 to 100 letters, digits, underscores or hyphens")
			}
			key = keys[0]
		}
		var req CreateRequest
		if err := readBody(w, r, "create", &req); err != nil {
			return err
		}
		name, err := cleanName(req.Name)
		if err != nil {
			return err
		}
		req.Name = name
		if err := validateNotes(req.Notes); err != nil {
			return err
		}
		if err := req.Snapshot.validate(); err != nil {
			return err
		}
		q, created, err := a.store.Create(ctx, owner, req, key)
		if err != nil {
			return err
		}
		if created {
			w.Header().Set("Location", base+"/"+q.ID)
			writeJSON(w, 201, q)
		} else {
			writeJSON(w, 200, q)
		}
		return nil
	}
	switch method {
	case http.MethodGet:
		if _, err := checkQuery(r); err != nil {
			return err
		}
		if history {
			revisions, err := a.store.History(ctx, owner, id)
			if err != nil {
				return err
			}
			writeJSON(w, 200, map[string]any{"revisions": revisions})
			return nil
		}
		q, err := a.store.Get(ctx, owner, id)
		if err != nil {
			return err
		}
		writeJSON(w, 200, q)
	case http.MethodPatch:
		if _, err := checkQuery(r); err != nil {
			return err
		}
		var req PatchRequest
		if err := readBody(w, r, "patch", &req); err != nil {
			return err
		}
		if req.Version < 1 {
			return fail(400, "version must be a positive integer")
		}
		if req.Name == nil && req.Notes == nil && req.Snapshot == nil {
			return fail(400, "at least one of name, notes or snapshot is required")
		}
		if req.Name != nil {
			name, err := cleanName(*req.Name)
			if err != nil {
				return err
			}
			req.Name = &name
		}
		if req.Notes != nil {
			if err := validateNotes(*req.Notes); err != nil {
				return err
			}
		}
		if req.Snapshot != nil {
			if err := req.Snapshot.validate(); err != nil {
				return err
			}
		}
		q, err := a.store.Update(ctx, owner, id, req)
		if err != nil {
			return err
		}
		writeJSON(w, 200, q)
	case http.MethodDelete:
		q, err := checkQuery(r, "version")
		if err != nil {
			return err
		}
		version := 0
		if q.Has("version") {
			if version, err = positiveInt(q.Get("version"), "version", 2147483647); err != nil {
				return err
			}
		}
		if err := a.store.Delete(ctx, owner, id, version); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
	}
	return nil
}
