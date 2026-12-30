import { createContext, useContext, useEffect, useMemo, useState } from 'react'
import type { Plan } from '@baori/contract'

import type { Api } from '../../data/api.js'
import type { Clock } from '../../data/clock.js'
import { stopHold } from '../../data/hold/stop-hold.js'
import { draftView, type DraftView, type StepTestResult } from '../../state/draft/draft-status.js'

/** A result shows within one second of the test run. */
const POLL_MS = 1000

/** The draft view of the plan on the page. Undefined for a normal run: no test feed, so nothing is draft. */
export const DraftContext = createContext<DraftView | undefined>(undefined)

export const useDraft = (): DraftView | undefined => useContext(DraftContext)

/** Polls the guard for step test results. A guard with no feed leaves the view undefined. */
export function useDraftFeed(
  api: Api,
  clock: Clock,
  plan: Plan | undefined,
): DraftView | undefined {
  const [results, setResults] = useState<readonly StepTestResult[] | undefined>(undefined)
  useEffect(() => {
    let live = true
    const read = (): void => {
      if (document.hidden || stopHold.held()) return
      api.stepTests().then(
        (found) => {
          if (live) setResults(found)
        },
        () => {
          if (live) setResults(undefined)
        },
      )
    }
    read()
    const stop = clock.every(POLL_MS, read)
    return () => {
      live = false
      stop()
    }
  }, [api, clock])
  return useMemo(
    () => (plan === undefined || results === undefined ? undefined : draftView(plan, results)),
    [plan, results],
  )
}
