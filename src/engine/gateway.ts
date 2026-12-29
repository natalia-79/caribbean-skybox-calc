import { mapApiComparison, type ApiComparison } from './api'
import { compareCouriers } from './calculator'
import type { CalculatorInputs, ComparisonResult } from './types'

/**
 * Client for the Kotlin landed-quote gateway. It is enabled only when a gateway
 * is configured, either at build time or by the container that serves the app.
 * Static hosting such as GitHub Pages therefore calculates in the browser.
 */

export const DEFAULT_GATEWAY_TIMEOUT_MS = 8000

export type FallbackReason =
  'not-configured' | 'invalid-config' | 'timeout' | 'unavailable' | 'invalid-response'

export interface GatewayConfig {
  url: string | null
  timeoutMs: number
  invalid?: boolean
}

export type ComplianceOutcome = 'clear' | 'review' | 'restricted' | 'prohibited'

export interface ComplianceFlag {
  id: string
  title: string
  outcome: ComplianceOutcome
  summary: string
  agencies: string[]
  permits: string[]
}

export interface ComplianceResult {
  outcome: ComplianceOutcome
  flags: ComplianceFlag[]
  permits: string[]
  disclaimer: string
}

export interface ResolvedQuote {
  comparison: ComparisonResult
  source: 'gateway' | 'browser'
  compliance: ComplianceResult | null
  fallbackReason: FallbackReason | null
  warnings: string[]
}

type Obj = Record<string, unknown>

