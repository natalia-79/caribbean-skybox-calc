# LandedTT — Roadmap

This roadmap describes what has shipped and what is planned next. Dates are targets and may change as courier data is verified. See the [PRD](PRD.md) for scope and prioritization, and [Issues](https://github.com/natalia-79/caribbean-skybox-calc/issues) for individual items.

## v1.0 — MVP (shipped)

Live at https://natalia-79.github.io/caribbean-skybox-calc/

- [x] Verified dataset of 13 Trinidad & Tobago Miami skybox couriers, tax rules, 12 product categories, and the Central Bank USD/TTD rate (verified 2026-12-19)
- [x] Landed-cost calculator with freight, fuel surcharge, fees, CIF, duty, 7% OPT, and 12.5% VAT
- [x] Courier-specific rate structures: flat per-pound, tiered per-pound, total-price tables, additional-pound rates, and 0.5 lb steps
- [x] Ranking by estimated landed total, with eZone excluded while its rate unit is unconfirmed
- [x] Trinidad / Tobago destination with published Tobago fees
- [x] Aeropost pre-alert pricing and editable USD→TTD exchange rate
- [x] Courier directory, compare table, and shareable calculation links
- [x] Python dataset validation CLI, Vitest unit tests, Docker image, and GitHub Actions CI

## v1.1 — Data & UX polish (planned)

- [ ] **Volumetric weight toggle** — optional package dimensions, with billable weight as the greater of actual and dimensional weight for couriers that publish a dimensional rule (for example Trinebox, L × W × H / 139)
- [ ] **Verify eZone rate unit and currency** — confirm with eZone whether its table is per pound or a total and which currency applies; include eZone in ranking only once confirmed
- [ ] **Automated courier rate-change checker** — scheduled check of courier rate pages that flags changes for manual review before the dataset is updated
- [ ] Improve mobile layout of the results breakdown and compare table
- [ ] Show the dataset verification date prominently in the app with a "report outdated rate" link

## v2.0 — Regional expansion (planned)

- [ ] **Multi-island customs support** — Jamaica and Barbados tax and duty rules, with island-specific courier datasets
- [ ] Guyana courier and customs support
- [ ] Island selector with per-island currency conversion
- [ ] Shared calculation engine reused across islands, with island rules kept in separate verified datasets

## Later ideas

- Historical rate tracking per courier
- Export a comparison as PDF for sharing
