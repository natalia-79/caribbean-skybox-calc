import type {
  CalculatorInputs,
  ComparisonResult,
  CourierQuote,
  CustomsBreakdown,
  LineItem,
} from './types'

/**
 * Optional integration with the Go rate engine (services/rate-engine).
 *
 * When the site is served behind the Nginx reverse proxy or the Kubernetes
 * Ingress, /api/v1/compare is reachable and quotes come from the API. When the
 * site is opened statically (GitHub Pages, file preview, Vite dev server
 * without the API), the request fails or returns non-JSON and the caller keeps
 * the in-browser calculation.
 */

export type EngineSource = 'browser' | 'rate-engine'

interface ApiLine {
  key: string
  label: string
  amount_usd: number | null
  amount_ttd: number | null
  status: LineItem['status']
  note?: string
}

interface ApiCustoms {
  cif_usd: number
  cif_ttd: number
  duty_ttd: number
  opt_ttd: number
  vat_ttd: number
  total_tax_ttd: number
  duty_pct: number
  opt_pct: number
  vat_pct: number
}

interface ApiQuote {
  courier_id: string
  official_name: string
  calculable: boolean
  ranked: boolean
  rank: number | null
  exclusion_reason?: string
  billed_weight_lb: number | null
  lines: ApiLine[]
  customs: ApiCustoms | null
  courier_charges_usd: number
  courier_charges_ttd: number
  grand_total_usd: number | null
  grand_total_ttd: number | null
  incomplete: boolean
  incomplete_reasons: string[] | null
  notes: string[] | null
  badges: string[] | null
}

export interface ApiComparison {
  duty_pct: number
  opt_pct: number
  vat_pct: number
  ranked: ApiQuote[]
  unranked: ApiQuote[]
}

function mapCustoms(customs: ApiCustoms | null): CustomsBreakdown | null {
  if (!customs) return null
  return {
    cifUsd: customs.cif_usd,
    cifTtd: customs.cif_ttd,
    dutyTtd: customs.duty_ttd,
    optTtd: customs.opt_ttd,
    vatTtd: customs.vat_ttd,
    totalTaxTtd: customs.total_tax_ttd,
    dutyPct: customs.duty_pct,
    optPct: customs.opt_pct,
    vatPct: customs.vat_pct,
  }
}

export function mapApiQuote(quote: ApiQuote): CourierQuote {
  const mapped: CourierQuote = {
    courierId: quote.courier_id,
    officialName: quote.official_name,
    calculable: quote.calculable,
    ranked: quote.ranked,
    rank: quote.rank,
    billedWeightLb: quote.billed_weight_lb,
    lines: (quote.lines ?? []).map((line) => ({
      key: line.key,
      label: line.label,
      amountUsd: line.amount_usd,
      amountTtd: line.amount_ttd,
      status: line.status,
      note: line.note,
    })),
    customs: mapCustoms(quote.customs),
    courierChargesUsd: quote.courier_charges_usd,
    courierChargesTtd: quote.courier_charges_ttd,
    grandTotalUsd: quote.grand_total_usd,
    grandTotalTtd: quote.grand_total_ttd,
    incomplete: quote.incomplete,
    incompleteReasons: quote.incomplete_reasons ?? [],
    notes: quote.notes ?? [],
    badges: quote.badges ?? [],
  }
  if (quote.exclusion_reason) mapped.exclusionReason = quote.exclusion_reason
  return mapped
}

export function mapApiComparison(body: ApiComparison, inputs: CalculatorInputs): ComparisonResult {
  return {
    inputs,
    dutyPct: body.duty_pct,
    optPct: body.opt_pct,
    vatPct: body.vat_pct,
    ranked: body.ranked.map(mapApiQuote),
    unranked: body.unranked.map(mapApiQuote),
  }
}

function isComparison(body: unknown): body is ApiComparison {
  if (typeof body !== 'object' || body === null) return false
  const candidate = body as Partial<ApiComparison>
  return Array.isArray(candidate.ranked) && Array.isArray(candidate.unranked)
}

export function apiBaseUrl(): string {
  const configured = import.meta.env?.VITE_RATE_ENGINE_URL as string | undefined
  return (configured ?? '').replace(/\/$/, '')
}

/** Calls the rate engine. Resolves to null whenever the API is unavailable. */
export async function compareViaApi(
  inputs: CalculatorInputs,
  signal?: AbortSignal,
): Promise<ComparisonResult | null> {
  if (typeof fetch !== 'function') return null
  if (typeof window !== 'undefined' && window.location.protocol === 'file:') return null
  try {
    const response = await fetch(`${apiBaseUrl()}/api/v1/compare`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        item_value_usd: inputs.itemValueUsd,
        weight_lb: inputs.weightLb,
        category: inputs.category,
        custom_duty_pct: inputs.customDutyPct,
        custom_opt_pct: inputs.customOptPct,
        custom_vat_pct: inputs.customVatPct,
        destination: inputs.destination,
        pre_alerted: inputs.preAlerted,
        fx_rate: inputs.fxRate,
      }),
      signal,
    })
    if (!response.ok) return null
    const contentType = response.headers.get('content-type') ?? ''
    if (!contentType.includes('application/json')) return null
    const body: unknown = await response.json()
    if (!isComparison(body)) return null
    return mapApiComparison(body, inputs)
  } catch {
    return null
  }
}
