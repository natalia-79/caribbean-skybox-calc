-- LandedTT FX rate snapshot and batch shipment landed-cost audit.
-- Used by the Python service in services/fx-audit.
--
-- Stores the USD/TTD reference snapshot and courier commercial rates, the
-- bands used to review a rate, and audited shipment batches with their
-- indicative C82 declaration summaries.
--
-- Apply after the base schema and seed:
--   psql "$DATABASE_URL" -f db/schema.sql -f db/seed.sql -f db/fx_audit.sql
--
-- Safe to re-run: tables use IF NOT EXISTS and rows are upserted.

BEGIN;

CREATE TABLE IF NOT EXISTS fx_rate_snapshots (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    pair            text           NOT NULL DEFAULT 'USD/TTD',
    rate_date       date           NOT NULL,
    buying_rate     numeric(10, 4) NOT NULL CHECK (buying_rate > 0),
    selling_rate    numeric(10, 4) NOT NULL CHECK (selling_rate > 0),
    source          text           NOT NULL,
    UNIQUE (pair, rate_date, source),
    CHECK (selling_rate >= buying_rate)
);

CREATE TABLE IF NOT EXISTS fx_courier_rates (
    snapshot_id     bigint         NOT NULL REFERENCES fx_rate_snapshots (id) ON DELETE CASCADE,
    courier_name    text           NOT NULL,
    rate            numeric(10, 4) NOT NULL CHECK (rate > 0),
    PRIMARY KEY (snapshot_id, courier_name)
);

CREATE TABLE IF NOT EXISTS fx_rate_bands (
    band            text PRIMARY KEY,
    label           text    NOT NULL,
    review          boolean NOT NULL DEFAULT false,
    sort_order      integer NOT NULL
);

