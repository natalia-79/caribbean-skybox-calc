package quotes

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/natalia-79/caribbean-skybox-calc/services/saved-quotes/migrations"
)

const migrationLock = 7319087

type Store struct {
	DB *sql.DB
}

type migration struct {
	version  int
	checksum string
	sql      string
}

func loadMigrations() ([]migration, error) {
	entries, err := migrations.Files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(e.Name(), "_")
		version, err := strconv.Atoi(prefix)
		if !ok || err != nil {
			return nil, fmt.Errorf("invalid migration filename %q", e.Name())
		}
		data, err := migrations.Files.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: version, checksum: hash(data), sql: string(data)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration versions must be contiguous from 1")
		}
	}
	return out, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func appliedMigrations(ctx context.Context, q querier, list []migration) (int, error) {
	rows, err := q.QueryContext(ctx, `SELECT version, checksum FROM saved_quotes.schema_migrations ORDER BY version`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var version int
		var checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return 0, err
		}
		if count >= len(list) || version != list[count].version {
			return 0, fmt.Errorf("database migration version %d is not supported by this service", version)
		}
		if checksum != list[count].checksum {
			return 0, fmt.Errorf("checksum mismatch for migration %d", version)
		}
		count++
	}
	return count, rows.Err()
}

// Migrate applies all pending migrations atomically. The advisory lock serializes
// concurrent starts across replicas.
func (s *Store) Migrate(ctx context.Context) (int, error) {
	list, err := loadMigrations()
	if err != nil {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `
CREATE SCHEMA IF NOT EXISTS saved_quotes;
CREATE TABLE IF NOT EXISTS saved_quotes.schema_migrations (
    version integer PRIMARY KEY,
    checksum text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
);`); err != nil {
		return 0, err
	}
	count, err := appliedMigrations(ctx, tx, list)
	if err != nil {
		return 0, err
	}
	for _, m := range list[count:] {
		if _, err = tx.ExecContext(ctx, m.sql); err != nil {
			return 0, fmt.Errorf("apply migration %d: %w", m.version, err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO saved_quotes.schema_migrations (version, checksum) VALUES ($1, $2)`, m.version, m.checksum); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return len(list) - count, nil
}

func (s *Store) Ready(ctx context.Context) error {
	list, err := loadMigrations()
	if err != nil {
		return err
	}
	count, err := appliedMigrations(ctx, s.DB, list)
	if err != nil {
		return err
	}
	if count != len(list) {
		return fmt.Errorf("database has %d of %d migrations", count, len(list))
	}
	return nil
}

const selectQuote = `
SELECT q.id::text, q.name, q.notes, q.version, q.created_at, q.updated_at,
       r.revision, r.snapshot, r.created_at
FROM saved_quotes.quotes q
JOIN saved_quotes.revisions r ON r.quote_id = q.id AND r.revision = q.current_revision
`

type scanner interface {
	Scan(dest ...any) error
}

func scanQuote(row scanner) (Quote, error) {
	var q Quote
	var data []byte
	err := row.Scan(&q.ID, &q.Name, &q.Notes, &q.Version, &q.CreatedAt, &q.UpdatedAt,
		&q.Current.Revision, &data, &q.Current.CreatedAt)
	if err != nil {
		return q, err
	}
	q.CreatedAt = q.CreatedAt.UTC()
	q.UpdatedAt = q.UpdatedAt.UTC()
	q.Current.CreatedAt = q.Current.CreatedAt.UTC()
	err = json.Unmarshal(data, &q.Current.Snapshot)
	return q, err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fail(404, "saved quote not found")
	}
	return err
}

func (s *Store) Get(ctx context.Context, owner, id string) (Quote, error) {
	q, err := scanQuote(s.DB.QueryRowContext(ctx, selectQuote+`WHERE q.owner_hash = $1 AND q.id = $2`, owner, id))
	return q, notFound(err)
}

type cursor struct {
	UpdatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

func encodeCursor(q Quote) string {
	data, _ := json.Marshal(cursor{UpdatedAt: q.UpdatedAt, ID: q.ID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCursor(value string) (*cursor, error) {
	if len(value) > 256 {
		return nil, fail(400, "invalid cursor")
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, fail(400, "invalid cursor")
	}
	var c cursor
	if json.Unmarshal(data, &c) != nil || c.UpdatedAt.IsZero() || !uuidPattern.MatchString(c.ID) {
		return nil, fail(400, "invalid cursor")
	}
	return &c, nil
}

func (s *Store) List(ctx context.Context, owner string, limit int, after *cursor, search string) (Page, error) {
	page := Page{Quotes: []Quote{}}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()

	filter := `WHERE q.owner_hash = $1
AND ($2 = '' OR strpos(lower(q.name), lower($2)) > 0 OR strpos(lower(q.notes), lower($2)) > 0)
`
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM saved_quotes.quotes q `+filter, owner, search).Scan(&page.Total); err != nil {
		return page, err
	}
	var afterTime any
	var afterID any
	if after != nil {
		afterTime = after.UpdatedAt
		afterID = after.ID
	}
	rows, err := tx.QueryContext(ctx, selectQuote+filter+
		`AND ($3::timestamptz IS NULL OR (q.updated_at, q.id) < ($3::timestamptz, $4::uuid))
ORDER BY q.updated_at DESC, q.id DESC
LIMIT $5`, owner, search, afterTime, afterID, limit+1)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		q, err := scanQuote(rows)
		if err != nil {
			rows.Close()
			return page, err
		}
		page.Quotes = append(page.Quotes, q)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if len(page.Quotes) > limit {
		page.Quotes = page.Quotes[:limit]
		next := encodeCursor(page.Quotes[limit-1])
		page.NextCursor = &next
	}
	return page, tx.Commit()
}

func insertRevision(ctx context.Context, tx *sql.Tx, id string, revision int, snapshot *Snapshot, now time.Time) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO saved_quotes.revisions (quote_id, revision, snapshot, created_at) VALUES ($1, $2, $3::jsonb, $4)`,
		id, revision, string(data), now)
	return err
}

func (s *Store) Create(ctx context.Context, owner string, req CreateRequest, key string) (Quote, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Quote{}, false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", owner); err != nil {
		return Quote{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO saved_quotes.workspaces (owner_hash) VALUES ($1) ON CONFLICT DO NOTHING`, owner); err != nil {
		return Quote{}, false, err
	}
	if err = lockOwner(ctx, tx, owner); err != nil {
		return Quote{}, false, err
	}
	encoded, err := json.Marshal(req)
	if err != nil {
		return Quote{}, false, err
	}
	fingerprint := hash(encoded)
	if key != "" {
		var id, previous string
		err := tx.QueryRowContext(ctx, `SELECT id::text, request_hash FROM saved_quotes.quotes WHERE owner_hash = $1 AND idempotency_key = $2`, owner, key).Scan(&id, &previous)
		if err == nil {
			if previous != fingerprint {
				return Quote{}, false, fail(409, "Idempotency-Key was already used for a different quote")
			}
			q, err := scanQuote(tx.QueryRowContext(ctx, selectQuote+`WHERE q.owner_hash = $1 AND q.id = $2`, owner, id))
			return q, false, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Quote{}, false, err
		}
	}
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM saved_quotes.quotes WHERE owner_hash = $1`, owner).Scan(&count); err != nil {
		return Quote{}, false, err
	}
	if count >= MaxQuotes {
		return Quote{}, false, fail(409, "a workspace can contain at most %d saved quotes", MaxQuotes)
	}
	id, err := newID()
	if err != nil {
		return Quote{}, false, err
	}
	var keyValue, hashValue any
	if key != "" {
		keyValue, hashValue = key, fingerprint
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err = tx.ExecContext(ctx, `INSERT INTO saved_quotes.quotes
(id, owner_hash, name, notes, created_at, updated_at, idempotency_key, request_hash)
VALUES ($1, $2, $3, $4, $5, $5, $6, $7)`, id, owner, req.Name, req.Notes, now, keyValue, hashValue); err != nil {
		return Quote{}, false, err
	}
	if err = insertRevision(ctx, tx, id, 1, req.Snapshot, now); err != nil {
		return Quote{}, false, err
	}
	q, err := scanQuote(tx.QueryRowContext(ctx, selectQuote+`WHERE q.owner_hash = $1 AND q.id = $2`, owner, id))
	if err != nil {
		return Quote{}, false, err
	}
	return q, true, tx.Commit()
}

func lockOwner(ctx context.Context, tx *sql.Tx, owner string) error {
	var locked string
	err := tx.QueryRowContext(ctx, `SELECT owner_hash FROM saved_quotes.workspaces WHERE owner_hash = $1 FOR UPDATE`, owner).Scan(&locked)
	return notFound(err)
}

func lockedQuote(ctx context.Context, tx *sql.Tx, owner, id string) (Quote, error) {
	if err := lockOwner(ctx, tx, owner); err != nil {
		return Quote{}, err
	}
	q, err := scanQuote(tx.QueryRowContext(ctx, selectQuote+`WHERE q.owner_hash = $1 AND q.id = $2`, owner, id))
	return q, notFound(err)
}

func (s *Store) Update(ctx context.Context, owner, id string, req PatchRequest) (Quote, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Quote{}, err
	}
	defer tx.Rollback()
	q, err := lockedQuote(ctx, tx, owner, id)
	if err != nil {
		return Quote{}, err
	}
	if q.Version != req.Version {
		return Quote{}, fail(409, "saved quote changed; reload it and try again")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(q.UpdatedAt) {
		now = q.UpdatedAt.Add(time.Microsecond)
	}
	if req.Name != nil {
		q.Name = *req.Name
	}
	if req.Notes != nil {
		q.Notes = *req.Notes
	}
	if req.Snapshot != nil {
		if q.Current.Revision >= MaxRevisions {
			return Quote{}, fail(409, "a saved quote can contain at most %d revisions; save the calculation as a new quote", MaxRevisions)
		}
		q.Current.Revision++
		if err = insertRevision(ctx, tx, id, q.Current.Revision, req.Snapshot, now); err != nil {
			return Quote{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE saved_quotes.quotes
SET name = $3, notes = $4, version = version + 1, current_revision = $5, updated_at = $6
WHERE owner_hash = $1 AND id = $2`, owner, id, q.Name, q.Notes, q.Current.Revision, now); err != nil {
		return Quote{}, err
	}
	q, err = scanQuote(tx.QueryRowContext(ctx, selectQuote+`WHERE q.owner_hash = $1 AND q.id = $2`, owner, id))
	if err != nil {
		return Quote{}, err
	}
	return q, tx.Commit()
}

func (s *Store) Delete(ctx context.Context, owner, id string, version int) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", owner); err != nil {
		return err
	}
	q, err := lockedQuote(ctx, tx, owner, id)
	if err != nil {
		return err
	}
	if version > 0 && q.Version != version {
		return fail(409, "saved quote changed; reload it and try again")
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM saved_quotes.quotes WHERE owner_hash = $1 AND id = $2`, owner, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM saved_quotes.workspaces w WHERE w.owner_hash = $1
AND NOT EXISTS (SELECT 1 FROM saved_quotes.quotes q WHERE q.owner_hash = w.owner_hash)`, owner); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) History(ctx context.Context, owner, id string) ([]Revision, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.revision, r.snapshot, r.created_at
FROM saved_quotes.revisions r
JOIN saved_quotes.quotes q ON q.id = r.quote_id
WHERE q.owner_hash = $1 AND q.id = $2
ORDER BY r.revision DESC`, owner, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Revision{}
	for rows.Next() {
		var r Revision
		var data []byte
		if err := rows.Scan(&r.Revision, &data, &r.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &r.Snapshot); err != nil {
			return nil, err
		}
		r.CreatedAt = r.CreatedAt.UTC()
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fail(404, "saved quote not found")
	}
	return out, nil
}
