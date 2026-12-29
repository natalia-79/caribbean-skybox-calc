// @vitest-environment jsdom
import '@testing-library/jest-dom/vitest'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../../App'
import { wire } from './gateway-fixture'

const fixture = wire()

afterEach(() => {
  cleanup()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
  vi.resetModules()
  window.history.replaceState(null, '', '/')
})

// The configuration module caches its result, so import a fresh app for each case.
async function mount(fetcher: typeof fetch) {
  vi.resetModules()
  vi.stubGlobal('fetch', fetcher)
  const { default: FreshApp } = await import('../../App')
  return render(<FreshApp />)
}

function response(body: unknown = fixture) {
  return new Response(JSON.stringify(body), {
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('live quote UI', () => {
  it('shows an offline estimate on the static site', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
    render(<App />)
    expect(screen.getByText('Offline estimate')).toBeInTheDocument()
    expect(screen.queryByLabelText('Item description (optional)')).not.toBeInTheDocument()
  })

  it('shows live quotes and compliance flags, and clears them', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_GATEWAY_URL', '/gateway')
    const fetcher = vi.fn<typeof fetch>().mockImplementation(async () => response())
    await mount(fetcher)
    expect(await screen.findByText('Live quote')).toBeInTheDocument()
    expect(fetcher.mock.calls[0]![0]).toBe('/gateway/v1/landed-quote')
    const panel = screen.getByRole('region', { name: 'Import screening' })
    expect(panel).toHaveTextContent('Plants and seeds')
    expect(panel).toHaveTextContent('Plant import permit')
    expect(panel).toHaveTextContent('Sample rules only.')

    fireEvent.change(screen.getByLabelText('Item description (optional)'), {
      target: { value: 'tomato seeds' },
    })
    await waitFor(() => {
      expect(
        fetcher.mock.calls.some(([, init]) =>
          String(init?.body).includes('"compliance_description":"tomato seeds"'),
        ),
      ).toBe(true)
    })

    fireEvent.click(screen.getByRole('button', { name: /Clear/ }))
    expect(screen.queryByRole('region', { name: 'Import screening' })).not.toBeInTheDocument()
    expect(screen.queryByText('Live quote')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Item description (optional)')).toHaveValue('')
    expect(document.querySelectorAll('.quote-card')).toHaveLength(0)
  })

  it('ignores a response that arrives after the calculator was cleared', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_GATEWAY_URL', '/gateway')
    let finish: ((value: Response) => void) | undefined
    const fetcher = vi.fn<typeof fetch>().mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          finish = resolve
        }),
    )
    await mount(fetcher)
    await waitFor(() => expect(fetcher).toHaveBeenCalled())
    fireEvent.click(screen.getByRole('button', { name: /Clear/ }))
    await act(async () => {
      finish?.(response())
    })
    expect(screen.queryByText('Live quote')).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Import screening' })).not.toBeInTheDocument()
    expect(document.querySelectorAll('.quote-card')).toHaveLength(0)
  })

  it('shows the browser estimate when the configured gateway fails', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_GATEWAY_URL', '/gateway')
    await mount(vi.fn<typeof fetch>().mockRejectedValue(new TypeError('offline')))
    expect(
      await screen.findByText(
        'The live quote service is unavailable. Quotes calculated in your browser.',
      ),
    ).toBeInTheDocument()
    expect(screen.getByText('Offline estimate')).toBeInTheDocument()
    expect(document.querySelectorAll('.quote-card').length).toBeGreaterThan(0)
  })
})
