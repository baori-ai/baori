import { useEffect, type Dispatch } from 'react'
import type { Event } from '@baori/contract'

import type { Clock } from '../data/clock.js'
import { openStream } from '../data/sse.js'
import type { ViewAction } from '../state/reduce-view.js'
import { holdPath } from '../state/selectors.js'

interface RunEdges {
  readonly clock: Clock
  readonly refresh: () => Promise<void>
}

interface RunPlace {
  readonly runId?: string
  readonly replay: boolean
}

const urlOf = (runId: string): string => `/api/runs/${encodeURIComponent(runId)}/events`

/** One live stream for the selected run, gone when the selection changes. A replay is a story. */
export function useRun(
  { runId, replay }: RunPlace,
  { clock, refresh }: RunEdges,
  dispatch: Dispatch<ViewAction>,
): void {
  useEffect(() => {
    if (runId === undefined || replay) return undefined
    const onEvent = (event: Event): void => {
      dispatch({ type: 'event', event })
      const held = holdPath(event)
      if (held !== undefined) {
        dispatch({ type: 'panel', path: held })
        void refresh()
      }
      if (event.type === 'RUN_FINISHED' || event.type === 'RUN_ERROR') void refresh()
    }
    const listener = {
      onEvent,
      onGone: () => {
        dispatch({ type: 'stream', gone: true })
      },
      onBack: () => {
        dispatch({ type: 'stream', gone: false })
      },
    }
    return openStream({ url: urlOf(runId), from: 0, clock }, listener)
  }, [runId, replay, clock, dispatch, refresh])
}
