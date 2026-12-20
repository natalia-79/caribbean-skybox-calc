import { useState } from 'react'
import { dataset } from '../data/dataset'
import { formatTtd, formatUsd } from '../engine/format'
import type { ComparisonResult, CourierQuote, LineItem } from '../engine/types'

interface ResultsListProps {
  result: ComparisonResult
  /** False while the item price or weight is empty; shows the friendly empty state. */
  ready?: boolean
}

export const EMPTY_STATE_MESSAGE = 'Enter an item price and weight to compare T&T skybox couriers.'

function statusText(line: LineItem): string {
  if (line.status === 'not_published') return 'Not published'
  if (line.status === 'excluded_unconfirmed') return 'Omitted'
  if (line.status === 'included') return 'Included'
  if (line.status === 'not_applicable') return 'Not applied'
  if (line.amountTtd == null) return '—'
  return formatTtd(line.amountTtd)
}

function Breakdown({ quote }: { quote: CourierQuote }) {
  return (
    <div className="breakdown">
      {quote.lines.map((line) => (
        <div key={line.key} className={`break-row ${line.key === 'total' ? 'total' : ''}`}>
          <div>
            <span>{line.label}</span>
            {line.note && line.note !== 'Not published' ? <small>{line.note}</small> : null}
          </div>
          <div className="break-amt">
            <strong>{statusText(line)}</strong>
            {line.amountUsd != null && line.status === 'calculated' ? (
              <small>{formatUsd(line.amountUsd)}</small>
            ) : null}
          </div>
        </div>
      ))}
      {quote.notes.length > 0 ? (
        <ul className="quote-notes">
          {quote.notes.map((note) => (
            <li key={`${quote.courierId}-${note}`}>{note}</li>
          ))}
        </ul>
      ) : null}
      {quote.incompleteReasons.length > 0 ? (
        <p className="warn">{quote.incompleteReasons.join(' ')}</p>
      ) : null}
    </div>
  )
}

function QuoteCard({
  quote,
  cheapestTtd,
  defaultOpen,
  best = false,
}: {
  quote: CourierQuote
  cheapestTtd: number | null
  defaultOpen: boolean
  best?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  const courier = dataset.couriers.find((item) => item.id === quote.courierId)
  const delta =
    quote.grandTotalTtd != null && cheapestTtd != null ? quote.grandTotalTtd - cheapestTtd : null

  return (
    <article className={`quote-card ${best ? 'best' : ''} ${quote.incomplete ? 'incomplete' : ''}`}>
      {best ? (
        <p className="best-banner">
          <span className="cheapest-pill">Cheapest</span>
          <span>Lowest total of the couriers with complete published fees</span>
        </p>
      ) : null}
      <button
        className="quote-summary"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
      >
        <div className="rank">{quote.rank ?? '—'}</div>
        <div className="quote-main">
          <h3>{quote.officialName}</h3>
          <div className="badges">
            {quote.badges.map((badge) => (
              <span key={badge}>{badge}</span>
            ))}
            {quote.incomplete ? (
              <span className="warn-badge">Incomplete published fees</span>
            ) : null}
          </div>
        </div>
        <div className="quote-price">
          {quote.grandTotalTtd != null ? (
            <>
              <strong>{formatTtd(quote.grandTotalTtd)}</strong>
              <small>{formatUsd(quote.grandTotalUsd ?? 0)}</small>
              {quote.incomplete ? (
                <em>Published fees only</em>
              ) : delta != null && delta > 0 ? (
                <em>+{formatTtd(delta)} more than cheapest</em>
              ) : (
                <em>Cheapest total</em>
              )}
            </>
          ) : (
            <>
              <strong>Not ranked</strong>
              <small>{quote.exclusionReason}</small>
            </>
          )}
        </div>
      </button>
      <button
        type="button"
        className="breakdown-toggle"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
      >
        {open ? 'Hide cost breakdown' : 'See cost breakdown'}
        <span aria-hidden="true">{open ? '▴' : '▾'}</span>
      </button>
      {open ? <Breakdown quote={quote} /> : null}
      {courier ? (
        <div className="quote-links">
          <a href={courier.rates_page_url} target="_blank" rel="noreferrer">
            Official rates
          </a>
          <a href={courier.signup_url} target="_blank" rel="noreferrer">
            Sign up
          </a>
          {courier.prealert_url ? (
            <a href={courier.prealert_url} target="_blank" rel="noreferrer">
              Pre-alert
            </a>
          ) : null}
        </div>
      ) : null}
    </article>
  )
}

export function ResultsList({ result, ready = true }: ResultsListProps) {
  const complete = result.ranked.filter((quote) => !quote.incomplete)
  const incomplete = result.ranked.filter((quote) => quote.incomplete)
  const winner = complete[0] ?? result.ranked[0]
  const cheapest = winner?.grandTotalTtd ?? null

  if (!ready) {
    return (
      <section className="results" aria-live="polite">
        <div className="results-head">
          <div>
            <h2>Couriers ranked by total cost</h2>
            <p>Every total includes freight, courier fees, customs duty, 7% OPT and VAT.</p>
          </div>
        </div>
        <div className="empty-state">
          <span className="empty-icon" aria-hidden="true">
            TT$
          </span>
          <p className="empty-title">{EMPTY_STATE_MESSAGE}</p>
          <p className="hint">
            Tip: not sure which category fits? Use <strong>Not sure?</strong> next to &ldquo;What
            are you ordering?&rdquo;
          </p>
        </div>
      </section>
    )
  }

  return (
    <section className="results" aria-live="polite">
      <div className="results-head">
        <div>
          <h2>Couriers ranked by total cost</h2>
          <p>
            Cheapest first. Each total is what you pay in the end: shipping, courier fees, customs
            duty, 7% OPT and VAT.
          </p>
        </div>
        {winner ? (
          <div className="winner">
            <span>Cheapest total</span>
            <strong>{winner.officialName}</strong>
            <b>{formatTtd(winner.grandTotalTtd ?? 0)}</b>
          </div>
        ) : null}
      </div>

      {result.inputs.destination === 'tobago' ? (
        <p className="warn">
          Tobago is selected. Couriers that publish a Tobago fee include it. Couriers with an
          unpublished Tobago fee stay in the incomplete group so a missing fee is not treated as
          zero.
        </p>
      ) : null}

      <div className="quote-list">
        {complete.map((quote, index) => (
          <QuoteCard
            key={`${quote.courierId}-${quote.rank}`}
            quote={quote}
            cheapestTtd={cheapest}
            defaultOpen={false}
            best={index === 0}
          />
        ))}
      </div>

      {incomplete.length > 0 ? (
        <div className="unranked">
          <h3>Incomplete published totals</h3>
          <p className="hint">
            These couriers are calculable, but a required fee amount or calculation base is not
            published. Their totals omit that fee and are not used as the winning complete total.
          </p>
          {incomplete.map((quote) => (
            <QuoteCard
              key={`${quote.courierId}-${quote.rank}`}
              quote={quote}
              cheapestTtd={null}
              defaultOpen={false}
            />
          ))}
        </div>
      ) : null}

      {result.unranked.length > 0 ? (
        <div className="unranked">
          <h3>Shown separately</h3>
          {result.unranked.map((quote) => (
            <QuoteCard key={quote.courierId} quote={quote} cheapestTtd={null} defaultOpen={false} />
          ))}
        </div>
      ) : null}
    </section>
  )
}
