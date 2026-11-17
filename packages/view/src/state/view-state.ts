import type { Plan } from '@baori/contract'

import { emptyRun, type RunState } from './run-state.js'
import type { ParkedRow, PendingRow, RunRow } from './run-rows.js'

export interface AgentRow {
  readonly agent: string
  readonly version?: string
  readonly title?: string
  readonly module?: string
  readonly digest?: string
  readonly refused?: string
}

export interface AgentPlan {
  readonly digest: string
  readonly plan?: Plan
  readonly refused?: string
  readonly samples: readonly unknown[]
}

/** A connector tool a live run calls and the hosts it reaches, as the guard lists them. */
export interface Reach {
  readonly tool: string
  readonly hosts: readonly string[]
}

export interface ViewState {
  readonly agents: readonly AgentRow[]
  readonly mode?: string
  readonly models?: string
  readonly reach?: readonly Reach[]
  readonly allowRemote: boolean
  readonly plans: Readonly<Record<string, AgentPlan>>
  readonly agent?: string
  readonly agentChosen: boolean
  readonly runs: readonly RunRow[]
  readonly approvals: readonly PendingRow[]
  readonly parked: readonly ParkedRow[]
  readonly runId?: string
  readonly run: RunState
  readonly runPlan?: Plan
  readonly replay: boolean
  readonly panel?: string
  readonly panelFocus: boolean
  readonly explain: boolean
  readonly expanded: readonly string[]
  readonly nextPlanReady: boolean
  readonly guardGone: boolean
  readonly streamGone: boolean
  readonly notice?: string
  readonly answerRefused?: string
  /** Where to sign in again, when the guard refused a high-risk answer for want of a fresh sign-in. */
  readonly signInAsked?: string
  readonly answering: boolean
  readonly settleRefused?: string
  readonly settling: boolean
  readonly starting: boolean
  readonly loaded: boolean
}

export const emptyView: ViewState = {
  agents: [],
  allowRemote: false,
  plans: {},
  agentChosen: false,
  runs: [],
  approvals: [],
  parked: [],
  run: emptyRun,
  replay: false,
  panelFocus: false,
  explain: false,
  expanded: [],
  nextPlanReady: false,
  guardGone: false,
  streamGone: false,
  answering: false,
  settling: false,
  starting: false,
  loaded: false,
}
