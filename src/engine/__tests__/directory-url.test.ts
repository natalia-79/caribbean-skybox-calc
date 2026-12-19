import { describe, expect, it } from 'vitest'
import { defaultInputs } from '../calculator'
import { directoryEntries, filterDirectory } from '../directory'
import { inputsFromSearch, searchFromInputs } from '../urlState'

describe('directory and shareable URL state', () => {
  it('lists all 13 couriers and applies directory filters from published fields', () => {
    const entries = directoryEntries()
    expect(entries).toHaveLength(13)
    expect(
      filterDirectory(entries, '', ['all_inclusive']).map((entry) => entry.courier.id),
    ).toEqual(['jetpak'])
    expect(filterDirectory(entries, 'swiftbox', [])).toHaveLength(1)
    expect(
      filterDirectory(entries, '', ['free_trinidad_delivery']).some(
        (entry) => entry.courier.id === 'aeropost',
      ),
    ).toBe(true)
    expect(
      filterDirectory(entries, '', ['tobago']).some((entry) => entry.courier.id === 'first_class'),
    ).toBe(false)
    expect(entries.find((entry) => entry.courier.id === 'first_class')?.tobagoLabel).toBe(
      'Not published',
    )
  })

  it('round-trips calculator inputs through query params', () => {
    const inputs = {
      ...defaultInputs(),
      itemValueUsd: 125.5,
      weightLb: 3.5,
      category: 'custom',
      customDutyPct: 15,
      destination: 'tobago' as const,
      preAlerted: false,
      fxRate: 6.8,
    }
    expect(inputsFromSearch(`?${searchFromInputs(inputs)}`)).toEqual(inputs)
  })
})
