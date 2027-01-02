import { dataset } from '../data/dataset'
import type { CalculatorInputs, Destination } from './types'

export interface SavedEstimate {
  courier_id: string
  courier_name: string
  total_ttd: number
  source: 'gateway' | 'rate-engine' | 'browser'
}

export interface SavedSnapshot {
  inputs: CalculatorInputs
  estimate: SavedEstimate | null
  description: string
}

export interface SavedRevision {
  revision: number
  snapshot: SavedSnapshot
  created_at: string
}

export interface SavedQuote {
  id: string
  name: string
  notes: string
  version: number
  created_at: string
  updated_at: string
  current: SavedRevision
}

export interface SavedPage {
  quotes: SavedQuote[]
  next_cursor: string | null
  total: number
}

export interface NewSavedQuote {
  name: string
  notes: string
  snapshot: SavedSnapshot
}

export interface SavedPatch {
  version: number
  name?: string
  notes?: string
  snapshot?: SavedSnapshot
}

export interface SavedQuotesClient {
  list(search?: string, cursor?: string | null): Promise<SavedPage>
  create(quote: NewSavedQuote, idempotencyKey: string): Promise<SavedQuote>
  update(id: string, patch: SavedPatch): Promise<SavedQuote>
  remove(quote: SavedQuote): Promise<void>
  history(id: string): Promise<SavedRevision[]>
}

export const ACCESS_KEY_STORAGE = 'landedtt.saved-quotes.key.v1'
export const LOCAL_QUOTES_STORAGE = 'landedtt.saved-quotes.local.v1'
const PAGE_SIZE = 10

type Obj = Record<string, unknown>
const obj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v)
const num = (v: unknown, min: number, max: number): v is number =>
  typeof v === 'number' && Number.isFinite(v) && v >= min && v <= max

export function randomHex(bytes = 32): string {
  const data = new Uint8Array(bytes)
  crypto.getRandomValues(data)
  return Array.from(data, (b) => b.toString(16).padStart(2, '0')).join('')
}

export function validAccessKey(key: string): boolean {
  return /^[0-9a-f]{64}$/.test(key)
}

export function readAccessKey(): string | null {
  try {
    const key = window.localStorage.getItem(ACCESS_KEY_STORAGE)
    if (key === null) return null
    if (!validAccessKey(key)) {
      throw new Error('The saved-quotes access key in this browser is invalid.')
    }
    return key
  } catch (e) {
    if (e instanceof Error && e.message.includes('access key')) throw e
    throw new Error('Browser storage is unavailable. Allow site storage to keep saved quotes.', {
      cause: e,
    })
  }
}

export function storeAccessKey(key: string): void {
  if (!validAccessKey(key)) {
    throw new Error('Enter the 64-character private access key from your other device.')
  }
  try {
    window.localStorage.setItem(ACCESS_KEY_STORAGE, key)
  } catch {
    throw new Error('Browser storage is unavailable. Allow site storage to keep saved quotes.')
  }
}

export function ensureAccessKey(): string {
  const existing = readAccessKey()
  if (existing) return existing
  const key = randomHex()
  storeAccessKey(key)
  return key
}

function validSnapshot(v: unknown): v is SavedSnapshot {
  if (!obj(v) || !obj(v.inputs) || typeof v.description !== 'string') return false
  const i = v.inputs
  const e = v.estimate
  return (
    num(i.itemValueUsd, Number.MIN_VALUE, 100_000_000) &&
    num(i.weightLb, Number.MIN_VALUE, 100_000) &&
    typeof i.category === 'string' &&
    num(i.customDutyPct, 0, 1000) &&
    num(i.customOptPct, 0, 1000) &&
    num(i.customVatPct, 0, 1000) &&
    (i.destination === 'trinidad' || i.destination === 'tobago') &&
    typeof i.preAlerted === 'boolean' &&
    num(i.fxRate, 0.0001, 100_000) &&
    (e === null ||
      (obj(e) &&
        typeof e.courier_id === 'string' &&
        typeof e.courier_name === 'string' &&
        num(e.total_ttd, 0, 1e15) &&
        (e.source === 'gateway' || e.source === 'rate-engine' || e.source === 'browser')))
  )
}

