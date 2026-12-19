import { dataset, FX_PAGE_DATE } from '../data/dataset'

export function Footer() {
  return (
    <footer className="site-footer">
      <div className="wrap footer-grid">
        <div>
          <strong>Data transparency</strong>
          <p>
            Central Bank USD selling rate {dataset.fx_rate.usd_selling_rate} TTD, latest date on the
            Central Bank page 18 Dec 2026 ({FX_PAGE_DATE}). Dataset verified 19 Dec 2026.
          </p>
        </div>
        <div>
          <strong>Customs categories</strong>
          <p>
            Duty, OPT, and VAT categories are standard estimates based on published government and
            courier tables. Customs assesses the final amount.
          </p>
        </div>
        <div>
          <strong>Missing fields</strong>
          <p>
            {dataset.disclaimer} eZone stays out of the automatic ranking because its published
            table does not confirm whether the rate is per pound or a total.
          </p>
        </div>
      </div>
    </footer>
  )
}
