import type { Event } from '@baori/contract'

import { openStream } from '../../data/sse.js'
import { holdPath } from '../../state/selectors.js'
import { isLiveOnly } from '../../state/stream/text.js'
import { buildStory } from '../../state/story/story.js'
import { PACES } from '../../state/story/timing.js'
import { Narrator } from './narrator.js'
import { reducedMotion, urlOf, type Telling } from './telling-types.js'

const ENDS = new Set(['RUN_FINISHED', 'RUN_ERROR'])

/** Tells a live run as a story while its events arrive; a decision holds until the real answer. */
export const liveRun = (telling: Telling): (() => void) => {
  const reduced = reducedMotion()
  const told = new Narrator(telling, { reduced, real: true, waits: false, speed: 1 })
  const events: Event[] = []
  const onEvent = (event: Event): void => {
    events.push(event)
    const plan = telling.plan()
    if (plan === undefined) {
      telling.dispatch({ type: 'event', event })
      return
    }
    const ended = events.some(({ type }) => ENDS.has(type))
    told.grow(buildStory(plan, events, { pace: PACES.normal, reduced, real: true }), !ended)
    if (holdPath(event) !== undefined || ENDS.has(event.type)) telling.refresh()
  }
  const close = openStream(
    { url: urlOf(telling.runId), from: 0, clock: telling.clock },
    {
      onEvent,
      onGone: () => {
        telling.dispatch({ type: 'stream', gone: true })
      },
      onBack: () => {
        const kept = events.filter((event) => !isLiveOnly(event))
        events.splice(0, events.length, ...kept)
        telling.dispatch({ type: 'stream', gone: false })
      },
    },
  )
  return () => {
    close()
    told.leave()
  }
}
