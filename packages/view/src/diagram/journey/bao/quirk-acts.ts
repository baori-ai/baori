import { clamp01, ease, mix } from '../dot/curves.js'
import type { BaoLook } from './gestures.js'

/** The moments of a quirky walk that are not a plain stretch of walking. */
export type Act =
  | 'overshoot'
  | 'skid'
  | 'sniff'
  | 'look-back'
  | 'scratch'
  | 'crouch'
  | 'leap'
  | 'chase'
  | 'trip'
  | 'roll'
  | 'land'
  | 'look'

/** What an act changes of Bao's look, and how far past the route's end he is. */
export type ActLook = Partial<BaoLook> & { readonly beyond?: number }

/** How far the zoomies carry Bao past where he meant to stop, in drawing units. */
const OVERSHOOT = 24
const SIT = { x: 0.06, y: 0.1 }

const easeOut = (k: number): number => 1 - (1 - k) ** 2

/** Up quickly at the start of an act and down at its end: `edge` is how many times faster than the act. */
const swell = (k: number, edge: number): number => Math.min(1, k * edge, (1 - k) * edge)

const sitting = (share: number): ActLook => ({
  squashX: 1 + SIT.x * share,
  squashY: 1 - SIT.y * share,
})

/** Sits up and looks this way, then that way, then a glad face: did anyone see? */
const look = (k: number): ActLook => {
  const ramp = (from: number, length: number): number => ease(clamp01((k - from) / length))
  const turn =
    k < 0.3 ? -ramp(0.08, 0.1) : k < 0.62 ? mix(-1, 1, ramp(0.3, 0.12)) : 1 - ramp(0.62, 0.1)
  return {
    ...sitting(k < 0.85 ? 1 : 1 - (k - 0.85) / 0.15),
    lookX: 3.2 * turn,
    tilt: 9 * turn,
    eyes: k > 0.72 ? 'happy' : 'open',
  }
}

export const QUIRK_ACTS: Readonly<Record<Act, (k: number, way: number) => ActLook>> = {
  overshoot: (k, way) => ({ beyond: OVERSHOOT * easeOut(k), tilt: way * 11, eyes: 'happy' }),
  skid: (k, way) => ({
    beyond: OVERSHOOT * (1 - easeOut(k)),
    tilt: -way * 14 * (1 - easeOut(k)),
    squashX: 1 + 0.1 * (1 - k),
    squashY: 1 - 0.1 * (1 - k),
    eyes: k < 0.6 ? 'wide' : 'happy',
  }),
  sniff: (k, way) => {
    const e = swell(k, 5)
    return { tilt: way * 12 * e, lookX: way * 3 * e, lookY: 3 * e, squashY: 1 - 0.06 * e }
  },
  'look-back': (k, way) => {
    const e = swell(k, 5)
    return k < 0.6
      ? { lookX: -way * 3 * e, tilt: -way * 10 * e }
      : { lookX: way * 2.5, tilt: way * 8 * e, eyes: 'happy' }
  },
  scratch: (k) => {
    const scratching = k > 0.15 && k < 0.85
    return {
      ...sitting(swell(k, 6)),
      ...(scratching ? { tilt: 8 * Math.sin(k * 40), eyes: 'happy' as const } : {}),
    }
  },
  crouch: (k, way) => {
    const e = easeOut(Math.min(1, k * 4))
    return { squashX: 1 + 0.1 * e, squashY: 1 - 0.18 * e, eyes: 'wide', lookX: way * 3, lookY: 2 }
  },
  leap: (k, way) => ({
    lift: 34 * Math.sin(k * Math.PI),
    tilt: way * mix(-12, 12, k),
    eyes: k < 0.8 ? 'wide' : 'happy',
  }),
  chase: (k) => {
    const turn = easeOut(Math.min(1, k * 1.15)) * Math.PI * 4
    return {
      squashX: Math.cos(turn),
      lift: 3 * Math.abs(Math.sin(turn)),
      eyes: k > 0.85 ? 'spin' : 'open',
      orbit: 2 * Math.PI * k,
    }
  },
  trip: (k, way) => ({ spin: way * 50 * k ** 3, lift: 5 * Math.sin(k * Math.PI), eyes: 'wide' }),
  roll: (k, way) => ({
    spin: way * (50 + 310 * ease(k)),
    lift: 12 * Math.sin(k * Math.PI),
    squashX: 1.05,
    squashY: 0.92,
    eyes: 'nap',
  }),
  land: (k) => ({
    ...sitting(easeOut(k)),
    squashY: 1 - SIT.y * easeOut(k) - 0.2 * (1 - k) * Math.cos(k * 8),
    eyes: 'spin',
    orbit: 4 * Math.PI * k,
  }),
  look,
}
