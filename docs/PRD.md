# LandedTT — Product Requirements Document

**Product:** LandedTT — Trinidad & Tobago skybox rate comparison and landed-cost calculator
**Status:** v1.0 shipped
**Dataset verified:** 2026-12-19
**Live app:** https://natalia-79.github.io/caribbean-skybox-calc/

## 1. Problem statement

People in Trinidad & Tobago buy regularly from US online stores and ship to a Miami skybox address. Before choosing a courier, a shopper wants to know the full cost of getting a package home. Today that means:

- Opening many courier websites, each of which publishes rates differently (flat per-pound rates, total-price tables, weight tiers, additional-pound rates).
- Finding fuel surcharges, handling, admin, service, brokerage, insurance, and membership fees that are often listed separately from the headline rate.
- Estimating T&T customs charges: import duty, the 7% Online Purchase Tax (OPT), and 12.5% VAT, all assessed on the CIF value converted to TTD.
- Remembering Tobago delivery surcharges when the package is going to Tobago.

The result is guesswork, and surprise charges at pickup. LandedTT gives one neutral, side-by-side estimate of the landed cost for each verified courier, with every component shown.

## 2. Target users

### Persona A — Trinidad online shopper

- **Context:** Shops from US retailers several times a year and uses a Miami skybox.
- **Goal:** Pick the courier with the lowest real landed cost for a specific order, not just the lowest headline rate.
- **Pain:** Headline rates hide fuel and handling fees; customs charges are unclear.
- **Needs:** Quick comparison by weight, value, and category; clear breakdown; ability to share the result.

### Persona B — Tobago buyer

- **Context:** Lives in Tobago and collects or receives packages forwarded from Trinidad.
- **Goal:** Compare couriers that serve Tobago, including any Tobago delivery fee.
- **Pain:** Tobago fees vary (for example TT$30 per delivery, or USD 2.00 per invoice) and are easy to miss.
- **Needs:** A Tobago destination option that adds published Tobago fees to the estimate.

### Persona C — Diaspora sender

- **Context:** Lives in the US, Canada, or the UK and orders gifts or essentials for family in T&T.
- **Goal:** Estimate what family members will pay locally when the package is collected, and choose a sensible courier.
- **Pain:** Unfamiliar with T&T customs rules and local courier pricing.
- **Needs:** Plain explanations of duty, OPT, and VAT; totals in both USD and TTD.

## 3. Scope

### In scope for v1.0

- Comparison of 13 verified T&T Miami skybox couriers.
- Inputs: item value (USD), weight (lb), product category (14 categories plus custom rates), destination (Trinidad or Tobago), Aeropost pre-alert status, and USD→TTD exchange rate.
- Per-courier breakdown: freight, fuel surcharge, fees, CIF, duty, OPT, VAT, Tobago fees, and estimated landed total in USD and TTD.
- Ranking by estimated landed total, with unrankable couriers listed separately and explained.
- Courier directory and side-by-side compare table, including unpublished fields shown as **Not published**.
- Shareable calculation links through URL query parameters.
- Verified dataset with a Python validation CLI, unit tests, Docker image, and CI.

### Non-goals

- Booking, paying for, or tracking shipments.
- Acting as a courier, customs broker, or official customs assessment.
- Accounts, saved history, or notifications.
- Domestic or inter-island courier pricing.
- Guessing unpublished rates or fees.

## 4. Prioritization (MoSCoW)

| Priority    | Feature                                                                            | Release | Notes                                                           |
| ----------- | ---------------------------------------------------------------------------------- | ------- | --------------------------------------------------------------- |
| Must        | Landed-cost comparison across verified couriers                                    | v1.0    | Core value of the product                                       |
| Must        | T&T customs calculation (CIF, duty, 7% OPT, 12.5% VAT)                             | v1.0    | Matches published government method                             |
| Must        | Courier-specific rate structures and rounding (tiers, tables, 0.5 lb steps)        | v1.0    | Needed for accurate freight                                     |
| Must        | Show unpublished data as **Not published**                                         | v1.0    | Protects trust                                                  |
| Must        | Exclude eZone from ranking while its rate unit is unconfirmed                      | v1.0    | Avoids misleading "cheapest" results                            |
| Should      | Tobago destination with published Tobago fees                                      | v1.0    | Serves Tobago buyers                                            |
| Should      | Editable USD→TTD exchange rate                                                     | v1.0    | Couriers use commercial rates around 6.80                       |
| Should      | Aeropost pre-alert vs non-pre-alert service charge                                 | v1.0    | Pre-alerted USD 2.99 + VAT, otherwise USD 4.99 + VAT            |
| Should      | Shareable calculation URL                                                          | v1.0    | Lets users send results to family                               |
| Should      | Directory filters (free membership, free Trinidad delivery, Tobago, all-inclusive) | v1.0    | Helps narrow choices                                            |
| Could       | Volumetric (dimensional) weight input                                              | v1.1    | Some couriers bill the greater of actual and dimensional weight |
| Could       | Automated courier rate-change checks                                               | v1.1    | Keeps the dataset current                                       |
| Could       | Multi-island customs support (Jamaica, Barbados, Guyana)                           | v2.0    | Regional expansion                                              |
| Won't (now) | Shipment booking or payments                                                       | —       | Outside product scope                                           |
| Won't (now) | User accounts                                                                      | —       | Adds friction without improving estimates                       |