function validRevision(v: unknown): v is SavedRevision {
  return (
    obj(v) &&
    Number.isInteger(v.revision) &&
    num(v.revision, 1, 50) &&
    validSnapshot(v.snapshot) &&
    typeof v.created_at === 'string' &&
    Number.isFinite(Date.parse(v.created_at))
  )
}

function validSavedQuote(v: unknown): v is SavedQuote {
  return (
    obj(v) &&
    typeof v.id === 'string' &&
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(v.id) &&
    typeof v.name === 'string' &&
    typeof v.notes === 'string' &&
    Number.isInteger(v.version) &&
    num(v.version, 1, Number.MAX_SAFE_INTEGER) &&
    typeof v.created_at === 'string' &&
    typeof v.updated_at === 'string' &&
    validRevision(v.current)
  )
}

function invalidResponse(): never {
  throw new Error('The saved-quotes service returned an unexpected response.')
}

function parseQuote(v: unknown): SavedQuote {
  return validSavedQuote(v) ? v : invalidResponse()
}

export function validateSavedQuote(name: string, notes: string, snapshot: SavedSnapshot): void {
  if (name.trim().length === 0 || Array.from(name.trim()).length > 100) {
    throw new Error('Give the quote a name of 1 to 100 characters.')
  }
  if (Array.from(notes).length > 1000) throw new Error('Notes must be at most 1000 characters.')
  if (!validSnapshot(snapshot)) {
    throw new Error('Enter valid package values before saving this quote.')
  }
}

export class SavedQuoteError extends Error {
  readonly status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

/** Bind each client to one private workspace so switching keys cannot mix requests. */
export function remoteSavedQuotes(
  gateway: string,
  accessKey: string | null,
  timeoutMs = 8000,
): SavedQuotesClient {
  async function request(
    path = '',
    method = 'GET',
    body?: unknown,
    key?: string,
  ): Promise<unknown> {
    if (!accessKey) throw new Error('A private access key is required.')
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), timeoutMs)
    try {
      const headers: Record<string, string> = {
        Accept: 'application/json',
        Authorization: 'Bearer ' + accessKey,
      }
      if (body !== undefined) headers['Content-Type'] = 'application/json'
      if (key) headers['Idempotency-Key'] = key
      const response = await fetch(gateway + '/v1/saved-quotes' + path, {
        method,
        headers,
        credentials: 'omit',
        cache: 'no-store',
        signal: controller.signal,
        ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
      })
      if (response.status === 204) return null
      let data: unknown
      try {
        data = await response.json()
      } catch {
        if (controller.signal.aborted) throw new Error('timeout')
        data = null
      }
      if (!response.ok) {
        const message =
          obj(data) && typeof data.error === 'string'
            ? data.error
            : 'The saved-quotes service is unavailable. Please try again.'
        throw new SavedQuoteError(message, response.status)
      }
      if (data === null) invalidResponse()
      return data
    } catch (e) {
      if (controller.signal.aborted) {
        throw new Error('The saved-quotes service took too long to respond. Please try again.', {
          cause: e,
        })
      }
      if (e instanceof TypeError) {
        throw new Error('The saved-quotes service is unavailable. Please try again.', { cause: e })
      }
      throw e
    } finally {
      window.clearTimeout(timer)
    }
  }

  return {
    async list(search = '', cursor = null) {
      if (!accessKey) return { quotes: [], next_cursor: null, total: 0 }
      const params = new URLSearchParams({ limit: String(PAGE_SIZE) })
      if (search) params.set('q', search)
      if (cursor) params.set('cursor', cursor)
      const data = await request('?' + params.toString())
      if (
        !obj(data) ||
        !Array.isArray(data.quotes) ||
        !data.quotes.every(validSavedQuote) ||
        !(data.next_cursor === null || typeof data.next_cursor === 'string') ||
        !num(data.total, 0, 100)
      ) {
        return invalidResponse()
      }
      return { quotes: data.quotes, next_cursor: data.next_cursor, total: data.total }
    },
    async create(quote, key) {
      return parseQuote(await request('', 'POST', quote, key))
    },
    async update(id, patch) {
      return parseQuote(await request('/' + encodeURIComponent(id), 'PATCH', patch))
    },
    async remove(quote) {
      await request('/' + encodeURIComponent(quote.id) + '?version=' + quote.version, 'DELETE')
    },
    async history(id) {
      const data = await request('/' + encodeURIComponent(id) + '/history', 'GET')
      if (!obj(data) || !Array.isArray(data.revisions) || !data.revisions.every(validRevision)) {
        return invalidResponse()
      }
      return data.revisions
    },
  }
}

