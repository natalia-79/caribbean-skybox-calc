import { describe, expect, it } from 'vitest'
import { compare, lineAmountTtd, lineAmountUsd, quoteById } from './helpers'

describe('courier fee rules', () => {
  it('applies published Tobago surcharges and marks unpublished Tobago fees incomplete', () => {
    const trinidad = compare({ destination: 'trinidad' })
    const tobago = compare({ destination: 'tobago' })

    expect(lineAmountUsd(quoteById(tobago, 'csf'), 'tobago')).toBe(2)
    expect(lineAmountTtd(quoteById(tobago, 'swiftbox'), 'tobago')).toBe(30)
    expect(lineAmountUsd(quoteById(tobago, 'ship_blue_sky'), 'tobago')).toBe(2)

    expect(quoteById(tobago, 'csf').grandTotalTtd!).toBeGreaterThan(
      quoteById(trinidad, 'csf').grandTotalTtd!,
    )
    expect(quoteById(tobago, 'swiftbox').grandTotalTtd!).toBeGreaterThan(
      quoteById(trinidad, 'swiftbox').grandTotalTtd!,
    )

    expect(quoteById(tobago, 'jetpak').incomplete).toBe(true)
    expect(quoteById(tobago, 'web_source').incomplete).toBe(true)
    expect(quoteById(tobago, 'dexpress').lines.find((line) => line.key === 'tobago')?.status).toBe(
      'not_published',
    )
  })

  it('marks Swiftbox Tobago incomplete above the published 50 lb fee band', () => {
    const quote = quoteById(compare({ destination: 'tobago', weightLb: 51 }), 'swiftbox')
    expect(quote.incomplete).toBe(true)
    expect(quote.incompleteReasons.join(' ')).toContain('over 50 lb')
  })

  it('uses the cheaper aeropost pre-alert service charge', () => {
    const prealerted = quoteById(compare({ preAlerted: true }), 'aeropost')
    const walkIn = quoteById(compare({ preAlerted: false }), 'aeropost')
    expect(lineAmountUsd(prealerted, 'handling')).toBe(3.36)
    expect(lineAmountUsd(walkIn, 'handling')).toBe(5.61)
    expect(walkIn.grandTotalTtd!).toBeGreaterThan(prealerted.grandTotalTtd!)
  })

  it('omits Tropical Express brokerage because the calculation base is unpublished', () => {
    const quote = quoteById(compare(), 'tropical_express')
    expect(quote.incomplete).toBe(true)
    expect(quote.lines.find((line) => line.key === 'brokerage')?.status).toBe(
      'excluded_unconfirmed',
    )
  })

  it('shows unpublished fees as Not published instead of inventing amounts', () => {
    const jetpak = quoteById(compare(), 'jetpak')
    expect(jetpak.lines.find((line) => line.key === 'fuel')?.status).toBe('not_published')
    expect(jetpak.lines.find((line) => line.key === 'insurance')?.status).toBe('not_published')
  })
})

describe('ranking and eZone exclusion', () => {
  it('ranks complete published totals first and leaves eZone unranked', () => {
    const result = compare()
    expect(result.ranked).toHaveLength(12)
    expect(result.unranked).toHaveLength(1)
    expect(result.unranked[0]?.courierId).toBe('ezone')
    expect(result.unranked[0]?.exclusionReason).toContain('Rate unit unconfirmed')
    expect(result.ranked.some((quote) => quote.courierId === 'ezone')).toBe(false)

    const complete = result.ranked.filter((quote) => !quote.incomplete)
    const incomplete = result.ranked.filter((quote) => quote.incomplete)
    expect(complete.length).toBeGreaterThan(0)
    expect(result.ranked[0]?.incomplete).toBe(false)
    expect(result.ranked.slice(0, complete.length).every((quote) => !quote.incomplete)).toBe(true)

    for (const group of [complete, incomplete]) {
      for (let i = 1; i < group.length; i += 1) {
        expect(group[i]!.grandTotalTtd!).toBeGreaterThanOrEqual(group[i - 1]!.grandTotalTtd!)
      }
    }
  })

  it('re-ranks when destination changes to Tobago', () => {
    const tobago = compare({
      destination: 'tobago',
      itemValueUsd: 150,
      weightLb: 5,
      category: 'Phones / tablets',
    })
    const completeIds = tobago.ranked
      .filter((quote) => !quote.incomplete)
      .map((quote) => quote.courierId)
    expect(completeIds).toEqual(expect.arrayContaining(['csf', 'swiftbox', 'ship_blue_sky']))
    expect(tobago.ranked.filter((quote) => quote.incomplete).length).toBeGreaterThan(0)
  })
})
