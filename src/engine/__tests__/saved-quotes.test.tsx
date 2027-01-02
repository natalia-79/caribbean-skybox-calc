// @vitest-environment jsdom
import '@testing-library/jest-dom/vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../../App'
import { SavedQuotes } from '../../components/SavedQuotes'
import { compareCouriers, defaultInputs } from '../calculator'
import {
  ACCESS_KEY_STORAGE,
  LOCAL_QUOTES_STORAGE,
  allSavedQuotes,
  localSavedQuotes,
  remoteSavedQuotes,
  restorableInputs,
  savedQuotesCsv,
  type NewSavedQuote,
  type SavedSnapshot,
} from '../savedQuotes'

function snapshot(): SavedSnapshot {
  return {
    inputs: defaultInputs(),
    estimate: {
      courier_id: 'dexpress',
      courier_name: 'DExpress',
      total_ttd: 700,
      source: 'browser',
    },
    description: 'cotton shirt',
  }
}

function draft(name = 'Birthday gift'): NewSavedQuote {
  return { name, notes: 'Gift note', snapshot: snapshot() }
}

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

beforeEach(() => {
  window.localStorage.clear()
})

afterEach(() => {
  cleanup()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.resetModules()
  window.localStorage.clear()
  window.history.replaceState(null, '', '/')
})

describe('browser saved quotes', () => {
  it('persists quotes, revisions and edits across client instances', async () => {
    const first = localSavedQuotes()
    const q = await first.create(draft(), 'one')
    const next = snapshot()
    next.inputs.destination = 'tobago'
    next.estimate!.total_ttd = 750
    const updated = await first.update(q.id, { version: 1, snapshot: next })
    expect(updated.current.revision).toBe(2)
    await first.update(q.id, { version: 2, name: 'Renamed', notes: '' })

    const second = localSavedQuotes()
    const page = await second.list()
    expect(page.quotes[0]).toMatchObject({ name: 'Renamed', notes: '', version: 3 })
    expect((await second.history(q.id)).map((r) => r.revision)).toEqual([2, 1])
    await expect(second.update(q.id, { version: 1, name: 'Stale' })).rejects.toThrow('changed')
    await expect(second.remove(q)).rejects.toThrow('changed')
    await second.remove(page.quotes[0]!)
    expect((await second.list()).total).toBe(0)
  })

  it('deduplicates retries and paginates search results', async () => {
    const client = localSavedQuotes()
    const original = await client.create(draft(), 'same')
    expect((await client.create(draft(), 'same')).id).toBe(original.id)
    await expect(client.create(draft('Other'), 'same')).rejects.toThrow('differs')
    for (let i = 0; i < 11; i++) await client.create(draft('Order ' + i), 'key-' + i)
    const page = await client.list()
    expect(page.quotes).toHaveLength(10)
    expect(page.total).toBe(12)
    expect(await allSavedQuotes(client)).toHaveLength(12)
    expect((await client.list('birthday')).quotes.map((q) => q.name)).toEqual(['Birthday gift'])
  })

  it('does not overwrite unreadable stored data', async () => {
    window.localStorage.setItem(LOCAL_QUOTES_STORAGE, '{broken')
    await expect(localSavedQuotes().create(draft(), 'one')).rejects.toThrow('could not be read')
    expect(window.localStorage.getItem(LOCAL_QUOTES_STORAGE)).toBe('{broken')
  })

  it('exports quoted CSV and prevents spreadsheet formulas', async () => {
    const q = await localSavedQuotes().create(
      { ...draft('=SUM(A1:A2)'), notes: 'He said "yes", twice' },
      'csv',
    )
    const csv = savedQuotesCsv([q])
    expect(csv).toContain('"\'=SUM(A1:A2)"')
    expect(csv).toContain('"He said ""yes"", twice"')
    expect(csv.split('\r\n')).toHaveLength(3)
  })

  it('restores custom taxes and rejects removed categories', () => {
    const value = snapshot()
    value.inputs = { ...value.inputs, category: 'custom', customDutyPct: 8, preAlerted: false }
    expect(restorableInputs(value)).toEqual(value.inputs)
    value.inputs.category = 'Removed category'
    expect(() => restorableInputs(value)).toThrow('no longer available')
  })
})

