import { clamp01 } from './curves.js'

/** What the ring around the dot says: a person deciding, an approval closing it, time running out. */
export type RingCase = 'deciding' | 'closing' | 'expired' | 'none'

export interface RingTokens {
  readonly wait: number
  readonly breathe: number
  readonly close: number
}

export interface RingPose {
  readonly scale: number
  readonly opacity: number
}

const NONE: RingPose = { scale: 1, opacity: 0 }
const EXPIRY_FADE = 600

const deciding = (since: number, tokens: RingTokens, reduced: boolean): RingPose => {
  if (reduced) return { scale: tokens.wait, opacity: 0.6 }
  const breath =
    (1 - Math.cos(((Math.max(0, since) % tokens.breathe) / tokens.breathe) * Math.PI * 2)) / 2
  return { scale: tokens.wait * (1 + 0.12 * breath), opacity: 0.7 - 0.35 * breath }
}

/** The ring's pose a time after its beat began, as a share of the dot's own size. */
export const ringPose = (
  ring: RingCase,
  moment: { readonly since: number; readonly reduced: boolean },
  tokens: RingTokens,
): RingPose => {
  const { since, reduced } = moment
  if (ring === 'deciding') return deciding(since, tokens, reduced)
  if (ring === 'expired') {
    return { scale: tokens.wait, opacity: reduced ? 0.4 : 0.7 - 0.3 * clamp01(since / EXPIRY_FADE) }
  }
  if (ring === 'closing') {
    const shut = reduced ? 1 : clamp01(since / tokens.close)
    return { scale: tokens.wait * (1 - 0.4 * shut), opacity: 0.7 * (1 - shut) }
  }
  return NONE
}

/** The ring a beat shows: waiting at a decision, closing on an approval, faint when time ran out. */
export const ringOf = (kind: string, stamps: readonly { readonly text: string }[]): RingCase => {
  if (kind === 'decision') return 'deciding'
  if (kind === 'expired') return 'expired'
  const said = stamps.at(-1)?.text ?? ''
  return kind === 'answer' && said.startsWith('approved') ? 'closing' : 'none'
}
