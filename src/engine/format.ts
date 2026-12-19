export { formatTtd, formatUsd } from './money'

export function formatPct(value: number): string {
  return `${value}%`
}

export function displayPublished(value: string | null | undefined): string {
  return value && value.trim() ? value : 'Not published'
}
