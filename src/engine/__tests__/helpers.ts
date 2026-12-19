import { compareCouriers, defaultInputs } from '../calculator'
import type { CalculatorInputs, ComparisonResult, CourierQuote } from '../types'

export function quoteById(result: ComparisonResult, courierId: string): CourierQuote {
  const quote = [...result.ranked, ...result.unranked].find((item) => item.courierId === courierId)
  if (!quote) {
    throw new Error(`Missing quote for ${courierId}`)
  }
  return quote
}

export function lineAmountUsd(quote: CourierQuote, key: string): number | null {
  return quote.lines.find((line) => line.key === key)?.amountUsd ?? null
}

export function lineAmountTtd(quote: CourierQuote, key: string): number | null {
  return quote.lines.find((line) => line.key === key)?.amountTtd ?? null
}

export function compare(overrides: Partial<CalculatorInputs> = {}): ComparisonResult {
  return compareCouriers({ ...defaultInputs(), ...overrides })
}