function isObj(value: unknown): value is Obj {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function finite(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function nullableNumber(value: unknown): boolean {
  return value == null || finite(value)
}

function strings(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : []
}

export function parseGatewayConfig(url: unknown, timeout?: unknown): GatewayConfig {
  const n = typeof timeout === 'string' && timeout.trim() !== '' ? Number(timeout) : timeout
  const timeoutMs = finite(n) && n >= 100 && n <= 60000 ? Math.round(n) : DEFAULT_GATEWAY_TIMEOUT_MS
  if (url == null) return { url: null, timeoutMs }
  if (typeof url !== 'string') return { url: null, timeoutMs, invalid: true }
  const value = url.trim()
  if (value === '' || value.toLowerCase() === 'off') return { url: null, timeoutMs }
  const invalid = { url: null, timeoutMs, invalid: true }
  try {
    if (value.includes('?') || value.includes('#') || value.includes('\\')) return invalid
    if (value.startsWith('/')) {
      if (value.startsWith('//')) return invalid
      return { url: value.replace(/\/+$/, ''), timeoutMs }
    }
    const parsed = new URL(value)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return invalid
    if (parsed.username || parsed.password) return invalid
    return { url: (parsed.origin + parsed.pathname).replace(/\/+$/, ''), timeoutMs }
  } catch {
    return invalid
  }
}

class GatewayError extends Error {
  readonly reason: FallbackReason
  constructor(reason: FallbackReason) {
    super(reason)
    this.reason = reason
  }
}

/** Bounds the whole request, including reading the response body. */
async function fetchJson(
  url: string,
  init: RequestInit,
  timeoutMs: number,
  signal?: AbortSignal,
  fetcher: typeof fetch = fetch,
): Promise<unknown> {
  const controller = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined
  let onAbort: (() => void) | undefined
  try {
    const interrupted = new Promise<never>((_, reject) => {
      onAbort = () => {
        controller.abort()
        reject(new DOMException('Request aborted', 'AbortError'))
      }
      if (signal?.aborted) {
        onAbort()
        return
      }
      signal?.addEventListener('abort', onAbort, { once: true })
      timer = setTimeout(() => {
        controller.abort()
        reject(new GatewayError('timeout'))
      }, timeoutMs)
    })
    const request = (async () => {
      const response = await fetcher(url, {
        ...init,
        credentials: 'omit',
        signal: controller.signal,
      })
      if (!response.ok) throw new GatewayError('unavailable')
      if (
        !(response.headers.get('content-type') ?? '').toLowerCase().includes('application/json')
      ) {
        throw new GatewayError('invalid-response')
      }
      try {
        return (await response.json()) as unknown
      } catch {
        throw new GatewayError('invalid-response')
      }
    })()
    return await Promise.race([request, interrupted])
  } finally {
    if (timer !== undefined) clearTimeout(timer)
    if (onAbort) signal?.removeEventListener('abort', onAbort)
  }
}

let runtimeConfig: Promise<GatewayConfig> | undefined

async function loadConfig(): Promise<GatewayConfig> {
  const env = import.meta.env
  const configured = env.VITE_LANDED_QUOTE_GATEWAY_URL as string | undefined
  const timeout = env.VITE_LANDED_QUOTE_TIMEOUT_MS as string | undefined
  if (configured !== undefined) return parseGatewayConfig(configured, timeout)
  if (
    typeof fetch !== 'function' ||
    typeof window === 'undefined' ||
    window.location.protocol === 'file:'
  ) {
    return parseGatewayConfig(null, timeout)
  }
  // Only the container build discovers runtime configuration. Static hosts such
  // as GitHub Pages make no gateway request unless a URL was set at build time.
  if (env.VITE_LANDED_QUOTE_RUNTIME_CONFIG !== 'true') {
    return parseGatewayConfig(null, timeout)
  }
  try {
    const body = await fetchJson(
      env.BASE_URL + 'gateway-config',
      { method: 'GET', cache: 'no-store' },
      2000,
    )
    if (!isObj(body)) return parseGatewayConfig(null, timeout)
    return parseGatewayConfig(body.gateway_url, timeout ?? body.timeout_ms)
  } catch {
    return parseGatewayConfig(null, timeout)
  }
}

export function getGatewayConfig(): Promise<GatewayConfig> {
  runtimeConfig ??= loadConfig()
  return runtimeConfig
}

const LINE_STATUSES = new Set([
  'calculated',
  'included',
  'not_published',
  'not_applicable',
  'excluded_unconfirmed',
])

function stringArrayOrNull(value: unknown): boolean {
  return value == null || (Array.isArray(value) && value.every((v) => typeof v === 'string'))
}

function validQuote(value: unknown): boolean {
  if (!isObj(value)) return false
  if (
    typeof value.courier_id !== 'string' ||
    typeof value.official_name !== 'string' ||
    typeof value.calculable !== 'boolean' ||
    typeof value.ranked !== 'boolean' ||
    typeof value.incomplete !== 'boolean' ||
    !nullableNumber(value.rank) ||
    !nullableNumber(value.billed_weight_lb) ||
    !nullableNumber(value.grand_total_usd) ||
    !nullableNumber(value.grand_total_ttd) ||
    !finite(value.courier_charges_usd) ||
    !finite(value.courier_charges_ttd) ||
    (value.exclusion_reason != null && typeof value.exclusion_reason !== 'string') ||
    !stringArrayOrNull(value.incomplete_reasons) ||
    !stringArrayOrNull(value.notes) ||
    !stringArrayOrNull(value.badges) ||
    !Array.isArray(value.lines)
  ) {
    return false
  }
  const linesValid = value.lines.every(
    (line: unknown) =>
      isObj(line) &&
      typeof line.key === 'string' &&
      typeof line.label === 'string' &&
      nullableNumber(line.amount_usd) &&
      nullableNumber(line.amount_ttd) &&
      typeof line.status === 'string' &&
      LINE_STATUSES.has(line.status) &&
      (line.note == null || typeof line.note === 'string'),
  )
  if (!linesValid) return false
  if (value.customs == null) return true
  const customs = value.customs
  return (
    isObj(customs) &&
    [
      'cif_usd',
      'cif_ttd',
      'duty_ttd',
      'opt_ttd',
      'vat_ttd',
      'total_tax_ttd',
      'duty_pct',
      'opt_pct',
      'vat_pct',
    ].every((key) => finite(customs[key]))
  )
}

function isOutcome(value: unknown): value is ComplianceOutcome {
  return value === 'clear' || value === 'review' || value === 'restricted' || value === 'prohibited'
}

export function parseCompliance(value: unknown): ComplianceResult | null {
  if (!isObj(value) || value.status !== 'ok' || !isOutcome(value.outcome)) return null
  if (!Array.isArray(value.flags)) return null
  const flags: ComplianceFlag[] = []
  for (const flag of value.flags) {
    if (
      !isObj(flag) ||
      typeof flag.id !== 'string' ||
      typeof flag.title !== 'string' ||
      !isOutcome(flag.outcome)
    ) {
      return null
    }
    flags.push({
      id: flag.id,
      title: flag.title,
      outcome: flag.outcome,
      summary: typeof flag.summary === 'string' ? flag.summary : '',
      agencies: strings(flag.agencies),
      permits: strings(flag.permits),
    })
  }
  const permits = Array.isArray(value.required_permits)
    ? value.required_permits.flatMap((p: unknown) =>
        isObj(p) && typeof p.permit === 'string' ? [p.permit] : [],
      )
    : []
  const disclaimer =
    isObj(value.ruleset) && typeof value.ruleset.disclaimer === 'string'
      ? value.ruleset.disclaimer
      : 'Sample screening only. Verify import requirements with the Trinidad and Tobago Customs and Excise Division.'
  return {
    outcome: value.outcome,
    flags: [...new Map(flags.map((flag) => [flag.id, flag])).values()],
    permits: [...new Set(permits)],
    disclaimer,
  }
}

export function gatewayRequest(inputs: CalculatorInputs, description = ''): Obj {
  const request: Obj = {
    category: inputs.category,
    item_value_usd: inputs.itemValueUsd,
    weight_lb: inputs.weightLb,
    destination: inputs.destination,
    pre_alerted: inputs.preAlerted,
    fx_rate: inputs.fxRate,
    include_breakdown: true,
    include_compliance: true,
    include_forwarders: false,
  }
  if (inputs.category === 'custom') {
    request.custom_duty_pct = inputs.customDutyPct
    request.custom_opt_pct = inputs.customOptPct
    request.custom_vat_pct = inputs.customVatPct
  }
  if (description.trim()) request.compliance_description = description.trim()
  return request
}

/** Returns a gateway quote, or the browser calculation when the gateway cannot answer. */
export async function resolveGatewayQuote(
  inputs: CalculatorInputs,
  config: GatewayConfig,
  options: { signal?: AbortSignal; description?: string; fetcher?: typeof fetch } = {},
): Promise<ResolvedQuote> {
  const fallback = (reason: FallbackReason): ResolvedQuote => ({
    comparison: compareCouriers(inputs),
    source: 'browser',
    compliance: null,
    fallbackReason: reason,
    warnings: [],
  })
  if (config.url === null) return fallback(config.invalid ? 'invalid-config' : 'not-configured')
  if (!options.fetcher && typeof fetch !== 'function') return fallback('unavailable')
  try {
    const body = await fetchJson(
      config.url + '/v1/landed-quote',
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(gatewayRequest(inputs, options.description)),
      },
      config.timeoutMs,
      options.signal,
      options.fetcher,
    )
    const comparison = isObj(body) ? body.comparison : null
    if (
      !isObj(body) ||
      !isObj(comparison) ||
      !finite(comparison.duty_pct) ||
      !finite(comparison.opt_pct) ||
      !finite(comparison.vat_pct) ||
      !Array.isArray(comparison.ranked) ||
      !Array.isArray(comparison.unranked) ||
      comparison.ranked.length + comparison.unranked.length === 0 ||
      !comparison.ranked.every(validQuote) ||
      !comparison.unranked.every(validQuote)
    ) {
      return fallback('invalid-response')
    }

    // Never present a server price that applied different customs rates as live.
    const local = compareCouriers(inputs)
    if (
      comparison.duty_pct !== local.dutyPct ||
      comparison.opt_pct !== local.optPct ||
      comparison.vat_pct !== local.vatPct
    ) {
      return fallback('invalid-response')
    }

    return {
      comparison: mapApiComparison(comparison as unknown as ApiComparison, inputs),
      source: 'gateway',
      compliance: parseCompliance(body.import_compliance),
      fallbackReason: null,
      warnings: strings(body.warnings),
    }
  } catch (error) {
    if (options.signal?.aborted) throw error
    return fallback(error instanceof GatewayError ? error.reason : 'unavailable')
  }
}
