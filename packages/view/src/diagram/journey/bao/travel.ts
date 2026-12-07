import type { Travel } from '../../../state/story/personality/personality.js'
import { clamp01, ease, mix } from '../dot/curves.js'
import type { BaoLook } from './gestures.js'
import { STILL } from './looks.js'
import { QUIRK_ACTS, type Act, type ActLook } from './quirk-acts.js'

/** How Bao moves along a stretch of a quirky walk: hop counts and heights, in his own units. */
type Style = 'trot' | 'hop' | 'run' | 'zoom' | 'cute' | 'scoot'

/** One stretch of a walk: it ends `to` of the way along the route, after `share` of the walking time. */
interface Piece {
  readonly share: number
  readonly to: number
  readonly style: Style
  readonly act?: Act
}

/** Bao part way through a quirky walk: where he is along the route, past its end, his look and the close-up. */
export interface TravelPose {
  /** The share of the route behind him, 0 to 1. */
  readonly along: number
  /** How far past the route's end he has run, in drawing units: the zoomies overshoot. */
  readonly beyond: number
  readonly look: BaoLook
  /** How far the camera has moved in, 0 to 1: only the big three get a close-up. */
  readonly closeUp: number
}

const STRIDES: Readonly<Record<Style, { readonly count: number; readonly height: number }>> = {
  trot: { count: 3, height: 3 },
  hop: { count: 3, height: 14 },
  run: { count: 4, height: 2 },
  zoom: { count: 4, height: 2 },
  cute: { count: 2, height: 4 },
  scoot: { count: 1, height: 0 },
}

const move = (share: number, to: number, style: Style): Piece => ({ share, to, style })
const act = (share: number, name: Act, to?: number): Piece => ({
  share,
  to: to ?? -1,
  style: 'trot',
  act: name,
})

/** Each quirk as stretches of the walk: they always add up to the whole walking time, never more. */
type Script = readonly [Piece, ...Piece[]]

const SCRIPTS: Readonly<Record<Exclude<Travel, 'trot'>, Script>> = {
  hops: [move(1, 1, 'hop')],
  scoot: [move(1, 1, 'scoot')],
  zoomies: [move(0.55, 1, 'zoom'), act(0.15, 'overshoot'), act(0.3, 'skid')],
  sniff: [move(0.35, 0.5, 'trot'), act(0.35, 'sniff'), move(0.3, 1, 'trot')],
  'look-back': [move(0.35, 0.55, 'trot'), act(0.35, 'look-back'), move(0.3, 1, 'trot')],
  scratch: [move(0.3, 0.5, 'trot'), act(0.4, 'scratch'), move(0.3, 1, 'trot')],
  pounce: [
    move(0.25, 0.3, 'trot'),
    act(0.2, 'crouch'),
    act(0.15, 'leap', 0.55),
    move(0.4, 1, 'trot'),
  ],
  chase: [move(0.25, 0.5, 'trot'), act(0.45, 'chase'), move(0.3, 1, 'trot')],
  tumble: [
    move(0.2, 0.36, 'run'),
    act(0.06, 'trip', 0.42),
    act(0.14, 'roll', 0.58),
    act(0.08, 'land'),
    act(0.32, 'look'),
    move(0.2, 1, 'cute'),
  ],
}

const BIG: ReadonlySet<Travel> = new Set(['pounce', 'chase', 'tumble'])

const stride = (style: Style, k: number, way: number): ActLook => {
  if (style === 'scoot')
    return { squashX: 1.09, squashY: 0.88, tilt: way * 4 * Math.sin(k * 38), lookY: 1 }
  const { count, height } = STRIDES[style]
  const q = (k * count) % 1
  const happy = style === 'zoom' || style === 'cute' ? { eyes: 'happy' as const } : {}
  const lean = style === 'run' || style === 'zoom' ? 11 : 7
  return {
    ...happy,
    lift: 4 * q * (1 - q) * height,
    tilt: way * lean * 0.3 * Math.sin(q * Math.PI),
  }
}

interface Found {
  readonly piece: Piece
  readonly k: number
  readonly from: number
}

/** The stretch of the script at walk share p, how far into it, and where along the route it began. */
const pieceAt = (script: Script, p: number): Found => {
  let start = 0
  let from = 0
  let found: Found = { piece: script[0], k: 0, from }
  for (const piece of script) {
    found = { piece, k: clamp01((p - start) / piece.share), from }
    if (p < start + piece.share) break
    start += piece.share
    from = piece.to < 0 ? from : piece.to
  }
  return found
}

/** A share of the walk's close-up: in gently over its first fifth, out over its last. */
const closeUpOf = (travel: Travel, p: number): number =>
  BIG.has(travel) ? ease(clamp01(Math.min(5 * p, 5 * (1 - p)))) : 0

/**
 * Bao at share p of a quirky walk: a pure function of the walk's own time, so a quirk only ever spends the walking
 * time the story already has. A plain trot has no pose here and walks as before.
 */
export const travelPose = (travel: Travel, p: number, way: number): TravelPose | undefined => {
  if (travel === 'trot') return undefined
  const { piece, k, from } = pieceAt(SCRIPTS[travel], clamp01(p))
  const to = piece.to < 0 ? from : piece.to
  const along = mix(from, to, piece.act === undefined ? ease(k) : 1 - (1 - k) ** 2)
  const drawn =
    piece.act === undefined ? stride(piece.style, k, way) : QUIRK_ACTS[piece.act](k, way)
  const { beyond = 0, ...look } = drawn
  return { along, beyond, look: { ...STILL, ...look }, closeUp: closeUpOf(travel, p) }
}
