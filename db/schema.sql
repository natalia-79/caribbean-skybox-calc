-- LandedTT PostgreSQL schema: courier tariffs, tax categories, FX reference
-- rates and landed-cost quote history.
--
-- Apply with:
--   psql "$DATABASE_URL" -f db/schema.sql -f db/seed.sql

BEGIN;

CREATE TABLE IF NOT EXISTS couriers (
    id              text PRIMARY KEY,
    official_name   text        NOT NULL,
    website_url     text        NOT NULL,
    rates_page_url  text        NOT NULL,
    currency        text        NOT NULL DEFAULT 'USD',
    rate_type       text        NOT NULL,
    ranked          boolean     NOT NULL DEFAULT true,
    bills_dimensional_weight boolean NOT NULL DEFAULT false,
    transit_time    text,
    date_verified   date        NOT NULL
);

CREATE TABLE IF NOT EXISTS courier_rate_tiers (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    courier_id      text        NOT NULL REFERENCES couriers (id) ON DELETE CASCADE,
    tier_label      text        NOT NULL,
    min_weight_lb   numeric(8, 2) NOT NULL CHECK (min_weight_lb >= 0),
    max_weight_lb   numeric(8, 2) CHECK (max_weight_lb IS NULL OR max_weight_lb >= min_weight_lb),
    pricing_basis   text        NOT NULL CHECK (pricing_basis IN ('per_lb', 'total', 'additional_lb')),
    amount_usd      numeric(10, 4),
    amount_ttd      numeric(10, 4),
    UNIQUE (courier_id, tier_label),
    CHECK (amount_usd IS NOT NULL OR amount_ttd IS NOT NULL)
);

CREATE TABLE IF NOT EXISTS courier_fees (
    courier_id      text        NOT NULL REFERENCES couriers (id) ON DELETE CASCADE,
    fee_key         text        NOT NULL,
    description     text,
    PRIMARY KEY (courier_id, fee_key)
);

CREATE TABLE IF NOT EXISTS tax_categories (
    category        text PRIMARY KEY,
    duty_pct        numeric(5, 2) NOT NULL CHECK (duty_pct BETWEEN 0 AND 100),
    opt_pct         numeric(5, 2) NOT NULL CHECK (opt_pct BETWEEN 0 AND 100),
    vat_pct         numeric(5, 2) NOT NULL CHECK (vat_pct BETWEEN 0 AND 100),
    confidence      text,
    source_url      text
);

CREATE TABLE IF NOT EXISTS fx_rates (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    pair            text        NOT NULL DEFAULT 'USD/TTD',
    rate_date       date        NOT NULL,
    buying_rate     numeric(10, 4) NOT NULL CHECK (buying_rate > 0),
    selling_rate    numeric(10, 4) NOT NULL CHECK (selling_rate > 0),
    source          text        NOT NULL,
    UNIQUE (pair, rate_date, source)
);

CREATE TABLE IF NOT EXISTS quote_history (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requested_at      timestamptz   NOT NULL DEFAULT now(),
    item_value_usd    numeric(12, 2) NOT NULL CHECK (item_value_usd >= 0),
    weight_lb         numeric(8, 2)  NOT NULL CHECK (weight_lb > 0),
    category          text          NOT NULL,
    destination       text          NOT NULL CHECK (destination IN ('trinidad', 'tobago')),
    fx_rate           numeric(10, 4) NOT NULL CHECK (fx_rate > 0),
    best_courier_id   text          REFERENCES couriers (id) ON DELETE SET NULL,
    best_total_ttd    numeric(12, 2) CHECK (best_total_ttd IS NULL OR best_total_ttd >= 0)
);

CREATE INDEX IF NOT EXISTS quote_history_requested_at_idx ON quote_history (requested_at DESC);
CREATE INDEX IF NOT EXISTS quote_history_category_idx ON quote_history (category, destination);
CREATE INDEX IF NOT EXISTS courier_rate_tiers_courier_idx ON courier_rate_tiers (courier_id, min_weight_lb);

-- Lowest complete published total per category over the last 30 days.
CREATE OR REPLACE VIEW recent_best_quotes AS
SELECT category,
       destination,
       count(*)                                   AS quotes,
       round(avg(best_total_ttd), 2)              AS avg_best_total_ttd,
       min(best_total_ttd)                        AS min_best_total_ttd,
       mode() WITHIN GROUP (ORDER BY best_courier_id) AS most_frequent_best_courier
FROM quote_history
WHERE requested_at >= now() - interval '30 days'
GROUP BY category, destination;

COMMIT;
