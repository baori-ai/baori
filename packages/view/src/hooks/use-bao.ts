import { useCallback, useEffect, useEffectEvent, useMemo, useRef } from 'react'

import { baoAt } from '../diagram/journey/bao/place.js'
import { dotMarks } from '../diagram/journey/dot/marks.js'
import { dotLegs } from '../diagram/journey/dot/routes.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { usePage } from './shell/use-page.js'
import { paintBao, paintMarks, readTokens, type BaoHold, type BaoParts } from './story/bao-paint.js'
import type { Reel } from './story/telling.js'

export interface BaoStage {
  readonly graph: PlanGraph
  readonly reel: Reel
  readonly camera: number
  readonly playing: boolean
}

const stepKinds = (graph: PlanGraph, reel: Reel): readonly (string | undefined)[] => {
  const kinds = new Map(graph.nodes.map((node) => [node.path, node.step?.kind]))
  return reel.beats.map(({ focus }) => kinds.get(focus))
}

/** Runs `draw` on every animation frame while the tab shows, and stops it while the tab is hidden. */
const frameLoop = (draw: () => void): (() => void) => {
  let frame = 0
  const tick = (): void => {
    draw()
    frame = requestAnimationFrame(tick)
  }
  const follow = (): void => {
    cancelAnimationFrame(frame)
    if (!document.hidden) frame = requestAnimationFrame(tick)
  }
  follow()
  document.addEventListener('visibilitychange', follow)
  return () => {
    cancelAnimationFrame(frame)
    document.removeEventListener('visibilitychange', follow)
  }
}

/**
 * Bao on the stage: one requestAnimationFrame loop that writes his pose and gesture from the story clock, by
 * transform and opacity only. The loop runs only while the story plays, the tab shows and the Living view is the page open; a paused story paints
 * its moment on a render only when its time or picture moved, and leaving the Living view unmounts it.
 */
export function useBao({ graph, reel, camera, playing }: BaoStage): BaoHold {
  const shown = usePage() === 'living-view'
  const looping = playing && shown
  const tokens = useMemo(() => readTokens(), [])
  const legs = useMemo(
    () => dotLegs(graph, reel.beats, { rest: tokens.rest, completed: reel.completed }),
    [graph, reel, tokens],
  )
  const steps = useMemo(() => stepKinds(graph, reel), [graph, reel])
  const parts = useRef<BaoParts>({})
  const painted = useRef<readonly unknown[]>([])
  const paint = useEffectEvent((): void => {
    const t = reel.now()
    const seen = [t, camera, legs, steps]
    if (seen.every((value, at) => value === painted.current[at])) return
    painted.current = seen
    const moment = { beats: reel.beats, legs, steps, t, camera, reduced: reel.reduced }
    const place = baoAt({ ...moment, completed: reel.completed, tokens, bao: tokens.bao })
    paintBao(parts.current, place, tokens.size)
    paintMarks(parts.current.layer, dotMarks(reel.beats, t, reel.completed))
  })
  const at = looping ? undefined : reel.now()
  useEffect(() => {
    if (!looping) paint()
  }, [looping, at, camera, legs, steps])
  useEffect(() => (looping ? frameLoop(paint) : undefined), [looping])
  return useCallback<BaoHold>(
    (name) => (element) => {
      parts.current[name] = element ?? undefined
    },
    [],
  )
}