describe('server saved quotes client', () => {
  const key = 'a'.repeat(64)
  const id = '11111111-1111-4111-8111-111111111111'

  it('sends private credentials and idempotency keys to the gateway', async () => {
    const q = await localSavedQuotes().create(draft(), 'one')
    const fetcher = vi.fn<typeof fetch>().mockImplementation(async () => json(q, 201))
    vi.stubGlobal('fetch', fetcher)
    const client = remoteSavedQuotes('/gateway', key)
    expect(await client.create(draft(), 'retry-key')).toEqual(q)
    const [url, init] = fetcher.mock.calls[0]!
    expect(url).toBe('/gateway/v1/saved-quotes')
    expect(init?.credentials).toBe('omit')
    expect(init?.headers).toMatchObject({
      Authorization: 'Bearer ' + key,
      'Idempotency-Key': 'retry-key',
    })

    fetcher.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await client.remove({ ...q, id })
    expect(fetcher.mock.calls[1]![0]).toBe('/gateway/v1/saved-quotes/' + id + '?version=1')
    expect(fetcher.mock.calls[1]![1]?.method).toBe('DELETE')
  })

  it('reports conflicts and rejects malformed responses', async () => {
    const fetcher = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(json({ error: 'saved quote changed' }, 409))
      .mockResolvedValueOnce(json({ quotes: [{ id: 'bad' }], next_cursor: null, total: 1 }))
    vi.stubGlobal('fetch', fetcher)
    const client = remoteSavedQuotes('/gateway', key)
    await expect(client.update(id, { version: 1, name: 'New' })).rejects.toMatchObject({
      status: 409,
      message: 'saved quote changed',
    })
    await expect(client.list()).rejects.toThrow('unexpected response')
  })
})

function panel() {
  return screen.getByRole('region', { name: 'Saved quotes' })
}

async function openPanel() {
  fireEvent.click(screen.getByRole('button', { name: 'Open saved quotes' }))
  await waitFor(() => expect(within(panel()).getByLabelText('Quote name')).toBeEnabled())
}

async function savePanel(name: string) {
  fireEvent.change(within(panel()).getByLabelText('Quote name'), { target: { value: name } })
  fireEvent.click(within(panel()).getByRole('button', { name: 'Save current quote' }))
  await screen.findByText('Saved “' + name + '”.')
  return await within(panel()).findByRole('listitem', { name })
}

