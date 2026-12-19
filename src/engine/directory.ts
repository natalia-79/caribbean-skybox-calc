import { dataset } from '../data/dataset'
import type { CourierRecord } from './types'

export type DirectoryFilter =
  'free_membership' | 'free_trinidad_delivery' | 'tobago' | 'all_inclusive'

export interface CourierDirectoryEntry {
  courier: CourierRecord
  freeMembership: boolean | null
  freeTrinidadDelivery: boolean | null
  tobagoDeliveryOrPickup: boolean | null
  allInclusive: boolean | null
  membershipLabel: string
  deliveryLabel: string
  tobagoLabel: string
  rateLabel: string
}

function text(value: string | null | undefined): string {
  return value?.toLowerCase() ?? ''
}

function membershipFlag(courier: CourierRecord): boolean | null {
  const fee = courier.extra_fees.membership_fee
  if (fee == null) return null
  const value = text(fee)
  if (value.includes('required') || value.includes('ttd 150')) return false
  if (
    value.includes('free') ||
    value.includes('no membership') ||
    value.includes('no annual') ||
    value.includes('no registration')
  ) {
    return true
  }
  return null
}

function trinidadDeliveryFlag(courier: CourierRecord): boolean | null {
  const home = text(courier.delivery.home_delivery)
  const local = text(courier.extra_fees.local_delivery)
  if (!home && !local) return courier.delivery.home_delivery == null ? null : false
  if (home.includes('free') || home.includes('included') || local.includes('free')) return true
  return false
}

function mentionsTobagoPlace(value: string): boolean {
  const cleaned = value.replace(/trinidad\s*&\s*tobago/g, '').replace(/trinidad and tobago/g, '')
  return cleaned.includes('tobago')
}

function tobagoFlag(courier: CourierRecord): boolean | null {
  const extras = courier.extra_fees
  const pickup = (courier.delivery.pickup_locations ?? []).join(' ').toLowerCase()
  const coverage = text(courier.delivery.coverage)
  const home = text(courier.delivery.home_delivery)
  if (extras.tobago_surcharge || extras.tobago_delivery) return true
  if (mentionsTobagoPlace(pickup)) return true
  if (mentionsTobagoPlace(coverage) || coverage.includes('trinidad and tobago')) return true
  if (home.includes('t&t') || home.includes('trinidad and tobago')) return true
  return null
}

function allInclusiveFlag(courier: CourierRecord): boolean | null {
  const handling = text(courier.extra_fees.handling_fee)
  if (handling.includes('all-inclusive')) return true
  if (
    courier.extra_fees.fuel_surcharge ||
    courier.extra_fees.insurance ||
    courier.extra_fees.admin_fee ||
    courier.extra_fees.service_charge
  ) {
    return false
  }
  return null
}

function rateSummary(courier: CourierRecord): string {
  const structure = courier.rate_structure
  if (courier.id === 'ezone') return 'Published range table; unit unconfirmed'
  if (structure.type === 'flat_per_lb' && structure.rate_usd_per_lb != null) {
    return `US$${structure.rate_usd_per_lb.toFixed(2)} per lb`
  }
  if (structure.table_usd_total) {
    const first = Object.entries(structure.table_usd_total)[0]
    return first
      ? `Published totals from ${first[0]} lb = US$${first[1].toFixed(2)}`
      : 'Published total-price table'
  }
  if (structure.table && !Array.isArray(structure.table)) {
    const first = Object.entries(structure.table)[0]
    return first
      ? `Published table from ${first[0]} lb = ${first[1]} (shown as $)`
      : 'Published rate table'
  }
  if (structure.tiers?.length) {
    return structure.tiers
      .map((tier) => {
        const range = tier.weight_lb.replace(/\s*-\s*/g, '–')
        if (tier.rate_usd_per_lb != null)
          return `${range} lb: US$${tier.rate_usd_per_lb.toFixed(2)}/lb`
        if (tier.rate_usd != null) return `${range} lb: US$${tier.rate_usd.toFixed(2)}/lb`
        if (tier.rate) return `${range} lb: ${tier.rate}`
        return `${range} lb`
      })
      .join(' · ')
  }
  return 'See official rates page'
}

export function directoryEntries(): CourierDirectoryEntry[] {
  return dataset.couriers.map((courier) => ({
    courier,
    freeMembership: membershipFlag(courier),
    freeTrinidadDelivery: trinidadDeliveryFlag(courier),
    tobagoDeliveryOrPickup: tobagoFlag(courier),
    allInclusive: allInclusiveFlag(courier),
    membershipLabel: courier.extra_fees.membership_fee ?? 'Not published',
    deliveryLabel: courier.delivery.home_delivery ?? 'Not published',
    tobagoLabel:
      courier.extra_fees.tobago_surcharge ??
      courier.extra_fees.tobago_delivery ??
      ((courier.delivery.pickup_locations ?? []).some((place) =>
        mentionsTobagoPlace(place.toLowerCase()),
      )
        ? 'Tobago pickup published'
        : mentionsTobagoPlace(text(courier.delivery.coverage)) ||
            text(courier.delivery.coverage).includes('trinidad and tobago')
          ? (courier.delivery.coverage ?? 'Not published')
          : text(courier.delivery.home_delivery).includes('t&t')
            ? (courier.delivery.home_delivery ?? 'Not published')
            : 'Not published'),
    rateLabel: rateSummary(courier),
  }))
}

export function filterDirectory(
  entries: CourierDirectoryEntry[],
  query: string,
  filters: DirectoryFilter[],
): CourierDirectoryEntry[] {
  const needle = query.trim().toLowerCase()
  return entries.filter((entry) => {
    const haystack = [
      entry.courier.official_name,
      entry.courier.id,
      entry.rateLabel,
      entry.membershipLabel,
      entry.deliveryLabel,
      ...(entry.courier.delivery.pickup_locations ?? []),
    ]
      .join(' ')
      .toLowerCase()
    if (needle && !haystack.includes(needle)) return false
    if (filters.includes('free_membership') && entry.freeMembership !== true) return false
    if (filters.includes('free_trinidad_delivery') && entry.freeTrinidadDelivery !== true)
      return false
    if (filters.includes('tobago') && entry.tobagoDeliveryOrPickup !== true) return false
    if (filters.includes('all_inclusive') && entry.allInclusive !== true) return false
    return true
  })
}
