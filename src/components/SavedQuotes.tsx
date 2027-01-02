import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { getGatewayConfig, type GatewayConfig } from '../engine/gateway'
import { formatTtd, formatUsd } from '../engine/money'
import {
  allSavedQuotes,
  destinationName,
  ensureAccessKey,
  localSavedQuotes,
  randomHex,
  readAccessKey,
  remoteSavedQuotes,
  SavedQuoteError,
  savedQuotesCsv,
  storeAccessKey,
  validateSavedQuote,
  type SavedQuote,
  type SavedQuotesClient,
  type SavedRevision,
  type SavedSnapshot,
} from '../engine/savedQuotes'
import './SavedQuotes.css'

interface Props {
  snapshot: SavedSnapshot | null
  onRestore: (snapshot: SavedSnapshot) => void
}

type Mode = 'server' | 'browser'

function message(error: unknown): string {
  return error instanceof Error ? error.message : 'Something went wrong. Please try again.'
}

function date(value: string): string {
  return new Date(value).toLocaleString('en-TT', {
    dateStyle: 'medium',
    timeStyle: 'short',
  })
}

export function SavedQuotes(props: Props) {
  const [open, setOpen] = useState(false)
  return (
    <section className="wrap saved-quotes" id="saved-quotes" aria-labelledby="saved-quotes-heading">
      <div className="saved-heading">
        <div>
          <h2 id="saved-quotes-heading">Saved quotes</h2>
          <p className="hint">
            Keep package estimates, reopen them later, and track price changes.
          </p>
        </div>
        <button
          type="button"
          className="saved-button saved-primary"
          aria-expanded={open}
          aria-controls="saved-quotes-content"
          onClick={() => setOpen((value) => !value)}
        >
          {open ? 'Close saved quotes' : 'Open saved quotes'}
        </button>
      </div>
      <div id="saved-quotes-content">{open ? <SavedQuotesSession {...props} /> : null}</div>
    </section>
  )
}

function SavedQuotesSession(props: Props) {
  const [config, setConfig] = useState<GatewayConfig | null>(null)
  const [mode, setMode] = useState<Mode>('browser')

  useEffect(() => {
    let active = true
    void getGatewayConfig().then((value) => {
      if (!active) return
      setConfig(value)
      setMode(value.url !== null ? 'server' : 'browser')
    })
    return () => {
      active = false
    }
  }, [])

  if (!config) return <p role="status">Loading saved quotes…</p>
  return (
    <>
      {config.url !== null ? (
        <label className="saved-storage">
          Storage
          <select value={mode} onChange={(e) => setMode(e.target.value as Mode)}>
            <option value="server">Private server storage</option>
            <option value="browser">This browser only</option>
          </select>
        </label>
      ) : null}
      <SavedQuotesPanel key={mode} {...props} config={config} mode={mode} />
    </>
  )
}

