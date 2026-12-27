-- LandedTT freight forwarder quotes and volumetric weight comparison.
-- Used by the C# service in services/freight-quotes.
--
-- Stores freight forwarders and the origins they collect from, per-mode rate
-- cards (volumetric divisor, rounding, minimums, fuel, handling, consolidation
-- and insurance) with their weight tiers, and quote requests with the parcels
-- and ranked forwarder results.
--
-- The seeded rate cards mirror services/freight-quotes/src/FreightQuotes/config/forwarders.json.
-- They are example rates for comparison only, not any forwarder's published tariff.
--
-- Apply after the base schema and seed:
--   psql "$DATABASE_URL" -f db/schema.sql -f db/seed.sql -f db/freight_quotes.sql
--
-- Safe to re-run: tables use IF NOT EXISTS and rows are upserted.

BEGIN;

CREATE TABLE IF NOT EXISTS freight_forwarders (
    id              text PRIMARY KEY,
    name            text    NOT NULL,
    rates_label     text    NOT NULL DEFAULT 'example',
    active          boolean NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS freight_forwarder_origins (
    forwarder_id    text NOT NULL REFERENCES freight_forwarders (id) ON DELETE CASCADE,
    origin          text NOT NULL CHECK (origin = lower(origin)),
    PRIMARY KEY (forwarder_id, origin)
);

CREATE TABLE IF NOT EXISTS freight_rate_cards (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    forwarder_id        text          NOT NULL REFERENCES freight_forwarders (id) ON DELETE CASCADE,
    mode                text          NOT NULL CHECK (mode IN ('air', 'sea')),
    billing_unit        text          NOT NULL CHECK (billing_unit IN ('lb', 'kg')),
    dim_divisor         numeric(10, 2) NOT NULL CHECK (dim_divisor > 0),
    rounding_increment  numeric(6, 3) NOT NULL DEFAULT 1 CHECK (rounding_increment >= 0),
    minimum_charge_usd  numeric(10, 2) NOT NULL DEFAULT 0 CHECK (minimum_charge_usd >= 0),
    fuel_surcharge_pct  numeric(6, 3) NOT NULL DEFAULT 0 CHECK (fuel_surcharge_pct >= 0),
    handling_fee_usd    numeric(10, 2) NOT NULL DEFAULT 0 CHECK (handling_fee_usd >= 0),
    consolidation_fee_usd numeric(10, 2) NOT NULL DEFAULT 0 CHECK (consolidation_fee_usd >= 0),
    insurance_pct       numeric(6, 3) NOT NULL DEFAULT 0 CHECK (insurance_pct >= 0),
    insurance_minimum_usd numeric(10, 2) NOT NULL DEFAULT 0 CHECK (insurance_minimum_usd >= 0),
    transit_days_min    integer       NOT NULL DEFAULT 0 CHECK (transit_days_min >= 0),
    transit_days_max    integer       NOT NULL DEFAULT 0 CHECK (transit_days_max >= transit_days_min),
    UNIQUE (forwarder_id, mode)
);

COMMENT ON COLUMN freight_rate_cards.dim_divisor IS
    'Volumetric divisor: cubic inches per lb when billing in lb, cubic centimetres per kg when billing in kg.';

CREATE TABLE IF NOT EXISTS freight_rate_tiers (
    rate_card_id        bigint        NOT NULL REFERENCES freight_rate_cards (id) ON DELETE CASCADE,
    tier_no             integer       NOT NULL CHECK (tier_no > 0),
    up_to_weight        numeric(10, 3) CHECK (up_to_weight IS NULL OR up_to_weight > 0),
    rate_usd_per_unit   numeric(10, 4) NOT NULL CHECK (rate_usd_per_unit >= 0),
    PRIMARY KEY (rate_card_id, tier_no)
);

COMMENT ON COLUMN freight_rate_tiers.up_to_weight IS
    'Upper bound of the tier in the card billing unit; NULL marks the open-ended final tier.';

CREATE TABLE IF NOT EXISTS freight_quote_requests (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_ref         text          NOT NULL UNIQUE,
    origin              text          NOT NULL DEFAULT 'miami',
    destination         text          NOT NULL DEFAULT 'trinidad' CHECK (destination IN ('trinidad', 'tobago')),
    mode                text          NOT NULL DEFAULT 'all' CHECK (mode IN ('air', 'sea', 'all')),
    insured             boolean       NOT NULL DEFAULT false,
    fx_rate             numeric(10, 4) NOT NULL CHECK (fx_rate > 0),
    parcel_count        integer       NOT NULL DEFAULT 0 CHECK (parcel_count >= 0),
    declared_value_usd  numeric(12, 2) NOT NULL DEFAULT 0 CHECK (declared_value_usd >= 0),
    requested_at        timestamptz   NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS freight_quote_parcels (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id          bigint        NOT NULL REFERENCES freight_quote_requests (id) ON DELETE CASCADE,
    parcel_ref          text          NOT NULL,
    length_cm           numeric(8, 2) CHECK (length_cm IS NULL OR length_cm > 0),
    width_cm            numeric(8, 2) CHECK (width_cm IS NULL OR width_cm > 0),
    height_cm           numeric(8, 2) CHECK (height_cm IS NULL OR height_cm > 0),
    actual_weight_kg    numeric(10, 3) NOT NULL CHECK (actual_weight_kg > 0),
    declared_value_usd  numeric(12, 2) NOT NULL DEFAULT 0 CHECK (declared_value_usd >= 0),
    UNIQUE (request_id, parcel_ref)
);

CREATE TABLE IF NOT EXISTS freight_quote_results (
    id                          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id                  bigint        NOT NULL REFERENCES freight_quote_requests (id) ON DELETE CASCADE,
    rank                        integer       NOT NULL CHECK (rank > 0),
    forwarder_id                text          NOT NULL REFERENCES freight_forwarders (id),
    mode                        text          NOT NULL CHECK (mode IN ('air', 'sea')),
    billing_unit                text          NOT NULL CHECK (billing_unit IN ('lb', 'kg')),
    consolidated_billed_weight  numeric(10, 3) NOT NULL CHECK (consolidated_billed_weight >= 0),
    separate_total_usd          numeric(12, 2) NOT NULL CHECK (separate_total_usd >= 0),
    consolidated_total_usd      numeric(12, 2) NOT NULL CHECK (consolidated_total_usd >= 0),
    consolidation_savings_usd   numeric(12, 2) NOT NULL,
    comparison_total_usd        numeric(12, 2) NOT NULL CHECK (comparison_total_usd >= 0),
    comparison_total_ttd        numeric(14, 2) NOT NULL CHECK (comparison_total_ttd >= 0),
    cif_freight_usd             numeric(12, 2) NOT NULL CHECK (cif_freight_usd >= 0),
    cif_usd                     numeric(12, 2) NOT NULL CHECK (cif_usd >= 0),
    cif_ttd                     numeric(14, 2) NOT NULL CHECK (cif_ttd >= 0),
    UNIQUE (request_id, rank),
    UNIQUE (request_id, forwarder_id, mode)
);

CREATE INDEX IF NOT EXISTS freight_quote_requests_origin_idx
    ON freight_quote_requests (origin, requested_at DESC);
CREATE INDEX IF NOT EXISTS freight_quote_results_forwarder_idx
    ON freight_quote_results (forwarder_id, mode);

-- Rate cards with their tier count, for review.
CREATE OR REPLACE VIEW freight_rate_card_summary AS
SELECT f.id AS forwarder_id,
       f.name AS forwarder_name,
       c.mode,
       c.billing_unit,
       c.dim_divisor,
       c.minimum_charge_usd,
       c.fuel_surcharge_pct,
       c.handling_fee_usd,
       count(t.tier_no) AS tier_count,
       min(t.rate_usd_per_unit) AS lowest_rate_usd_per_unit,
       max(t.rate_usd_per_unit) AS highest_rate_usd_per_unit
FROM freight_rate_cards c
JOIN freight_forwarders f ON f.id = c.forwarder_id
LEFT JOIN freight_rate_tiers t ON t.rate_card_id = c.id
GROUP BY f.id, f.name, c.id, c.mode, c.billing_unit, c.dim_divisor,
         c.minimum_charge_usd, c.fuel_surcharge_pct, c.handling_fee_usd;

-- Seed: example forwarders and rate cards.
INSERT INTO freight_forwarders (id, name, rates_label) VALUES
    ('gulfstream-cargo', 'Gulfstream Cargo (example)', 'example'),
    ('island-link-freight', 'Island Link Freight (example)', 'example'),
    ('caroni-consolidators', 'Caroni Consolidators (example)', 'example'),
    ('tradewind-ocean', 'Tradewind Ocean & Air (example)', 'example')
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    rates_label = EXCLUDED.rates_label;

INSERT INTO freight_forwarder_origins (forwarder_id, origin) VALUES
    ('gulfstream-cargo', 'miami'),
    ('gulfstream-cargo', 'fort lauderdale'),
    ('island-link-freight', 'miami'),
    ('caroni-consolidators', 'miami'),
    ('caroni-consolidators', 'new york'),
    ('tradewind-ocean', 'miami'),
    ('tradewind-ocean', 'houston')
ON CONFLICT (forwarder_id, origin) DO NOTHING;

INSERT INTO freight_rate_cards (
    forwarder_id, mode, billing_unit, dim_divisor, rounding_increment, minimum_charge_usd,
    fuel_surcharge_pct, handling_fee_usd, consolidation_fee_usd, insurance_pct, insurance_minimum_usd,
    transit_days_min, transit_days_max
) VALUES
    ('gulfstream-cargo', 'air', 'lb', 139, 1, 12.00, 15.0, 4.50, 3.00, 1.5, 2.00, 3, 6),
    ('gulfstream-cargo', 'sea', 'lb', 166, 1, 25.00, 6.0, 7.50, 5.00, 2.0, 3.00, 14, 28),
    ('island-link-freight', 'air', 'lb', 166, 0.5, 10.00, 12.5, 6.00, 2.50, 1.25, 2.50, 4, 7),
    ('island-link-freight', 'sea', 'lb', 166, 1, 20.00, 5.0, 9.00, 4.00, 1.75, 3.00, 18, 30),
    ('caroni-consolidators', 'air', 'kg', 5000, 0.5, 14.00, 17.0, 3.75, 3.50, 1.5, 2.00, 3, 5),
    ('tradewind-ocean', 'air', 'kg', 6000, 1, 16.00, 14.0, 5.00, 4.00, 1.0, 1.50, 5, 8),
    ('tradewind-ocean', 'sea', 'kg', 6000, 1, 22.00, 4.0, 8.00, 6.00, 1.5, 2.50, 21, 35)
ON CONFLICT (forwarder_id, mode) DO UPDATE SET
    billing_unit = EXCLUDED.billing_unit,
    dim_divisor = EXCLUDED.dim_divisor,
    rounding_increment = EXCLUDED.rounding_increment,
    minimum_charge_usd = EXCLUDED.minimum_charge_usd,
    fuel_surcharge_pct = EXCLUDED.fuel_surcharge_pct,
    handling_fee_usd = EXCLUDED.handling_fee_usd,
    consolidation_fee_usd = EXCLUDED.consolidation_fee_usd,
    insurance_pct = EXCLUDED.insurance_pct,
    insurance_minimum_usd = EXCLUDED.insurance_minimum_usd,
    transit_days_min = EXCLUDED.transit_days_min,
    transit_days_max = EXCLUDED.transit_days_max;

INSERT INTO freight_rate_tiers (rate_card_id, tier_no, up_to_weight, rate_usd_per_unit)
SELECT c.id, v.tier_no, v.up_to_weight, v.rate
FROM (VALUES
    ('gulfstream-cargo', 'air', 1, 5::numeric, 4.75::numeric),
    ('gulfstream-cargo', 'air', 2, 20, 4.10),
    ('gulfstream-cargo', 'air', 3, 50, 3.65),
    ('gulfstream-cargo', 'air', 4, NULL, 3.30),
    ('gulfstream-cargo', 'sea', 1, 50, 1.45),
    ('gulfstream-cargo', 'sea', 2, 200, 1.20),
    ('gulfstream-cargo', 'sea', 3, NULL, 1.05),
    ('island-link-freight', 'air', 1, 10, 4.40),
    ('island-link-freight', 'air', 2, 30, 3.90),
    ('island-link-freight', 'air', 3, NULL, 3.45),
    ('island-link-freight', 'sea', 1, 100, 1.35),
    ('island-link-freight', 'sea', 2, NULL, 1.10),
    ('caroni-consolidators', 'air', 1, 5, 9.60),
    ('caroni-consolidators', 'air', 2, 20, 8.40),
    ('caroni-consolidators', 'air', 3, NULL, 7.50),
    ('tradewind-ocean', 'air', 1, 10, 9.10),
    ('tradewind-ocean', 'air', 2, NULL, 7.80),
    ('tradewind-ocean', 'sea', 1, 100, 2.60),
    ('tradewind-ocean', 'sea', 2, NULL, 2.20)
) AS v(forwarder_id, mode, tier_no, up_to_weight, rate)
JOIN freight_rate_cards c ON c.forwarder_id = v.forwarder_id AND c.mode = v.mode
ON CONFLICT (rate_card_id, tier_no) DO UPDATE SET
    up_to_weight = EXCLUDED.up_to_weight,
    rate_usd_per_unit = EXCLUDED.rate_usd_per_unit;

COMMIT;
