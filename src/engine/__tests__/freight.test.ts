import { describe, expect, it } from 'vitest'
import { calculateFreight } from '../freight'

describe('published freight rules and boundaries', () => {
  it('supports 0.5 lb on couriers that publish a half-pound rate', () => {
    expect(calculateFreight('csf', 0.5).freightUsd).toBe(4.68)
    expect(calculateFreight('aeropost', 0.5).freightUsd).toBe(5.65)
    expect(calculateFreight('web_source', 0.5).freightUsd).toBe(4.49)
  })

  it('rounds Jetpak fractional weights up and matches published examples', () => {
    expect(calculateFreight('jetpak', 0.5).freightUsd).toBe(5)
    expect(calculateFreight('jetpak', 1).freightUsd).toBe(5)
    expect(calculateFreight('jetpak', 1.1).freightUsd).toBe(8.6)
    expect(calculateFreight('jetpak', 2).freightUsd).toBe(8.6)
    expect(calculateFreight('jetpak', 5).freightUsd).toBe(21.5)
    expect(calculateFreight('jetpak', 6).freightUsd).toBe(22.2)
    expect(calculateFreight('jetpak', 10).freightUsd).toBe(37)
  })

  it('uses the CSF table through 5 lb and USD 3.50/lb from 6 lb', () => {
    expect(calculateFreight('csf', 5).freightUsd).toBe(18.69)
    expect(calculateFreight('csf', 6).freightUsd).toBe(21)
  })

  it('rounds Swiftbox up to the next pound at USD 2.49', () => {
    expect(calculateFreight('swiftbox', 1).freightUsd).toBe(2.49)
    expect(calculateFreight('swiftbox', 1.2).freightUsd).toBe(4.98)
  })

  it('uses aeropost table values and the additional-pound rate after 3 lb', () => {
    expect(calculateFreight('aeropost', 3).freightUsd).toBe(13.6)
    expect(calculateFreight('aeropost', 4).freightUsd).toBe(17.1)
    expect(calculateFreight('aeropost', 35).freightUsd).toBe(125.6)
    expect(calculateFreight('aeropost', 36).freightUsd).toBe(128.75)
  })

  it('applies Web Source rounding and the published over-15 / over-99 rules', () => {
    expect(calculateFreight('web_source', 1.2).freightUsd).toBe(8.99)
    expect(calculateFreight('web_source', 15).freightUsd).toBe(48)
    expect(calculateFreight('web_source', 16).freightUsd).toBe(51.12)
    expect(calculateFreight('web_source', 99).freightUsd).toBe(310.08)
    expect(calculateFreight('web_source', 100).freightUsd).toBe(313.08)
  })

  it('changes Tropical Express member rates at the published tier boundaries', () => {
    expect(calculateFreight('tropical_express', 5).freightUsd).toBe(16.25)
    expect(calculateFreight('tropical_express', 6).freightUsd).toBe(17.7)
    expect(calculateFreight('tropical_express', 25).freightUsd).toBe(73.75)
    expect(calculateFreight('tropical_express', 26).freightUsd).toBe(70.2)
  })

  it('changes Blue Sky tier rates at 1, 5, and 25 lb', () => {
    expect(calculateFreight('ship_blue_sky', 1).freightUsd).toBe(3)
    expect(calculateFreight('ship_blue_sky', 2).freightUsd).toBe(5)
    expect(calculateFreight('ship_blue_sky', 5).freightUsd).toBe(12.5)
    expect(calculateFreight('ship_blue_sky', 6).freightUsd).toBe(13.2)
    expect(calculateFreight('ship_blue_sky', 26).freightUsd).toBe(54.6)
  })

  it('uses Islanders table values, rounding, and later per-lb bands', () => {
    expect(calculateFreight('islanders', 0.5).freightUsd).toBe(3.5)
    expect(calculateFreight('islanders', 1.4).freightUsd).toBe(7)
    expect(calculateFreight('islanders', 10).freightUsd).toBe(32)
    expect(calculateFreight('islanders', 11).freightUsd).toBe(34.1)
    expect(calculateFreight('islanders', 51).freightUsd).toBe(153)
  })

  it('uses the Trinebox 1 lb TTD rate and later USD tiers', () => {
    expect(calculateFreight('trinebox', 1).freightTtd).toBe(30)
    expect(calculateFreight('trinebox', 2).freightUsd).toBe(6.76)
    expect(calculateFreight('trinebox', 26).freightUsd).toBe(76.7)
    expect(calculateFreight('trinebox', 51).freightUsd).toBe(142.8)
  })

  it('uses First Class table values and USD 4 per additional pound after 16 lb', () => {
    expect(calculateFreight('first_class', 16).freightUsd).toBe(64)
    expect(calculateFreight('first_class', 17).freightUsd).toBe(68)
  })

  it('changes Jet Box rates after 50 lb', () => {
    expect(calculateFreight('jet_box', 50).freightUsd).toBe(130)
    expect(calculateFreight('jet_box', 51).freightUsd).toBe(122.4)
  })

  it('keeps eZone uncalculable because the rate unit is unconfirmed', () => {
    const freight = calculateFreight('ezone', 3)
    expect(freight.calculable).toBe(false)
    expect(freight.reason).toBe('Rate unit unconfirmed — check directly with eZone')
  })
})
