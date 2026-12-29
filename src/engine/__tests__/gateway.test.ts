import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { compareCouriers } from '../calculator'
import { inputs, json, wire } from './gateway-fixture'

import {
  DEFAULT_GATEWAY_TIMEOUT_MS,
  gatewayRequest,
  parseGatewayConfig,
  resolveGatewayQuote,
} from '../gateway'

const config = { url: 'https://quotes.example/gateway', timeoutMs: 1000 }
beforeEach(() => {
  vi.stubGlobal('window', { location: { protocol: 'https:' } })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  vi.resetModules()
})

describe('gateway configuration', () => {
  it('accepts absolute HTTP URLs and root-relative proxy paths', () => {
    expect(parseGatewayConfig(' https://quotes.example/base/// ', '1500')).toEqual({
      url: 'https://quotes.example/base',
      timeoutMs: 1500,
    })
    expect(parseGatewayConfig('http://localhost:8085/')).toEqual({
      url: 'http://localhost:8085',
      timeoutMs: DEFAULT_GATEWAY_TIMEOUT_MS,
    })
    expect(parseGatewayConfig('/gateway/').url).toBe('/gateway')
    expect(parseGatewayConfig('/').url).toBe('')
  })

  it('treats missing and disabled gateways as unconfigured', () => {
    expect(parseGatewayConfig(undefined).url).toBeNull()
    expect(parseGatewayConfig('').invalid).toBeUndefined()
    expect(parseGatewayConfig('off').url).toBeNull()
  })

  it.each([
    'javascript:alert(1)',
    'ftp://quotes.example',
    '//quotes.example',
    'quotes.example',
    'https://user:pass@quotes.example',
    'https://quotes.example?x=1',
    'https://quotes.example#x',
    42,
  ])('rejects invalid gateway URL %s', (url) => {
    expect(parseGatewayConfig(url)).toMatchObject({ url: null, invalid: true })
  })

  it.each([0, -1, 99, 60001, 'abc', '', NaN])('uses the default timeout for %s', (timeout) => {
    expect(parseGatewayConfig('/gateway', timeout).timeoutMs).toBe(DEFAULT_GATEWAY_TIMEOUT_MS)
  })

  it('makes no request on a static build without a gateway', async () => {
    const fetcher = vi.fn()
    vi.stubGlobal('fetch', fetcher)
    expect((await (await import('../gateway')).getGatewayConfig()).url).toBeNull()
    expect(fetcher).not.toHaveBeenCalled()
  })

  it('loads runtime configuration once in the container build', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_RUNTIME_CONFIG', 'true')
    vi.stubEnv('BASE_URL', '/')
    const fetcher = vi.fn().mockResolvedValue(json({ gateway_url: '/gateway', timeout_ms: 3000 }))
    vi.stubGlobal('fetch', fetcher)
    expect(await (await import('../gateway')).getGatewayConfig()).toEqual({
      url: '/gateway',
      timeoutMs: 3000,
    })
    await (await import('../gateway')).getGatewayConfig()
    expect(fetcher).toHaveBeenCalledTimes(1)
    expect(fetcher.mock.calls[0]![0]).toBe('/gateway-config')
  })

  it('gives the build-time gateway precedence and allows disabling it', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_RUNTIME_CONFIG', 'true')
    vi.stubEnv('VITE_LANDED_QUOTE_GATEWAY_URL', 'off')
    const fetcher = vi.fn()
    vi.stubGlobal('fetch', fetcher)
    expect((await (await import('../gateway')).getGatewayConfig()).url).toBeNull()
    expect(fetcher).not.toHaveBeenCalled()
  })

  it('disables the gateway when runtime configuration is unavailable', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_RUNTIME_CONFIG', 'true')
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('network')))
    expect((await (await import('../gateway')).getGatewayConfig()).url).toBeNull()
  })
})

