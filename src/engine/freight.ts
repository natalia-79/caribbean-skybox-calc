import { dataset } from '../data/dataset'
import { ceilHalfLb, ceilWholeLb, round2 } from './money'
import type { CourierRecord, EzoneRateRow } from './types'

export interface FreightResult {
  freightUsd: number | null
  freightTtd: number | null
  billedWeightLb: number | null
  calculable: boolean
  reason?: string
  notes: string[]
}

function courierById(id: string): CourierRecord {
  const courier = dataset.couriers.find((item) => item.id === id)
  if (!courier) {
    throw new Error(`Unknown courier ${id}`)
  }
  return courier
}

function lookupTotal(table: Record<string, number>, weightKey: string): number | undefined {
  return table[weightKey]
}

function jetpakFreight(weightLb: number): FreightResult {
  const courier = courierById('jetpak')
  const billed = Math.max(1, ceilWholeLb(weightLb))
  const tiers = courier.rate_structure.tiers ?? []
  const rate =
    billed === 1
      ? (tiers[0]?.rate_usd_per_lb ?? 0)
      : billed <= 5
        ? (tiers[1]?.rate_usd_per_lb ?? 0)
        : (tiers[2]?.rate_usd_per_lb ?? 0)

  return {
    freightUsd: round2(billed * rate),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes: [
      courier.rate_structure.rounding ?? '',
      billed !== weightLb ? `Entered ${weightLb} lb billed as ${billed} lb.` : '',
    ].filter(Boolean),
  }
}

function csfFreight(weightLb: number): FreightResult {
  const courier = courierById('csf')
  const table = courier.rate_structure.table_usd_total ?? {}
  const notes: string[] = []

  if (weightLb <= 5) {
    const billed = Math.max(0.5, ceilHalfLb(weightLb))
    const key = billed.toFixed(1)
    const total = lookupTotal(table, key)
    if (total == null) {
      return {
        freightUsd: null,
        freightTtd: null,
        billedWeightLb: billed,
        calculable: false,
        reason: `CSF table has no published total for ${key} lb.`,
        notes,
      }
    }
    if (billed !== weightLb) {
      notes.push(
        `CSF publishes 0.5 lb table steps through 5 lb; ${weightLb} lb uses the ${key} lb published total.`,
      )
    }
    return {
      freightUsd: total,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: true,
      notes,
    }
  }

  const perLb = courier.rate_structure.per_lb_from_6lb ?? 0
  notes.push(courier.rate_structure.note ?? '6.0 lbs and over charged per lb.')
  notes.push(
    'CSF does not publish a rounding rule for weights of 6 lb and over; freight uses the entered weight.',
  )
  return {
    freightUsd: round2(weightLb * perLb),
    freightTtd: null,
    billedWeightLb: weightLb,
    calculable: true,
    notes,
  }
}

function swiftboxFreight(weightLb: number): FreightResult {
  const courier = courierById('swiftbox')
  const billed = Math.max(1, ceilWholeLb(weightLb))
  const rate = courier.rate_structure.rate_usd_per_lb ?? 0
  return {
    freightUsd: round2(billed * rate),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes: [
      courier.rate_structure.rounding ?? '',
      billed !== weightLb ? `Entered ${weightLb} lb billed as ${billed} lb.` : '',
    ].filter(Boolean),
  }
}

function aeropostFreight(weightLb: number): FreightResult {
  const courier = courierById('aeropost')
  const table = courier.rate_structure.table_usd_total ?? {}
  const additional = courier.rate_structure.each_additional_lb_usd ?? 0
  const over35 = courier.rate_structure.over_35lb_usd_per_lb ?? 0
  const notes: string[] = []

  if (weightLb <= 0.5) {
    return {
      freightUsd: table['0.5'] ?? null,
      freightTtd: null,
      billedWeightLb: 0.5,
      calculable: table['0.5'] != null,
      notes:
        weightLb < 0.5
          ? ['aeropost publishes a 0.5 lb rate; lighter weights use that published 0.5 lb total.']
          : [],
    }
  }

  const billed = Math.max(1, ceilWholeLb(weightLb))
  if (billed !== weightLb) {
    notes.push(
      `aeropost table is published at whole-pound steps after 0.5 lb; ${weightLb} lb uses the ${billed} lb calculation.`,
    )
  }

  if (billed <= 3) {
    const total = lookupTotal(table, String(billed))
    return {
      freightUsd: total ?? null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: total != null,
      reason: total == null ? `aeropost has no published total for ${billed} lb.` : undefined,
      notes,
    }
  }

  const threeLb = table['3'] ?? 0
  if (billed <= 35) {
    return {
      freightUsd: round2(threeLb + (billed - 3) * additional),
      freightTtd: null,
      billedWeightLb: billed,
      calculable: true,
      notes,
    }
  }

  const thirtyFive = threeLb + 32 * additional
  notes.push(
    'aeropost lists USD 3.15 per lb over 35 lb without stating whether that rate replaces the whole shipment. This calculator applies USD 3.15 only to pounds above 35, after the published additional-lb rate through 35 lb.',
  )
  return {
    freightUsd: round2(thirtyFive + (billed - 35) * over35),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes,
  }
}