interface LocalEntry {
  quote: SavedQuote
  revisions: SavedRevision[]
  key: string
  original: string
}

function readLocal(): LocalEntry[] {
  let raw: string | null
  try {
    raw = window.localStorage.getItem(LOCAL_QUOTES_STORAGE)
  } catch {
    throw new Error('Browser storage is unavailable. Allow site storage to keep saved quotes.')
  }
  if (raw === null) return []
  try {
    const data: unknown = JSON.parse(raw)
    if (
      !Array.isArray(data) ||
      !data.every(
        (e: unknown) =>
          obj(e) &&
          validSavedQuote(e.quote) &&
          Array.isArray(e.revisions) &&
          e.revisions.length > 0 &&
          e.revisions.every(validRevision) &&
          typeof e.key === 'string' &&
          typeof e.original === 'string',
      )
    ) {
      throw new Error('invalid')
    }
    return data as LocalEntry[]
  } catch {
    throw new Error('The saved quotes in this browser could not be read.')
  }
}

function writeLocal(entries: LocalEntry[]): void {
  try {
    window.localStorage.setItem(LOCAL_QUOTES_STORAGE, JSON.stringify(entries))
  } catch {
    throw new Error('Could not save the change in this browser. Check available storage.')
  }
}

async function localWrite<T>(fn: (entries: LocalEntry[]) => T): Promise<T> {
  const run = () => {
    const entries = readLocal()
    // Copy before changing so the returned value does not alias caller state.
    const result = fn(entries)
    writeLocal(entries)
    return structuredClone(result)
  }
  if (typeof navigator !== 'undefined' && navigator.locks) {
    return await navigator.locks.request(LOCAL_QUOTES_STORAGE, run)
  }
  return run()
}

function findLocal(entries: LocalEntry[], id: string): LocalEntry {
  const entry = entries.find((e) => e.quote.id === id)
  if (!entry) throw new SavedQuoteError('saved quote not found', 404)
  return entry
}

