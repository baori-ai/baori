import { useCallback, useRef, type Dispatch } from 'react'

import { isRefusal, signInAsked, type Api, type BudgetWord, type Settlement } from '../data/api.js'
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
  readonly comment?: string
  readonly by: string
}

export interface Actions {
  readonly play: () => Promise<void>
  readonly select: (row: Pick<RunRow, 'id' | 'state' | 'pendingApprovals'>) => Promise<void>
  readonly answer: (answer: Answering) => Promise<void>
  readonly freshRead: () => Promise<void>
  readonly settle: (settlement: Settlement & { readonly runId: string }) => Promise<void>
  readonly budget: (runId: string, word: BudgetWord) => Promise<void>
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
    starting.current = true
    dispatch({ type: 'starting', starting: true })
    dispatch({ type: 'notice' })
    try {
      const { samples } = await api.agent(state.agent)
      const sample = nextSample(state, samples)
      if (sample === undefined) {
        dispatch({ type: 'notice', sentence: noSample(state.agent) })
        return
      }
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

/** One answer goes once. The guard's refusal stays with its answer until a fresh read forgets it. */
const useAnswer = ({
  api,
  dispatch,
  refresh,
}: ActionEdges): Pick<Actions, 'answer' | 'freshRead'> => {
  const sent = useRef(new Map<string, string | undefined>())
  const answer: Actions['answer'] = async (answering) => {
    const { id, ...parts } = answering
    const key = answerKey(answering)
    if (sent.current.has(key)) {
      const refused = sent.current.get(key)
      if (refused !== undefined) dispatch({ type: 'answering', answering: false, refused })
      return
    }
    sent.current.set(key, undefined)
    dispatch({ type: 'answering', answering: true })
    try {
      await api.answer(id, parts)
      dispatch({ type: 'answering', answering: false })
      await refresh()
    } catch (error) {
      const signIn = signInAsked(error)
      if (isRefusal(error) && signIn === undefined) sent.current.set(key, sentenceOf(error))
      else sent.current.delete(key)
      dispatch({
        type: 'answering',
        answering: false,
        refused: sentenceOf(error),
        ...(signIn === undefined ? {} : { signIn }),
      })
    }
  }
  const freshRead: Actions['freshRead'] = async () => {
    sent.current.clear()
    dispatch({ type: 'answering', answering: false })
    await refresh()
  }
  return { answer, freshRead }
}

/** Sends one settling answer at a time; the guard's refusal, such as a run that already moved on, shows on the card. */
const useSettling = ({
  dispatch,
  refresh,
}: ActionEdges): ((send: () => Promise<unknown>) => Promise<void>) => {
  const inFlight = useRef(false)
  return async (send) => {
    if (inFlight.current) return
    inFlight.current = true
    dispatch({ type: 'settling', settling: true })
    try {
      await send()
      await refresh()
      dispatch({ type: 'settling', settling: false })
    } catch (error) {
      dispatch({ type: 'settling', settling: false, refused: sentenceOf(error) })
    } finally {
      inFlight.current = false
    }
  }
}

const useSettle = (edges: ActionEdges): Actions['settle'] => {
  const settling = useSettling(edges)
  return ({ runId, ...settlement }) => settling(() => edges.api.settle(runId, settlement))
}

const useBudget = (edges: ActionEdges): Actions['budget'] => {
  const settling = useSettling(edges)
  return (runId, word) => settling(() => edges.api.budget(runId, word))
}

export function useActions(state: ViewState, edges: ActionEdges): Actions {
  const { api, dispatch } = edges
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
  return {
    play: usePlay(state, edges, select),
    select,
    ...useAnswer(edges),
    settle: useSettle(edges),
    budget: useBudget(edges),
  }
}
