import type { Plan } from '@baori/contract'

import type { StepTestResult } from '../state/draft/draft-status.js'
import type { ParkedRow, PendingRow, RunRow } from '../state/run-rows.js'
import type { CodeCount, FoundRun } from '../state/search/run-search.js'
import type { AgentRow, Reach } from '../state/view-state.js'
import { confirmInBrowser } from '../components/stepup/step-up-confirm.js'
import { bearer } from './key.js'
import { KeyHold, keyHold } from './key-hold.js'
import { stepUpTransport } from './stepup/step-up.js'

export const NO_ANSWER = 'The guard is not answering. Is baori dev still running?'
export const LOCAL_DEVELOPER = 'local developer'

/** The guard's own answer that it will not do this. */
export class GuardRefusal extends Error {
  readonly status: number
  /** Where the console signs the person in again, when the guard refused for want of a fresh sign-in. */
  readonly signIn: string | undefined

  constructor(sentence: string, status: number, signIn?: string) {
    super(sentence)
    this.status = status
    this.signIn = signIn
  }
}

/** The fresh sign-in a refusal asks for, if it asks for one. */
export const signInAsked = (error: unknown): string | undefined =>
  error instanceof GuardRefusal ? error.signIn : undefined

/** A 4xx is the guard's word on this answer. A 5xx, or no answer at all, says nothing about it. */
export const isRefusal = (error: unknown): boolean =>
  error instanceof GuardRefusal && error.status < 500

export type Transport = (url: string, init?: RequestInit) => Promise<Response>

interface AgentsAnswer {
  readonly agents: readonly AgentRow[]
  readonly mode: string
  readonly allowRemote: boolean
  readonly models?: string
  readonly reach?: readonly Reach[]
}

interface AgentAnswer extends AgentRow {
  readonly digest: string
  readonly plan?: Plan
  readonly samples: readonly unknown[]
}

interface RunAnswer {
  readonly run: { readonly id: string; readonly status: string; readonly agent: string }
  readonly plan?: Plan
}

interface Answer {
  readonly decision: 'approved' | 'declined'
  readonly revision: number
  readonly change?: Readonly<Record<string, unknown>>
  readonly comment?: string
  readonly by: string
}

export interface Settlement {
  readonly operationId: string
  readonly happened: boolean
  readonly output?: Readonly<Record<string, unknown>>
}

/** A person's word on a run parked at its budget: a new limit, finish the parked step and end, or stop the run. */
export type BudgetWord =
  { readonly raise: number } | { readonly finish: true } | { readonly stop: true }

export interface Api {
  readonly agents: () => Promise<AgentsAnswer>
  readonly agent: (name: string) => Promise<AgentAnswer>
  readonly runs: () => Promise<readonly RunRow[]>
  readonly run: (id: string) => Promise<RunAnswer>
  readonly approvals: () => Promise<readonly PendingRow[]>
  readonly parked: () => Promise<readonly ParkedRow[]>
  readonly start: (agent: string, input: unknown) => Promise<string>
  readonly answer: (id: string, answer: Answer) => Promise<void>
  readonly settle: (runId: string, settlement: Settlement) => Promise<void>
  readonly budget: (runId: string, word: BudgetWord) => Promise<void>
  readonly search: (query: string) => Promise<RunPage>
  readonly codes: () => Promise<readonly CodeCount[]>
  /** The last test results per step, for the draft view. Undefined until a test run has saved results. */
  readonly stepTests: () => Promise<readonly StepTestResult[] | undefined>
}

/** One page of a run search, with the cursor of the next when there is one. */
export interface RunPage {
  readonly runs: readonly FoundRun[]
  readonly next?: string
  readonly filling?: boolean
}

interface Refused {
  readonly sentence: string
  readonly signIn?: string
}

const refusalOf = async (response: Response): Promise<Refused> => {
  const body = (await response.json().catch(() => ({}))) as {
    readonly error?: string
    readonly signIn?: string
  }
  const sentence =
    body.error ?? `The guard answered ${String(response.status)} and gave no sentence.`
  return typeof body.signIn === 'string' ? { sentence, signIn: body.signIn } : { sentence }
}

/** Calls the guard with the held key, and turns a refusal into a GuardRefusal with its sentence. */
export function caller(transport: Transport, hold: KeyHold) {
  return async <T>(url: string, init: RequestInit = {}): Promise<T> => {
    const headers = {
      ...(init.headers as Record<string, string> | undefined),
      ...bearer(hold.current()),
    }
    const response = await transport(url, { ...init, headers }).catch(() => {
      throw new Error(NO_ANSWER)
    })
    if (!response.ok) {
      const { sentence, signIn } = await refusalOf(response)
      if (response.status === 401) hold.refused(sentence)
      throw new GuardRefusal(sentence, response.status, signIn)
    }
    return (await response.json()) as T
  }
}

export function createApi(transport: Transport, hold: KeyHold = new KeyHold()): Api {
  const call = caller(transport, hold)
  const post = <T>(url: string, body: object): Promise<T> =>
    call<T>(url, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    })
  return {
    agents: () => call<AgentsAnswer>('/api/agents'),
    agent: (name) => call<AgentAnswer>(`/api/agents/${encodeURIComponent(name)}`),
    runs: async () => (await call<{ runs: readonly RunRow[] }>('/api/runs')).runs,
    search: (query) => call<RunPage>(`/api/runs?${query}`),
    codes: async () => (await call<{ codes: readonly CodeCount[] }>('/api/runs/codes')).codes,
    stepTests: async () =>
      (await call<{ results?: readonly StepTestResult[] }>('/api/step-tests')).results,
    run: (id) => call<RunAnswer>(`/api/runs/${encodeURIComponent(id)}`),
    approvals: async () =>
      (await call<{ approvals: readonly PendingRow[] }>('/api/approvals')).approvals,
    parked: async () => (await call<{ parked: readonly ParkedRow[] }>('/api/parked')).parked,
    start: async (agent, input) =>
      (await post<{ runId: string }>('/api/runs', { agent, input })).runId,
    answer: async (id, answer) => {
      await post(`/api/approvals/${encodeURIComponent(id)}`, { ...answer, via: 'view' })
    },
    settle: async (runId, settlement) => {
      await post(`/api/parked/${encodeURIComponent(runId)}`, {
        ...settlement,
        by: LOCAL_DEVELOPER,
      })
    },
    budget: async (runId, word) => {
      await post(`/api/runs/${encodeURIComponent(runId)}/budget`, { ...word, by: LOCAL_DEVELOPER })
    },
  }
}

export const guardApi = (): Api =>
  createApi(
    stepUpTransport((url, init) => fetch(url, init), confirmInBrowser),
    keyHold(),
  )
