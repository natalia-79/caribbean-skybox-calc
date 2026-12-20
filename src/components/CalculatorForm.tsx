import { dataset, DEFAULT_FX_RATE, PRESET_FX_RATE } from '../data/dataset'
import type { CalculatorInputs } from '../engine/types'
import { shareUrl } from '../engine/urlState'

interface CalculatorFormProps {
  inputs: CalculatorInputs
  onChange: (next: CalculatorInputs) => void
  onCopyLink: () => void
  copied: boolean
}

export function CalculatorForm({ inputs, onChange, onCopyLink, copied }: CalculatorFormProps) {
  const selectedCategory = dataset.categories.find((item) => item.category === inputs.category)

  function update<K extends keyof CalculatorInputs>(key: K, value: CalculatorInputs[K]) {
    onChange({ ...inputs, [key]: value })
  }

  return (
    <form className="panel form-panel" onSubmit={(event) => event.preventDefault()}>
      <div className="panel-head">
        <h2>Your package</h2>
        <p>Estimates update instantly from the verified courier and customs tables.</p>
      </div>

      <div className="form-grid">
        <label>
          Item value (USD)
          <input
            type="number"
            min="0"
            step="0.01"
            inputMode="decimal"
            value={inputs.itemValueUsd}
            onChange={(event) => update('itemValueUsd', Number(event.target.value))}
          />
        </label>

        <label>
          Package weight (lb)
          <input
            type="number"
            min="0.5"
            step="0.1"
            inputMode="decimal"
            value={inputs.weightLb}
            onChange={(event) => update('weightLb', Number(event.target.value))}
          />
          <span className="hint">
            Supports 0.5 lb and 1–50+ lb. Published rounding rules are applied where the courier
            lists them.
          </span>
        </label>
      </div>

      <div className="weight-chips" role="group" aria-label="Quick weights">
        {[0.5, 1, 2, 5, 10, 20].map((weight) => (
          <button
            key={weight}
            type="button"
            className={inputs.weightLb === weight ? 'chip active' : 'chip'}
            onClick={() => update('weightLb', weight)}
          >
            {weight} lb
          </button>
        ))}
      </div>

      <div className="form-grid form-grid-category">
        <label>
          Product category
          <select
            value={inputs.category}
            onChange={(event) => update('category', event.target.value)}
          >
            {dataset.categories.map((category) => (
              <option key={category.category} value={category.category}>
                {category.category}
              </option>
            ))}
            <option value="custom">Custom duty / OPT / VAT</option>
          </select>
        </label>

        {selectedCategory?.note ? <p className="note">{selectedCategory.note}</p> : null}

        {inputs.category === 'custom' ? (
          <div className="triple">
            <label>
              Duty %
              <input
                type="number"
                min="0"
                step="0.1"
                value={inputs.customDutyPct}
                onChange={(event) => update('customDutyPct', Number(event.target.value))}
              />
            </label>
            <label>
              OPT %
              <input
                type="number"
                min="0"
                step="0.1"
                value={inputs.customOptPct}
                onChange={(event) => update('customOptPct', Number(event.target.value))}
              />
            </label>
            <label>
              VAT %
              <input
                type="number"
                min="0"
                step="0.1"
                value={inputs.customVatPct}
                onChange={(event) => update('customVatPct', Number(event.target.value))}
              />
            </label>
          </div>
        ) : (
          <p className="tax-pills">
            <span>Duty {selectedCategory?.duty_pct ?? 0}%</span>
            <span>OPT {selectedCategory?.opt_pct ?? 0}%</span>
            <span>VAT {selectedCategory?.vat_pct ?? 0}%</span>
          </p>
        )}
      </div>

      <div className="form-grid">
        <fieldset className="dest-field">
          <legend>Destination</legend>
          <div className="segmented">
            <button
              type="button"
              className={inputs.destination === 'trinidad' ? 'active' : ''}
              onClick={() => update('destination', 'trinidad')}
            >
              Trinidad
            </button>
            <button
              type="button"
              className={inputs.destination === 'tobago' ? 'active' : ''}
              onClick={() => update('destination', 'tobago')}
            >
              Tobago
            </button>
          </div>
        </fieldset>

        <label className="toggle">
          <input
            type="checkbox"
            checked={inputs.preAlerted}
            onChange={(event) => update('preAlerted', event.target.checked)}
          />
          <span>
            Package is pre-alerted
            <small>
              Used for aeropost’s published service charge: USD 2.99 + VAT if pre-alerted, USD 4.99
              + VAT if not.
            </small>
          </span>
        </label>
      </div>

      <div className="form-grid form-grid-fx">
        <label>
          USD → TTD exchange rate
          <input
            type="number"
            min="0.0001"
            step="0.0001"
            inputMode="decimal"
            value={inputs.fxRate}
            onChange={(event) => update('fxRate', Number(event.target.value))}
          />
        </label>
        <div className="weight-chips fx-chips">
          <button
            type="button"
            className={inputs.fxRate === DEFAULT_FX_RATE ? 'chip active' : 'chip'}
            onClick={() => update('fxRate', DEFAULT_FX_RATE)}
          >
            Central Bank {DEFAULT_FX_RATE}
          </button>
          <button
            type="button"
            className={inputs.fxRate === PRESET_FX_RATE ? 'chip active' : 'chip'}
            onClick={() => update('fxRate', PRESET_FX_RATE)}
          >
            Courier preset 6.80
          </button>
        </div>
      </div>

      <div className="form-actions">
        <button type="button" className="primary" onClick={onCopyLink}>
          {copied ? 'Link copied' : 'Copy link'}
        </button>
        <a
          className="ghost"
          href={`https://wa.me/?text=${encodeURIComponent(`LandedTT calculation: ${shareUrl(inputs)}`)}`}
          target="_blank"
          rel="noreferrer"
        >
          Share on WhatsApp
        </a>
      </div>
    </form>
  )
}
