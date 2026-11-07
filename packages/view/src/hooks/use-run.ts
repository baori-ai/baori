import { useEffect, type Dispatch } from 'react'
import type { Event } from '@baori/contract'

import type { Clock } from '../data/clock.js'
import { openStream, readStored } from '../data/sse.js'
import type { ViewAction } from '../state/reduce-view.js'
import { replaySchedule } from '../state/replay.js'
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

const replayRun = (runId: string, clock: Clock, dispatch: Dispatch<ViewAction>): (() => void) => {
  const cancels: (() => void)[] = []
  let left = false
  void readStored({ url: urlOf(runId), from: 0, clock })
    .then((events) => {
      if (left) return
      for (const { atMs, event } of replaySchedule(events)) {
        cancels.push(
          clock.after(atMs, () => {
            dispatch({ type: 'event', event })
          }),
        )
      }
    })
    .catch((error: unknown) => {
      dispatch({ type: 'notice', sentence: (error as Error).message })
    })
  return () => {
    left = true
    for (const cancel of cancels) cancel()
  }
}

/** One stream or one replay for the selected run, gone when the selection changes. */
export function useRun(
  { runId, replay }: RunPlace,
  { clock, refresh }: RunEdges,
  dispatch: Dispatch<ViewAction>,
): void {
  useEffect(() => {
    if (runId === undefined) return undefined
    if (replay) return replayRun(runId, clock, dispatch)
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
