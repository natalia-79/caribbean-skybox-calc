# LandedTT

**Live app:** [natalia-79.github.io/caribbean-skybox-calc](https://natalia-79.github.io/caribbean-skybox-calc/)

LandedTT is a Trinidad & Tobago skybox rate comparison and landed-cost calculator. It shows online shoppers what a Miami skybox package will really cost by the time it is collected in Trinidad or Tobago: courier freight, fuel and handling add-ons, and T&T customs charges.

## The shopper problem

Shopping from US stores through a Miami skybox is routine in Trinidad & Tobago, but the true cost of a package is hard to see before it arrives:

- **Rates are published in different shapes.** Some couriers quote a flat US$ rate per pound, some publish total-price tables with 0.5 lb steps, and others use weight tiers or an additional-pound rate. Comparing them means doing the arithmetic by hand.
- **Add-ons change the picture.** Fuel surcharges (13–20% of freight at several couriers), handling or admin fees, service charges, brokerage, insurance, and membership fees are listed on separate pages or in fine print.
- **Customs charges surprise people at pickup.** Online purchases attract the 7% Online Purchase Tax (OPT) and 12.5% VAT on top of import duty, all assessed on the CIF value in TTD.
- **Tobago deliveries can carry an extra local fee** that is easy to miss.

LandedTT puts 13 verified T&T skybox couriers side by side for a given item value, weight, product category, and destination, and breaks each quote into freight, fees, duty, OPT, VAT, and an estimated landed total in USD and TTD.

## Who it is for

- **Trinidad online shoppers** choosing a skybox courier before their next US order.
- **Tobago buyers** who need Tobago delivery fees included in the comparison.
- **Diaspora senders** in the US, Canada, or UK estimating what family back home will pay on collection.

## Data-trust decisions

- **One verified source of truth.** [`src/data/tt-skybox-data.json`](src/data/tt-skybox-data.json) was verified on **2026-12-19**. Rates, fees, transit times, and URLs come from that file. Unpublished fields stay `null` and are shown as **Not published** rather than guessed.
- **eZone is listed but not ranked.** eZone remains in the directory, but it is excluded from automatic ranking because its published table does not confirm whether the rate is per pound or a total. Showing it as "cheapest" could mislead shoppers.
- **Published rounding rules are respected.** For example, 0.5 lb table steps are used where a courier publishes them.
- **Fuel is treated as shipping cost.** Published fuel surcharges are included in CIF freight; handling, brokerage, and local Tobago fees stay outside CIF.
- **Editable exchange rate.** The default USD→TTD rate is the Central Bank selling rate **6.7716**; couriers often apply their own commercial rate (around 6.80), so shoppers can change it.
- **Estimates, not assessments.** Category duty rates are standard estimates from published government and courier tables. Customs assesses the final amount.

## Using the calculator

1. **Enter price & weight.** Type the item price in USD and the package weight in pounds.
2. **Pick what you're buying.** Choose a category under **What are you ordering?**, or tap **Not sure?** to open the category helper, type an everyday item such as "dumbbells", "treadmill" or "sneakers", and tap **Use this category**.
3. **Compare total cost in TTD.** Couriers are ranked cheapest first. The cheapest courier is marked with a **Cheapest** pill, and each card has a **See cost breakdown** toggle for freight, fees, duty, OPT and VAT.

- **Clear** resets the calculator: price and weight are emptied, the category, island, pre-alert and exchange rate return to their defaults, and the results show a prompt until a price and weight are entered again.
- **More options** keeps the pre-alert switch and the USD to TTD exchange rate tucked away until needed, so the main inputs fit on one screen.
- **Exercise equipment.** _Exercise & fitness equipment_ (treadmills, exercise bikes, weight benches, yoga mats, resistance bands) uses 20% duty, 7% OPT and 12.5% VAT, matching "Exercise Equipment (Other)" in the courier-published government rate table. _Exercise equipment (duty & tax waived)_ covers items on the 2025 sporting equipment waiver, such as dumbbells, kettlebells, barbells, weight plates and foam rollers, at 0% duty, 0% OPT and 0% VAT.
- **Saved quotes.** Open **Saved quotes** below the calculator to name and keep the current estimate, restore it later, or track changes across revisions. See [Saved quotes](#saved-quotes-go--postgresql).
- **FAQ** answers common questions about landed cost, OPT, categories, volumetric weight, pre-alerts and why estimates can differ from a final invoice.
- **About** introduces Natalia, the creator of LandedTT.

## Product documentation

- [Product Requirements Document](docs/PRD.md) — problem, personas, scope, prioritization, data-integrity rules, KPIs, and user stories with acceptance criteria
- [Roadmap](docs/ROADMAP.md) — shipped v1.0 and planned v1.1 and v2.0 work
- [Issues](https://github.com/natalia-79/caribbean-skybox-calc/issues) — shipped stories and the open backlog

LandedTT is a Trinidad & Tobago skybox rate comparison and landed-cost calculator. Shoppers enter an item value, package weight, item category and destination, and LandedTT ranks Miami skybox couriers by estimated landed cost in TTD and USD using published courier rates and the official CIF, Duty, Online Purchase Tax and VAT formulas.

The repository contains the React + TypeScript web app, a Go rate engine that serves the same calculation over HTTP, Python tooling that audits the tariff dataset, a Rust tariff matcher for customs classification and manifest estimates, a Python FX audit service for exchange-rate snapshots, batch shipment landed-cost audits and indicative C82 declaration summaries, a Go saved-quotes service backed by PostgreSQL, a PostgreSQL schema for tariffs and quote history, and Docker and Kubernetes deployment configuration.

The single source of truth is [`src/data/tt-skybox-data.json`](src/data/tt-skybox-data.json), verified on **2026-12-19**. Rates, fees, transit times, and URLs come from that file. Unpublished fields stay `null` and are shown as **Not published**. The Go service embeds a copy of the same file, and a Go test fails if the two copies diverge.

## Architecture

```mermaid
flowchart LR
  User["Browser"] --> Ingress["Ingress / Nginx"]
  Ingress --> Web["web: Nginx + React build"]
  Web -- "/api/*" --> API["rate-engine: Go HTTP API"]
  Web -- "/gateway/v1/landed-quote" --> GW["landed-quote-gateway: Kotlin"]
  GW --> API
  GW --> TM["tariff-matcher: Rust"]
  GW --> FX["fx-audit: Python"]
  GW --> FQ["freight-quotes: C#"]
  GW --> IC["import-compliance: Go"]
  GW --> SQ["saved-quotes: Go"]
  SQ --> PG
  API --> Engine["internal/calculator"]
  Engine --> Data["embedded tt-skybox-data.json"]
  API -. "optional quote history" .-> PG[("PostgreSQL")]
  Prom["Prometheus"] -- "/metrics" --> API
  JSON["src/data/tt-skybox-data.json"] --> PY["scripts/validate_data.py<br/>tools/tariff-validator"]
  JSON --> EngineTS["src/engine (browser fallback)"]
  EngineTS --> Web
```

| Layer          | Path                                                                  | Responsibility                                                               |
| -------------- | --------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| Dataset        | `src/data/tt-skybox-data.json`                                        | Verified couriers, tax rules, categories, FX                                 |
| Browser engine | `src/engine/`                                                         | Pure TypeScript customs, freight, fees, ranking; used when the API is absent |
| UI             | `src/components/`, `src/App.tsx`                                      | Calculator, directory, compare table, shareable URL state                    |
| Rate engine    | `services/rate-engine/`                                               | Go HTTP API for courier quotes, comparisons, health and Prometheus metrics   |
| Tariff matcher | `services/tariff-matcher/`                                            | Rust HTTP API and CLI for customs classification, manifest estimates and base-freight comparison |
| FX audit       | `services/fx-audit/`                                                  | Python HTTP API and CLI for USD/TTD snapshots, batch landed-cost audits and C82 summaries |
| Freight quotes | `services/freight-quotes/`                                            | C# / .NET 8 HTTP API and CLI for forwarder quotes, volumetric weight and consolidation savings |
| Landed quote gateway | `services/landed-quote-gateway/`                                | Kotlin HTTP API that aggregates classification, courier quotes, FX audit and forwarder quotes into `POST /v1/landed-quote` |
| Import compliance | `services/import-compliance/`                                      | Go HTTP API and CLI that screens carts against sample T&T import licensing, restricted and prohibited goods rules |
| Saved quotes | `services/saved-quotes/` | Go HTTP API for private saved quotes and revision history in PostgreSQL |
| Data tooling   | `scripts/`, `tools/tariff-validator/`                                 | Dataset audit, tariff schedule validation and courier freight benchmarks     |
| Database       | `db/`                                                                 | PostgreSQL schema and seed for couriers, rate tiers, fees, taxes, FX, quotes |
| Containers     | `Dockerfile`, `services/rate-engine/Dockerfile`, `services/tariff-matcher/Dockerfile`, `services/fx-audit/Dockerfile`, `docker-compose.yml` | Nginx web image, distroless Go and Rust images, Python FX audit image, local stack |
| Cluster        | `deploy/k8s/`                                                         | Kustomize base with staging and production overlays                          |
| Automation     | `.github/workflows/ci.yml`, `Makefile`, `scripts/dev.*`               | CI pipeline and developer workflows                                          |

### How the web app chooses an engine

The web app calculates quotes in the browser first. When the landed-quote gateway is configured, it then sends `POST /v1/landed-quote` with the same shipment and requests the full cost breakdown and import screening. A successful response is shown as **Live quote**, together with any restricted or prohibited item flags and required permits returned by the Go import compliance service. Shoppers can enter an optional item description, such as "wifi router" or "tomato seeds", to screen a specific item; the description does not change the selected customs category or price.

If the gateway times out, cannot be reached, or returns an invalid response, the calculator keeps the in-browser calculation and shows **Offline estimate**. If only import screening is unavailable, the live price remains and the page says that screening was unavailable.

Without a gateway, the web app asks `POST /api/v1/compare` for the same shipment. When the API answers with JSON, its result is shown and the page notes that quotes came from the rate engine. When the site is opened statically (for example from a static host or a plain file preview) or the API is unavailable, the browser result stays on screen, so the site works without a backend. Nginx returns `503` JSON for `/api/` when the rate engine is down, which triggers the same fallback. If a gateway is configured and that gateway fails, the web app falls back directly to the browser.

| Setting | Default | Description |
| ------- | ------- | ----------- |
| `VITE_LANDED_QUOTE_GATEWAY_URL` | unset | Build-time gateway base URL, either an absolute HTTP(S) URL or a root-relative path such as `/gateway`. Takes precedence over runtime configuration; an empty value or `off` disables the gateway |
| `VITE_LANDED_QUOTE_TIMEOUT_MS` | `8000` | Build-time timeout in milliseconds (100 to 60000) |
| `WEB_GATEWAY_URL` | `/gateway` | Runtime gateway base URL served by the web container at `/gateway-config`; `off` disables it |
| `WEB_GATEWAY_TIMEOUT_MS` | `8000` | Runtime timeout served by the web container |

Docker Compose and Kubernetes enable the gateway automatically through the same-origin Nginx proxy. The default GitHub Pages build has no gateway and calculates in the browser. To connect GitHub Pages to a deployed HTTPS gateway, set the repository Actions variable `LANDED_QUOTE_GATEWAY_URL` (and optionally `LANDED_QUOTE_TIMEOUT_MS`), redeploy, and add `https://natalia-79.github.io` to the gateway's `CORS_ALLOWED_ORIGINS`.

## T&T customs formula

Customs assesses in TTD.

```text
CIF  = item cost + insurance (if paid) + freight
Duty = CIF_TTD × duty rate
OPT  = CIF_TTD × OPT rate
VAT  = (CIF_TTD + Duty + OPT) × VAT rate
```

Default OPT is 7% and default VAT is 12.5%, unless a verified category publishes 0%. Category rates are standard estimates from published government and courier tables. Customs assesses the final amount.

Published fuel surcharge is included in CIF freight because fuel is part of the shipping cost. Handling, brokerage, and local Tobago fees stay outside CIF. The default USD→TTD rate is the Central Bank selling rate **6.7716**.

When package dimensions are supplied to the API, couriers that bill dimensional weight (Trinebox and Jet Box) use the greater of actual weight and `L × W × H / 139` inches. Couriers that publish actual-weight-only pricing are unaffected.

eZone remains in the directory but is excluded from automatic ranking because its published table does not confirm whether the rate is per pound or a total.

## Rate engine API

Base URL locally: `http://localhost:8081` (direct) or `http://localhost:8080/api/...` through Nginx.

| Method     | Path                 | Description                                                                      |
| ---------- | -------------------- | -------------------------------------------------------------------------------- |
| `GET`      | `/healthz`           | Liveness: process is running                                                     |
| `GET`      | `/readyz`            | Readiness: dataset loaded, database reachable when configured, not shutting down |
| `GET`      | `/metrics`           | Prometheus text metrics                                                          |
| `GET`      | `/api/v1/couriers`   | Courier directory with rate type and FX reference                                |
| `GET`      | `/api/v1/categories` | Item categories with duty, OPT and VAT rates                                     |
| `GET/POST` | `/api/v1/calculate`  | Landed-cost quote for one courier (`courier_id` required)                        |
| `GET/POST` | `/api/v1/compare`    | Ranked landed-cost comparison across all couriers                                |

Request fields (POST JSON; GET uses the same names as query parameters):

| Field                                                 | Type    | Default              | Notes                                                  |
| ----------------------------------------------------- | ------- | -------------------- | ------------------------------------------------------ |
| `item_value_usd`                                      | number  | `0`                  | Declared item value in USD                             |
| `weight_lb`                                           | number  | `2`                  | Actual package weight in pounds                        |
| `category`                                            | string  | `Clothing / apparel` | Category name, or `custom` to use the custom rates     |
| `custom_duty_pct`, `custom_opt_pct`, `custom_vat_pct` | number  | 20 / 7 / 12.5        | Used for `custom`                                      |
| `destination`                                         | string  | `trinidad`           | `trinidad` or `tobago`                                 |
| `pre_alerted`                                         | boolean | `true`               | Affects the aeropost service charge                    |
| `fx_rate`                                             | number  | `6.7716`             | USD→TTD rate                                           |
| `dimensions`                                          | object  | none                 | `{ "length_in": .., "width_in": .., "height_in": .. }` |
| `courier_id`                                          | string  | none                 | Required by `/api/v1/calculate`                        |

The browser engine's camelCase keys (`itemValueUsd`, `weightLb`, ...) are accepted as well.

```bash
# Compare all couriers
curl -s -X POST http://localhost:8081/api/v1/compare \
  -H 'Content-Type: application/json' \
  -d '{"item_value_usd":80,"weight_lb":2,"category":"Clothing / apparel","destination":"trinidad"}'

# Same comparison with query parameters
curl -s 'http://localhost:8081/api/v1/compare?value=80&weight=2&category=Clothing%20%2F%20apparel&dest=trinidad'

# One courier, with dimensions for dimensional-weight billing
curl -s 'http://localhost:8081/api/v1/calculate?courier_id=trinebox&weight_lb=3&item_value_usd=100&length_in=24&width_in=18&height_in=18'

# Directory, health and metrics
curl -s http://localhost:8081/api/v1/couriers
curl -s http://localhost:8081/healthz
curl -s http://localhost:8081/metrics
```

Invalid input returns `400` with an `{"error": "..."}` body; an unknown courier returns `404`.

### Configuration

| Variable               | Default | Description                                                           |
| ---------------------- | ------- | --------------------------------------------------------------------- |
| `PORT`                 | `8081`  | Listen port                                                           |
| `RATE_ENGINE_ADDR`     | unset   | Full listen address, overrides `PORT`                                 |
| `CORS_ALLOWED_ORIGINS` | `*`     | Comma-separated allowed origins                                       |
| `DATABASE_URL`         | unset   | PostgreSQL URL; when set, comparisons are recorded in `quote_history` |
| `LANDEDTT_DATASET`     | unset   | Path to an alternative dataset JSON file                              |
| `APP_VERSION`          | build   | Version reported by `/healthz` and metrics                            |
| `SHUTDOWN_TIMEOUT`     | `15s`   | Grace period for in-flight requests on `SIGINT`/`SIGTERM`             |

The service logs structured JSON with `log/slog` and shuts down gracefully.

## Tariff matcher (Rust)

`services/tariff-matcher/` is a Rust HTTP API and CLI that turns an everyday item description into a T&T customs category, estimates customs charges for a whole shipment manifest, and compares base air freight across the 12 ranked skybox couriers. It uses the same catalogue and scoring as the browser **Not sure?** category helper, so both give the same category for the same description, including the split between _Exercise & fitness equipment_ and _Exercise equipment (duty & tax waived)_.

The service depends only on the Rust standard library plus `serde`/`serde_json`, and keeps its catalogue compiled in.

| Method | Path                            | Description                                                                   |
| ------ | ------------------------------- | ----------------------------------------------------------------------------- |
| `GET`  | `/healthz`                      | Liveness                                                                      |
| `GET`  | `/readyz`                       | Readiness, with the catalogue entry count                                     |
| `GET`  | `/metrics`                      | Prometheus text metrics                                                       |
| `GET`  | `/api/v1/tariff/categories`     | The 14 customs categories with duty, OPT, VAT, indicative HS hint and examples |
| `GET`  | `/api/v1/tariff/classify`       | Classify `description` (or `q`); optional `limit` (1–10, default 3)            |
| `POST` | `/api/v1/tariff/classify`       | `{ "description": "dumbbells", "limit": 3 }`                                   |
| `POST` | `/api/v1/tariff/manifest`       | Estimate a JSON manifest; `?format=csv` returns line results as CSV            |
| `POST` | `/api/v1/tariff/manifest/csv`   | Estimate a CSV manifest (`description,value_usd,weight_lb,quantity,category`)  |

Each match returns the matched item, category, duty/OPT/VAT, a `custom` flag when the item has its own published rate (strollers, smart watches, exercise equipment parts), a score and confidence, the explanation shown to shoppers, and an indicative HS heading. HS hints are guidance only, not a customs ruling.

A manifest request takes `items` (each with `description`, `value_usd`, optional `weight_lb`, `quantity` and explicit `category`), plus optional `package_weight_lb`, `fx_rate`, `freight_usd` and `compare_couriers`. Freight is the supplied amount or, by default, the cheapest published base freight for the package weight. It is shared across lines by weight when every line has a weight, otherwise by value. Each line's taxes follow the CIF, duty, OPT and VAT formula. Lines that cannot be classified are reported and left out of the tax totals. Courier figures are base air freight only: fuel surcharges, handling, brokerage, insurance and Tobago fees are excluded, so use the rate engine for full landed-cost quotes.

```bash
# Classify a description
curl -s 'http://localhost:8082/api/v1/tariff/classify?description=kettlebells'

# Estimate a manifest
curl -s -X POST http://localhost:8082/api/v1/tariff/manifest \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"description":"dumbbells","value_usd":45,"weight_lb":8},{"description":"yoga mat","value_usd":20,"weight_lb":2}]}'

# Estimate a CSV manifest and get CSV back
curl -s -X POST http://localhost:8082/api/v1/tariff/manifest/csv \
  --data-binary @items.csv
```

CLI:

```bash
tariff-matcher classify "resistance bands"
tariff-matcher manifest items.csv --format csv
tariff-matcher manifest items.json --fx 6.80 --weight 12
tariff-matcher categories
```

| Variable               | Default | Description                           |
| ---------------------- | ------- | ------------------------------------- |
| `PORT`                 | `8082`  | Listen port                           |
| `TARIFF_MATCHER_ADDR`  | unset   | Full listen address, overrides `PORT` |
| `CORS_ALLOWED_ORIGINS` | `*`     | Comma-separated allowed origins       |

Run and test locally (requires Rust 1.75 or newer):

```bash
./scripts/tariff-matcher.sh test        # scripts\tariff-matcher.bat test on Windows
./scripts/tariff-matcher.sh serve       # HTTP API on http://localhost:8082
make rust-test
```

Deployment: `services/tariff-matcher/Dockerfile` builds a release binary and runs it on `distroless/cc:nonroot` as UID 65532, with the binary's `--healthcheck` flag for `HEALTHCHECK`. The `tariff-matcher` Compose service publishes port 8082. `deploy/k8s/base` adds a ConfigMap, Deployment, Service and NetworkPolicy for it. `db/tariff_classification.sql` stores the classification terms, aliases and indicative HS headings, the `tariff_classification_rates` view, and a `tariff_manifest_lines` table for reviewed manifests.

## FX audit (Python)

`services/fx-audit/` is a Python 3 HTTP API and CLI that records the USD/TTD reference snapshot, audits a batch of skybox shipments against the T&T customs formula, and produces an indicative C82 declaration summary. It uses only the Python standard library.

The reference snapshot is the Central Bank daily rate for **2026-12-18**: buying **6.7359**, selling **6.7716**. The selling rate is the LandedTT default assessment rate. Courier commercial rates recorded at verification are Swiftbox 6.80, Jet Box 6.80 and Trinebox 6.7999. A supplied courier rate is placed in one of these bands: below buying, inside the Central Bank spread, at the selling rate, between selling and the commercial band, within the commercial band, or above the commercial band.

Each shipment line is valued on CIF (item cost + insurance + freight), converted to TTD, and assessed as duty, 7% Online Purchase Tax and 12.5% VAT using the same category rates as the calculator. Declared duty, OPT, VAT or total taxes are compared with the recomputed amounts. Dimensions use volumetric weight `L × W × H / 139`, and the chargeable weight is the greater of actual and volumetric weight. Tobago lines note that local delivery fees sit outside the customs assessment. The C82 summary groups the audited lines by customs category. It is a review worksheet, not a lodged declaration.

| Method | Path | Description |
| ------ | ---- | ----------- |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Readiness, with the category count |
| `GET` | `/metrics` | Prometheus text metrics |
| `GET` | `/api/v1/fx/snapshot` | USD/TTD buying and selling rates, courier commercial rates and bands |
| `GET` | `/api/v1/fx/bands` | Band list, or classify `fx_rate` |
| `GET` | `/api/v1/categories` | The 14 customs categories with duty, OPT and VAT rates |
| `POST` | `/api/v1/audit` | Audit a JSON batch; `?format=csv` returns line results as CSV |
| `POST` | `/api/v1/audit/csv` | Audit a CSV batch (`shipment_ref,category,item_value_usd,...`) |
| `POST` | `/api/v1/declarations/c82` | Indicative C82 summary from JSON or CSV |
| `POST` | `/api/v1/declarations/c82/csv` | Indicative C82 summary as CSV |

A batch request takes `shipments` and optional `batch_ref`, `assessment_fx_rate` and `tolerance_ttd` (default 0.05). Each shipment needs `shipment_ref`, `category` and `item_value_usd`. Optional fields are `description`, `quantity`, `freight_usd`, `insurance_usd`, `weight_lb`, dimensions, `destination`, the courier `fx_rate`, and declared duty, OPT, VAT or total taxes. Lines that need attention are marked `review`.

```bash
# Reference snapshot and a courier rate band
curl -s http://localhost:8083/api/v1/fx/snapshot
curl -s 'http://localhost:8083/api/v1/fx/bands?fx_rate=6.80'

# Audit a JSON batch
curl -s -X POST http://localhost:8083/api/v1/audit \
  -H 'Content-Type: application/json' \
  -d '{"shipments":[{"shipment_ref":"SBX-1001","category":"Clothing / apparel","item_value_usd":80,"freight_usd":20}]}'

# Audit a CSV batch and get CSV back
curl -s -X POST 'http://localhost:8083/api/v1/audit/csv?format=csv' \
  --data-binary @services/fx-audit/tests/testdata/shipments.csv

# Indicative C82 summary
curl -s -X POST http://localhost:8083/api/v1/declarations/c82 \
  --data-binary @services/fx-audit/tests/testdata/shipments.csv
```

CLI:

```bash
python3 -m fx_audit snapshot
python3 -m fx_audit band 6.80
python3 -m fx_audit audit tests/testdata/shipments.csv --format csv
python3 -m fx_audit c82 tests/testdata/shipments.csv
python3 -m fx_audit categories
```

`audit` and `c82` exit with status 1 when any line is marked for review, and 2 when the input is invalid.

| Variable | Default | Description |
| -------- | ------- | ----------- |
| `PORT` | `8083` | Listen port |
| `FX_AUDIT_ADDR` | unset | Full listen address, overrides `PORT` |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated allowed origins |

Run and test locally (requires Python 3.11 or newer):

```bash
./scripts/fx-audit.sh test        # scripts\fx-audit.bat test on Windows
./scripts/fx-audit.sh serve       # HTTP API on http://localhost:8083
make fx-test
```

Deployment: `services/fx-audit/Dockerfile` runs the service on `python:3.13-slim` as UID 65532, with `python -m fx_audit --healthcheck` for `HEALTHCHECK`. The `fx-audit` Compose service publishes port 8083. `deploy/k8s/base` adds a ConfigMap, Deployment, Service and NetworkPolicy for it. `db/fx_audit.sql` stores the FX snapshot, courier commercial rates, rate bands, audited shipment batches and lines, and indicative C82 category summaries.

## Freight quotes (C# / .NET)

`services/freight-quotes/` is a .NET 8 minimal API and CLI that compares freight forwarder quotes for one or more parcels headed to Trinidad & Tobago. For each forwarder and mode (air or sea) it converts the parcel dimensions and weight into the rate card's billing unit, calculates the volumetric weight, and bills the chargeable weight: the greater of the actual and volumetric weight, rounded up to the card's billing increment.

Volumetric divisors are set per rate card. Cards billed in pounds use cubic inches per pound (139 or 166), and cards billed in kilograms use cubic centimetres per kilogram (5000 or 6000). Each card also sets per-unit weight tiers, a minimum charge, a fuel surcharge percentage, a handling fee, a consolidation fee and optional insurance (a percentage of the declared value, with a minimum). When several parcels are quoted, each forwarder is priced both as separate shipments and as one consolidated shipment, and the consolidation saving is reported. Quotes are ranked cheapest first by the consolidated total when there is more than one parcel.

Each quote includes a landed-cost handoff on the CIF basis used by the calculator: CIF = item cost + insurance (if paid) + freight, with the fuel surcharge counted as part of freight. Handling and consolidation fees stay outside CIF. Freight and CIF are given in USD and TTD at the Central Bank selling rate 6.7716 unless `fx_rate` is supplied. When `landed_cost` is present, duty, 7% Online Purchase Tax and 12.5% VAT are estimated on the CIF value in TTD.

The bundled rate cards in `services/freight-quotes/src/FreightQuotes/config/forwarders.json` are realistic in shape but are **example** rates, not any forwarder's published tariff. `FREIGHT_QUOTES_CONFIG` can point to another rate card file.

| Method | Path | Description |
| ------ | ---- | ----------- |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Readiness, with the forwarder count |
| `GET` | `/api/v1/freight/forwarders` | Forwarders, origins and example rate cards |
| `POST` | `/api/v1/freight/quotes` | Ranked quotes with volumetric weights, breakdowns, consolidation savings and the CIF handoff |

A quote request takes `parcels` and optional `origin` (default Miami), `destination` (`trinidad` or `tobago`), `mode` (`air`, `sea` or `all`), `insure`, `fx_rate`, `forwarders` and `landed_cost` (`duty_pct`, `opt_pct`, `vat_pct`). Each parcel needs `weight`; `weight_unit` is `kg` (default) or `lb`. Dimensions `length`, `width` and `height` are optional but must be given together, in `cm` (default) or `in`. Invalid input returns HTTP 400 with an `error` and a `details` list.

```bash
curl -s http://localhost:8084/api/v1/freight/forwarders

curl -s -X POST http://localhost:8084/api/v1/freight/quotes   -H 'Content-Type: application/json' \
  -d @services/freight-quotes/examples/quote-request.json
```

CLI:

```
dotnet FreightQuotes.dll quote services/freight-quotes/examples/quote-request.json
dotnet FreightQuotes.dll quote request.json --format json
dotnet FreightQuotes.dll forwarders
```

`quote` reads standard input when no file is given, and exits with status 2 when the input is invalid.

| Variable | Default | Description |
| -------- | ------- | ----------- |
| `PORT` | `8084` | Listen port |
| `FREIGHT_QUOTES_CONFIG` | bundled `config/forwarders.json` | Forwarder rate card JSON |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated allowed origins |

Run and test locally (requires the .NET 8 SDK):

```bash
./scripts/freight-quotes.sh test        # scripts\freight-quotes.bat test on Windows
./scripts/freight-quotes.sh serve       # HTTP API on http://localhost:8084
./scripts/freight-quotes.sh quote services/freight-quotes/examples/quote-request.json
make freight-test
```

Deployment: `services/freight-quotes/Dockerfile` is a multi-stage build that runs the xUnit tests, publishes the service and runs it on the ASP.NET Core 8 runtime as UID 65532, with `--healthcheck` for `HEALTHCHECK`. The `freight-quotes` Compose service publishes port 8084. `deploy/k8s/base` adds a ConfigMap, Deployment, Service and NetworkPolicy for it. `db/freight_quotes.sql` stores forwarders and their origins, rate cards and tiers, and quote requests with parcels and ranked results.

## Landed quote gateway (Kotlin)

`services/landed-quote-gateway/` is a Kotlin service on the JVM that gives API clients one call for a complete landed-cost quote. `POST /v1/landed-quote` accepts an item description or a customs category, the item value and the package weight, and combines the LandedTT services:

1. **Tariff matcher (Rust)** classifies the description when no category is supplied, and reports the match, its confidence and alternatives. Items with their own published rate, such as strollers at 0% duty, are priced with those item-specific percentages.
2. **Rate engine (Go)** ranks the skybox couriers by full landed cost for the chosen category, destination and exchange rate.
3. **FX audit (Python)** reassesses the customs charges for the cheapest courier at the Central Bank rate and checks the exchange rate used, for example flagging a courier commercial rate.
4. **Freight quotes (C#)** compares forwarder air and sea options for the same parcel, using the supplied dimensions when present.

The rate engine result is required. The FX audit and freight quotes are supplementary: if either is unavailable, the quote is still returned with that section marked `unavailable` and a warning. An explicit `category` always takes precedence over the matcher, and a warning notes when the two differ.

| Method | Path | Description |
| ------ | ---- | ----------- |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Readiness: `ready`, `degraded` when an optional service is down, or `503` `unavailable` when the rate engine is down |
| `GET` | `/metrics` | Prometheus text metrics |
| `POST` | `/v1/landed-quote` | Aggregated landed-cost quote |

Request fields:

| Field | Required | Description |
| ----- | -------- | ----------- |
| `description` | one of `description` or `category` | Everyday item description, for example `dumbbells` |
| `category` | one of `description` or `category` | Customs category name; overrides the matcher |
| `item_value_usd` | yes | Invoice value in USD, 0 to 1,000,000 |
| `weight_lb` | yes | Package weight in pounds, greater than 0 and at most 1000 |
| `destination` | no | `trinidad` (default) or `tobago` |
| `pre_alerted` | no | Whether the package was pre-alerted (default `true`) |
| `fx_rate` | no | USD to TTD rate; defaults to the Central Bank selling rate |
| `dimensions` | no | `{ "length_in": 24, "width_in": 18, "height_in": 12 }` for dimensional weight and forwarder quotes |
| `include_forwarders` | no | Set `false` to skip forwarder quotes (default `true`) |
| `custom_duty_pct`, `custom_opt_pct`, `custom_vat_pct` | no | All three percentages (0 to 100), with `category` set to `custom`; forwarded to the rate engine |
| `include_breakdown` | no | Set `true` to include `comparison`, the full rate-engine result with every courier's cost lines (default `false`) |
| `include_compliance` | no | Set `true` to screen the item with the import compliance service and include `import_compliance` (default `false`) |
| `compliance_description` | no | Additional item description (up to 200 characters) used only for import screening |
| `forwarder_mode` | no | `all` (default), `air` or `sea` |

```bash
curl -s -X POST http://localhost:8085/v1/landed-quote \
  -H 'Content-Type: application/json' \
  -d '{"description":"stroller","item_value_usd":120,"weight_lb":15,"destination":"tobago",
       "dimensions":{"length_in":30,"width_in":18,"height_in":14}}'
```

The response contains the normalised `request`, the `classification` (category, where it came from, the matcher suggestion and alternatives), the `customs_rates` applied, `couriers` (best, ranked and unranked, with customs breakdowns), the `fx_audit` assessment and findings, `freight_forwarders` with ranked options, and `warnings`. Invalid input returns `400`, a description that cannot be classified returns `422` with the instruction to pass a category, and an unavailable rate engine or tariff matcher returns `502`.

| Variable | Default | Description |
| -------- | ------- | ----------- |
| `PORT` | `8085` | Listen port |
| `RATE_ENGINE_URL` | `http://localhost:8081` | Go rate engine base URL |
| `TARIFF_MATCHER_URL` | `http://localhost:8082` | Rust tariff matcher base URL |
| `FX_AUDIT_URL` | `http://localhost:8083` | Python FX audit base URL |
| `FREIGHT_QUOTES_URL` | `http://localhost:8084` | C# freight quotes base URL |
| `IMPORT_COMPLIANCE_URL` | `http://localhost:8086` | Go import compliance base URL; `off` disables screening |
| `SAVED_QUOTES_URL` | `http://localhost:8087` | Go saved-quotes base URL; `off` disables saved quotes through the gateway |
| `UPSTREAM_TIMEOUT_MS` | `4000` | Timeout for each upstream call |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated allowed origins |
| `APP_VERSION` | `dev` | Version reported by `/healthz` and metrics |

Run and test locally (requires a Java 21 JDK and Gradle 8.11 or later):

```bash
./scripts/landed-quote-gateway.sh test    # scripts\landed-quote-gateway.bat test on Windows
./scripts/landed-quote-gateway.sh serve   # HTTP API on http://localhost:8085
make gateway-test
```

The service uses the JDK HTTP server and client with Gson for JSON, so it has no web framework dependency. Deployment: `services/landed-quote-gateway/Dockerfile` is a multi-stage build that runs the JUnit tests, installs the application and runs it on the Eclipse Temurin 21 JRE as UID 65532, with `--healthcheck` for `HEALTHCHECK`. The `landed-quote-gateway` Compose service publishes port 8085. `deploy/k8s/base` adds a ConfigMap, Deployment and Service for it, routes `/v1/landed-quote` on the Ingress to it, and its NetworkPolicy allows egress only to the six services it calls.

## Import compliance (Go)

`services/import-compliance/` is a Go service that screens a cart of items before they are shipped to Trinidad & Tobago. For each item it matches the HS code and the description against a sample set of import licensing, restricted and prohibited goods rules, and returns the overall outcome, the matched rules with the agencies involved, the permits that may be required, warnings and a pre-shipment checklist.

> **Sample rules only.** The rules in [`services/import-compliance/internal/rules/data/tt-import-rules.json`](services/import-compliance/internal/rules/data/tt-import-rules.json) are a sample screening set (`"status": "sample"`). They are not an official list and are not legal advice. Verify every result with the Trinidad and Tobago Customs and Excise Division, the Ministry of Trade and Industry and the licensing agency named on the matched rule before shipping. An item that matches no rule is reported as `review`, not `clear`, because the absence of a sample rule does not mean the item can be imported freely.

| Method | Path | Description |
| ------ | ---- | ----------- |
| `GET` | `/healthz` | Liveness, with the ruleset id, version and status |
| `GET` | `/readyz` | Readiness (`503` while shutting down) |
| `GET` | `/metrics` | Prometheus text metrics |
| `GET` | `/api/v1/compliance/rules` | The loaded ruleset |
| `GET` | `/api/v1/compliance/rules/{id}` | One rule, or `404` |
| `POST` | `/api/v1/compliance/check` | Screen a cart of up to 100 items |

Each item needs a `description`, an `hs_code` or a `category`; `quantity` and `origin_country` are optional. HS codes may be written with or without dots or spaces (`8517.62`, `851762`). Invalid input returns `400` with a list of problems.

```bash
curl -s -X POST http://localhost:8086/api/v1/compliance/check \
  -H 'Content-Type: application/json' \
  -d @services/import-compliance/examples/cart.json
```

Outcomes, from least to most severe: `clear`, `review`, `restricted` (a permit or licence may be required) and `prohibited`. The cart outcome is the most severe item outcome. The sample ruleset covers narcotics, counterfeit currency and goods, obscene material and offensive weapons (prohibited); firearms, explosives and fireworks, medicines, plants and seeds, live animals, animal products, pesticides, radio and wireless equipment, alcohol, tobacco, used tyres and left-hand drive vehicles (restricted); and used clothing and household goods (review).

The same checks are available from the command line:

```bash
./scripts/import-compliance.sh rules                                  # list the sample rules
./scripts/import-compliance.sh check services/import-compliance/examples/cart.json --format text
./scripts/import-compliance.sh check cart.json --strict               # exit 1 unless every item is clear
```

| Variable | Default | Description |
| -------- | ------- | ----------- |
| `PORT` | `8086` | Listen port |
| `IMPORT_COMPLIANCE_ADDR` | unset | Full listen address, overrides `PORT` |
| `COMPLIANCE_RULES` | unset | Path to an alternative ruleset JSON file (must keep `"status": "sample"`) |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated allowed origins |
| `APP_VERSION` | `dev` | Version reported by `/healthz` |

Run and test locally (requires Go 1.25 or later):

```bash
./scripts/import-compliance.sh test    # scripts\import-compliance.bat test on Windows
./scripts/import-compliance.sh serve   # HTTP API on http://localhost:8086
make compliance-test
```

The service uses only the Go standard library. Deployment: `services/import-compliance/Dockerfile` builds a static binary into a distroless, non-root image with `healthcheck` for `HEALTHCHECK`. The `import-compliance` Compose service publishes port 8086. `deploy/k8s/base` adds a ConfigMap, Deployment, Service and NetworkPolicy for it.

## Saved quotes (Go / PostgreSQL)

The **Saved quotes** panel below the calculator stores named package estimates and notes. Shoppers can reopen a quote, edit its details, save the current calculation as a new revision, view the price difference between revisions, search, export to CSV and delete quotes. Opening a saved quote restores its inputs and recalculates the estimate using current rates.

When the web app has a gateway configured, saved quotes pass through the Kotlin gateway to the Go `saved-quotes` service on port 8087, which stores them in PostgreSQL. On first save, the browser generates a random 256-bit private access key and keeps it in local storage. The database stores only the key's SHA-256 hash. Copy the key from **Private access key and other devices** to use the same workspace elsewhere; anyone with the key can access that workspace, and a lost key cannot be recovered.

Static hosting such as GitHub Pages stores saved quotes in the browser instead. When a gateway is configured, users can switch between server storage and browser storage; the two collections are separate, and a server error never silently saves data elsewhere.

Every private request requires `Authorization: Bearer <key>`, where the key is 64 lowercase hexadecimal characters (for example, generated with `openssl rand -hex 32`).

| Endpoint                            | Behavior                                                                                                 |
| ----------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `GET /v1/saved-quotes`              | List newest updates first; accepts `limit` (1–50, default 10), `cursor` and `q` (search names and notes) |
| `POST /v1/saved-quotes`             | Create a quote; optional `Idempotency-Key` makes retries safe                                            |
| `GET /v1/saved-quotes/{id}`         | Read one quote                                                                                           |
| `PATCH /v1/saved-quotes/{id}`       | Change `name` or `notes`, or add a `snapshot` revision; requires the current `version`                   |
| `DELETE /v1/saved-quotes/{id}`      | Delete a quote and its history; optional `?version=` prevents deleting a changed quote                   |
| `GET /v1/saved-quotes/{id}/history` | List revisions, newest first                                                                             |

The same paths are available on the gateway, and through the web container under `/gateway/v1/saved-quotes`. The service itself also exposes `/healthz`, `/readyz` and `/metrics`.

```bash
SAVED_KEY=$(openssl rand -hex 32)
curl -X POST http://localhost:8085/v1/saved-quotes \
  -H "Authorization: Bearer $SAVED_KEY" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: first-quote' \
  -d @services/saved-quotes/examples/create.json

curl -H "Authorization: Bearer $SAVED_KEY" \
  'http://localhost:8085/v1/saved-quotes?limit=10&q=Christmas'
```

The estimate is a snapshot of the result displayed by the calculator when the user saved it; restoring a quote recalculates it. Edits and new revisions increment `version`, and a stale version returns HTTP 409. A workspace holds up to 100 quotes, and each quote holds up to 50 revisions.

Run locally with Go 1.25 or later and PostgreSQL 17. The test database user must be allowed to create databases, because each integration test creates and drops an isolated database.

```bash
export DATABASE_URL='postgres://landedtt:landedtt@localhost:5432/landedtt?sslmode=disable'
bash ./scripts/saved-quotes.sh migrate
bash ./scripts/saved-quotes.sh serve
# In another terminal:
SAVED_QUOTES_TEST_DATABASE_URL="$DATABASE_URL" bash ./scripts/saved-quotes.sh test
```

Windows users can run `scripts\saved-quotes.bat` with `test`, `build`, `migrate` or `serve`. Without `SAVED_QUOTES_TEST_DATABASE_URL`, the database integration tests are skipped.

The [embedded migrations](services/saved-quotes/migrations/) create the independent `saved_quotes` schema and record each version and checksum in `saved_quotes.schema_migrations`. They apply atomically under an advisory lock, and the service refuses to start if an applied migration has changed. `AUTO_MIGRATE=true` is the default locally and in Compose. Set `AUTO_MIGRATE=false` to require migrations to be run separately. `PORT` defaults to 8087; the helper scripts use `SAVED_QUOTES_PORT`.

Compose runs the service only on the internal network. In Kubernetes, create the `landedtt-db` Secret with a `url` key containing the PostgreSQL URL before deploying. Each saved-quotes pod runs an init container that applies pending migrations, and the main container starts with `AUTO_MIGRATE=false`. Its NetworkPolicy allows requests only from the gateway and Prometheus and allows database connections on port 5432.

## Local development

```bash
npm ci
make dev            # or ./scripts/dev.sh (macOS/Linux), scripts\dev.bat (Windows)
```

The dev script starts the Go rate engine on port 8081 and the Vite dev server on [http://localhost:5173](http://localhost:5173), which proxies `/api` to the rate engine. Without Go installed, only the web app starts and calculations run in the browser. Start the tariff matcher separately with `./scripts/tariff-matcher.sh serve` (port 8082). Start the FX audit service with `./scripts/fx-audit.sh serve` (port 8083). Start the freight quotes service with `./scripts/freight-quotes.sh serve` (port 8084). Start the landed quote gateway with `./scripts/landed-quote-gateway.sh serve` (port 8085) once the other services are running. Start the import compliance service with `./scripts/import-compliance.sh serve` (port 8086).

To use the gateway from the Vite development server, run `VITE_LANDED_QUOTE_GATEWAY_URL=/gateway npm run dev` (macOS/Linux) or, in Windows Command Prompt, `set VITE_LANDED_QUOTE_GATEWAY_URL=/gateway && npm run dev`. Vite proxies `/gateway` to the gateway on port 8085 (`LANDED_QUOTE_GATEWAY_PORT` changes the port). Because this uses the same origin, no CORS change is needed. If the browser calls a gateway on another origin directly, list the web app's origin in the gateway's `CORS_ALLOWED_ORIGINS`.

### Docker Compose

```bash
docker compose up --build            # web, rate-engine, tariff-matcher, fx-audit, freight-quotes, landed-quote-gateway, import-compliance, postgres
docker compose --profile monitoring up --build   # also starts Prometheus on :9090
docker compose down
```

- Web app: [http://localhost:8080](http://localhost:8080)
- Rate engine: [http://localhost:8081](http://localhost:8081)
- Tariff matcher: [http://localhost:8082](http://localhost:8082)
- FX audit: [http://localhost:8083](http://localhost:8083)
- Freight quotes: [http://localhost:8084](http://localhost:8084)
- PostgreSQL is initialised from `db/schema.sql`, `db/seed.sql`, `db/tariff_classification.sql`, `db/fx_audit.sql` and `db/freight_quotes.sql` on first start.

Override `WEB_PORT`, `RATE_ENGINE_PORT`, `TARIFF_MATCHER_PORT`, `FX_AUDIT_PORT`, `FREIGHT_QUOTES_PORT`, `POSTGRES_USER`, `POSTGRES_PASSWORD` and `POSTGRES_DB` through the environment.

The web image builds the Vite bundle and serves it from unprivileged Nginx, which reverse-proxies `/api/` to `RATE_ENGINE_UPSTREAM` (default `rate-engine:8081`) and `/gateway/v1/landed-quote` and `/gateway/v1/saved-quotes` to `LANDED_QUOTE_GATEWAY_UPSTREAM` (default `landed-quote-gateway:8085`). Run `WEB_GATEWAY_URL=off docker compose up --build` to disable live gateway quotes in the web app. The rate engine image is a multi-stage build that produces a static binary on `distroless/static:nonroot`, runs as UID 65532 with a read-only filesystem, and uses the binary's `-healthcheck` flag for `HEALTHCHECK`.

## Kubernetes

```bash
# Inspect rendered manifests
kubectl kustomize deploy/k8s/overlays/production

# Deploy
kubectl apply -k deploy/k8s/overlays/staging
kubectl apply -k deploy/k8s/overlays/production

# Validate
make k8s-validate
```

`deploy/k8s/base` defines the namespace (Pod Security restricted), ConfigMap, web and rate engine Deployments, Services, Ingress, HorizontalPodAutoscalers, PodDisruptionBudgets and NetworkPolicies. Deployments run as non-root with `readOnlyRootFilesystem`, all capabilities dropped and the `RuntimeDefault` seccomp profile, and define liveness and readiness probes plus resource requests and limits.

| Overlay      | Namespace          | Replicas (web / rate engine) | HPA range  | Ingress host                                     |
| ------------ | ------------------ | ---------------------------- | ---------- | ------------------------------------------------ |
| `staging`    | `landedtt-staging` | 1 / 1                        | 1–2        | `staging.landedtt.example`                       |
| `production` | `landedtt`         | 3 / 3                        | 3–8 / 3–10 | `landedtt.example`, `www.landedtt.example` (TLS) |

Images are referenced as `ghcr.io/natalia-79/landedtt-web` and `ghcr.io/natalia-79/landedtt-rate-engine`; change the `images` entries in the overlays for your registry. The rate engine reads an optional `DATABASE_URL` from a Secret named `landedtt-db`. The saved-quotes service requires this Secret.

## Database

```bash
psql "$DATABASE_URL" -f db/schema.sql -f db/seed.sql
```

`db/schema.sql` creates `couriers`, `courier_rate_tiers`, `courier_fees`, `tax_categories`, `fx_rates` and `quote_history`, plus the `recent_best_quotes` view. `db/seed.sql` loads the verified dataset and can be re-run safely.

```bash
psql "$DATABASE_URL" -f db/tariff_classification.sql
```

`db/tariff_classification.sql` runs after the seed. It adds `tariff_classification_terms` (everyday item names and synonyms with their customs category, item-specific rates and indicative HS heading), the `tariff_classification_rates` view and `tariff_manifest_lines`, and can be re-run safely.

```bash
psql "$DATABASE_URL" -f db/fx_audit.sql
```

`db/fx_audit.sql` runs after the classification reference data. It adds the FX snapshot and courier commercial rates, FX rate bands, shipment audit batches and lines, indicative C82 declaration summaries, and the `fx_audit_reference` view, and can be re-run safely.

```
psql "$DATABASE_URL" -f db/freight_quotes.sql
```

`db/freight_quotes.sql` runs after the FX audit schema. It adds `freight_forwarders`, `freight_forwarder_origins`, `freight_rate_cards`, `freight_rate_tiers`, `freight_quote_requests`, `freight_quote_parcels` and `freight_quote_results`, plus the `freight_rate_card_summary` view. It seeds the example forwarder rate cards used by the freight quotes service and can be re-run safely.

```bash
psql "$DATABASE_URL" -f db/import_compliance.sql
```

`db/import_compliance.sql` runs after the freight quotes schema. It adds `import_compliance_rulesets`, `import_compliance_rules`, `import_compliance_checks` and `import_compliance_check_items`, plus the `import_compliance_rule_catalog` view. It seeds the sample ruleset used by the import compliance service and can be re-run safely.

Saved quotes use their own versioned migrations, applied by the [saved-quotes service](#saved-quotes-go--postgresql). They do not depend on the reference-data scripts above.

## Testing and validation

```bash
make test              # Vitest + Go tests (race detector) + Rust tariff matcher tests + Python FX audit tests + .NET freight quotes tests + Kotlin gateway tests + Go import compliance tests + Python tariff validator tests
make lint              # ESLint, gofmt check, go vet
make validate-data     # Python dataset audit
make validate-tariffs  # Tariff schedule validation and courier freight benchmark
make ci                # Everything CI runs for the app and tooling
```

Direct commands:

```bash
npm run typecheck && npm run lint && npm test && npm run build
npm run test:web-gateway   # browser gateway client, fallback and live quote UI
(cd services/rate-engine && go vet ./... && go test -race ./...)
(cd services/tariff-matcher && cargo test --locked)
(cd services/fx-audit && python3 -m unittest discover -s tests -v)
python3 scripts/validate_data.py
python3 tools/tariff-validator/validate_tariffs.py --benchmark
python3 -m pytest -q tools/tariff-validator
```

The Go calculator is checked against 225 quote sets produced by the browser engine (`services/rate-engine/internal/calculator/testdata/browser_engine_golden.json`), and the Python benchmark checks 2,439 freight values from the same source, so all three implementations stay in agreement.

## Continuous integration

`.github/workflows/ci.yml` runs on pushes to `main` and on pull requests:

- **web**: typecheck, lint, Vitest, production build
- **rate-engine**: `gofmt` check, `go vet`, `go test -race`, build
- **tariff-matcher**: `cargo test --locked`, release build and CLI smoke test
- **fx-audit**: `python -m unittest discover -s tests -v` and CLI smoke test
- **freight-quotes**: `dotnet build`, `dotnet test` and CLI smoke test on .NET 8
- **landed-quote-gateway**: Gradle build, JUnit tests and HTTP smoke test on Java 21
- **import-compliance**: `gofmt` check, `go vet`, `go test -race`, build and CLI/HTTP smoke test
- **saved-quotes**: `gofmt` check, `go vet`, `go test -race` with PostgreSQL 17, migration and HTTP smoke test
- **tariffs**: dataset audit, tariff validation and benchmark, pytest
- **database**: loads the schema, seed, classification reference data, FX audit schema, freight quotes schema and import compliance schema twice into PostgreSQL 17 and verifies quote history writes
- **containers**: builds all eight images and smoke-tests the Compose stack through the Nginx proxy, the tariff matcher port, the FX audit port, the freight quotes port, the landed quote gateway port and the import compliance port
- **manifests**: builds each Kustomize overlay and validates it with kubeconform

## Make targets

| Target                      | Action                                                 |
| --------------------------- | ------------------------------------------------------ |
| `make dev`                  | Start the rate engine and Vite dev server              |
| `make test`                 | Run Vitest, Go and Python tests                        |
| `make lint`                 | Run ESLint, gofmt check and `go vet`                   |
| `make typecheck`            | Run the TypeScript project build                       |
| `make validate-data`        | Run the Python dataset audit                           |
| `make validate-tariffs`     | Validate tariff schedules and print courier benchmarks |
| `make build`                | Typecheck and create the production bundle             |
| `make go-build`             | Build the rate engine binary into `bin/`               |
| `make rust-test`            | Run the Rust tariff matcher tests                      |
| `make rust-run`             | Start the tariff matcher API on port 8082              |
| `make fx-test`              | Run the Python FX audit tests                          |
| `make fx-run`               | Start the FX audit API on port 8083                    |
| `make freight-test`         | Run the .NET freight quotes tests                      |
| `make freight-run`          | Start the freight quotes API on port 8084              |
| `make compliance-test`      | Run the Go import compliance tests                     |
| `make compliance-run`       | Start the import compliance API on port 8086           |
| `make saved-test`           | Test the Go saved-quotes service                       |
| `make saved-run`            | Start the saved-quotes API on port 8087                |
| `make saved-migrate`        | Apply saved-quotes database migrations                 |
| `make db-check`             | Load schema and seed twice into `DATABASE_URL`         |
| `make docker-build`         | Build the web and rate engine images                   |
| `make docker-up`            | Start the Compose stack                                |
| `make docker-down`          | Stop the Compose stack                                 |
| `make k8s-validate`         | Render and validate all Kustomize overlays             |
| `make k8s-apply-staging`    | Apply the staging overlay                              |
| `make k8s-apply-production` | Apply the production overlay                           |

## Repository layout

```text
.
├── src/                      React + TypeScript app and browser calculation engine
├── public/                   Static assets and dataset copy
├── services/rate-engine/     Go rate engine (cmd/server, internal/{api,calculator,store,tariff})
├── services/tariff-matcher/  Rust tariff matcher HTTP API and CLI
├── services/fx-audit/        Python FX snapshot, batch landed-cost audit and C82 summary
├── services/freight-quotes/  C# / .NET freight forwarder quote and volumetric weight comparator
├── services/landed-quote-gateway/  Kotlin gateway aggregating the services into one landed quote
├── services/import-compliance/  Go import compliance screening for sample T&T licensing and restricted goods rules
├── services/saved-quotes/    Go private saved quotes API and PostgreSQL migrations
├── tools/tariff-validator/   Python tariff validator, benchmark and tests
├── scripts/                  Dataset audit CLI, dev scripts, tariff-matcher, fx-audit, freight-quotes and import-compliance helpers
├── db/                       schema.sql, seed.sql, tariff_classification.sql, fx_audit.sql, freight_quotes.sql and import_compliance.sql
├── deploy/k8s/               Kustomize base and staging/production overlays
├── deploy/prometheus/        Prometheus scrape configuration for Compose
├── Dockerfile                Web image (Vite build + unprivileged Nginx)
├── nginx.conf                Nginx template with /api/ reverse proxy
├── docker-compose.yml        web, rate-engine, tariff-matcher, fx-audit, freight-quotes, landed-quote-gateway, import-compliance, saved-quotes, postgres, optional prometheus
└── .github/workflows/ci.yml  CI pipeline
```