CREATE TABLE IF NOT EXISTS shipment_audit_batches (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_ref           text           NOT NULL UNIQUE,
    assessment_fx_rate  numeric(10, 4) NOT NULL CHECK (assessment_fx_rate > 0),
    tolerance_ttd       numeric(10, 2) NOT NULL DEFAULT 0.05 CHECK (tolerance_ttd >= 0),
    line_count          integer        NOT NULL DEFAULT 0 CHECK (line_count >= 0),
    review_count        integer        NOT NULL DEFAULT 0 CHECK (review_count >= 0),
    cif_ttd             numeric(14, 2) CHECK (cif_ttd IS NULL OR cif_ttd >= 0),
    duty_ttd            numeric(14, 2) CHECK (duty_ttd IS NULL OR duty_ttd >= 0),
    opt_ttd             numeric(14, 2) CHECK (opt_ttd IS NULL OR opt_ttd >= 0),
    vat_ttd             numeric(14, 2) CHECK (vat_ttd IS NULL OR vat_ttd >= 0),
    total_tax_ttd       numeric(14, 2) CHECK (total_tax_ttd IS NULL OR total_tax_ttd >= 0),
    audited_at          timestamptz    NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS shipment_audit_lines (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_id            bigint         NOT NULL REFERENCES shipment_audit_batches (id) ON DELETE CASCADE,
    line_no             integer        NOT NULL CHECK (line_no > 0),
    shipment_ref        text           NOT NULL,
    description         text,
    category            text           NOT NULL REFERENCES tax_categories (category),
    quantity            integer        NOT NULL DEFAULT 1 CHECK (quantity > 0),
    destination         text           NOT NULL DEFAULT 'trinidad' CHECK (destination IN ('trinidad', 'tobago')),
    item_value_usd      numeric(12, 2) NOT NULL CHECK (item_value_usd >= 0),
    freight_usd         numeric(12, 2) NOT NULL DEFAULT 0 CHECK (freight_usd >= 0),
    insurance_usd       numeric(12, 2) NOT NULL DEFAULT 0 CHECK (insurance_usd >= 0),
    weight_lb           numeric(8, 2) CHECK (weight_lb IS NULL OR weight_lb > 0),
    courier_fx_rate     numeric(10, 4) CHECK (courier_fx_rate IS NULL OR courier_fx_rate > 0),
    cif_usd             numeric(12, 2) NOT NULL CHECK (cif_usd >= 0),
    cif_ttd             numeric(14, 2) NOT NULL CHECK (cif_ttd >= 0),
    duty_ttd            numeric(14, 2) NOT NULL CHECK (duty_ttd >= 0),
    opt_ttd             numeric(14, 2) NOT NULL CHECK (opt_ttd >= 0),
    vat_ttd             numeric(14, 2) NOT NULL CHECK (vat_ttd >= 0),
    total_tax_ttd       numeric(14, 2) NOT NULL CHECK (total_tax_ttd >= 0),
    declared_taxes_ttd  numeric(14, 2) CHECK (declared_taxes_ttd IS NULL OR declared_taxes_ttd >= 0),
    status              text           NOT NULL CHECK (status IN ('ok', 'review')),
    UNIQUE (batch_id, line_no)
);

CREATE INDEX IF NOT EXISTS shipment_audit_lines_ref_idx
    ON shipment_audit_lines (shipment_ref);
CREATE INDEX IF NOT EXISTS shipment_audit_lines_status_idx
    ON shipment_audit_lines (status, category);

CREATE TABLE IF NOT EXISTS customs_declaration_summaries (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_id            bigint         NOT NULL REFERENCES shipment_audit_batches (id) ON DELETE CASCADE,
    document            text           NOT NULL DEFAULT 'C82',
    category            text           NOT NULL REFERENCES tax_categories (category),
    lines               integer        NOT NULL CHECK (lines >= 0),
    quantity            integer        NOT NULL CHECK (quantity >= 0),
    cif_ttd             numeric(14, 2) NOT NULL CHECK (cif_ttd >= 0),
    duty_ttd            numeric(14, 2) NOT NULL CHECK (duty_ttd >= 0),
    opt_ttd             numeric(14, 2) NOT NULL CHECK (opt_ttd >= 0),
    vat_ttd             numeric(14, 2) NOT NULL CHECK (vat_ttd >= 0),
    total_tax_ttd       numeric(14, 2) NOT NULL CHECK (total_tax_ttd >= 0),
    generated_at        timestamptz    NOT NULL DEFAULT now(),
    UNIQUE (batch_id, document, category)
);

INSERT INTO fx_rate_snapshots (pair, rate_date, buying_rate, selling_rate, source) VALUES
    ('USD/TTD', '2026-12-18', 6.7359, 6.7716, 'Central Bank of Trinidad and Tobago - Exchange Rates (Daily)')
ON CONFLICT (pair, rate_date, source) DO UPDATE SET
    buying_rate = EXCLUDED.buying_rate,
    selling_rate = EXCLUDED.selling_rate;

INSERT INTO fx_courier_rates (snapshot_id, courier_name, rate)
SELECT s.id, v.courier_name, v.rate
FROM fx_rate_snapshots s
CROSS JOIN (VALUES
    ('Swiftbox', 6.8000::numeric),
    ('Jet Box', 6.8000::numeric),
    ('Trinebox', 6.7999::numeric)
) AS v(courier_name, rate)
WHERE s.pair = 'USD/TTD'
  AND s.rate_date = '2026-12-18'
  AND s.source = 'Central Bank of Trinidad and Tobago - Exchange Rates (Daily)'
ON CONFLICT (snapshot_id, courier_name) DO UPDATE SET rate = EXCLUDED.rate;

INSERT INTO fx_rate_bands (band, label, review, sort_order) VALUES
    ('below_buying', 'Below the Central Bank buying rate', true, 1),
    ('cbtt_spread', 'Inside the Central Bank buying-to-selling spread', false, 2),
    ('cbtt_selling', 'Central Bank selling rate', false, 3),
    ('between_selling_and_commercial', 'Above the Central Bank selling rate and below recorded courier rates', false, 4),
    ('commercial', 'Within the courier commercial rate band', false, 5),
    ('above_commercial', 'Above the recorded courier commercial rates', true, 6)
ON CONFLICT (band) DO UPDATE SET
    label = EXCLUDED.label,
    review = EXCLUDED.review,
    sort_order = EXCLUDED.sort_order;

-- Latest snapshot with the courier commercial band used by the audit.
CREATE OR REPLACE VIEW fx_audit_reference AS
SELECT s.pair,
       s.rate_date,
       s.buying_rate,
       s.selling_rate,
       s.selling_rate - s.buying_rate AS spread,
       s.source,
       min(c.rate) AS commercial_low,
       max(c.rate) AS commercial_high
FROM fx_rate_snapshots s
LEFT JOIN fx_courier_rates c ON c.snapshot_id = s.id
GROUP BY s.id, s.pair, s.rate_date, s.buying_rate, s.selling_rate, s.source;

COMMIT;
