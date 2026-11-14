import type { Event, Plan } from '@baori/contract'

import { reduceAll, reduceRun } from './reduce-run.js'
import { emptyRun, isLive } from './run-state.js'
import { pendingApproval } from './selectors.js'
import type { ParkedRow, PendingRow, RunRow } from './run-rows.js'
import type { AgentPlan, AgentRow, ViewState } from './view-state.js'

export type ViewAction =
  | ({
      readonly type: 'agents'
      readonly agents: readonly AgentRow[]
      readonly mode: string
      readonly allowRemote: boolean
    } & Pick<ViewState, 'models' | 'reach'>)
  | { readonly type: 'plan'; readonly agent: string; readonly plan: AgentPlan }
  | {
      readonly type: 'rows'
      readonly runs: readonly RunRow[]
      readonly approvals: readonly PendingRow[]
      readonly parked: readonly ParkedRow[]
    }
  | { readonly type: 'chooseAgent'; readonly agent: string }
  | {
      readonly type: 'select'
      readonly runId: string
      readonly plan?: Plan
      readonly replay: boolean
    }
  | { readonly type: 'deselect' }
  | { readonly type: 'event'; readonly event: Event }
  | { readonly type: 'rewind'; readonly events: readonly Event[] }
  | { readonly type: 'panel'; readonly path?: string; readonly focus?: boolean }
  | { readonly type: 'explain' }
  | { readonly type: 'expand'; readonly path: string }
  | { readonly type: 'guard'; readonly gone: boolean }
  | { readonly type: 'stream'; readonly gone: boolean }
  | { readonly type: 'notice'; readonly sentence?: string }
  | { readonly type: 'starting'; readonly starting: boolean }
  | { readonly type: 'answering'; readonly answering: boolean; readonly refused?: string }
  | { readonly type: 'settling'; readonly settling: boolean; readonly refused?: string }

type ActionOf<T extends ViewAction['type']> = Extract<ViewAction, { readonly type: T }>
type Table = {
  readonly [T in ViewAction['type']]: (state: ViewState, action: ActionOf<T>) => ViewState
}

const omit = (state: ViewState, keys: readonly (keyof ViewState)[]): ViewState =>
  Object.fromEntries(
    Object.entries(state).filter(([key]) => !keys.includes(key as keyof ViewState)),
  ) as unknown as ViewState

const leaveRun = (state: ViewState): ViewState => ({
  ...omit(state, ['runId', 'runPlan', 'panel', 'answerRefused', 'settleRefused']),
  run: emptyRun,
  replay: false,
  streamGone: false,
  nextPlanReady: false,
  answering: false,
  settling: false,
})

export const defaultAgent = (state: ViewState): string | undefined => {
  const names = state.agents.map(({ agent }) => agent)
  const sampled = names.find((name) => (state.plans[name]?.samples.length ?? 0) > 0)
  return sampled ?? state.agent ?? names[0]
}

const withDefaultAgent = (state: ViewState): ViewState => {
  if (state.agentChosen) return state
  const agent = defaultAgent(state)
  return agent === undefined ? state : { ...state, agent }
}

const withPlan: Table['plan'] = (state, { agent, plan }) => {
  const known = state.plans[agent]
  const changed = known !== undefined && known.digest !== plan.digest
  const plans = { ...state.plans, [agent]: plan }
  const next = withDefaultAgent({ ...state, plans })
  if (!changed || next.agent !== agent || next.runId === undefined) return next
  return isLive(next.run.status) ? { ...next, nextPlanReady: true } : leaveRun(next)
}

const reopened = (state: ViewState): ViewState => {
  const parked = state.parked.find((row) => row.runId === state.runId)?.step
  const path = pendingApproval(state.run)?.path ?? parked
  return path === undefined ? state : { ...state, panel: path, panelFocus: true }
}

const table: Table = {
  agents: (state, { agents, mode, allowRemote, models, reach }) => ({
    ...state,
    agents,
    mode,
    allowRemote,
    ...(models === undefined ? {} : { models }),
    ...(reach === undefined ? {} : { reach }),
    loaded: true,
    guardGone: false,
  }),
  plan: withPlan,
  rows: (state, { runs, approvals, parked }) => ({ ...state, runs, approvals, parked }),
  chooseAgent: (state, { agent }) => ({
    ...leaveRun(state),
    agent,
    agentChosen: true,
  }),
  select: (state, { runId, plan, replay }) =>
    state.runId === runId && (state.replay || !replay)
      ? reopened(state)
      : {
          ...leaveRun(state),
          runId,
          replay,
          ...(plan === undefined ? {} : { runPlan: plan }),
        },
  deselect: (state) => leaveRun(state),
  event: (state, { event }) => ({ ...state, run: reduceRun(state.run, event) }),
  rewind: (state, { events }) => ({ ...state, run: reduceAll(events) }),
  panel: (state, { path, focus }) =>
    path === undefined
      ? { ...omit(state, ['panel']), panelFocus: false }
      : { ...state, panel: path, panelFocus: focus === true },
  explain: (state) => ({ ...state, explain: !state.explain }),
  expand: (state, { path }) => ({
    ...state,
    expanded: state.expanded.includes(path)
      ? state.expanded.filter((known) => known !== path)
      : [...state.expanded, path],
  }),
  guard: (state, { gone }) => ({ ...state, guardGone: gone }),
  stream: (state, { gone }) => ({ ...state, streamGone: gone }),
  notice: (state, { sentence }) =>
    sentence === undefined ? omit(state, ['notice']) : { ...state, notice: sentence },
  starting: (state, { starting }) => ({ ...state, starting }),
  answering: (state, { answering, refused }) => ({
    ...omit(state, ['answerRefused']),
    answering,
    ...(refused === undefined ? {} : { answerRefused: refused }),
  }),
  settling: (state, { settling, refused }) => ({
    ...omit(state, ['settleRefused']),
    settling,
    ...(refused === undefined ? {} : { settleRefused: refused }),
  }),
}

export const reduceView = (state: ViewState, action: ViewAction): ViewState =>
  (table[action.type] as (held: ViewState, seen: ViewAction) => ViewState)(state, action)

export const drawnPlan = (state: ViewState): Plan | undefined =>
  state.runPlan ?? (state.agent === undefined ? undefined : state.plans[state.agent]?.plan)

/**
 * The sample of the next Play: one per run this agent has, so each uses a fresh order, then round
 * again. A declined run counts as a run, so it uses up its turn too.
 */
export const nextSample = (state: ViewState, samples: readonly unknown[]): unknown => {
  const played = state.runs.filter(({ agent }) => agent === state.agent).length
  return samples[played % samples.length]
}

export const fakesBadge = (s: ViewState): boolean =>
  s.models !== 'live' && (s.run.mode ?? s.mode) === 'fakes'

export const canPlay = (state: ViewState): boolean =>
  !state.starting && (state.replay || !isLive(state.run.status))

export const isEmptyState = (state: ViewState): boolean =>
  state.loaded && state.runs.length === 0 && state.runId === undefined && state.notice === undefined