function SavedQuotesPanel({
  snapshot,
  onRestore,
  config,
  mode,
}: Props & { config: GatewayConfig; mode: Mode }) {
  const [quotes, setQuotes] = useState<SavedQuote[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [total, setTotal] = useState(0)
  const [searchText, setSearchText] = useState('')
  const [search, setSearch] = useState('')
  const searchRef = useRef('')
  const [name, setName] = useState('')
  const [notes, setNotes] = useState('')
  const [busy, setBusy] = useState(true)
  const busyRef = useRef(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [accessKey, setAccessKey] = useState<string | null>(null)
  const [keyInput, setKeyInput] = useState('')
  const [showKey, setShowKey] = useState(false)
  const [history, setHistory] = useState<{ id: string; revisions: SavedRevision[] } | null>(null)
  const [editing, setEditing] = useState<{ quote: SavedQuote; name: string; notes: string } | null>(
    null,
  )
  const [deleting, setDeleting] = useState<SavedQuote | null>(null)
  const pending = useRef<{ body: string; key: string; owner: string } | null>(null)
  const mounted = useRef(true)

  const client = useCallback(
    (createKey = false): SavedQuotesClient => {
      if (mode === 'browser' || config.url === null) return localSavedQuotes()
      const key = createKey ? ensureAccessKey() : readAccessKey()
      setAccessKey(key)
      return remoteSavedQuotes(config.url, key, config.timeoutMs)
    },
    [config, mode],
  )

  const reload = useCallback(
    async (query = searchRef.current) => {
      const page = await client().list(query)
      if (!mounted.current) return
      setQuotes(page.quotes)
      setCursor(page.next_cursor)
      setTotal(page.total)
    },
    [client],
  )

  useEffect(() => {
    mounted.current = true
    let active = true
    void Promise.resolve()
      .then(() => (active ? reload('') : undefined))
      .catch((e: unknown) => {
        if (active) setError(message(e))
      })
      .finally(() => {
        if (active) {
          busyRef.current = false
          setBusy(false)
        }
      })
    return () => {
      active = false
      mounted.current = false
    }
  }, [reload])

  async function run(action: () => Promise<void>) {
    if (busyRef.current) return
    busyRef.current = true
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await action()
    } catch (e) {
      if (e instanceof SavedQuoteError && e.status === 409) {
        try {
          await reload()
          setHistory(null)
          setEditing(null)
          setDeleting(null)
        } catch {
          // Preserve the original conflict message.
        }
      }
      if (mounted.current) setError(message(e))
    } finally {
      busyRef.current = false
      if (mounted.current) setBusy(false)
    }
  }

  async function afterChange(text: string) {
    setHistory(null)
    setNotice(text)
    try {
      await reload()
    } catch (e) {
      setError('The change was saved, but the list could not be refreshed. ' + message(e))
    }
  }

  function save(e: FormEvent) {
    e.preventDefault()
    if (!snapshot) return
    void run(async () => {
      validateSavedQuote(name, notes, snapshot)
      const storage = client(true)
      const input = { name: name.trim(), notes, snapshot }
      const body = JSON.stringify(input)
      const owner = mode === 'server' ? (readAccessKey() ?? '') : 'browser'
      if (pending.current?.body !== body || pending.current.owner !== owner) {
        pending.current = { body, key: randomHex(16), owner }
      }
      const saved = await storage.create(input, pending.current.key)
      pending.current = null
      setName('')
      setNotes('')
      await afterChange('Saved “' + saved.name + '”.')
    })
  }

  function restore(value: SavedSnapshot, quoteName: string) {
    try {
      onRestore(value)
      setError('')
      setNotice('Opened “' + quoteName + '” in the calculator.')
    } catch (e) {
      setError(message(e))
    }
  }

  function submitSearch(e: FormEvent) {
    e.preventDefault()
    void run(async () => {
      const query = searchText.trim()
      await reload(query)
      searchRef.current = query
      setSearch(query)
      setHistory(null)
      setEditing(null)
      setDeleting(null)
    })
  }

  async function exportCsv() {
    await run(async () => {
      const all = await allSavedQuotes(client(), searchRef.current)
      const blob = new Blob(['\uFEFF', savedQuotesCsv(all)], { type: 'text/csv;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = 'landedtt-saved-quotes.csv'
      document.body.appendChild(link)
      link.click()
      link.remove()
      window.setTimeout(() => URL.revokeObjectURL(url), 0)
      setNotice('Exported ' + all.length + (all.length === 1 ? ' quote.' : ' quotes.'))
    })
  }

  function connectKey(e: FormEvent) {
    e.preventDefault()
    void run(async () => {
      const previous = accessKey
      const key = keyInput.trim().toLowerCase()
      storeAccessKey(key)
      // Hide all data and edit state belonging to the previous workspace.
      setQuotes([])
      setCursor(null)
      setTotal(0)
      setHistory(null)
      setEditing(null)
      setDeleting(null)
      setAccessKey(key)
      setKeyInput('')
      setShowKey(false)
      pending.current = null
      await reload()
      setNotice(previous === key ? 'Access key confirmed.' : 'Switched to the private workspace.')
    })
  }

  return (
    <div className="saved-content" aria-busy={busy}>
      <p className="hint">
        {mode === 'server'
          ? 'Stored privately on the server. Use your private access key to open these quotes on another device.'
          : 'Stored only in this browser. Clearing browser data removes these quotes.'}
      </p>

      <form className="saved-form" onSubmit={save}>
        <label>
          Quote name
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={100}
            required
            placeholder="e.g. Christmas shopping"
            disabled={busy}
          />
        </label>
        <label>
          Notes (optional)
          <textarea
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            maxLength={1000}
            rows={2}
            disabled={busy}
          />
        </label>
        <button
          type="submit"
          className="saved-button saved-primary"
          disabled={busy || !snapshot || !name.trim()}
        >
          Save current quote
        </button>
        {!snapshot ? (
          <p className="hint">Enter a price and weight in the calculator to save a quote.</p>
        ) : null}
      </form>

      {error ? (
        <p className="saved-error" role="alert">
          {error}
        </p>
      ) : null}
      <p className="saved-notice" role="status">
        {notice}
      </p>

      <form className="saved-search" role="search" onSubmit={submitSearch}>
        <label>
          Search saved quotes
          <input
            type="search"
            value={searchText}
            maxLength={100}
            onChange={(e) => setSearchText(e.target.value)}
            disabled={busy}
          />
        </label>
        <button type="submit" className="saved-button" disabled={busy}>
          Search
        </button>
        <button
          type="button"
          className="saved-button"
          disabled={busy}
          onClick={() =>
            void run(async () => {
              await reload()
              setHistory(null)
              setEditing(null)
              setDeleting(null)
            })
          }
        >
          Refresh
        </button>
        <button
          type="button"
          className="saved-button"
          disabled={busy || total === 0}
          onClick={() => void exportCsv()}
        >
          Export CSV
        </button>
      </form>

      {!busy && !error && quotes.length === 0 ? (
        <p className="hint saved-empty">
          {search ? 'No saved quotes match your search.' : 'No saved quotes yet.'}
        </p>
      ) : null}
      {busy ? <p className="hint">Working…</p> : null}

      <ul className="saved-list">
        {quotes.map((quote) => {
          const { inputs, estimate } = quote.current.snapshot
          return (
            <li className="saved-card" key={quote.id} aria-label={quote.name}>
              <div className="saved-card-head">
                <div>
                  <h3>{quote.name}</h3>
                  <p>
                    {formatUsd(inputs.itemValueUsd)} · {inputs.weightLb} lb · {inputs.category} ·{' '}
                    {destinationName(inputs.destination)}
                  </p>
                </div>
                <div className="saved-price">
                  <strong>
                    {estimate ? formatTtd(estimate.total_ttd) : 'No complete estimate'}
                  </strong>
                  {estimate ? <small>{estimate.courier_name}</small> : null}
                </div>
              </div>
              {quote.notes ? <p className="saved-notes">{quote.notes}</p> : null}
              <p className="hint saved-meta">
                Updated {date(quote.updated_at)} · Revision {quote.current.revision}
              </p>

              <div className="saved-actions">
                <button
                  type="button"
                  className="saved-button saved-primary"
                  disabled={busy}
                  onClick={() => restore(quote.current.snapshot, quote.name)}
                >
                  Open
                </button>
                <button
                  type="button"
                  className="saved-button"
                  disabled={busy || !snapshot || quote.current.revision >= 50}
                  onClick={() => {
                    if (!snapshot) return
                    void run(async () => {
                      validateSavedQuote(quote.name, quote.notes, snapshot)
                      await client().update(quote.id, { version: quote.version, snapshot })
                      setEditing(null)
                      setDeleting(null)
                      await afterChange('Added a revision to “' + quote.name + '”.')
                    })
                  }}
                >
                  Save current as revision
                </button>
                <button
                  type="button"
                  className="saved-button"
                  disabled={busy}
                  aria-expanded={history?.id === quote.id}
                  onClick={() => {
                    if (history?.id === quote.id) {
                      setHistory(null)
                      return
                    }
                    void run(async () => {
                      const revisions = await client().history(quote.id)
                      setHistory({ id: quote.id, revisions })
                    })
                  }}
                >
                  History
                </button>
                <button
                  type="button"
                  className="saved-button"
                  disabled={busy}
                  onClick={() => {
                    setDeleting(null)
                    setEditing({ quote, name: quote.name, notes: quote.notes })
                  }}
                >
                  Edit details
                </button>
                <button
                  type="button"
                  className="saved-button saved-danger"
                  disabled={busy}
                  onClick={() => {
                    setEditing(null)
                    setDeleting(quote)
                  }}
                >
                  Delete
                </button>
              </div>

              {editing?.quote.id === quote.id ? (
                <form
                  className="saved-detail saved-form"
                  onSubmit={(e) => {
                    e.preventDefault()
                    const edit = editing
                    void run(async () => {
                      validateSavedQuote(edit.name, edit.notes, edit.quote.current.snapshot)
                      await client().update(edit.quote.id, {
                        version: edit.quote.version,
                        name: edit.name.trim(),
                        notes: edit.notes,
                      })
                      setEditing(null)
                      await afterChange('Quote details updated.')
                    })
                  }}
                >
                  <label>
                    Edit quote name
                    <input
                      value={editing.name}
                      maxLength={100}
                      required
                      disabled={busy}
                      onChange={(e) => setEditing({ ...editing, name: e.target.value })}
                    />
                  </label>
                  <label>
                    Edit notes
                    <textarea
                      value={editing.notes}
                      maxLength={1000}
                      rows={2}
                      disabled={busy}
                      onChange={(e) => setEditing({ ...editing, notes: e.target.value })}
                    />
                  </label>
                  <div className="saved-actions">
                    <button type="submit" className="saved-button saved-primary" disabled={busy}>
                      Update details
                    </button>
                    <button
                      type="button"
                      className="saved-button"
                      disabled={busy}
                      onClick={() => setEditing(null)}
                    >
                      Cancel
                    </button>
                  </div>
                </form>
              ) : null}

              {deleting?.id === quote.id ? (
                <div className="saved-detail">
                  <p>Delete “{quote.name}” and all of its history? This cannot be undone.</p>
                  <div className="saved-actions">
                    <button
                      type="button"
                      className="saved-button saved-danger"
                      disabled={busy}
                      onClick={() => {
                        const target = deleting
                        void run(async () => {
                          await client().remove(target)
                          setDeleting(null)
                          await afterChange('Deleted “' + target.name + '”.')
                        })
                      }}
                    >
                      Confirm delete
                    </button>
                    <button
                      type="button"
                      className="saved-button"
                      disabled={busy}
                      onClick={() => setDeleting(null)}
                    >
                      Cancel
                    </button>
                  </div>
                </div>
              ) : null}

              {history?.id === quote.id ? (
                <ol className="saved-detail saved-history" aria-label={'History for ' + quote.name}>
                  {history.revisions.map((revision, index) => {
                    const older = history.revisions[index + 1]
                    const currentTotal = revision.snapshot.estimate?.total_ttd
                    const olderTotal = older?.snapshot.estimate?.total_ttd
                    const difference =
                      currentTotal != null && olderTotal != null
                        ? Math.round((currentTotal - olderTotal) * 100) / 100
                        : null
                    return (
                      <li key={revision.revision}>
                        <div>
                          <strong>Revision {revision.revision}</strong> ·{' '}
                          {date(revision.created_at)}
                          <p>
                            {formatUsd(revision.snapshot.inputs.itemValueUsd)} ·{' '}
                            {revision.snapshot.inputs.weightLb} lb ·{' '}
                            {destinationName(revision.snapshot.inputs.destination)}
                            {revision.snapshot.estimate
                              ? ' · ' +
                                formatTtd(revision.snapshot.estimate.total_ttd) +
                                ' with ' +
                                revision.snapshot.estimate.courier_name
                              : ' · No complete estimate'}
                          </p>
                          {difference !== null ? (
                            <p className="hint">
                              {difference > 0 ? '+' : difference < 0 ? '−' : ''}
                              {formatTtd(Math.abs(difference))} from previous revision
                            </p>
                          ) : null}
                        </div>
                        <button
                          type="button"
                          className="saved-button"
                          disabled={busy}
                          onClick={() =>
                            restore(
                              revision.snapshot,
                              quote.name + ' (revision ' + revision.revision + ')',
                            )
                          }
                        >
                          Open revision {revision.revision}
                        </button>
                      </li>
                    )
                  })}
                </ol>
              ) : null}
            </li>
          )
        })}
      </ul>

      {cursor ? (
        <button
          type="button"
          className="saved-button saved-more"
          disabled={busy}
          onClick={() =>
            void run(async () => {
              const page = await client().list(searchRef.current, cursor)
              setQuotes((existing) => {
                const ids = new Set(existing.map((q) => q.id))
                return [...existing, ...page.quotes.filter((q) => !ids.has(q.id))]
              })
              setCursor(page.next_cursor)
              setTotal(page.total)
            })
          }
        >
          Load more ({quotes.length} of {total})
        </button>
      ) : null}

      {mode === 'server' ? (
        <details className="saved-access">
          <summary>Private access key and other devices</summary>
          <p className="hint">
            Anyone with this key can view, change and delete your saved quotes. Keep it private. It
            cannot be recovered if it is lost.
          </p>
          {accessKey ? (
            <div className="saved-key">
              <label>
                Your access key
                <input type={showKey ? 'text' : 'password'} value={accessKey} readOnly />
              </label>
              <div className="saved-actions">
                <button
                  type="button"
                  className="saved-button"
                  onClick={() => setShowKey((value) => !value)}
                >
                  {showKey ? 'Hide key' : 'Show key'}
                </button>
                <button
                  type="button"
                  className="saved-button"
                  onClick={() => {
                    void Promise.resolve()
                      .then(() => navigator.clipboard.writeText(accessKey))
                      .then(() => setNotice('Private access key copied.'))
                      .catch(() => {
                        setShowKey(true)
                        setError('Could not copy automatically. Copy the access key shown above.')
                      })
                  }}
                >
                  Copy key
                </button>
              </div>
            </div>
          ) : (
            <p className="hint">An access key is created when you save your first quote.</p>
          )}
          <form className="saved-form saved-switch" onSubmit={connectKey}>
            <label>
              Access key from another device
              <input
                type="password"
                autoComplete="off"
                spellCheck={false}
                value={keyInput}
                maxLength={64}
                required
                disabled={busy}
                onChange={(e) => setKeyInput(e.target.value)}
              />
            </label>
            <p className="hint">
              Switching replaces the key stored in this browser. Copy your current key first if you
              want to return to these quotes.
            </p>
            <button type="submit" className="saved-button" disabled={busy || !keyInput.trim()}>
              Use this access key
            </button>
          </form>
        </details>
      ) : null}
    </div>
  )
}
