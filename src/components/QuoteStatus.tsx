import type { ComplianceOutcome, ComplianceResult } from '../engine/gateway'

export function QuoteIndicator({ live, detail }: { live: boolean; detail?: string }) {
  return (
    <div className="quote-indicator" data-status={live ? 'live' : 'offline'} role="status">
      <span className="quote-badge">{live ? 'Live quote' : 'Offline estimate'}</span>
      {detail ? <span className="quote-indicator-detail">{detail}</span> : null}
    </div>
  )
}

const LABELS: Record<ComplianceOutcome, string> = {
  clear: 'No issues flagged',
  review: 'Review before shipping',
  restricted: 'Restricted — permit or licence may be needed',
  prohibited: 'Prohibited — do not ship',
}

export function CompliancePanel({ compliance }: { compliance: ComplianceResult | null }) {
  return (
    <section
      className="wrap compliance-panel"
      aria-labelledby="compliance-heading"
      data-outcome={compliance?.outcome ?? 'unavailable'}
    >
      <h2 id="compliance-heading">Import screening</h2>
      {compliance ? (
        <>
          <p className="compliance-outcome">{LABELS[compliance.outcome]}</p>
          {compliance.flags.length > 0 ? (
            <ul className="compliance-flags">
              {compliance.flags.map((flag) => (
                <li key={flag.id}>
                  <strong>{flag.title}</strong>
                  {flag.summary ? <p>{flag.summary}</p> : null}
                  {flag.agencies.length > 0 ? (
                    <p className="hint">Agency: {flag.agencies.join('; ')}</p>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : (
            <p className="hint">
              {compliance.outcome === 'clear'
                ? 'No matching restriction was returned for this item.'
                : 'No sample rule matched this item. This does not mean it can be imported without checks.'}
            </p>
          )}
          {compliance.permits.length > 0 ? (
            <p>
              <strong>Permits to check:</strong> {compliance.permits.join('; ')}
            </p>
          ) : null}
          <p className="hint compliance-disclaimer">{compliance.disclaimer}</p>
        </>
      ) : (
        <p className="hint">
          Import screening is currently unavailable. Check import requirements before shipping.
        </p>
      )}
    </section>
  )
}
