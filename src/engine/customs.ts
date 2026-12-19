import { round2 } from './money'
import type { CustomsBreakdown } from './types'

export function calculateCustomsTaxes(
  cifUsd: number,
  fxRate: number,
  dutyPct: number,
  optPct: number,
  vatPct: number,
): CustomsBreakdown {
  const cifTtd = round2(cifUsd * fxRate)
  const dutyTtd = round2(cifTtd * (dutyPct / 100))
  const optTtd = round2(cifTtd * (optPct / 100))
  const vatTtd = round2((cifTtd + dutyTtd + optTtd) * (vatPct / 100))
  const totalTaxTtd = round2(dutyTtd + optTtd + vatTtd)

  return {
    cifUsd: round2(cifUsd),
    cifTtd,
    dutyTtd,
    optTtd,
    vatTtd,
    totalTaxTtd,
    dutyPct,
    optPct,
    vatPct,
  }
}
