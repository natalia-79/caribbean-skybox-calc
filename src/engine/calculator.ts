import { dataset, VAT_RATE_PCT } from '../data/dataset'
import { calculateCustomsTaxes } from './customs'
import { calculateFreight } from './freight'
import { perHundredOrPart, round2, ttdToUsd, usdToTtd } from './money'
import type {
  CalculatorInputs,
  ComparisonResult,
  CourierQuote,
  CourierRecord,
  LineItem,
} from './types'

function line(
  key: string,
  label: string,
  amountUsd: number | null,
  amountTtd: number | null,
  status: LineItem['status'],
  note?: string,
): LineItem {
  return { key, label, amountUsd, amountTtd, status, note }
}

function unpublished(key: string, label: string): LineItem {
  return line(key, label, null, null, 'not_published', 'Not published')
}

function usdLine(key: string, label: string, usd: number, fx: number, note?: string): LineItem {
  return line(key, label, round2(usd), usdToTtd(usd, fx), 'calculated', note)
}

function ttdLine(key: string, label: string, ttd: number, fx: number, note?: string): LineItem {
  return line(key, label, ttdToUsd(ttd, fx), round2(ttd), 'calculated', note)
}

function resolveTaxRates(inputs: CalculatorInputs): {
  dutyPct: number
  optPct: number
  vatPct: number
} {
  if (inputs.category === 'custom') {
    return {
      dutyPct: inputs.customDutyPct,
      optPct: inputs.customOptPct,
      vatPct: inputs.customVatPct,
    }
  }
  const category = dataset.categories.find((item) => item.category === inputs.category)
  if (!category) {
    return {
      dutyPct: inputs.customDutyPct,
      optPct: inputs.customOptPct,
      vatPct: inputs.customVatPct,
    }
  }
  return {
    dutyPct: category.duty_pct,
    optPct: category.opt_pct,
    vatPct: category.vat_pct,
  }
}

function freightUsdOf(freightUsd: number | null, freightTtd: number | null, fx: number): number {
  if (freightUsd != null) return freightUsd
  if (freightTtd != null) return ttdToUsd(freightTtd, fx)
  return 0
}