export function localSavedQuotes(): SavedQuotesClient {
  return {
    async list(search = '', cursor = null) {
      const needle = search.trim().toLowerCase()
      const matches = readLocal()
        .map((e) => e.quote)
        .filter(
          (q) =>
            !needle ||
            q.name.toLowerCase().includes(needle) ||
            q.notes.toLowerCase().includes(needle),
        )
        .sort((a, b) => b.updated_at.localeCompare(a.updated_at) || b.id.localeCompare(a.id))
      const start = cursor ? Number(cursor) : 0
      const end = start + PAGE_SIZE
      return {
        quotes: matches.slice(start, end),
        next_cursor: end < matches.length ? String(end) : null,
        total: matches.length,
      }
    },
    async create(input, key) {
      validateSavedQuote(input.name, input.notes, input.snapshot)
      return localWrite((entries) => {
        const original = JSON.stringify(input)
        const previous = entries.find((e) => e.key === key)
        if (previous) {
          if (previous.original !== original) {
            throw new SavedQuoteError('This save request differs from the previous request.', 409)
          }
          return previous.quote
        }
        if (entries.length >= 100) {
          throw new Error('You can save at most 100 quotes. Delete a quote to save another.')
        }
        const h = randomHex(16)
        const id = `${h.slice(0, 8)}-${h.slice(8, 12)}-4${h.slice(13, 16)}-a${h.slice(17, 20)}-${h.slice(20, 32)}`
        const now = new Date().toISOString()
        const revision: SavedRevision = {
          revision: 1,
          snapshot: structuredClone(input.snapshot),
          created_at: now,
        }
        const quote: SavedQuote = {
          id,
          name: input.name.trim(),
          notes: input.notes,
          version: 1,
          created_at: now,
          updated_at: now,
          current: revision,
        }
        entries.push({ quote, revisions: [revision], key, original })
        return quote
      })
    },
    async update(id, patch) {
      return localWrite((entries) => {
        const entry = findLocal(entries, id)
        const q = entry.quote
        if (q.version !== patch.version) {
          throw new SavedQuoteError('saved quote changed; reload it and try again', 409)
        }
        const name = (patch.name ?? q.name).trim()
        const notes = patch.notes ?? q.notes
        const snapshot = patch.snapshot ?? q.current.snapshot
        validateSavedQuote(name, notes, snapshot)
        const now = new Date(Math.max(Date.now(), Date.parse(q.updated_at) + 1)).toISOString()
        if (patch.snapshot) {
          if (entry.revisions.length >= 50) {
            throw new Error('This quote has 50 revisions. Save the calculation as a new quote.')
          }
          const revision = {
            revision: q.current.revision + 1,
            snapshot: structuredClone(patch.snapshot),
            created_at: now,
          }
          entry.revisions.unshift(revision)
          q.current = revision
        }
        q.name = name
        q.notes = notes
        q.version++
        q.updated_at = now
        return q
      })
    },
    async remove(quote) {
      await localWrite((entries) => {
        const entry = findLocal(entries, quote.id)
        if (entry.quote.version !== quote.version) {
          throw new SavedQuoteError('saved quote changed; reload it and try again', 409)
        }
        entries.splice(entries.indexOf(entry), 1)
      })
    },
    async history(id) {
      return findLocal(readLocal(), id).revisions
    },
  }
}

export function destinationName(destination: Destination): string {
  return destination === 'tobago' ? 'Tobago' : 'Trinidad'
}

export function restorableInputs(snapshot: SavedSnapshot): CalculatorInputs {
  const { inputs } = snapshot
  if (
    inputs.category === 'custom' ||
    dataset.categories.some((c) => c.category === inputs.category)
  ) {
    return { ...inputs }
  }
  throw new Error('The category used by this quote is no longer available.')
}

export async function allSavedQuotes(
  client: SavedQuotesClient,
  search = '',
): Promise<SavedQuote[]> {
  const result: SavedQuote[] = []
  const seen = new Set<string>()
  let cursor: string | null = null
  for (let page = 0; page < 100; page++) {
    const data = await client.list(search, cursor)
    for (const quote of data.quotes) {
      if (!seen.has(quote.id)) {
        seen.add(quote.id)
        result.push(quote)
      }
    }
    cursor = data.next_cursor
    if (!cursor) return result
  }
  throw new Error('Could not export all saved quotes. Refresh the list and try again.')
}

function csvCell(value: string | number): string {
  let text = String(value)
  if (typeof value === 'string' && /^[\s]*[=+@-]|^[\t\r\n]/.test(text)) {
    text = "'" + text
  }
  return '"' + text.replace(/"/g, '""') + '"'
}

export function savedQuotesCsv(quotes: SavedQuote[]): string {
  const rows: (string | number)[][] = [
    [
      'Name',
      'Notes',
      'Item value (USD)',
      'Weight (lb)',
      'Category',
      'Destination',
      'USD to TTD',
      'Courier when saved',
      'Landed cost when saved (TTD)',
      'Revision',
      'Updated at',
    ],
    ...quotes.map((q) => {
      const { inputs, estimate } = q.current.snapshot
      return [
        q.name,
        q.notes,
        inputs.itemValueUsd,
        inputs.weightLb,
        inputs.category,
        destinationName(inputs.destination),
        inputs.fxRate,
        estimate?.courier_name ?? '',
        estimate?.total_ttd ?? '',
        q.current.revision,
        q.updated_at,
      ]
    }),
  ]
  return rows.map((row) => row.map(csvCell).join(',')).join('\r\n') + '\r\n'
}