## 5. Data-integrity rules

1. `src/data/tt-skybox-data.json` is the single source of truth. UI and engine values come from it.
2. Every courier record keeps its source URLs. The dataset records the verification date.
3. Unpublished values are stored as `null` and displayed as **Not published**; they are never filled with estimates.
4. A courier whose published rate cannot be interpreted reliably is excluded from automatic ranking and shown with the reason (currently eZone: "Rate unit unconfirmed — check directly with eZone").
5. Published fuel surcharges are included in CIF freight. Handling, brokerage, and local Tobago fees stay outside CIF.
6. Customs is assessed in TTD using the editable exchange rate, defaulting to the Central Bank selling rate 6.7716.
7. Category duty, OPT, and VAT rates are standard estimates from published government and courier tables; the UI states that customs assesses the final amount.
8. Couriers that do not offer Miami skybox service to Trinidad (for example ShipMe, which serves Jamaica) are excluded and the reason recorded.
9. `scripts/validate_data.py` checks schema, URLs, rates, and customs examples in CI.

## 6. Success metrics

These are proposed measures for the live app; analytics are not yet instrumented.

| Metric                  | Definition                                                                | v1.0 target                     |
| ----------------------- | ------------------------------------------------------------------------- | ------------------------------- |
| Completed comparisons   | Sessions where a user changes at least one input and views ranked results | Track baseline in first 60 days |
| Shared calculations     | Share-link actions as a share of completed comparisons                    | ≥ 10%                           |
| Tobago usage            | Comparisons with destination set to Tobago                                | Track baseline                  |
| Data freshness          | Days since `last_verified_date` in the dataset                            | ≤ 30 days                       |
| Data accuracy reports   | Reported mismatches between LandedTT and courier invoices                 | Trending down each month        |
| Calculation correctness | Engine unit tests passing in CI                                           | 100%                            |
| Performance             | Time to interactive on a mid-range mobile connection                      | < 3 s                           |

## 7. Core user stories and acceptance criteria

### US-1 — Compare landed cost across couriers

**As a** Trinidad online shopper, **I want** to enter my item value, weight, and category **so that** I can see which courier gives the lowest estimated landed cost.

- **Given** the calculator is open with default inputs, **when** I enter an item value of US$100, a weight of 3 lb, and category "Clothing / apparel", **then** each rankable courier shows freight, fees, duty, OPT, VAT, and an estimated landed total in USD and TTD.
- **Given** results are shown, **when** I look at the ranking, **then** couriers are ordered from lowest to highest estimated landed total.

### US-2 — See customs charges before pickup

**As a** diaspora sender, **I want** duty, OPT, and VAT shown separately **so that** I understand what my family will pay at collection.

- **Given** a category with standard rates, **when** a quote is calculated, **then** CIF = item cost + insurance (if paid) + freight, OPT = CIF × 7%, and VAT = (CIF + duty + OPT) × 12.5%, assessed in TTD.
- **Given** a category published as exempt (for example laptops or phones), **when** a quote is calculated, **then** the exempt charges are shown as 0%.

### US-3 — Include Tobago delivery fees

**As a** Tobago buyer, **I want** to choose Tobago as my destination **so that** published Tobago delivery fees are included in my estimate.

- **Given** destination is Trinidad, **when** I switch to Tobago, **then** couriers with a published Tobago fee add it to the landed total and couriers without one are unchanged.
- **Given** destination is Tobago, **when** I share the calculation link, **then** the link reopens with Tobago selected.

### US-4 — Trust the ranking

**As a** shopper, **I want** couriers with unclear published rates kept out of the ranking **so that** I am not misled by a wrong "cheapest" result.

- **Given** eZone is in the dataset, **when** results are ranked, **then** eZone does not appear in the ranked list and is listed separately with "Rate unit unconfirmed — check directly with eZone".
- **Given** a courier does not publish a field, **when** I view the directory or compare table, **then** the field shows **Not published**.

### US-5 — Share a calculation

**As a** shopper, **I want** to copy a link to my calculation **so that** I can send it to family or revisit it later.

- **Given** I have entered inputs, **when** I copy the share link and open it, **then** the calculator restores the same value, weight, category, destination, pre-alert setting, and exchange rate.

## 8. Open questions

- Can eZone confirm whether its published "Rate" column is per pound or a total, and in which currency?
- Should volumetric weight be an optional advanced input or estimated from package dimensions?
- Which analytics approach fits a static site without accounts while respecting user privacy?
