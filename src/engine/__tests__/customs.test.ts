import { describe, expect, it } from 'vitest'
import { dataset } from '../../data/dataset'
import { calculateCustomsTaxes } from '../customs'
import { compare, quoteById } from './helpers'

describe('T&T customs formula', () => {
  it('matches the official clothing worked example', () => {
    const example = dataset.tax_rules.worked_examples_official[0]
    expect(example).toBeDefined()
    const result = calculateCustomsTaxes(example!.cif_usd, example!.fx, example!.duty_pct, 7, 12.5)
    expect(result.cifTtd).toBe(example!.cif_ttd)
    expect(result.dutyTtd).toBe(example!.duty_ttd)
    expect(result.optTtd).toBe(example!.opt_ttd)
    expect(result.vatTtd).toBe(example!.vat_ttd)
    expect(result.totalTaxTtd).toBe(example!.total_ttd)
  })

  it('matches the official laptop worked example tax math', () => {
    const example = dataset.tax_rules.worked_examples_official[1]
    expect(example).toBeDefined()
    const result = calculateCustomsTaxes(example!.cif_usd, example!.fx, example!.duty_pct, 7, 12.5)
    expect(result.cifTtd).toBe(example!.cif_ttd)
    expect(result.dutyTtd).toBe(example!.duty_ttd)
    expect(result.optTtd).toBe(example!.opt_ttd)
    expect(result.vatTtd).toBe(example!.vat_ttd)
    expect(result.totalTaxTtd).toBe(example!.total_ttd)
  })

  it('applies Duty = CIF × duty, OPT = CIF × 7%, VAT = (CIF + Duty + OPT) × 12.5%', () => {
    const result = calculateCustomsTaxes(100, 6.7716, 20, 7, 12.5)
    expect(result.cifTtd).toBe(677.16)
    expect(result.dutyTtd).toBe(135.43)
    expect(result.optTtd).toBe(47.4)
    expect(result.vatTtd).toBe(107.5)
    expect(result.totalTaxTtd).toBe(290.33)
  })

  it('returns zero tax when a category is published as 0/0/0', () => {
    const result = compare({ category: 'Phones / tablets' })
    expect(result.dutyPct).toBe(0)
    expect(result.optPct).toBe(0)
    expect(result.vatPct).toBe(0)
    expect(result.ranked[0]?.customs?.totalTaxTtd).toBe(0)
  })

  it('uses custom duty, OPT, and VAT percentages', () => {
    const result = compare({
      category: 'custom',
      customDutyPct: 10,
      customOptPct: 5,
      customVatPct: 15,
    })
    const quote = quoteById(result, 'swiftbox')
    expect(quote.customs?.dutyPct).toBe(10)
    expect(quote.customs?.optPct).toBe(5)
    expect(quote.customs?.vatPct).toBe(15)
    expect(quote.customs!.dutyTtd).toBeCloseTo(quote.customs!.cifTtd * 0.1, 2)
  })

  it('builds CIF from item + insurance + freight, including published fuel', () => {
    const quote = quoteById(compare({ itemValueUsd: 80, weightLb: 2 }), 'swiftbox')
    expect(quote.customs?.cifUsd).toBe(87.98)
  })
})
