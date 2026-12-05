import type { Cheer } from '../../../state/story/personality/personality.js'
import { clamp01, ease } from '../dot/curves.js'
import type { BaoLook, BaoTokens } from './gestures.js'
import { STILL } from './looks.js'

/** One cheer's look at share k of its time: always glad, and back to standing still at its end. */
type CheerLook = (k: number) => Partial<BaoLook>

const hop = (k: number, height: number): number => height * Math.sin(Math.PI * clamp01(k))

/** Up quickly at the start and down at the end, the share a cheer leans in by. */
const swell = (k: number): number => Math.min(1, k * 5, (1 - k) * 5)

const CHEER_LOOKS: Readonly<Record<Cheer, CheerLook>> = {
  wag: (k) => ({ tilt: 8 * swell(k) * Math.sin(2 * Math.PI * 3 * k) }),
  'double-hop': (k) => ({ lift: k < 0.45 ? hop(k / 0.45, 16) : hop((k - 0.5) / 0.4, 10) }),
  'play-bow': (k) => {
    const bow = k < 0.65 ? swell(k / 0.65) : 0
    return {
      squashX: 1 + 0.1 * bow,
      squashY: 1 - 0.16 * bow,
      lookY: 2 * bow,
      lift: k < 0.65 ? 0 : hop((k - 0.65) / 0.35, 14),
    }
  },
  wiggle: (k) => {
    const wiggle = swell(k) * Math.sin(k * 32)
    return { squashX: 1 + 0.07 * wiggle, squashY: 1 - 0.05 * wiggle }
  },
  'proud-sit': (k) => ({
    squashX: 1 + 0.06 * swell(k),
    squashY: 1 - 0.1 * swell(k),
    lookY: -2.5 * swell(k),
    tilt: -4 * swell(k),
  }),
  spin: (k) => ({ lift: hop(k, 16), spin: 360 * ease(clamp01(k)) }),
}

/**
 * Bao's cheer at a small success, a time `a` after he landed: it starts once he has settled and lasts one wag, inside
 * the time the step already rests, so a cheer never adds time. Outside it he stands still.
 */
export const cheerLook = (cheer: Cheer, a: number, tokens: BaoTokens): BaoLook => {
  const k = (a - tokens.settle) / tokens.wag
  if (k < 0 || k >= 1) return STILL
  return { ...STILL, eyes: 'happy', ...CHEER_LOOKS[cheer](k) }
}
