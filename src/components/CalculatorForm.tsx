import { useState } from 'react'
import { CategoryHelper } from './CategoryHelper'
import { dataset, DEFAULT_FX_RATE, PRESET_FX_RATE } from '../data/dataset'
import type { HelperMatch } from '../engine/categoryHelper'
import type { CalculatorInputs } from '../engine/types'
import { shareUrl } from '../engine/urlState'

interface CalculatorFormProps {
  inputs: CalculatorInputs
  valueText: string
  weightText: string
  onValueText: (text: string) => void
  onWeightText: (text: string) => void
  onChange: (next: CalculatorInputs) => void
  onClear: () => void
  onCopyLink: () => void
  copied: boolean
  helperResetKey: number
  screening?: { value: string; onChange: (value: string) => void }
}

export function CalculatorForm({
  inputs,
  valueText,
  weightText,
  onValueText,
  onWeightText,
  onChange,
  onClear,
  onCopyLink,
  copied,
  helperResetKey,
  screening,
}: CalculatorFormProps) {
  const [moreOpen, setMoreOpen] = useState(false)
  const selectedCategory = dataset.categories.find((item) => item.category === inputs.category)
  const isCustom = inputs.category === 'custom'

  function update<K extends keyof CalculatorInputs>(key: K, value: CalculatorInputs[K]) {
    onChange({ ...inputs, [key]: value })
  }

  function applyHelper(match: HelperMatch) {
    screening?.onChange(match.item.slice(0, 200))
    if (match.custom) {
      onChange({
        ...inputs,
        category: 'custom',
        customDutyPct: match.dutyPct,
        customOptPct: match.optPct,
        customVatPct: match.vatPct,
      })
      return
    }
    update('category', match.category)
  }

  const changedOptions =
    (!inputs.preAlerted ? 1 : 0) + (inputs.fxRate !== DEFAULT_FX_RATE ? 1 : 0) + (isCustom ? 1 : 0)

  return (
    <form className="panel form-panel" onSubmit={(event) => event.preventDefault()}>
      <div className="panel-head form-head">
        <div>
          <h2>Your package</h2>
          <p>Enter the basics. Totals update as you type.</p>
        </div>
        <button type="button" className="clear-button" onClick={onClear}>
          <span aria-hidden="true">&#8634;</span> Clear
        </button>
      </div>

      <div className="form-grid form-grid-basics">
        <label>
          Item price (USD)
          <input
            id="item-price"
            type="number"
            min="0"
            step="0.01"
            inputMode="decimal"
            placeholder="e.g. 80"
            value={valueText}
            onChange={(event) => onValueText(event.target.value)}
          />
        </label>

        <label>
          Weight (lbs)
          <input
            id="package-weight"
            type="number"
            min="0"
            step="0.1"
            inputMode="decimal"
            placeholder="e.g. 2"
            value={weightText}
            onChange={(event) => onWeightText(event.target.value)}
          />
        </label>
      </div>

      <div className="weight-chips" role="group" aria-label="Quick weights">
        {[0.5, 1, 2, 5, 10, 20].map((weight) => (
          <button
            key={weight}
            type="button"
            className={weightText !== '' && inputs.weightLb === weight ? 'chip active' : 'chip'}
            onClick={() => onWeightText(String(weight))}
          >
            {weight} lb
          </button>
        ))}
      </div>

      <div className="category-block">
        <div className="category-label-row">
          <label htmlFor="product-category">What are you ordering?</label>
          <CategoryHelper key={helperResetKey} onApply={applyHelper} />
        </div>
        <select
          id="product-category"
          value={inputs.category}
          onChange={(event) => {
            screening?.onChange('')
            update('category', event.target.value)
          }}
        >
          {dataset.categories.map((category) => (
            <option key={category.category} value={category.category}>
              {category.category}
            </option>
          ))}
          <option value="custom">Custom duty / OPT / VAT</option>
        </select>
        {selectedCategory?.note ? <p className="note">{selectedCategory.note}</p> : null}
        {isCustom ? (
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
          <p className="tax-pills" aria-label="Tax rates for this category">
            <span>Duty {selectedCategory?.duty_pct ?? 0}%</span>
            <span>OPT {selectedCategory?.opt_pct ?? 0}%</span>
            <span>VAT {selectedCategory?.vat_pct ?? 0}%</span>
          </p>
        )}
      </div>

      {screening ? (
        <div className="screening-field">
          <label htmlFor="screening-description">Item description (optional)</label>
          <input
            id="screening-description"
            type="text"
            maxLength={200}
            placeholder="e.g. wifi router, vitamins, tomato seeds"
            value={screening.value}
            onChange={(event) => screening.onChange(event.target.value)}
            aria-describedby="screening-description-hint"
          />
          <small id="screening-description-hint" className="hint">
            Used to check for import restrictions and permits.
          </small>
        </div>
      ) : null}

      <fieldset className="dest-field">
        <legend>Island</legend>
        <div className="segmented">
          <button
            type="button"
            aria-pressed={inputs.destination === 'trinidad'}
            className={inputs.destination === 'trinidad' ? 'active' : ''}
            onClick={() => update('destination', 'trinidad')}
          >
            Trinidad
          </button>
          <button
            type="button"
            aria-pressed={inputs.destination === 'tobago'}
            className={inputs.destination === 'tobago' ? 'active' : ''}
            onClick={() => update('destination', 'tobago')}
          >
            Tobago
          </button>
        </div>
      </fieldset>

      <details
        className="more-options"
        open={moreOpen}
        onToggle={(event) => setMoreOpen((event.currentTarget as HTMLDetailsElement).open)}
      >
        <summary>
          More options
          {changedOptions > 0 ? <span className="more-badge">{changedOptions} changed</span> : null}
        </summary>
        <div className="more-body">
          <label className="toggle">
            <input
              type="checkbox"
              checked={inputs.preAlerted}
              onChange={(event) => update('preAlerted', event.target.checked)}
            />
            <span>
              Package is pre-alerted
              <small>aeropost charges USD 2.99 + VAT if pre-alerted, USD 4.99 + VAT if not.</small>
            </span>
          </label>

          <label>
            USD &rarr; TTD exchange rate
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
      </details>

      <div className="form-actions">
        <button type="button" className="primary" onClick={onCopyLink}>
          {copied ? 'Link copied' : 'Copy link'}
        </button>
        <a
          className="ghost"
          href={
            'https://wa.me/?text=' + encodeURIComponent('LandedTT calculation: ' + shareUrl(inputs))
          }
          target="_blank"
          rel="noreferrer"
        >
          Share on WhatsApp
        </a>
      </div>
    </form>
  )
}
