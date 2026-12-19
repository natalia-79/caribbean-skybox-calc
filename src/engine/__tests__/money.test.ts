import { describe, expect, it } from 'vitest'
import { ceilHalfLb, ceilWholeLb, perHundredOrPart, round2, ttdToUsd, usdToTtd } from '../money'

describe('money helpers', () => {
  it('rounds currency to two decimal places', () => {
    expect(round2(1.006)).toBe(1.01)
    expect(usdToTtd(10, 6.7716)).toBe(67.72)
    expect(ttdToUsd(67.72, 6.7716)).toBe(10)
  })

  it('rounds published courier weights', () => {
    expect(ceilWholeLb(1.2)).toBe(2)
    expect(ceilHalfLb(1.1)).toBe(1.5)
  })

  it('charges insurance per USD 100 or part', () => {
    expect(perHundredOrPart(250, 1)).toBe(3)
    expect(perHundredOrPart(100, 1)).toBe(1)
  })
})
