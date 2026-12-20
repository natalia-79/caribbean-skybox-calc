import { dataset } from '../data/dataset'
import type { CategoryRecord } from './types'

export const EXERCISE_CATEGORY = 'Exercise & fitness equipment'
export const EXERCISE_WAIVED_CATEGORY = 'Exercise equipment (duty & tax waived)'

export interface HelperEntry {
  /** Everyday name shown to the shopper. */
  item: string
  /** Extra words shoppers might type for the same item. */
  aliases: string[]
  category: string
  why: string
  /** Optional rate override, when a courier table lists a different rate for this item. */
  rates?: { dutyPct: number; optPct: number; vatPct: number }
}

export interface HelperMatch {
  item: string
  category: string
  why: string
  dutyPct: number
  optPct: number
  vatPct: number
  /** True when the match needs the custom duty / OPT / VAT option instead of a listed category. */
  custom: boolean
  score: number
}

const WAIVER_WHY =
  'Listed on the 2025 sporting equipment waiver (Legal Notices Nos. 249, 250 and 251 of 2024), so customs duty, OPT and VAT are waived.'
const SPORT_WAIVED_WHY =
  'Sporting equipment listed on the 2025 sporting equipment waiver, so customs duty, OPT and VAT are waived.'
const EXERCISE_WHY =
  'Exercise and fitness equipment that is not on the 2025 sporting equipment waiver is listed by couriers as "Exercise Equipment (Other)".'

