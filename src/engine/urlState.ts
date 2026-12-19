import { dataset, DEFAULT_FX_RATE } from '../data/dataset'
import { defaultInputs } from './calculator'
import type { CalculatorInputs, Destination } from './types'

function parseNumber(value: string | null, fallback: number): number {
  if (value == null || value.trim() === '') return fallback
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : fallback
}

export function inputsFromSearch(search: string): CalculatorInputs {
  const defaults = defaultInputs()
  const params = new URLSearchParams(search)
  const categoryParam = params.get('category')
  const knownCategory = dataset.categories.some((item) => item.category === categoryParam)
  const destination = params.get('dest') === 'tobago' ? 'tobago' : 'trinidad'

  return {
    itemValueUsd: Math.max(0, parseNumber(params.get('value'), defaults.itemValueUsd)),
    weightLb: Math.max(0.1, parseNumber(params.get('weight'), defaults.weightLb)),
    category:
      categoryParam === 'custom' || knownCategory
        ? (categoryParam ?? defaults.category)
        : defaults.category,
    customDutyPct: parseNumber(params.get('duty'), defaults.customDutyPct),
    customOptPct: parseNumber(params.get('opt'), defaults.customOptPct),
    customVatPct: parseNumber(params.get('vat'), defaults.customVatPct),
    destination: destination as Destination,
    preAlerted: params.get('prealert') !== '0',
    fxRate: Math.max(0.0001, parseNumber(params.get('fx'), DEFAULT_FX_RATE)),
  }
}

export function searchFromInputs(inputs: CalculatorInputs): string {
  const params = new URLSearchParams()
  params.set('value', String(inputs.itemValueUsd))
  params.set('weight', String(inputs.weightLb))
  params.set('category', inputs.category)
  params.set('dest', inputs.destination)
  params.set('prealert', inputs.preAlerted ? '1' : '0')
  params.set('fx', String(inputs.fxRate))
  if (inputs.category === 'custom') {
    params.set('duty', String(inputs.customDutyPct))
    params.set('opt', String(inputs.customOptPct))
    params.set('vat', String(inputs.customVatPct))
  }
  return params.toString()
}

export function shareUrl(inputs: CalculatorInputs): string {
  const url = new URL(window.location.href)
  url.search = searchFromInputs(inputs)
  url.hash = 'calculator'
  return url.toString()
}
