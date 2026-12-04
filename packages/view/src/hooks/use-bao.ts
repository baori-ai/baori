import { useCallback, useEffect, useEffectEvent, useMemo, useRef } from 'react'

import { baoAt } from '../diagram/journey/bao/place.js'
import { personalityBeats } from '../diagram/journey/bao/walks.js'
import { dotMarks } from '../diagram/journey/dot/marks.js'
import { dotLegs } from '../diagram/journey/dot/routes.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import {
  personalityOf,
  personalityWords,
  plainPersonality,
  type Personality,
} from '../state/story/personality/personality.js'
import { prefs } from './shell/prefs-here.js'
import { usePage } from './shell/use-page.js'
import { useStored } from './shell/use-stored.js'
import type { BaoMoment } from '../diagram/journey/bao/place.js'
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

export interface BaoDrawn {
  readonly hold: BaoHold
  /** This run's draw of travels and cheers, as words the stage carries once. */
  readonly personality: string
}

/** Personality on draws from the run's seed; off, a plain trot and one plain wag. Drawn once per story, never per frame. */
const usePersonality = (
  { graph, reel }: Pick<BaoStage, 'graph' | 'reel'>,
  legs: BaoMoment['legs'],
  steps: BaoMoment['steps'],
): Personality => {
  const on = useStored(prefs.personality)
  return useMemo(() => {
    const beats = personalityBeats({
      graph,
      beats: reel.beats,
      legs,
      steps,
      completed: reel.completed,
    })
    return on ? personalityOf(reel.runId, beats) : plainPersonality(beats)
  }, [graph, reel, legs, steps, on])
}

/** The close-up around the drawing, which Bao's layer finds once it is on the stage. */
const CLOSE_UP = '[data-close-up]'

/** Keeps each painted part of Bao; his layer also finds the close-up, and sets it back when he leaves. */
const useHold = () => {
  const parts = useRef<BaoParts>({})
  const hold = useCallback<BaoHold>(
    (name) => (element) => {
      const held = parts.current
      if (name === 'layer') {
        if (element === null) held.closeUp?.style.removeProperty('transform')
        held.closeUp = element?.closest<HTMLElement>(CLOSE_UP) ?? undefined
      }
      held[name] = element ?? undefined
    },
    [],
  )
  return { parts, hold }
}

/**
 * Bao on the stage: one requestAnimationFrame loop that writes his pose and gesture from the story clock, by
 * transform and opacity only. The loop runs only while the story plays, the tab shows and the Living view is the page open; a paused story paints
 * its moment on a render only when its time or picture moved, and leaving the Living view unmounts it.
 */
export function useBao({ graph, reel, camera, playing }: BaoStage): BaoDrawn {
  const shown = usePage() === 'living-view'
  const looping = playing && shown
  const tokens = useMemo(() => readTokens(), [])
  const legs = useMemo(
    () => dotLegs(graph, reel.beats, { rest: tokens.rest, completed: reel.completed }),
    [graph, reel, tokens],
  )
  const steps = useMemo(() => stepKinds(graph, reel), [graph, reel])
  const personality = usePersonality({ graph, reel }, legs, steps)
  const { parts, hold } = useHold()
  const painted = useRef<readonly unknown[]>([])
  const paint = useEffectEvent((): void => {
    const t = reel.now()
    const seen = [t, camera, legs, steps, personality]
    if (seen.every((value, at) => value === painted.current[at])) return
    painted.current = seen
    const moment = { beats: reel.beats, legs, steps, t, camera, reduced: reel.reduced }
    const place = baoAt({
      ...moment,
      completed: reel.completed,
      tokens,
      bao: tokens.bao,
      personality,
    })
    paintBao(parts.current, place, tokens.size)
    paintMarks(parts.current.layer, dotMarks(reel.beats, t, reel.completed))
  })
  const at = looping ? undefined : reel.now()
  useEffect(() => {
    if (!looping) paint()
  }, [looping, at, camera, legs, steps, personality])
  useEffect(() => (looping ? frameLoop(paint) : undefined), [looping])
  return { hold, personality: personalityWords(personality) }
}