export const HELPER_ENTRIES: HelperEntry[] = [
  // Exercise and fitness equipment on the waiver
  {
    item: 'Dumbbells',
    aliases: ['dumb bells', 'dumbbell', 'free weights', 'hand weights'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Kettlebells',
    aliases: ['kettlebell', 'kettle bells'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Barbells',
    aliases: ['bar bells', 'barbell', 'olympic bar'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Weight plates',
    aliases: ['plates', 'bumper plates'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Foam roller',
    aliases: ['foam rollers'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Skipping rope',
    aliases: ['jump rope', 'skipping ropes', 'jumprope'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Punching bag',
    aliases: ['punch bag', 'punch bags', 'speed bag', 'punch balls'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Exercise ball',
    aliases: ['stability ball', 'fitness ball', 'swiss ball', 'yoga ball', 'medicine ball'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Chest expander',
    aliases: ['chest expanders'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Gymnastics equipment',
    aliases: ['gymnastic equipment', 'balance beam', 'parallel bars', 'vaulting horse'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: WAIVER_WHY,
  },
  {
    item: 'Boxing gloves',
    aliases: ['mma gloves', 'sparring gloves'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: SPORT_WAIVED_WHY,
  },
  {
    item: 'Golf clubs',
    aliases: ['golf club', 'golf balls', 'golf equipment'],
    category: EXERCISE_WAIVED_CATEGORY,
    why: SPORT_WAIVED_WHY,
  },
  {
    item: 'Basketball',
    aliases: [
      'soccer ball',
      'football',
      'tennis balls',
      'volleyball',
      'tennis racket',
      'badminton racket',
    ],
    category: EXERCISE_WAIVED_CATEGORY,
    why: SPORT_WAIVED_WHY,
  },

  // Exercise and fitness equipment not on the waiver
  {
    item: 'Treadmill',
    aliases: ['treadmills', 'running machine'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Exercise bike',
    aliases: ['stationary bike', 'spin bike', 'exercise bicycle', 'peloton'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Elliptical',
    aliases: ['elliptical trainer', 'cross trainer'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Rowing machine',
    aliases: ['rower', 'rowing machines'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Weight bench',
    aliases: ['gym bench', 'workout bench', 'bench press', 'squat rack', 'power rack'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Yoga mat',
    aliases: ['yoga mats', 'exercise mat', 'gym mat', 'fitness mat'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Resistance bands',
    aliases: ['resistance band', 'exercise bands', 'workout bands', 'loop bands'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Pull-up bar',
    aliases: ['pull up bar', 'chin up bar', 'doorway pull up bar'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Ankle weights',
    aliases: ['wrist weights'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Ab roller',
    aliases: ['ab wheel', 'ab roller wheel'],
    category: EXERCISE_CATEGORY,
    why: EXERCISE_WHY,
  },
  {
    item: 'Exercise equipment parts',
    aliases: [
      'treadmill part',
      'treadmill parts',
      'exercise equipment part',
      'exercise machine parts',
    ],
    category: EXERCISE_CATEGORY,
    why: 'Couriers list "Exercise Equipment Part" at 10% duty with 7% OPT and 12.5% VAT, so the custom rates below are applied.',
    rates: { dutyPct: 10, optPct: 7, vatPct: 12.5 },
  },
  {
    item: 'Gym equipment',
    aliases: [
      'exercise equipment',
      'fitness equipment',
      'workout equipment',
      'home gym',
      'gym gear',
    ],
    category: EXERCISE_CATEGORY,
    why:
      EXERCISE_WHY +
      ' Dumbbells, kettlebells, barbells, weight plates, foam rollers and skipping ropes are waived instead.',
  },

  // Other everyday purchases
  {
    item: 'Laptop',
    aliases: ['computer', 'desktop', 'computer monitor', 'computer parts', 'laptop screen'],
    category: 'Laptops / computers',
    why: 'Computers and computer parts are published as exempt from duty, OPT and VAT.',
  },
  {
    item: 'Phone',
    aliases: ['cell phone', 'smartphone', 'iphone', 'tablet', 'ipad'],
    category: 'Phones / tablets',
    why: 'Cell phones and tablets are published as exempt from duty, OPT and VAT.',
  },
  {
    item: 'Headphones',
    aliases: ['earphones', 'earbuds', 'headset', 'airpods'],
    category: 'Electronics / accessories',
    why: 'Headphones fall under electronics. Bluetooth headphones and earbuds are listed as exempt, while other headphones are listed at 20% duty.',
  },
  {
    item: 'Smart watch',
    aliases: ['smartwatch', 'fitness tracker', 'fitbit', 'apple watch'],
    category: 'Electronics / accessories',
    why: 'Smart watches are listed at 0% duty with 7% OPT and 12.5% VAT.',
    rates: { dutyPct: 0, optPct: 7, vatPct: 12.5 },
  },
  {
    item: 'TV',
    aliases: [
      'television',
      'speaker',
      'speakers',
      'camera',
      'video game console',
      'playstation',
      'xbox',
      'game console',
    ],
    category: 'Electronics / accessories',
    why: 'Consumer electronics and accessories are listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Phone case',
    aliases: ['phone accessories', 'screen protector', 'charger', 'phone charger'],
    category: 'Electronics / accessories',
    why: 'Cell phone accessories and screen protectors are listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Sneakers',
    aliases: ['shoes', 'trainers', 'boots', 'sandals', 'footwear', 'running shoes'],
    category: 'Footwear / shoes',
    why: 'Footwear is listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Clothes',
    aliases: [
      'clothing',
      'shirt',
      'dress',
      'jeans',
      'jacket',
      'apparel',
      'baby clothing',
      'leggings',
      'activewear',
      'gym clothes',
    ],
    category: 'Clothing / apparel',
    why: 'Clothing is listed at 20% duty with 7% OPT and 12.5% VAT. Gym clothing is clothing, not exercise equipment.',
  },
  {
    item: 'Skincare',
    aliases: [
      'skin cream',
      'cosmetics',
      'makeup',
      'moisturiser',
      'moisturizer',
      'serum',
      'perfume',
      'beauty',
    ],
    category: 'Cosmetics / skincare',
    why: 'Cosmetics and skin creams are listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Books',
    aliases: ['book', 'novel', 'novels', 'textbook'],
    category: 'Books',
    why: 'Books are listed at 0% duty with 7% OPT and 12.5% VAT. Educational books are listed as fully exempt.',
  },
  {
    item: 'Supplements',
    aliases: [
      'vitamins',
      'protein powder',
      'protein',
      'creatine',
      'pre workout',
      'food supplement',
    ],
    category: 'Supplements / vitamins',
    why: 'Vitamins and food supplements are listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Car parts',
    aliases: ['auto parts', 'brake pads', 'car battery', 'spark plugs', 'car accessories'],
    category: 'Auto parts',
    why: 'Auto parts are generally listed at 30% duty with 7% OPT and 12.5% VAT, though some parts differ.',
  },
  {
    item: 'Stroller',
    aliases: ['baby stroller', 'pram', 'pushchair'],
    category: 'Home / kitchen goods',
    why: 'Baby strollers are listed at 0% duty with 7% OPT and 12.5% VAT.',
    rates: { dutyPct: 0, optPct: 7, vatPct: 12.5 },
  },
  {
    item: 'Kitchen appliance',
    aliases: [
      'blender',
      'air fryer',
      'kitchenware',
      'pots',
      'furniture',
      'appliance',
      'home goods',
    ],
    category: 'Home / kitchen goods',
    why: 'Home, kitchen and furniture items are generally listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
  {
    item: 'Watch',
    aliases: ['watches', 'jewellery', 'jewelry', 'necklace', 'ring', 'bracelet'],
    category: 'Jewellery / watches',
    why: 'Jewellery and watches are listed at 30% duty with 7% OPT and 12.5% VAT. Smart watches are different.',
  },
  {
    item: 'Toys',
    aliases: ['toy', 'lego', 'doll', 'board game'],
    category: 'Toys',
    why: 'Toys are listed at 20% duty with 7% OPT and 12.5% VAT.',
  },
]

export const HELPER_EXAMPLES = [
  'dumbbells',
  'treadmill',
  'yoga mat',
  'resistance bands',
  'sneakers',
  'laptop',
  'headphones',
  'skincare',
  'books',
  'supplements',
  'car parts',
  'stroller',
]

function normalise(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ' ')
    .trim()
}

function singular(word: string): string {
  if (word.length > 3 && word.endsWith('es') && !word.endsWith('ses')) return word.slice(0, -2)
  if (word.length > 3 && word.endsWith('s') && !word.endsWith('ss')) return word.slice(0, -1)
  return word
}

function tokens(text: string): string[] {
  return normalise(text).split(' ').filter(Boolean).map(singular)
}

function categoryFor(name: string): CategoryRecord | undefined {
  return dataset.categories.find((item) => item.category === name)
}

function scoreEntry(query: string, entry: HelperEntry): number {
  const q = normalise(query)
  if (!q) return 0
  const names = [entry.item, ...entry.aliases].map(normalise)
  if (names.includes(q)) return 100
  const qTokens = tokens(query)
  let best = 0
  for (const name of names) {
    if (name.startsWith(q) || q.startsWith(name)) best = Math.max(best, 80)
    else if (name.includes(q) || (q.length >= 4 && q.includes(name))) best = Math.max(best, 70)
    const nameTokens = tokens(name)
    const overlap = qTokens.filter((token) =>
      nameTokens.some((n) => n === token || (token.length >= 4 && n.startsWith(token))),
    ).length
    if (overlap > 0) {
      best = Math.max(best, 30 + (40 * overlap) / Math.max(qTokens.length, nameTokens.length))
    }
  }
  return best
}

/** Returns the best matching customs categories for an everyday item description. */
export function findCategoryMatches(query: string, limit = 3): HelperMatch[] {
  const scored = HELPER_ENTRIES.map((entry, index) => ({
    entry,
    index,
    score: scoreEntry(query, entry),
  }))
    .filter((row) => row.score >= 30)
    .sort((a, b) => b.score - a.score || a.index - b.index)

  const matches: HelperMatch[] = []
  for (const { entry, score } of scored) {
    const category = categoryFor(entry.category)
    if (!category) continue
    const rates = entry.rates ?? {
      dutyPct: category.duty_pct,
      optPct: category.opt_pct,
      vatPct: category.vat_pct,
    }
    const key = [entry.category, rates.dutyPct, rates.optPct, rates.vatPct].join('|')
    if (matches.some((m) => [m.category, m.dutyPct, m.optPct, m.vatPct].join('|') === key)) continue
    matches.push({
      item: entry.item,
      category: entry.category,
      why: entry.why,
      ...rates,
      custom: Boolean(entry.rates),
      score,
    })
    if (matches.length >= limit) break
  }
  return matches
}
