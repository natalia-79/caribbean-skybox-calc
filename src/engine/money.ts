export function round2(value: number): number {
  return Math.round((value + Number.EPSILON) * 100) / 100
}

export function usdToTtd(usd: number, fxRate: number): number {
  return round2(usd * fxRate)
}

export function ttdToUsd(ttd: number, fxRate: number): number {
  if (fxRate === 0) return 0
  return round2(ttd / fxRate)
}

export function ceilWholeLb(weightLb: number): number {
  return Math.ceil(weightLb - 1e-9)
}

export function ceilHalfLb(weightLb: number): number {
  return Math.ceil(weightLb * 2 - 1e-9) / 2
}

export function perHundredOrPart(valueUsd: number, dollarsPerHundred: number): number {
  if (valueUsd <= 0) return 0
  return Math.ceil(valueUsd / 100 - 1e-9) * dollarsPerHundred
}

export function formatTtd(amount: number): string {
  return `TT$${amount.toLocaleString('en-TT', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}

export function formatUsd(amount: number): string {
  return `US$${amount.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}

export function publishedOrNull(value: string | null | undefined): string | null {
  if (value == null || value.trim() === '') return null
  return value
}
