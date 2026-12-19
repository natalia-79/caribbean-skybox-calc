export type Destination = 'trinidad' | 'tobago'

export type MoneyCurrency = 'USD' | 'TTD'

export interface RateTier {
  weight_lb: string
  rate_usd_per_lb?: number
  rate_usd?: number
  rate?: string
}

export interface EzoneRateRow {
  from_lb: number
  to_lb: number | string
  rate: number
}

export interface CourierRecord {
  id: string
  official_name: string
  website_url: string
  rates_page_url: string
  signup_url: string
  prealert_url: string | null
  currency: string
  rate_structure: {
    type: string
    tiers?: RateTier[]
    examples_usd?: Record<string, number>
    rounding?: string
    volumetric_weight?: string
    table_usd_total?: Record<string, number>
    table?: Record<string, number> | EzoneRateRow[]
    per_lb_from_6lb?: number
    note?: string
    each_additional_lb_usd?: number
    over_35lb_usd_per_lb?: number
    above_15lb?: string
    above_99lb?: string
    per_lb_11_to_50?: number
    per_lb_51_plus?: number
    per_lb_16_to_99?: number
    rate_usd_per_lb?: number
    unit_note?: string
  }
  extra_fees: Record<string, string | null | undefined>
  delivery: {
    home_delivery: string | null
    pickup_locations?: string[] | null
    coverage?: string
    miami_warehouse?: string
    miami_address?: string
    excluded_areas?: string
  }
  transit_time: string | null
  notes: string[]
  sources: string[]
  date_verified: string
  priority_service?: Record<string, string>
  sea_freight?: string
  hazmat?: string
}

export interface CategoryRecord {
  category: string
  duty_pct: number
  opt_pct: number
  vat_pct: number
  items: string[]
  note?: string
  confidence: string
  source: string
}

export interface Dataset {
  dataset: string
  last_verified_date: string
  couriers: CourierRecord[]
  tax_rules: {
    currency_of_assessment: string
    customs_value: { name: string; formula: string; source: string }
    exchange_rate_rule: string
    import_customs_duty: { basis: string; rate: string; formula: string }
    online_purchase_tax: {
      rate_pct: number
      basis: string
      applies_to: string
      formula: string
      status_note: string
    }
    vat: { rate_pct: number; basis: string; formula: string }
    total_formula: string
    exemptions_note: string
    non_customs_charges_note: string
    worked_examples_official: Array<{
      item: string
      invoice_usd: number
      insurance_usd: number
      freight_usd: number
      cif_usd: number
      fx: number
      cif_ttd: number
      duty_pct: number
      duty_ttd: number
      opt_ttd: number
      vat_ttd: number
      total_ttd: number
    }>
    de_minimis: null
    sources: string[]
  }
  categories: CategoryRecord[]
  fx_rate: {
    pair: string
    source: string
    source_url: string
    latest_date_on_page: string
    usd_buying_rate: number
    usd_selling_rate: number
    courier_used_rates: Array<{ courier: string; rate: number }>
    note: string
    date_verified: string
  }
  not_included: Array<{ name: string; reason: string }>
  sources: string[]
  disclaimer: string
}

export interface CalculatorInputs {
  itemValueUsd: number
  weightLb: number
  category: string
  customDutyPct: number
  customOptPct: number
  customVatPct: number
  destination: Destination
  preAlerted: boolean
  fxRate: number
}

export interface LineItem {
  key: string
  label: string
  amountUsd: number | null
  amountTtd: number | null
  status: 'calculated' | 'included' | 'not_published' | 'not_applicable' | 'excluded_unconfirmed'
  note?: string
}

export interface CustomsBreakdown {
  cifUsd: number
  cifTtd: number
  dutyTtd: number
  optTtd: number
  vatTtd: number
  totalTaxTtd: number
  dutyPct: number
  optPct: number
  vatPct: number
}

export interface CourierQuote {
  courierId: string
  officialName: string
  calculable: boolean
  ranked: boolean
  rank: number | null
  exclusionReason?: string
  billedWeightLb: number | null
  lines: LineItem[]
  customs: CustomsBreakdown | null
  courierChargesUsd: number
  courierChargesTtd: number
  grandTotalUsd: number | null
  grandTotalTtd: number | null
  incomplete: boolean
  incompleteReasons: string[]
  notes: string[]
  badges: string[]
}

export interface ComparisonResult {
  inputs: CalculatorInputs
  dutyPct: number
  optPct: number
  vatPct: number
  ranked: CourierQuote[]
  unranked: CourierQuote[]
}
