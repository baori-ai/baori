import type { Event } from '@baori/contract'

import { readStored } from '../../data/sse.js'
import { buildStory } from '../../state/story/story.js'
import { PACES } from '../../state/story/timing.js'
import { Narrator } from './narrator.js'
import { reducedMotion, urlOf, type Telling } from './telling-types.js'

export type { Reel, Shown, Telling } from './telling-types.js'
export { NOTHING, untaken } from './telling-types.js'

const dispatchAll = (telling: Telling, events: readonly Event[]): void => {
  for (const event of events) telling.dispatch({ type: 'event', event })
}

/** Reads a finished run's events and tells them as a story; the returned function leaves it. */
export const replayRun = (telling: Telling): (() => void) => {
  let left = false
  let told: Narrator | undefined
  void readStored({ url: urlOf(telling.runId), from: 0, clock: telling.clock })
    .then((events) => {
      const plan = telling.plan()
      if (left || events.length === 0) return
      if (plan === undefined) {
        dispatchAll(telling, events)
        return
      }
      const reduced = reducedMotion()
      told = new Narrator(telling, { reduced, real: false })
      told.grow(buildStory(plan, events, { pace: PACES.normal, reduced }), false)
    })
    .catch((error: unknown) => {
      if (!left) telling.dispatch({ type: 'notice', sentence: (error as Error).message })
    })
  return () => {
    left = true
    told?.leave()
    if (told === undefined) telling.onShown({ caption: '' })
  }
}
