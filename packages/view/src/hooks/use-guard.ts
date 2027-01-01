import { useCallback, useEffect, useRef, type Dispatch } from 'react'

import type { Api } from '../data/api.js'
import type { Clock } from '../data/clock.js'
import { stopHold } from '../data/hold/stop-hold.js'
import type { ViewAction } from '../state/reduce-view.js'

const POLL_MS = 2000

const readGuard = async (
  api: Api,
  digests: Map<string, string>,
  dispatch: Dispatch<ViewAction>,
): Promise<void> => {
  const { agents, mode, allowRemote, models, reach } = await api.agents()
  dispatch({
    type: 'agents',
    agents,
    mode,
    allowRemote,
    ...(models === undefined ? {} : { models }),
    ...(reach === undefined ? {} : { reach }),
  })
  for (const { agent, digest } of agents) {
    if (digest === undefined || digests.get(agent) === digest) continue
    const found = await api.agent(agent)
    digests.set(agent, digest)
    dispatch({ type: 'plan', agent, plan: { ...found, digest } })
  }
  const [runs, approvals, parked] = await Promise.all([api.runs(), api.approvals(), api.parked()])
  dispatch({ type: 'rows', runs, approvals, parked })
}

/** The one poll of the page: agents and runs on one timer, a plan only when its digest changes. */
export function useGuard(
  api: Api,
  clock: Clock,
  dispatch: Dispatch<ViewAction>,
): () => Promise<void> {
  const digests = useRef(new Map<string, string>())
  const refresh = useCallback(async () => {
    try {
      await readGuard(api, digests.current, dispatch)
    } catch {
      dispatch({ type: 'guard', gone: true })
    }
  }, [api, dispatch])
  useEffect(() => {
    const shown = (): void => {
      if (!document.hidden && !stopHold.held()) void refresh()
    }
    shown()
    const stop = clock.every(POLL_MS, shown)
    document.addEventListener('visibilitychange', shown)
    return () => {
      stop()
      document.removeEventListener('visibilitychange', shown)
    }
  }, [clock, refresh])
  return refresh
}
