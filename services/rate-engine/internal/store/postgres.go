// Package store persists comparison history in PostgreSQL.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/api"
)

// Postgres stores quote history using the schema in db/schema.sql.
type Postgres struct {
	db *sql.DB
}

// Open connects to PostgreSQL and verifies connectivity.
func Open(ctx context.Context, dsn string) (*Postgres, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Postgres{db: db}, nil
}

// Close releases the connection pool.
func (p *Postgres) Close() error { return p.db.Close() }

// Ping checks database connectivity.
func (p *Postgres) Ping(ctx context.Context) error { return p.db.PingContext(ctx) }

const insertQuote = `
INSERT INTO quote_history (item_value_usd, weight_lb, category, destination, fx_rate, best_courier_id, best_total_ttd)
VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7)`

// SaveQuote records a comparison and its best quote.
func (p *Postgres) SaveQuote(ctx context.Context, rec api.QuoteRecord) error {
	_, err := p.db.ExecContext(ctx, insertQuote, rec.ItemValueUSD, rec.WeightLb, rec.Category, rec.Destination, rec.FXRate, rec.BestCourierID, rec.BestTotalTTD)
	if err != nil {
		return fmt.Errorf("insert quote: %w", err)
	}
	return nil
}