describe('saved quotes panel', () => {
  it('saves, revises, opens, edits and deletes quotes in the calculator', async () => {
    render(<App />)
    await openPanel()
    expect(within(panel()).getByText('No saved quotes yet.')).toBeInTheDocument()
    fireEvent.change(within(panel()).getByLabelText('Notes (optional)'), {
      target: { value: 'For Tobago later' },
    })
    let card = await savePanel('Christmas order')
    const saved = (await localSavedQuotes().list()).quotes[0]!
    const expected = compareCouriers(defaultInputs()).ranked.find((q) => !q.incomplete)!
    expect(saved.current.snapshot.estimate?.total_ttd).toBe(expected.grandTotalTtd)

    fireEvent.change(screen.getByLabelText('Item price (USD)'), { target: { value: '150' } })
    fireEvent.click(screen.getByRole('button', { name: 'Tobago' }))
    await waitFor(() =>
      expect(within(card).getByRole('button', { name: 'Save current as revision' })).toBeEnabled(),
    )
    fireEvent.click(within(card).getByRole('button', { name: 'Save current as revision' }))
    await screen.findByText('Added a revision to “Christmas order”.')
    card = within(panel()).getByRole('listitem', { name: 'Christmas order' })
    await waitFor(() => expect(within(card).getByRole('button', { name: 'History' })).toBeEnabled())
    fireEvent.click(within(card).getByRole('button', { name: 'History' }))
    const history = await screen.findByRole('list', { name: 'History for Christmas order' })
    expect(within(history).getAllByText(/from previous revision/)).toHaveLength(1)
    fireEvent.click(within(history).getByRole('button', { name: 'Open revision 1' }))
    expect(screen.getByLabelText('Item price (USD)')).toHaveValue(80)
    expect(screen.getByRole('button', { name: 'Trinidad' })).toHaveAttribute('aria-pressed', 'true')

    fireEvent.click(within(card).getByRole('button', { name: 'Edit details' }))
    fireEvent.change(within(card).getByLabelText('Edit quote name'), {
      target: { value: 'Renamed order' },
    })
    fireEvent.click(within(card).getByRole('button', { name: 'Update details' }))
    card = await within(panel()).findByRole('listitem', { name: 'Renamed order' })
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Delete' })).toBeEnabled())
    fireEvent.click(within(card).getByRole('button', { name: 'Delete' }))
    expect((await localSavedQuotes().list()).total).toBe(1)
    fireEvent.click(within(card).getByRole('button', { name: 'Confirm delete' }))
    await screen.findByText('No saved quotes yet.')
    expect((await localSavedQuotes().list()).total).toBe(0)
  })

  it('retains the same request key when retrying an uncertain server save', async () => {
    vi.stubEnv('VITE_LANDED_QUOTE_GATEWAY_URL', '/gateway')
    const q = await localSavedQuotes().create(draft(), 'fixture')
    window.localStorage.removeItem(LOCAL_QUOTES_STORAGE)
    let attempts = 0
    let stored = false
    const keys: string[] = []
    const fetcher = vi.fn<typeof fetch>().mockImplementation(async (_url, init) => {
      if (init?.method === 'POST') {
        attempts++
        keys.push((init.headers as Record<string, string>)['Idempotency-Key']!)
        if (attempts === 1) throw new TypeError('network failure')
        stored = true
        return json(q, 201)
      }
      return json({ quotes: stored ? [q] : [], next_cursor: null, total: stored ? 1 : 0 })
    })
    vi.stubGlobal('fetch', fetcher)
    vi.resetModules()
    const fresh = await import('../../components/SavedQuotes')
    render(<fresh.SavedQuotes snapshot={snapshot()} onRestore={() => {}} />)
    await openPanel()
    expect(fetcher).not.toHaveBeenCalled()
    fireEvent.change(screen.getByLabelText('Quote name'), { target: { value: 'Birthday gift' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save current quote' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('unavailable')
    expect(window.localStorage.getItem(LOCAL_QUOTES_STORAGE)).toBeNull()
    const key = window.localStorage.getItem(ACCESS_KEY_STORAGE)
    expect(key).toMatch(/^[0-9a-f]{64}$/)

    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Save current quote' })).toBeEnabled(),
    )
    fireEvent.click(screen.getByRole('button', { name: 'Save current quote' }))
    await screen.findByRole('listitem', { name: 'Birthday gift' })
    expect(keys).toHaveLength(2)
    expect(keys[0]).toBe(keys[1])

    stored = false
    await waitFor(() =>
      expect(screen.getByLabelText('Access key from another device')).toBeEnabled(),
    )
    fireEvent.change(screen.getByLabelText('Access key from another device'), {
      target: { value: 'b'.repeat(64) },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Use this access key' }))
    await screen.findByText('Switched to the private workspace.')
    expect(screen.queryByRole('listitem', { name: 'Birthday gift' })).not.toBeInTheDocument()
    expect(window.localStorage.getItem(ACCESS_KEY_STORAGE)).toBe('b'.repeat(64))
  })

  it('disables saving when the calculator has no valid quote', async () => {
    render(<SavedQuotes snapshot={null} onRestore={() => {}} />)
    await openPanel()
    fireEvent.change(screen.getByLabelText('Quote name'), { target: { value: 'Empty' } })
    expect(screen.getByRole('button', { name: 'Save current quote' })).toBeDisabled()
  })
})