function webSourceFreight(weightLb: number): FreightResult {
  const courier = courierById('web_source')
  const table = courier.rate_structure.table_usd_total ?? {}
  const notes: string[] = [courier.rate_structure.rounding ?? '']

  if (weightLb <= 0.5) {
    return {
      freightUsd: table['0.5'] ?? null,
      freightTtd: null,
      billedWeightLb: 0.5,
      calculable: table['0.5'] != null,
      notes: notes.filter(Boolean),
    }
  }

  const billed = Math.max(1, ceilWholeLb(weightLb))
  if (billed !== weightLb) notes.push(`Entered ${weightLb} lb billed as ${billed} lb.`)

  if (billed <= 15) {
    const total = lookupTotal(table, String(billed))
    return {
      freightUsd: total ?? null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: total != null,
      reason: total == null ? `Web Source has no published total for ${billed} lb.` : undefined,
      notes: notes.filter(Boolean),
    }
  }

  const fifteen = table['15'] ?? 0
  if (billed <= 99) {
    notes.push(courier.rate_structure.above_15lb ?? '')
    return {
      freightUsd: round2(fifteen + (billed - 15) * 3.12),
      freightTtd: null,
      billedWeightLb: billed,
      calculable: true,
      notes: notes.filter(Boolean),
    }
  }

  const ninetyNine = fifteen + (99 - 15) * 3.12
  notes.push(courier.rate_structure.above_99lb ?? '')
  return {
    freightUsd: round2(ninetyNine + (billed - 99) * 3),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes: notes.filter(Boolean),
  }
}

function tropicalFreight(weightLb: number): FreightResult {
  const courier = courierById('tropical_express')
  let rate = 2.7
  if (weightLb <= 5) rate = 3.25
  else if (weightLb <= 25) rate = 2.95

  return {
    freightUsd: round2(weightLb * rate),
    freightTtd: null,
    billedWeightLb: weightLb,
    calculable: true,
    notes: [
      courier.rate_structure.note ?? 'SkyBox air freight, member rates',
      'Tropical Express does not publish a rounding rule; freight uses the entered weight.',
      'Member rates require annual membership of TTD 150.00, which is not added to this package total.',
    ],
  }
}

function blueSkyFreight(weightLb: number): FreightResult {
  const courier = courierById('ship_blue_sky')
  let rate = 2.1
  if (weightLb <= 1) rate = 3
  else if (weightLb <= 5) rate = 2.5
  else if (weightLb <= 25) rate = 2.2

  return {
    freightUsd: round2(weightLb * rate),
    freightTtd: null,
    billedWeightLb: weightLb,
    calculable: true,
    notes: [
      courier.rate_structure.unit_note ?? '',
      'Listed tier prices are treated as USD per lb because a 1 lb shipment at US$3.00 cannot be reconciled with a 2–5 lb total of US$2.50.',
      'Blue Sky does not publish a rounding rule; freight uses the entered weight.',
    ].filter(Boolean),
  }
}

function islandersFreight(weightLb: number): FreightResult {
  const courier = courierById('islanders')
  const table = courier.rate_structure.table_usd_total ?? {}
  const billed = Math.max(1, ceilWholeLb(weightLb))
  const notes = [
    courier.rate_structure.rounding ?? '',
    billed !== weightLb ? `Entered ${weightLb} lb billed as ${billed} lb.` : '',
  ].filter(Boolean)

  if (billed <= 10) {
    const total = lookupTotal(table, String(billed))
    return {
      freightUsd: total ?? null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: total != null,
      reason: total == null ? `Islanders has no published total for ${billed} lb.` : undefined,
      notes,
    }
  }

  if (billed <= 50) {
    notes.push('11–50 lb uses the published USD 3.10 per lb rate on billed weight.')
    return {
      freightUsd: round2(billed * (courier.rate_structure.per_lb_11_to_50 ?? 0)),
      freightTtd: null,
      billedWeightLb: billed,
      calculable: true,
      notes,
    }
  }

  notes.push('51 lb and over uses the published USD 3.00 per lb rate on billed weight.')
  return {
    freightUsd: round2(billed * (courier.rate_structure.per_lb_51_plus ?? 0)),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes,
  }
}

