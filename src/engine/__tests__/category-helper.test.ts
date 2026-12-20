import { describe, expect, it } from 'vitest'
import { dataset } from '../../data/dataset'
import { compareCouriers, defaultInputs } from '../calculator'
import {
  EXERCISE_CATEGORY,
  EXERCISE_WAIVED_CATEGORY,
  findCategoryMatches,
  HELPER_ENTRIES,
  HELPER_EXAMPLES,
} from '../categoryHelper'
import { inputsFromSearch } from '../urlState'
import { quoteById } from './helpers'

describe('exercise equipment categories', () => {
  it('adds exercise equipment as first-class categories with published rates', () => {
    const other = dataset.categories.find((item) => item.category === EXERCISE_CATEGORY)
    const waived = dataset.categories.find((item) => item.category === EXERCISE_WAIVED_CATEGORY)
    expect(dataset.categories).toHaveLength(14)
    expect(other).toMatchObject({ duty_pct: 20, opt_pct: 7, vat_pct: 12.5 })
    expect(waived).toMatchObject({ duty_pct: 0, opt_pct: 0, vat_pct: 0 })
  })

  it('calculates exercise equipment quotes with 20% duty, 7% OPT and 12.5% VAT', () => {
    const exercise = compareCouriers({ ...defaultInputs(), category: EXERCISE_CATEGORY })
    const clothing = compareCouriers({ ...defaultInputs(), category: 'Clothing / apparel' })
    expect(exercise.dutyPct).toBe(20)
    expect(exercise.optPct).toBe(7)
    expect(exercise.vatPct).toBe(12.5)
    const a = quoteById(exercise, 'jetpak')
    const b = quoteById(clothing, 'jetpak')
    expect(a.customs?.dutyTtd).toBe(b.customs?.dutyTtd)
    expect(a.grandTotalTtd).toBe(b.grandTotalTtd)
  })

  it('calculates waived exercise equipment with no duty, OPT or VAT', () => {
    const result = compareCouriers({ ...defaultInputs(), category: EXERCISE_WAIVED_CATEGORY })
    expect(result.dutyPct).toBe(0)
    expect(result.optPct).toBe(0)
    expect(result.vatPct).toBe(0)
    expect(quoteById(result, 'jetpak').customs?.totalTaxTtd).toBe(0)
  })

  it('restores exercise categories from a shared link', () => {
    expect(inputsFromSearch('?category=Exercise%20%26%20fitness%20equipment').category).toBe(
      EXERCISE_CATEGORY,
    )
  })
})

describe('category helper', () => {
  it.each([
    ['dumbbells', EXERCISE_WAIVED_CATEGORY],
    ['kettlebell', EXERCISE_WAIVED_CATEGORY],
    ['treadmill', EXERCISE_CATEGORY],
    ['yoga mat', EXERCISE_CATEGORY],
    ['resistance bands', EXERCISE_CATEGORY],
    ['weight bench', EXERCISE_CATEGORY],
    ['sneakers', 'Footwear / shoes'],
    ['laptop', 'Laptops / computers'],
    ['headphones', 'Electronics / accessories'],
    ['skincare', 'Cosmetics / skincare'],
    ['books', 'Books'],
    ['supplements', 'Supplements / vitamins'],
    ['car parts', 'Auto parts'],
  ])('maps "%s" to %s', (query, category) => {
    const [best] = findCategoryMatches(query)
    expect(best?.category).toBe(category)
    expect(best?.why.length).toBeGreaterThan(10)
  })

  it('uses the published stroller rate through custom rates', () => {
    const [best] = findCategoryMatches('stroller')
    expect(best).toMatchObject({ custom: true, dutyPct: 0, optPct: 7, vatPct: 12.5 })
  })

  it('returns nothing for empty or unknown searches', () => {
    expect(findCategoryMatches('')).toEqual([])
    expect(findCategoryMatches('zzqxv')).toEqual([])
  })

  it('only references categories that exist in the dataset', () => {
    const names = new Set(dataset.categories.map((item) => item.category))
    for (const entry of HELPER_ENTRIES) expect(names.has(entry.category)).toBe(true)
    for (const example of HELPER_EXAMPLES)
      expect(findCategoryMatches(example).length).toBeGreaterThan(0)
  })
})
