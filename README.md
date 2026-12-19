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

## Product documentation

- [Product Requirements Document](docs/PRD.md) — problem, personas, scope, prioritization, data-integrity rules, KPIs, and user stories with acceptance criteria
- [Roadmap](docs/ROADMAP.md) — shipped v1.0 and planned v1.1 and v2.0 work
- [Issues](https://github.com/natalia-79/caribbean-skybox-calc/issues) — shipped stories and the open backlog

The browser app is a React + TypeScript client. The calculation engine is pure TypeScript. A Python 3 CLI audits the verified courier and tax dataset.

# LandedTT

LandedTT is a Trinidad & Tobago skybox rate comparison and landed-cost calculator. The browser app is a React + TypeScript client. The calculation engine is pure TypeScript. A Python 3 CLI audits the verified courier and tax dataset.

The single source of truth is [`src/data/tt-skybox-data.json`](src/data/tt-skybox-data.json), verified on **2026-12-19**. Rates, fees, transit times, and URLs come from that file. Unpublished fields stay `null` and are shown as **Not published**.

## Architecture

```mermaid
flowchart LR
  JSON["src/data/tt-skybox-data.json"] --> PY["scripts/validate_data.py"]
  JSON --> DATA["src/data/dataset.ts"]
  DATA --> ENGINE["src/engine/*"]
  ENGINE --> UI["React UI"]
  ENGINE --> TESTS["Vitest"]
  UI --> BUILD["Vite production build"]
  BUILD --> DOCKER["Nginx container"]
  PY --> CI["GitHub Actions"]
  TESTS --> CI
  BUILD --> CI
```

| Layer     | Path                               | Responsibility                                            |
| --------- | ---------------------------------- | --------------------------------------------------------- |
| Dataset   | `src/data/tt-skybox-data.json`     | Verified couriers, tax rules, categories, FX              |
| Engine    | `src/engine/`                      | Pure TypeScript customs, freight, fees, ranking           |
| UI        | `src/components/`, `src/App.tsx`   | Calculator, directory, compare table, shareable URL state |
| Audit CLI | `scripts/validate_data.py`         | Schema, URL, rate, and customs-example invariants         |
| Delivery  | `Dockerfile`, `docker-compose.yml` | Multi-stage Node build + Nginx runtime                    |

The engine does not import React. UI components call `compareCouriers()` and render the returned quotes.

## Stack and tooling

- **TypeScript 5.9** with `strict: true` and `noUncheckedIndexedAccess`
- **React 19** and **Vite 8**
- **Vitest** for engine and ranking tests
- **ESLint 10** with `typescript-eslint`, React Hooks, and Prettier compatibility
- **Prettier** for formatting
- **Python 3.12** standard library for dataset validation
- **Docker** multi-stage image and Compose
- **GitHub Actions** CI
- **Make** targets for local workflows

## T&T customs formula

Customs assesses in TTD.

```text
CIF  = item cost + insurance (if paid) + freight
Duty = CIF_TTD × duty rate
OPT  = CIF_TTD × OPT rate
VAT  = (CIF_TTD + Duty + OPT) × VAT rate
```

Default OPT is 7% and default VAT is 12.5%, unless a verified category publishes 0%. Category rates are standard estimates from published government and courier tables. Customs assesses the final amount.

The engine includes published fuel surcharge in CIF freight because fuel is part of the shipping cost. Handling, brokerage, and local Tobago fees stay outside CIF. The default USD→TTD rate is the Central Bank selling rate **6.7716**.

eZone remains in the directory but is excluded from automatic ranking because its published table does not confirm whether the rate is per pound or a total.

## Local development

```bash
npm ci
make dev
```

The Vite dev server defaults to [http://localhost:5173](http://localhost:5173).

## Verification commands

```bash
make typecheck
make lint
make test
make validate-data
make build
make ci
```

Equivalent npm / Python commands:

```bash
npm run typecheck
npm run lint
npm test
python3 scripts/validate_data.py
python3 scripts/validate_data.py --json
npm run build
```

## Docker

```bash
make docker
make docker-up
```

Compose publishes the production site at [http://localhost:8080](http://localhost:8080).

## Make targets

| Target               | Action                                     |
| -------------------- | ------------------------------------------ |
| `make dev`           | Start the Vite dev server                  |
| `make test`          | Run Vitest                                 |
| `make lint`          | Run ESLint                                 |
| `make typecheck`     | Run the TypeScript project build           |
| `make validate-data` | Run the Python dataset audit               |
| `make build`         | Typecheck and create the production bundle |
| `make docker`        | Build the production image                 |