function trineboxFreight(weightLb: number): FreightResult {
  const courier = courierById('trinebox')
  const notes = [
    courier.rate_structure.volumetric_weight ?? '',
    'This calculator uses actual entered weight because package dimensions were not collected.',
  ].filter(Boolean)

  if (weightLb <= 1) {
    notes.push(
      'Trinebox publishes the 1 lb rate as TTD 30.00. Weights at or under 1 lb use that published 1 lb charge.',
    )
    return {
      freightUsd: null,
      freightTtd: 30,
      billedWeightLb: 1,
      calculable: true,
      notes,
    }
  }

  let rate = 2.8
  if (weightLb <= 25) rate = 3.38
  else if (weightLb <= 50) rate = 2.95

  notes.push(
    'Trinebox does not publish a rounding rule for weights above 1 lb; freight uses the entered weight.',
  )
  return {
    freightUsd: round2(weightLb * rate),
    freightTtd: null,
    billedWeightLb: weightLb,
    calculable: true,
    notes,
  }
}

function dexpressFreight(weightLb: number): FreightResult {
  const courier = courierById('dexpress')
  const table = (courier.rate_structure.table ?? {}) as Record<string, number>
  const billed = Math.max(1, ceilWholeLb(weightLb))
  const notes = [
    'DExpress shows rates as $ without an explicit USD label.',
    'DExpress does not publish a rounding rule; fractional weights are billed at the next whole pound to use the published table.',
    billed !== weightLb ? `Entered ${weightLb} lb billed as ${billed} lb.` : '',
  ].filter(Boolean)

  if (billed > 99) {
    return {
      freightUsd: null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: false,
      reason: 'DExpress publishes rates only through 99 lb.',
      notes,
    }
  }

  if (billed <= 15) {
    const total = lookupTotal(table, String(billed))
    return {
      freightUsd: total ?? null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: total != null,
      reason: total == null ? `DExpress has no published total for ${billed} lb.` : undefined,
      notes,
    }
  }

  notes.push('16–99 lb uses the published USD 3.12 per lb rate on billed weight.')
  return {
    freightUsd: round2(billed * (courier.rate_structure.per_lb_16_to_99 ?? 0)),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes,
  }
}

function firstClassFreight(weightLb: number): FreightResult {
  const courier = courierById('first_class')
  const table = courier.rate_structure.table_usd_total ?? {}
  const billed = Math.max(1, ceilWholeLb(weightLb))
  const notes = [
    'First Class does not publish a rounding rule; fractional weights are billed at the next whole pound to use the published table.',
    billed !== weightLb ? `Entered ${weightLb} lb billed as ${billed} lb.` : '',
  ].filter(Boolean)

  if (billed <= 16) {
    const total = lookupTotal(table, String(billed))
    return {
      freightUsd: total ?? null,
      freightTtd: null,
      billedWeightLb: billed,
      calculable: total != null,
      reason: total == null ? `First Class has no published total for ${billed} lb.` : undefined,
      notes,
    }
  }

  const sixteen = table['16'] ?? 0
  const additional = courier.rate_structure.each_additional_lb_usd ?? 0
  return {
    freightUsd: round2(sixteen + (billed - 16) * additional),
    freightTtd: null,
    billedWeightLb: billed,
    calculable: true,
    notes,
  }
}

function jetBoxFreight(weightLb: number): FreightResult {
  const courier = courierById('jet_box')
  const rate = weightLb <= 50 ? 2.6 : 2.4
  return {
    freightUsd: round2(weightLb * rate),
    freightTtd: null,
    billedWeightLb: weightLb,
    calculable: true,
    notes: [
      courier.rate_structure.volumetric_weight ?? '',
      'Jet Box does not publish a rounding rule; freight uses the entered weight.',
    ].filter(Boolean),
  }
}

function ezoneFreight(): FreightResult {
  const courier = courierById('ezone')
  return {
    freightUsd: null,
    freightTtd: null,
    billedWeightLb: null,
    calculable: false,
    reason: 'Rate unit unconfirmed — check directly with eZone',
    notes: [courier.rate_structure.unit_note ?? ''],
  }
}

export function calculateFreight(courierId: string, weightLb: number): FreightResult {
  switch (courierId) {
    case 'jetpak':
      return jetpakFreight(weightLb)
    case 'csf':
      return csfFreight(weightLb)
    case 'swiftbox':
      return swiftboxFreight(weightLb)
    case 'aeropost':
      return aeropostFreight(weightLb)
    case 'web_source':
      return webSourceFreight(weightLb)
    case 'tropical_express':
      return tropicalFreight(weightLb)
    case 'ezone':
      return ezoneFreight()
    case 'ship_blue_sky':
      return blueSkyFreight(weightLb)
    case 'islanders':
      return islandersFreight(weightLb)
    case 'trinebox':
      return trineboxFreight(weightLb)
    case 'dexpress':
      return dexpressFreight(weightLb)
    case 'first_class':
      return firstClassFreight(weightLb)
    case 'jet_box':
      return jetBoxFreight(weightLb)
    default:
      return {
        freightUsd: null,
        freightTtd: null,
        billedWeightLb: null,
        calculable: false,
        reason: 'No calculator rule is defined for this courier.',
        notes: [],
      }
  }
}

export function ezonePublishedTable(): EzoneRateRow[] {
  const table = courierById('ezone').rate_structure.table
  return Array.isArray(table) ? table : []
}