function quoteCourier(courier: CourierRecord, inputs: CalculatorInputs): CourierQuote {
  const fx = inputs.fxRate
  const freight = calculateFreight(courier.id, inputs.weightLb)
  const notes = [...freight.notes]
  const incompleteReasons: string[] = []
  const badges: string[] = []
  const lines: LineItem[] = [usdLine('item', 'Item cost', inputs.itemValueUsd, fx)]

  if (courier.id === 'ezone') {
    return {
      courierId: courier.id,
      officialName: courier.official_name,
      calculable: false,
      ranked: false,
      rank: null,
      exclusionReason: 'Rate unit unconfirmed — check directly with eZone',
      billedWeightLb: null,
      lines,
      customs: null,
      courierChargesUsd: 0,
      courierChargesTtd: 0,
      grandTotalUsd: null,
      grandTotalTtd: null,
      incomplete: true,
      incompleteReasons: ['Rate unit unconfirmed — check directly with eZone'],
      notes: freight.notes,
      badges: ['Rate unit unconfirmed'],
    }
  }

  if (!freight.calculable) {
    return {
      courierId: courier.id,
      officialName: courier.official_name,
      calculable: false,
      ranked: false,
      rank: null,
      exclusionReason: freight.reason,
      billedWeightLb: freight.billedWeightLb,
      lines,
      customs: null,
      courierChargesUsd: 0,
      courierChargesTtd: 0,
      grandTotalUsd: null,
      grandTotalTtd: null,
      incomplete: true,
      incompleteReasons: [freight.reason ?? 'Freight cannot be calculated from published rates.'],
      notes,
      badges: ['Not ranked'],
    }
  }

  if (freight.freightTtd != null) {
    lines.push(ttdLine('freight', 'Base air freight', freight.freightTtd, fx, freight.notes[0]))
  } else {
    lines.push(usdLine('freight', 'Base air freight', freight.freightUsd ?? 0, fx))
  }

  const freightUsd = freightUsdOf(freight.freightUsd, freight.freightTtd, fx)
  const billedWeight = freight.billedWeightLb ?? inputs.weightLb

  let fuelUsd = 0
  let fuelTtd = 0
  let handlingUsd = 0
  let handlingTtd = 0
  let insuranceUsd = 0
  const brokerageUsd = 0
  let tobagoUsd = 0
  let tobagoTtd = 0
  let otherUsd = 0

  switch (courier.id) {
    case 'jetpak': {
      lines.push(line('fuel', 'Fuel surcharge', null, null, 'not_published', 'Not published'))
      lines.push(
        line(
          'handling',
          'Handling / admin / service fee',
          0,
          0,
          'included',
          courier.extra_fees.handling_fee ?? 'Included',
        ),
      )
      lines.push(unpublished('insurance', 'Insurance'))
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.itemValueUsd > 2500) {
        otherUsd += 35
        lines.push(usdLine('sed', 'SED fee', 35, fx, courier.extra_fees.sed_fee ?? undefined))
      }
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('Tobago surcharge is not published.')
      }
      badges.push('All-inclusive freight')
      break
    }
    case 'csf': {
      fuelUsd = round2(freightUsd * 0.17)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      handlingTtd = 0.63
      lines.push(
        ttdLine(
          'handling',
          'Handling / admin / service fee',
          handlingTtd,
          fx,
          courier.extra_fees.vat_on_handling ?? undefined,
        ),
      )
      insuranceUsd = Math.max(1, perHundredOrPart(inputs.itemValueUsd, 1))
      if (inputs.itemValueUsd <= 0) insuranceUsd = 1
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        tobagoUsd = 2
        lines.push(
          usdLine(
            'tobago',
            'Tobago fee',
            tobagoUsd,
            fx,
            courier.extra_fees.tobago_surcharge ?? undefined,
          ),
        )
      }
      notes.push(
        'Insurance uses the published USD 1 per USD 100 or part rule, with the published USD 1.00 minimum.',
      )
      break
    }
    case 'swiftbox': {
      fuelUsd = round2(freightUsd * 0.2)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      lines.push(
        line(
          'handling',
          'Handling / admin / service fee',
          0,
          0,
          'included',
          'No separate handling fee published',
        ),
      )
      const insuredValue = Math.min(inputs.itemValueUsd, 500)
      insuranceUsd = Math.max(2, perHundredOrPart(insuredValue, 1) || 2)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(
        line(
          'brokerage',
          'Brokerage',
          0,
          0,
          'included',
          courier.extra_fees.brokerage ?? 'No brokerage fee',
        ),
      )
      if (inputs.destination === 'tobago') {
        if (inputs.weightLb <= 50) {
          tobagoTtd = 30
          lines.push(
            ttdLine(
              'tobago',
              'Tobago fee',
              tobagoTtd,
              fx,
              courier.extra_fees.tobago_delivery ?? undefined,
            ),
          )
        } else {
          lines.push(
            line(
              'tobago',
              'Tobago fee',
              null,
              null,
              'not_published',
              'Higher Tobago fee over 50 lb is not published',
            ),
          )
          incompleteReasons.push('Swiftbox Tobago fee over 50 lb is not published.')
        }
      }
      break
    }
    case 'aeropost': {
      lines.push(unpublished('fuel', 'Fuel surcharge'))
      const serviceUsd = inputs.preAlerted ? 2.99 : 4.99
      const serviceWithVat = round2(serviceUsd * (1 + VAT_RATE_PCT / 100))
      handlingUsd = serviceWithVat
      lines.push(
        usdLine(
          'handling',
          'Handling / admin / service fee',
          handlingUsd,
          fx,
          `${courier.extra_fees.service_charge} VAT applied at the official ${VAT_RATE_PCT}% rate.`,
        ),
      )
      lines.push(unpublished('insurance', 'Insurance'))
      lines.push(
        line(
          'brokerage',
          'Brokerage',
          0,
          0,
          'not_applicable',
          'Published brokerage applies only to commercial shipments requiring formal entry.',
        ),
      )
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('aeropost Tobago fee is not published.')
      }
      notes.push(
        inputs.preAlerted
          ? 'Pre-alerted service charge used.'
          : 'Not pre-alerted service charge used.',
      )
      break
    }
    case 'web_source': {
      fuelUsd = round2(freightUsd * 0.17)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      lines.push(unpublished('handling', 'Handling / admin / service fee'))
      insuranceUsd = perHundredOrPart(inputs.itemValueUsd, 1)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          `${courier.extra_fees.insurance} Included here as the published optional insurance.`,
        ),
      )
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.itemValueUsd >= 2500) {
        otherUsd += 25
        lines.push(usdLine('eei', 'EEI / SED fee', 25, fx, courier.extra_fees.eei_fee ?? undefined))
      }
      if (inputs.destination === 'tobago') {
        lines.push(
          line(
            'tobago',
            'Tobago fee',
            null,
            null,
            'not_published',
            courier.extra_fees.tobago_delivery ?? 'Not published',
          ),
        )
        incompleteReasons.push(
          'Web Source Tobago fee depends on size and/or weight and is not published as an amount.',
        )
      }
      break
    }
    case 'tropical_express': {
      fuelUsd = round2(freightUsd * 0.19)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          '19% of air freight. The published figure is 19%; this calculator applies it to freight.',
        ),
      )
      lines.push(unpublished('handling', 'Handling / admin / service fee'))
      lines.push(unpublished('insurance', 'Insurance'))
      lines.push(
        line(
          'brokerage',
          'Brokerage',
          null,
          null,
          'excluded_unconfirmed',
          '3% brokerage is published, but the calculation base is not. Brokerage is omitted from the total.',
        ),
      )
      incompleteReasons.push(
        'Tropical Express brokerage base is not published, so 3% brokerage is omitted.',
      )
      if (inputs.itemValueUsd > 2500) {
        otherUsd += 75
        lines.push(usdLine('sed', 'SED fee', 75, fx, courier.extra_fees.sed_fee ?? undefined))
      }
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('Tropical Express Tobago fee is not published.')
      }
      badges.push('Member rates')
      break
    }
    case 'ship_blue_sky': {
      fuelUsd = round2(freightUsd * 0.17)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          '17% on all shipments, applied here to air freight.',
        ),
      )
      handlingUsd = round2((freight.billedWeightLb ?? inputs.weightLb) * 0.75)
      lines.push(
        usdLine(
          'handling',
          'Handling / admin / service fee',
          handlingUsd,
          fx,
          courier.extra_fees.admin_fee ?? undefined,
        ),
      )
      const insuredValue = Math.min(inputs.itemValueUsd, 300)
      insuranceUsd = perHundredOrPart(insuredValue, 1)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        tobagoUsd = 2
        lines.push(
          usdLine(
            'tobago',
            'Tobago fee',
            tobagoUsd,
            fx,
            courier.extra_fees.tobago_delivery ?? undefined,
          ),
        )
      }
      break
    }
    case 'islanders': {
      fuelUsd = round2(freightUsd * 0.17)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      lines.push(unpublished('handling', 'Handling / admin / service fee'))
      insuranceUsd = perHundredOrPart(inputs.itemValueUsd, 1)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('Islanders Tobago skybox fee is not published.')
      }
      break
    }
    case 'trinebox': {
      if (freight.freightTtd != null) {
        fuelTtd = round2(freight.freightTtd * 0.13)
        lines.push(
          ttdLine(
            'fuel',
            'Fuel surcharge',
            fuelTtd,
            fx,
            courier.extra_fees.fuel_surcharge ?? undefined,
          ),
        )
      } else {
        fuelUsd = round2(freightUsd * 0.13)
        lines.push(
          usdLine(
            'fuel',
            'Fuel surcharge',
            fuelUsd,
            fx,
            courier.extra_fees.fuel_surcharge ?? undefined,
          ),
        )
      }
      handlingTtd = round2(20 * (1 + VAT_RATE_PCT / 100))
      lines.push(
        ttdLine(
          'handling',
          'Handling / admin / service fee',
          handlingTtd,
          fx,
          `${courier.extra_fees.handling_fee}. VAT applied at ${VAT_RATE_PCT}%.`,
        ),
      )
      if (inputs.itemValueUsd > 100) {
        insuranceUsd = perHundredOrPart(inputs.itemValueUsd, 2.5)
        lines.push(
          usdLine(
            'insurance',
            'Insurance',
            insuranceUsd,
            fx,
            courier.extra_fees.insurance ?? undefined,
          ),
        )
      } else {
        insuranceUsd = 0
        lines.push(
          line(
            'insurance',
            'Insurance',
            0,
            0,
            'included',
            'Published cover up to USD 100; additional insurance applies above USD 100.',
          ),
        )
      }
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('Trinebox Tobago fee is not published.')
      }
      break
    }
    case 'dexpress': {
      lines.push(unpublished('fuel', 'Fuel surcharge'))
      lines.push(unpublished('handling', 'Handling / admin / service fee'))
      lines.push(unpublished('insurance', 'Insurance'))
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('DExpress Tobago fee is not published.')
      }
      badges.push('Currency shown as $')
      break
    }
    case 'first_class': {
      fuelUsd = round2(freightUsd * 0.17)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      lines.push(unpublished('handling', 'Handling / admin / service fee'))
      insuranceUsd = perHundredOrPart(inputs.itemValueUsd, 1)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(unpublished('brokerage', 'Brokerage'))
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push('First Class Tobago fee is not published.')
      }
      break
    }
    case 'jet_box': {
      fuelUsd = round2(billedWeight * 0.77)
      lines.push(
        usdLine(
          'fuel',
          'Fuel surcharge',
          fuelUsd,
          fx,
          courier.extra_fees.fuel_surcharge ?? undefined,
        ),
      )
      handlingTtd = 15
      lines.push(
        ttdLine(
          'handling',
          'Handling / admin / service fee',
          handlingTtd,
          fx,
          courier.extra_fees.handling_fee ?? undefined,
        ),
      )
      insuranceUsd = perHundredOrPart(inputs.itemValueUsd, 1)
      lines.push(
        usdLine(
          'insurance',
          'Insurance',
          insuranceUsd,
          fx,
          courier.extra_fees.insurance ?? undefined,
        ),
      )
      lines.push(
        line('brokerage', 'Brokerage', 0, 0, 'included', 'Customs brokerage & clearance included'),
      )
      if (inputs.destination === 'tobago') {
        lines.push(unpublished('tobago', 'Tobago fee'))
        incompleteReasons.push(
          'Jet Box advertises door-to-door delivery in T&T, but a separate Tobago fee is not published.',
        )
      }
      break
    }
    default:
      break
  }

  const insuranceForCif = insuranceUsd
  const fuelForCifUsd = fuelUsd + (fuelTtd ? ttdToUsd(fuelTtd, fx) : 0)
  const cifUsd = round2(inputs.itemValueUsd + insuranceForCif + freightUsd + fuelForCifUsd)
  const taxes = resolveTaxRates(inputs)
  const customs = calculateCustomsTaxes(cifUsd, fx, taxes.dutyPct, taxes.optPct, taxes.vatPct)

  lines.push(
    line(
      'cif',
      'CIF customs value',
      customs.cifUsd,
      customs.cifTtd,
      'calculated',
      dataset.tax_rules.customs_value.formula,
    ),
  )
  lines.push(
    line(
      'duty',
      'Import Duty',
      ttdToUsd(customs.dutyTtd, fx),
      customs.dutyTtd,
      'calculated',
      `${taxes.dutyPct}% of CIF`,
    ),
  )
  lines.push(
    line(
      'opt',
      'Online Purchase Tax',
      ttdToUsd(customs.optTtd, fx),
      customs.optTtd,
      'calculated',
      `${taxes.optPct}% of CIF`,
    ),
  )
  lines.push(
    line(
      'vat',
      'VAT',
      ttdToUsd(customs.vatTtd, fx),
      customs.vatTtd,
      'calculated',
      `${taxes.vatPct}% of (CIF + Duty + OPT)`,
    ),
  )

  const courierChargesUsd = round2(
    freightUsd +
      fuelUsd +
      (fuelTtd ? ttdToUsd(fuelTtd, fx) : 0) +
      handlingUsd +
      (handlingTtd ? ttdToUsd(handlingTtd, fx) : 0) +
      insuranceUsd +
      brokerageUsd +
      tobagoUsd +
      (tobagoTtd ? ttdToUsd(tobagoTtd, fx) : 0) +
      otherUsd,
  )
  const courierChargesTtd = usdToTtd(courierChargesUsd, fx)
  const grandTotalTtd = round2(
    usdToTtd(inputs.itemValueUsd, fx) + courierChargesTtd + customs.totalTaxTtd,
  )
  const grandTotalUsd = ttdToUsd(grandTotalTtd, fx)

  lines.push(line('total', 'Grand Total', grandTotalUsd, grandTotalTtd, 'calculated'))

  if (incompleteReasons.length > 0) badges.push('Published fees only')

  return {
    courierId: courier.id,
    officialName: courier.official_name,
    calculable: true,
    ranked: true,
    rank: null,
    billedWeightLb: freight.billedWeightLb,
    lines,
    customs,
    courierChargesUsd,
    courierChargesTtd,
    grandTotalUsd,
    grandTotalTtd,
    incomplete: incompleteReasons.length > 0,
    incompleteReasons,
    notes: [...new Set(notes.filter(Boolean))],
    badges,
  }
}

