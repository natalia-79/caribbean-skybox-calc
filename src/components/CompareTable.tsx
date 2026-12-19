import { dataset } from '../data/dataset'
import { directoryEntries } from '../engine/directory'
import { displayPublished } from '../engine/format'

export function CompareTable() {
  const entries = directoryEntries()

  return (
    <section className="compare wrap" id="compare">
      <div className="section-head">
        <h2>Side-by-side courier table</h2>
        <p>Published fields only. Blank or missing source fields are shown as Not published.</p>
      </div>
      <p className="hint table-hint">
        Swipe sideways to see every column. The courier name stays pinned.
      </p>
      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              <th>Courier</th>
              <th>Rate snapshot</th>
              <th>Fuel</th>
              <th>Insurance</th>
              <th>Membership</th>
              <th>Trinidad delivery</th>
              <th>Tobago</th>
              <th>Transit</th>
              <th>Links</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((entry) => (
              <tr key={entry.courier.id} className={entry.courier.id === 'ezone' ? 'flagged' : ''}>
                <td>
                  <strong>{entry.courier.official_name}</strong>
                  {entry.courier.id === 'ezone' ? (
                    <small>Rate unit unconfirmed — check directly with eZone</small>
                  ) : null}
                </td>
                <td>{entry.rateLabel}</td>
                <td>{displayPublished(entry.courier.extra_fees.fuel_surcharge)}</td>
                <td>{displayPublished(entry.courier.extra_fees.insurance)}</td>
                <td>{entry.membershipLabel}</td>
                <td>{entry.deliveryLabel}</td>
                <td>{entry.tobagoLabel}</td>
                <td>{displayPublished(entry.courier.transit_time)}</td>
                <td>
                  <a href={entry.courier.rates_page_url} target="_blank" rel="noreferrer">
                    Rates
                  </a>
                  {' · '}
                  <a href={entry.courier.signup_url} target="_blank" rel="noreferrer">
                    Sign up
                  </a>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="hint">
        {dataset.couriers.length} couriers from the verified {dataset.last_verified_date} dataset.
      </p>
    </section>
  )
}
