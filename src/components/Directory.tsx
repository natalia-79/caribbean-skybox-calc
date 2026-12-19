import { useMemo, useState } from 'react'
import { directoryEntries, filterDirectory, type DirectoryFilter } from '../engine/directory'
import { displayPublished } from '../engine/format'

const FILTERS: Array<{ id: DirectoryFilter; label: string }> = [
  { id: 'free_membership', label: 'Free Membership' },
  { id: 'free_trinidad_delivery', label: 'Free Trinidad Delivery' },
  { id: 'tobago', label: 'Tobago Delivery/Pickup' },
  { id: 'all_inclusive', label: 'All-Inclusive Rate' },
]

export function Directory() {
  const [query, setQuery] = useState('')
  const [filters, setFilters] = useState<DirectoryFilter[]>([])
  const entries = useMemo(() => directoryEntries(), [])
  const visible = filterDirectory(entries, query, filters)

  function toggle(filter: DirectoryFilter) {
    setFilters((current) =>
      current.includes(filter) ? current.filter((item) => item !== filter) : [...current, filter],
    )
  }

  return (
    <section className="directory wrap" id="directory">
      <div className="section-head">
        <h2>Courier directory</h2>
        <p>All 13 verified Miami skybox couriers, with official rates and signup links.</p>
      </div>

      <div className="toolbar">
        <input
          type="search"
          placeholder="Search couriers, pickup points, or rates"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
        <div className="filter-row">
          {FILTERS.map((filter) => (
            <button
              key={filter.id}
              type="button"
              className={filters.includes(filter.id) ? 'chip active' : 'chip'}
              onClick={() => toggle(filter.id)}
            >
              {filter.label}
            </button>
          ))}
        </div>
      </div>

      <p className="hint">
        {visible.length} courier{visible.length === 1 ? '' : 's'} shown
      </p>

      <div className="dir-grid">
        {visible.map((entry) => (
          <article key={entry.courier.id} className="dir-card">
            <div className="dir-top">
              <h3>{entry.courier.official_name}</h3>
              {entry.courier.id === 'ezone' ? (
                <span className="warn-badge">Rate unit unconfirmed</span>
              ) : null}
            </div>
            <p className="rate-line">{entry.rateLabel}</p>
            <dl>
              <div>
                <dt>Membership</dt>
                <dd>{entry.membershipLabel}</dd>
              </div>
              <div>
                <dt>Trinidad delivery</dt>
                <dd>{entry.deliveryLabel}</dd>
              </div>
              <div>
                <dt>Tobago</dt>
                <dd>{entry.tobagoLabel}</dd>
              </div>
              <div>
                <dt>Fuel surcharge</dt>
                <dd>{displayPublished(entry.courier.extra_fees.fuel_surcharge)}</dd>
              </div>
              <div>
                <dt>Transit time</dt>
                <dd>{displayPublished(entry.courier.transit_time)}</dd>
              </div>
            </dl>
            {entry.courier.notes.length > 0 ? (
              <ul className="quote-notes">
                {entry.courier.notes.map((note) => (
                  <li key={note}>{note}</li>
                ))}
              </ul>
            ) : null}
            <div className="quote-links">
              <a href={entry.courier.website_url} target="_blank" rel="noreferrer">
                Website
              </a>
              <a href={entry.courier.rates_page_url} target="_blank" rel="noreferrer">
                Rates
              </a>
              <a href={entry.courier.signup_url} target="_blank" rel="noreferrer">
                Sign up
              </a>
              {entry.courier.prealert_url ? (
                <a href={entry.courier.prealert_url} target="_blank" rel="noreferrer">
                  Pre-alert
                </a>
              ) : (
                <span className="muted">Pre-alert URL not published</span>
              )}
            </div>
          </article>
        ))}
      </div>
    </section>
  )
}
