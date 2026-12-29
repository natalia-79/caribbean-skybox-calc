import { compareCouriers, defaultInputs } from '../calculator'
import type { ComparisonResult } from '../types'

export const inputs = defaultInputs()

export function wire(result: ComparisonResult = compareCouriers(inputs)) {
  const map = (q: ComparisonResult['ranked'][number]) => ({
    courier_id: q.courierId,
    official_name: q.officialName,
    calculable: q.calculable,
    ranked: q.ranked,
    rank: q.rank,
    billed_weight_lb: q.billedWeightLb,
    lines: q.lines.map((l) => ({
      key: l.key,
      label: l.label,
      amount_usd: l.amountUsd,
      amount_ttd: l.amountTtd,
      status: l.status,
      note: l.note,
    })),
    customs: q.customs
      ? {
          cif_usd: q.customs.cifUsd,
          cif_ttd: q.customs.cifTtd,
          duty_ttd: q.customs.dutyTtd,
          opt_ttd: q.customs.optTtd,
          vat_ttd: q.customs.vatTtd,
          total_tax_ttd: q.customs.totalTaxTtd,
          duty_pct: q.customs.dutyPct,
          opt_pct: q.customs.optPct,
          vat_pct: q.customs.vatPct,
        }
      : null,
    courier_charges_usd: q.courierChargesUsd,
    courier_charges_ttd: q.courierChargesTtd,
    grand_total_usd: q.grandTotalUsd,
    grand_total_ttd: q.grandTotalTtd,
    incomplete: q.incomplete,
    incomplete_reasons: q.incompleteReasons,
    notes: q.notes,
    badges: q.badges,
  })
  return {
    comparison: {
      duty_pct: result.dutyPct,
      opt_pct: result.optPct,
      vat_pct: result.vatPct,
      ranked: result.ranked.map(map),
      unranked: result.unranked.map(map),
    },
    import_compliance: {
      status: 'ok',
      outcome: 'restricted',
      flags: [
        {
          id: 'plants',
          title: 'Plants and seeds',
          outcome: 'restricted',
          summary: 'Check before importing.',
          agencies: ['Ministry of Agriculture'],
          permits: ['Plant import permit'],
        },
      ],
      required_permits: [{ permit: 'Plant import permit' }],
      ruleset: { disclaimer: 'Sample rules only.' },
    },
    warnings: [] as string[],
  }
}

export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  })
}
