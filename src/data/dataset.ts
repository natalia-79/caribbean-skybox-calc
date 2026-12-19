import raw from './tt-skybox-data.json'
import type { Dataset } from '../engine/types'

export const dataset = raw as unknown as Dataset

export const DEFAULT_FX_RATE = dataset.fx_rate.usd_selling_rate
export const PRESET_FX_RATE = 6.8
export const VERIFIED_DATE = dataset.last_verified_date
export const FX_PAGE_DATE = dataset.fx_rate.latest_date_on_page
export const VAT_RATE_PCT = dataset.tax_rules.vat.rate_pct
export const OPT_RATE_PCT = dataset.tax_rules.online_purchase_tax.rate_pct
