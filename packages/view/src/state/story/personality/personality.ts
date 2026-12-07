/**
 * Bao's personality for one run: how he travels between steps and how he cheers a small success, drawn from small
 * pools by a generator seeded from the run id. The same run always draws the same, so a replay and a saved story
 * file look alike, and a new run looks different. It only chooses: the drawing spends the walking time a story
 * already has, so a quirk never adds time. The gestures that mean something are fixed elsewhere and never drawn.
 */

/** How Bao travels a walk: a plain trot, or one quirk. */
export const TRAVELS = [
  'trot',
  'hops',
  'scoot',
  'zoomies',
  'sniff',
  'look-back',
  'scratch',
  'pounce',
  'chase',
  'tumble',
] as const

export type Travel = (typeof TRAVELS)[number]

/** Quirks that fit any walk. */
const NEAR_QUIRKS: readonly Travel[] = ['hops', 'scoot', 'zoomies', 'sniff', 'look-back', 'scratch']

/** The big three, only on the longer walk to the next row. */
export const BIG_QUIRKS: readonly Travel[] = ['pounce', 'chase', 'tumble']

/** Bao's cheers at a small success. */
export const CHEERS = ['wag', 'double-hop', 'play-bow', 'wiggle', 'proud-sit', 'spin'] as const

export type Cheer = (typeof CHEERS)[number]

/** Whether a beat walks, and how far: not at all, along its row, or on to the next row. */
export type Walk = 'none' | 'near' | 'next-row'

export interface PersonalityBeat {
  readonly walk: Walk
  /** A small success happens here, so Bao may cheer. */
  readonly cheers: boolean
}

export interface Personality {
  /** Each beat's travel, by the beat's index: a trot where it does not walk. */
  readonly travels: readonly Travel[]
  /** Each beat's cheer, by the beat's index, where a small success happens. */
  readonly cheers: readonly (Cheer | undefined)[]
}

/** About two walks in three stay a plain trot; a walk to the next row draws a quirk more often. */
const QUIRK_CHANCE: Readonly<Record<Exclude<Walk, 'none'>, number>> = {
  near: 0.22,
  'next-row': 0.6,
}

const FNV_OFFSET = 0x81_1c_9d_c5
const FNV_PRIME = 0x01_00_01_93
const MULBERRY = 0x6d_2b_79_f5
const UINT = 4_294_967_296

/** The run id as a 32 bit seed, by FNV-1a over its UTF-16 code units. */
export const seedOf = (runId: string): number => {
  let hash = FNV_OFFSET
  for (let at = 0; at < runId.length; at += 1) {
    hash = Math.imul(hash ^ runId.charCodeAt(at), FNV_PRIME) >>> 0
  }
  return hash
}

/** A small seeded generator, mulberry32: the same seed gives the same numbers in [0, 1). */
export const seeded = (seed: number): (() => number) => {
  let state = seed >>> 0
  return () => {
    state = (state + MULBERRY) >>> 0
    let x = Math.imul(state ^ (state >>> 15), 1 | state)
    x = (x + Math.imul(x ^ (x >>> 7), 61 | x)) ^ x
    return ((x ^ (x >>> 14)) >>> 0) / UINT
  }
}

interface Draw {
  readonly random: () => number
  readonly used: Set<Travel>
}

const pick = <T>(list: readonly T[], random: () => number): T | undefined =>
  list[Math.floor(random() * list.length)]

/** A walk's travel: mostly a trot; else a quirk not yet shown in this run, the big three only to the next row. */
const travelOf = (walk: Walk, draw: Draw): Travel => {
  if (walk === 'none' || draw.random() >= QUIRK_CHANCE[walk]) return 'trot'
  const pool = walk === 'next-row' ? [...BIG_QUIRKS, ...BIG_QUIRKS, ...NEAR_QUIRKS] : NEAR_QUIRKS
  const quirk = pick(
    pool.filter((travel) => !draw.used.has(travel)),
    draw.random,
  )
  if (quirk === undefined) return 'trot'
  draw.used.add(quirk)
  return quirk
}

/** A dealer of cheers from a shuffled deck: each shows before any repeats, and never twice in a row. */
const dealer = (random: () => number): (() => Cheer) => {
  let deck: Cheer[] = []
  let last: Cheer | undefined
  return () => {
    if (deck.length === 0) deck = CHEERS.filter((cheer) => cheer !== last)
    const [cheer = 'wag'] = deck.splice(Math.floor(random() * deck.length), 1)
    last = cheer
    return cheer
  }
}

/**
 * One run's personality from a seed, drawn beat by beat in order, so a story that grows keeps what it drew before.
 */
export const personalityFrom = (seed: number, beats: readonly PersonalityBeat[]): Personality => {
  const draw: Draw = { random: seeded(seed), used: new Set() }
  const deal = dealer(draw.random)
  const travels: Travel[] = []
  const cheers: (Cheer | undefined)[] = []
  for (const beat of beats) {
    travels.push(travelOf(beat.walk, draw))
    cheers.push(beat.cheers ? deal() : undefined)
  }
  return { travels, cheers }
}

/** One run's personality, seeded from its run id. */
export const personalityOf = (runId: string, beats: readonly PersonalityBeat[]): Personality =>
  personalityFrom(seedOf(runId), beats)

/** Personality off: a plain trot on every walk and one plain wag at each small success. */
export const plainPersonality = (beats: readonly PersonalityBeat[]): Personality => ({
  travels: beats.map(() => 'trot'),
  cheers: beats.map(({ cheers }) => (cheers ? 'wag' : undefined)),
})

/** The draw as one line of words, for the stage to carry once: travels, then cheers. */
export const personalityWords = ({ travels, cheers }: Personality): string =>
  `${travels.join(' ')} / ${cheers.map((cheer) => cheer ?? '-').join(' ')}`
