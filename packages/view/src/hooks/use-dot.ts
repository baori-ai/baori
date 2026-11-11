import { useCallback, useEffect, useMemo, useRef } from 'react'

import { durationMs } from '../data/duration.js'
import { dotMarks, type DotMarks } from '../diagram/journey/dot/marks.js'
import type { DotTokens } from '../diagram/journey/dot/pose.js'
import { reelPoses, type ReelPose } from '../diagram/journey/dot/reel-poses.js'
import type { RingTokens } from '../diagram/journey/dot/ring.js'
import { dotLegs, type Leg } from '../diagram/journey/dot/routes.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import type { Reel } from './story/telling.js'

type Painted = SVGGElement | SVGRectElement

type PartName = 'roots' | 'bodies' | 'waters' | 'ripples' | 'rings' | 'layers'

/** Hands a ref callback that keeps one painted part of one dot. */
export type Hold = (name: PartName, at: number) => (element: Painted | null) => void

export interface DotParts {
  readonly count: number
  readonly roots: (Painted | null)[]
  readonly bodies: (Painted | null)[]
  readonly waters: (Painted | null)[]
  readonly ripples: (Painted | null)[]
  readonly rings: (Painted | null)[]
  readonly layers: (Painted | null)[]
}

const WATER_HEIGHT = 14

const tokenOf = (style: CSSStyleDeclaration, name: string): number =>
  Number.parseFloat(style.getPropertyValue(name))

const readTokens = (): DotTokens & { readonly rest: number; readonly ring: RingTokens } => {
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
  }
}

const paintRing = (parts: DotParts, at: number, pose: ReelPose): void => {
  const ring = parts.rings[at]
  if (ring === null || ring === undefined) return
  ring.style.opacity = String(pose.ring.opacity)
  ring.style.transform = `scale(${String(pose.ring.scale)})`
}

const paintOne = (parts: DotParts, at: number, pose: ReelPose | undefined): void => {
  const root = parts.roots[at]
  if (root === null || root === undefined) return
  root.style.opacity = String(pose?.opacity ?? 0)
  if (pose === undefined) return
  const turn = (pose.heading * 180) / Math.PI
  root.style.transform = `translate(${String(pose.x)}px, ${String(pose.y)}px) scale(${String(pose.scale)})`
  paintRing(parts, at, pose)
  parts.bodies[at]?.style.setProperty(
    'transform',
    `rotate(${String(turn)}deg) scale(${String(pose.stretchX)}, ${String(pose.stretchY)}) rotate(${String(-turn)}deg)`,
  )
  parts.waters[at]?.style.setProperty(
    'transform',
    `rotate(${String(pose.tilt)}deg) translateY(${String(WATER_HEIGHT * (1 - pose.level))}px)`,
  )
  const ripple = parts.ripples[at]
  if (ripple === null || ripple === undefined) return
  ripple.style.opacity = String(pose.ripple.opacity)
  ripple.style.transform = `translate(${String(pose.x)}px, ${String(pose.y)}px) scale(${String(pose.ripple.scale)})`
}

const mark = (layer: Painted, name: string, value: string | undefined): void => {
  if ((layer.getAttribute(name) ?? undefined) === value) return
  if (value === undefined) layer.removeAttribute(name)
  else layer.setAttribute(name, value)
}

/** The dots' marks on their layer, written only when they change. */
const paintMarks = (layer: Painted | null | undefined, marks: DotMarks): void => {
  if (layer === null || layer === undefined) return
  mark(layer, 'data-mark', marks.mark === 'none' ? undefined : marks.mark)
  mark(layer, 'data-untrusted', marks.untrusted ? 'yes' : undefined)
}

const mostDots = (legs: readonly Leg[]): number =>
  Math.max(1, ...legs.map(({ routes }) => routes.length))

const emptyParts = (): DotParts => ({
  count: 0,
  roots: [],
  bodies: [],
  waters: [],
  ripples: [],
  rings: [],
  layers: [],
})

/** One requestAnimationFrame loop that writes every dot's pose from the story clock. */
export function useDot(
  graph: PlanGraph,
  reel: Reel,
  camera: number,
): DotParts & { readonly hold: Hold } {
  const tokens = useMemo(readTokens, [])
  const legs = useMemo(
    () => dotLegs(graph, reel.beats, { rest: tokens.rest, completed: reel.completed }),
    [graph, reel, tokens],
  )
  const parts = useRef<DotParts>(emptyParts())
  const latest = useRef({ legs, reel, camera })
  latest.current = { legs, reel, camera }
  useEffect(() => {
    let frame = 0
    const draw = (): void => {
      const { legs: now, reel: playing, camera: scale } = latest.current
      const moment = { beats: playing.beats, legs: now, t: playing.now(), camera: scale }
      const poses = reelPoses({ ...moment, ...playing, tokens })
      parts.current.roots.forEach((_, at) => {
        paintOne(parts.current, at, poses[at])
      })
      paintMarks(parts.current.layers[0], dotMarks(playing.beats, moment.t, playing.completed))
      frame = requestAnimationFrame(draw)
    }
    frame = requestAnimationFrame(draw)
    return () => {
      cancelAnimationFrame(frame)
    }
  }, [tokens])
  const hold = useCallback<Hold>(
    (name, at) => (element) => {
      parts.current[name][at] = element
    },
    [],
  )
  return { ...parts.current, count: mostDots(legs), hold }
}
