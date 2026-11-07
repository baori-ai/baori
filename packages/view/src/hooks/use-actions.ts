import { useCallback, useRef, type Dispatch } from 'react'

import { NO_ANSWER, type Api, type Settlement } from '../data/api.js'
import { answerKey } from '../state/answer.js'
import { canPlay, nextSample, type ViewAction } from '../state/reduce-view.js'
import { liveCardRun } from '../state/replay.js'
import type { RunRow } from '../state/run-rows.js'
import type { ViewState } from '../state/view-state.js'

export interface Answering {
  readonly id: string
  readonly revision: number
  readonly decision: 'approved' | 'declined'
  readonly change: Readonly<Record<string, unknown>>
}

export interface Actions {
  readonly play: () => Promise<void>
  readonly select: (row: Pick<RunRow, 'id' | 'state' | 'pendingApprovals'>) => Promise<void>
  readonly answer: (answer: Answering) => Promise<void>
  readonly freshRead: () => Promise<void>
  readonly settle: (settlement: Settlement & { readonly runId: string }) => Promise<void>
}

export interface ActionEdges {
  readonly api: Api
  readonly refresh: () => Promise<void>
  readonly dispatch: Dispatch<ViewAction>
}

const sentenceOf = (error: unknown): string => (error as Error).message

const noSample = (agent: string): string =>
  `The agent ${agent} has no sample yet. Add a samples.json beside its agent.yaml, then run baori build.`

const usePlay = (
  state: ViewState,
  edges: ActionEdges,
  select: Actions['select'],
): Actions['play'] => {
  const starting = useRef(false)
  const { api, dispatch, refresh } = edges
  return async () => {
    if (starting.current || !canPlay(state) || state.agent === undefined) return
    const sample = nextSample(state)
    if (sample === undefined) {
      dispatch({ type: 'notice', sentence: noSample(state.agent) })
      return
    }
    starting.current = true
    dispatch({ type: 'starting', starting: true })
    dispatch({ type: 'notice' })
    try {
      const id = await api.start(state.agent, sample)
      await select({ id, state: 'running', pendingApprovals: 0 })
      await refresh()
    } catch (error) {
      dispatch({ type: 'notice', sentence: sentenceOf(error) })
    } finally {
      starting.current = false
      dispatch({ type: 'starting', starting: false })
    }
  }
}

const useAnswer = ({ api, dispatch, refresh }: ActionEdges): Actions['answer'] => {
  const sent = useRef(new Set<string>())
  return async (answer) => {
    const { id, revision, decision, change } = answer
    const key = answerKey(answer)
    if (sent.current.has(key)) return
    sent.current.add(key)
    dispatch({ type: 'answering', answering: true })
    try {
      await api.answer(id, { decision, revision, change })
      dispatch({ type: 'answering', answering: false })
      await refresh()
    } catch (error) {
      if (sentenceOf(error) === NO_ANSWER) sent.current.delete(key)
      dispatch({ type: 'answering', answering: false, refused: sentenceOf(error) })
    }
  }
}

const useSettle = ({ api, dispatch, refresh }: ActionEdges): Actions['settle'] => {
  const inFlight = useRef(false)
  return async ({ runId, operationId, happened }) => {
    if (inFlight.current) return
    inFlight.current = true
    dispatch({ type: 'settling', settling: true })
    try {
      await api.settle(runId, { operationId, happened })
      await refresh()
      dispatch({ type: 'settling', settling: false })
    } catch (error) {
      dispatch({ type: 'settling', settling: false, refused: sentenceOf(error) })
    } finally {
      inFlight.current = false
    }
  }
}

export function useActions(state: ViewState, edges: ActionEdges): Actions {
  const { api, dispatch, refresh } = edges
  const select = useCallback<Actions['select']>(
    async ({ id, state: word, pendingApprovals }) => {
      try {
        const { plan } = await api.run(id)
        const replay = !liveCardRun(word, pendingApprovals)
        dispatch({ type: 'select', runId: id, replay, ...(plan === undefined ? {} : { plan }) })
      } catch (error) {
        dispatch({ type: 'notice', sentence: sentenceOf(error) })
      }
    },
    [api, dispatch],
  )
  const freshRead = async (): Promise<void> => {
    dispatch({ type: 'answering', answering: false })
    await refresh()
  }
  return {
    play: usePlay(state, edges, select),
    select,
    answer: useAnswer(edges),
    freshRead,
    settle: useSettle(edges),
  }
}
