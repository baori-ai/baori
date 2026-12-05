import { durationMs } from '../../data/duration.js'
import type { BaoEyes, BaoTokens } from '../../diagram/journey/bao/gestures.js'
import type { BaoPlace } from '../../diagram/journey/bao/place.js'
import type { DotMarks } from '../../diagram/journey/dot/marks.js'
import type { DotTokens } from '../../diagram/journey/dot/pose.js'
import type { RingTokens } from '../../diagram/journey/dot/ring.js'

/** The parts of Bao a frame paints, each only by its transform or its opacity. */
type BaoPart =
  | 'layer'
  | 'root'
  | 'shadow'
  | 'core'
  | BaoEyes
  | 'eyeLeft'
  | 'eyeRight'
  | 'brackets'
  | 'bracketLeft'
  | 'bracketRight'
  | 'z'
  | 'ring'

/** Hands a ref callback that keeps one painted part of Bao. */
export type BaoHold = (name: BaoPart) => (element: SVGElement | null) => void

export type BaoParts = Partial<Record<BaoPart, SVGElement | undefined>> & {
  /** The camera's close-up around the whole drawing, found from Bao's layer. */
  closeUp?: HTMLElement | undefined
}

export interface StageTokens extends DotTokens {
  readonly rest: number
  readonly ring: RingTokens
  readonly bao: BaoTokens
  /** Bao's size as a share of his drawn figure, so he stands as small as the dot did. */
  readonly size: number
}

const tokenOf = (style: CSSStyleDeclaration, name: string): number =>
  Number.parseFloat(style.getPropertyValue(name))

const baoTokens = (time: (name: string) => number): BaoTokens => ({
  trot: time('--duration-bao-trot'),
  settle: time('--duration-bao-settle'),
  stretch: time('--duration-bao-stretch'),
  hop: time('--duration-bao-hop'),
  wag: time('--duration-bao-wag'),
  eyes: time('--duration-bao-eyes'),
  z: time('--duration-bao-z'),
})

/** The stage's measures and Bao's gesture times, read once from the tokens. */
export const readTokens = (): StageTokens => {
  const style = getComputedStyle(document.documentElement)
  const read = (name: string): number => tokenOf(style, name)
  const time = (name: string): number => durationMs(style.getPropertyValue(name))
  return {
    rest: read('--drop-rest'),
    counter: read('--drop-counter-scale'),
    minOnScreen: read('--drop-min-onscreen'),
    growStep: read('--drop-grow-step'),
    growMax: read('--drop-grow-max'),
    stretch: read('--drop-stretch-max'),
    twin: read('--drop-twin'),
    inside: read('--drop-inside'),
    breath: read('--drop-breath'),
    breathing: time('--duration-breath'),
    slosh: read('--drop-slosh'),
    settle: time('--duration-settle'),
    land: time('--duration-land'),
    ripple: time('--duration-ripple'),
    level: time('--duration-level'),
    pour: time('--duration-pour'),
    ring: {
      wait: read('--drop-ring-wait'),
      breathe: time('--duration-wait-breathe'),
      close: time('--duration-wait-close'),
    },
    bao: baoTokens(time),
    size: read('--bao-scale'),
  }
}

const EYES: readonly BaoEyes[] = ['open', 'wide', 'nap', 'happy', 'spin']
const MIDDLE = -15.5
const ORBIT = 2.2
const BRACKET_OPEN = 26

const put = (part: SVGElement | undefined, transform: string, opacity?: number): void => {
  if (part === undefined) return
  part.style.setProperty('transform', transform)
  if (opacity !== undefined) part.style.setProperty('opacity', String(opacity))
}

const n = (value: number): string => String(Math.round(value * 1000) / 1000)

/** How far the camera moves in for a big quirk: a gentle quarter more, around Bao. */
const CLOSE_IN = 0.25

const paintCloseUp = (part: HTMLElement | undefined, place: BaoPlace | undefined): void => {
  const share = place?.closeUp ?? 0
  if (part === undefined) return
  if (place === undefined || share === 0) {
    part.style.setProperty('transform', 'none')
    return
  }
  const at = `${n(place.x)}px, ${n(place.y)}px`
  const away = `${n(-place.x)}px, ${n(-place.y)}px`
  part.style.setProperty(
    'transform',
    `translate(${at}) scale(${n(1 + CLOSE_IN * share)}) translate(${away})`,
  )
}

const paintEyes = (parts: BaoParts, place: BaoPlace): void => {
  for (const eyes of EYES) {
    put(
      parts[eyes],
      `translate(${n(place.lookX)}px, ${n(place.lookY)}px)`,
      eyes === place.eyes ? 1 : 0,
    )
  }
  const x = ORBIT * Math.cos(place.orbit)
  const y = ORBIT * Math.sin(place.orbit)
  put(parts.eyeLeft, `translate(${n(x)}px, ${n(y)}px)`)
  put(parts.eyeRight, `translate(${n(-x)}px, ${n(-y)}px)`)
}

const paintCore = (parts: BaoParts, place: BaoPlace): void => {
  const sx = place.squashX * place.stretchX
  const sy = place.squashY * place.stretchY
  put(
    parts.core,
    `translate(0px, ${n(-place.lift + MIDDLE)}px) rotate(${n(place.spin + place.tilt)}deg) translate(0px, ${n(-MIDDLE)}px) scale(${n(sx)}, ${n(sy)})`,
  )
  put(parts.shadow, `scale(${n(1 - Math.min(0.6, place.lift / 60))}, 1)`)
}

const paintAround = (parts: BaoParts, place: BaoPlace): void => {
  const open = BRACKET_OPEN * (1 - place.brackets)
  put(parts.brackets, 'none', place.brackets)
  put(parts.bracketLeft, `translate(${n(-open)}px, 0px)`)
  put(parts.bracketRight, `translate(${n(open)}px, 0px)`)
  put(parts.z, `translate(0px, ${n(-place.zRise)}px)`, place.z)
  put(parts.ring, `scale(${n(place.ring.scale)})`, place.ring.opacity)
}

/** One frame of Bao: where he stands and his gesture, written as transforms and opacities only. */
export const paintBao = (parts: BaoParts, place: BaoPlace | undefined, size: number): void => {
  const root = parts.root
  if (root === undefined) return
  root.style.opacity = place === undefined ? '0' : '1'
  paintCloseUp(parts.closeUp, place)
  if (place === undefined) return
  put(root, `translate(${n(place.x)}px, ${n(place.y)}px) scale(${n(place.scale * size)})`)
  paintCore(parts, place)
  paintEyes(parts, place)
  paintAround(parts, place)
}

const mark = (layer: SVGElement, name: string, value: string | undefined): void => {
  if ((layer.getAttribute(name) ?? undefined) === value) return
  if (value === undefined) layer.removeAttribute(name)
  else layer.setAttribute(name, value)
}

/** Bao's marks on his layer, written only when they change: a failure's !, a stop, untrusted text carried. */
export const paintMarks = (layer: SVGElement | undefined, marks: DotMarks): void => {
  if (layer === undefined) return
  mark(layer, 'data-mark', marks.mark === 'none' ? undefined : marks.mark)
  mark(layer, 'data-untrusted', marks.untrusted ? 'yes' : undefined)
}