export function compareCouriers(inputs: CalculatorInputs): ComparisonResult {
  const taxes = resolveTaxRates(inputs)
  const quotes = dataset.couriers.map((courier) => quoteCourier(courier, inputs))
  const calculable = quotes
    .filter((quote) => quote.ranked && quote.grandTotalTtd != null)
    .sort(
      (a, b) =>
        (a.grandTotalTtd ?? 0) - (b.grandTotalTtd ?? 0) ||
        a.officialName.localeCompare(b.officialName),
    )
  const complete = calculable.filter((quote) => !quote.incomplete)
  const incomplete = calculable.filter((quote) => quote.incomplete)
  const ranked = [...complete, ...incomplete].map((quote, index) => ({ ...quote, rank: index + 1 }))
  const unranked = quotes.filter((quote) => !quote.ranked)

  return {
    inputs,
    dutyPct: taxes.dutyPct,
    optPct: taxes.optPct,
    vatPct: taxes.vatPct,
    ranked,
    unranked,
  }
}

export function defaultInputs(): CalculatorInputs {
  return {
    itemValueUsd: 80,
    weightLb: 2,
    category: 'Clothing / apparel',
    customDutyPct: 20,
    customOptPct: 7,
    customVatPct: 12.5,
    destination: 'trinidad',
    preAlerted: true,
    fxRate: dataset.fx_rate.usd_selling_rate,
  }
}