describe('gateway quotes', () => {
  it('sends calculator inputs and maps the quote and compliance flags', async () => {
    const body = wire()
    body.comparison.ranked[0]!.grand_total_ttd = 999
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(json(body))
    const tobago = { ...inputs, destination: 'tobago' as const, preAlerted: false, fxRate: 6.8 }
    const result = await resolveGatewayQuote(tobago, config, {
      fetcher,
      description: '  tomato seeds  ',
    })

    expect(fetcher.mock.calls[0]![0]).toBe('https://quotes.example/gateway/v1/landed-quote')
    const init = fetcher.mock.calls[0]![1]!
    expect(init.method).toBe('POST')
    expect(init.credentials).toBe('omit')
    expect(JSON.parse(init.body as string)).toMatchObject({
      category: inputs.category,
      item_value_usd: 80,
      weight_lb: 2,
      destination: 'tobago',
      pre_alerted: false,
      fx_rate: 6.8,
      include_breakdown: true,
      include_compliance: true,
      compliance_description: 'tomato seeds',
    })
    expect(result.source).toBe('gateway')
    expect(result.comparison.ranked[0]!.grandTotalTtd).toBe(999)
    expect(result.comparison.ranked[0]!.lines.length).toBeGreaterThan(0)
    expect(result.compliance).toMatchObject({
      outcome: 'restricted',
      permits: ['Plant import permit'],
      disclaimer: 'Sample rules only.',
    })
    expect(result.fallbackReason).toBeNull()
  })

  it('sends custom tax percentages only for the custom category', () => {
    const custom = {
      ...inputs,
      category: 'custom',
      customDutyPct: 0,
      customOptPct: 7,
      customVatPct: 12.5,
    }
    expect(gatewayRequest(custom)).toMatchObject({
      category: 'custom',
      custom_duty_pct: 0,
      custom_opt_pct: 7,
      custom_vat_pct: 12.5,
    })
    expect(gatewayRequest(inputs)).not.toHaveProperty('custom_duty_pct')
    expect(gatewayRequest(inputs)).not.toHaveProperty('compliance_description')
  })

  it('uses the browser calculation without a configured gateway', async () => {
    const fetcher = vi.fn<typeof fetch>()
    const result = await resolveGatewayQuote(inputs, parseGatewayConfig(null), { fetcher })
    expect(result).toMatchObject({
      source: 'browser',
      fallbackReason: 'not-configured',
      compliance: null,
    })
    expect(result.comparison).toEqual(compareCouriers(inputs))
    expect(fetcher).not.toHaveBeenCalled()

    const invalid = await resolveGatewayQuote(inputs, parseGatewayConfig('bad'), { fetcher })
    expect(invalid.fallbackReason).toBe('invalid-config')
  })

  it.each([400, 404, 429, 500, 502, 503])('falls back on HTTP %s', async (status) => {
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(json({ error: 'failed' }, status))
    const result = await resolveGatewayQuote(inputs, config, { fetcher })
    expect(result.source).toBe('browser')
    expect(result.fallbackReason).toBe('unavailable')
    expect(result.comparison).toEqual(compareCouriers(inputs))
  })

  it('falls back on network and CORS failures', async () => {
    const fetcher = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('Failed to fetch'))
    expect((await resolveGatewayQuote(inputs, config, { fetcher })).fallbackReason).toBe(
      'unavailable',
    )
  })

  it('falls back when a static host returns HTML or broken JSON', async () => {
    for (const response of [
      new Response('<html></html>', { headers: { 'Content-Type': 'text/html' } }),
      new Response('{', { headers: { 'Content-Type': 'application/json' } }),
    ]) {
      const fetcher = vi.fn<typeof fetch>().mockResolvedValue(response)
      expect((await resolveGatewayQuote(inputs, config, { fetcher })).fallbackReason).toBe(
        'invalid-response',
      )
    }
  })

  it('rejects incomplete quotes and quotes priced with different tax rates', async () => {
    const broken = wire() as unknown as { comparison: { ranked: Record<string, unknown>[] } }
    broken.comparison.ranked[0]!.lines = [null]
    const different = wire()
    different.comparison.duty_pct = 99
    for (const body of [null, {}, { couriers: {} }, broken, different]) {
      const fetcher = vi.fn<typeof fetch>().mockResolvedValue(json(body))
      const result = await resolveGatewayQuote(inputs, config, { fetcher })
      expect(result.source).toBe('browser')
      expect(result.fallbackReason).toBe('invalid-response')
    }
  })

  it.each([
    null,
    { status: 'unavailable' },
    { status: 'ok', outcome: 'unknown', flags: [] },
    { status: 'ok', outcome: 'restricted', flags: [null] },
  ])('keeps the live quote when compliance data is missing or invalid (%j)', async (compliance) => {
    const body = { ...wire(), import_compliance: compliance }
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(json(body))
    const result = await resolveGatewayQuote(inputs, config, { fetcher })
    expect(result.source).toBe('gateway')
    expect(result.compliance).toBeNull()
  })

  it('times out and aborts a request that does not respond', async () => {
    vi.useFakeTimers()
    const fetcher = vi.fn<typeof fetch>().mockImplementation(() => new Promise(() => {}))
    const pending = resolveGatewayQuote(inputs, config, { fetcher })
    await vi.advanceTimersByTimeAsync(1000)
    expect(await pending).toMatchObject({ source: 'browser', fallbackReason: 'timeout' })
    expect(fetcher.mock.calls[0]![1]!.signal!.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('applies the timeout while reading the response body', async () => {
    vi.useFakeTimers()
    const response = {
      ok: true,
      headers: new Headers({ 'Content-Type': 'application/json' }),
      json: () => new Promise(() => {}),
    } as unknown as Response
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(response)
    const pending = resolveGatewayQuote(inputs, config, { fetcher })
    await vi.advanceTimersByTimeAsync(1000)
    expect((await pending).fallbackReason).toBe('timeout')
  })

  it('rejects superseded requests and clears the timer', async () => {
    vi.useFakeTimers()
    const controller = new AbortController()
    const fetcher = vi.fn<typeof fetch>().mockImplementation(() => new Promise(() => {}))
    const pending = resolveGatewayQuote(inputs, config, { fetcher, signal: controller.signal })
    controller.abort()
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
    expect(vi.getTimerCount()).toBe(0)
  })
})
