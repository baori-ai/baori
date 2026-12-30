import type { Actor } from './actor.js'
import type { BudgetPark } from './budget/park.js'
import { withEntry, withItem } from './fold/fold.js'
import type { NotebookLine, ShelfSearch, ShelfSync } from './notebook/reduce-memory.js'
import type { StreamText } from './stream/text.js'
export const stepStatuses = [
  'running',
  'waiting',
  'done',
  'failed',
  'skipped',
  'stopped',
  'unknown',
  'parked',
] as const

export type StepStatus = (typeof stepStatuses)[number]

export interface StepState {
  readonly path: string
  readonly id: string
  readonly kind: string
  readonly title?: string
  readonly status: StepStatus
  readonly starts: number
  readonly tries: number
  readonly input?: unknown
  readonly hasInput: boolean
  readonly output?: unknown
  readonly hasOutput: boolean
  readonly reads: readonly string[]
  readonly readsPartial: boolean
  readonly error?: string
  readonly durationMs?: number
  readonly cost?: unknown
  readonly untrusted: boolean
  readonly fallback?: { readonly path: string; readonly error?: string }
  readonly sentence?: string
  readonly write?: { readonly operationId?: string; readonly outcome?: string }
  readonly notify?: { readonly channel?: string; readonly to?: string; readonly preview?: string }
  readonly wait?: { readonly for?: string; readonly ended: boolean }
  readonly agentOutcome?: string
  /** The waiting mode the guard picked for an AI step, from model.mode, and why it runs live when it could not wait. */
  readonly modelMode?: { readonly mode: string; readonly reason?: string }
  readonly dataClasses: readonly string[]
  readonly moving: boolean
  readonly stream?: StreamText
}

type ApprovalStatus = 'pending' | 'approved' | 'declined' | 'expired' | 'skipped' | 'refused'

export interface BindsRef {
  readonly path: string
  readonly title?: string
}

export interface ApprovalState {
  readonly path: string
  readonly id?: string
  readonly status: ApprovalStatus
  readonly approvers: readonly string[]
  readonly count: number
  readonly shows: Readonly<Record<string, unknown>>
  readonly proposed: Readonly<Record<string, unknown>>
  readonly approved?: Readonly<Record<string, unknown>>
  readonly canChange: readonly string[]
  readonly expiresAt?: number
  readonly by?: string
  /** The verified person a console sign-in named, and when they answered, for an answer given signed in. */
  readonly person?: string
  readonly answeredAt?: number
  readonly via?: string
  readonly comment?: string
  readonly sentence?: string
  readonly bound: boolean
  readonly binds?: BindsRef
  readonly notes: readonly string[]
}

export type RunStatus =
  'idle' | 'running' | 'waiting' | 'parked' | 'queued' | 'held' | 'completed' | 'stopped' | 'failed'

export interface RunState {
  readonly lastSeq: number
  readonly runId?: string
  /** The sentence that says this is an AI agent, on the first run of a conversation. */
  readonly disclosure?: string
  readonly agent?: string
  readonly version?: string
  readonly mode?: string
  readonly actor?: Actor
  readonly input?: unknown
  readonly status: RunStatus
  readonly startedAt?: number
  readonly lastAt?: number
  readonly finishedAt?: number
  readonly steps: Readonly<Record<string, StepState>>
  readonly order: readonly string[]
  readonly approvals: Readonly<Record<string, ApprovalState>>
  readonly output?: unknown
  readonly hasOutput: boolean
  readonly cost?: unknown
  readonly durationMs?: number
  readonly sentence?: string
  readonly stoppedBy?: string
  readonly unknown: readonly string[]
  readonly snapshot?: unknown
  readonly messages: number
  readonly budget?: BudgetPark
  readonly notebook?: readonly NotebookLine[]
  readonly bookshelf?: readonly ShelfSearch[]
  readonly shelfSynced?: readonly ShelfSync[]
}

export const emptyRun: RunState = {
  lastSeq: 0,
  status: 'idle',
  steps: {},
  order: [],
  approvals: {},
  hasOutput: false,
  unknown: [],
  messages: 0,
}

export const firstLine = (text: string): string => text.replace(/\n[\s\S]*$/, '').trim()

export function touchStep(
  run: RunState,
  ref: {
    readonly path: string
    readonly id: string
    readonly kind: string
    readonly title?: string
  },
  change: (step: StepState) => StepState,
): RunState {
  const known = run.steps[ref.path]
  const base: StepState = known ?? {
    path: ref.path,
    id: ref.id,
    kind: ref.kind,
    status: 'running',
    starts: 0,
    tries: 0,
    hasInput: false,
    hasOutput: false,
    reads: [],
    readsPartial: false,
    untrusted: false,
    dataClasses: [],
    moving: false,
    ...(ref.title === undefined ? {} : { title: ref.title }),
  }
  return {
    ...run,
    steps: withEntry(run.steps, ref.path, change(base)),
    order: known === undefined ? withItem(run.order, ref.path) : run.order,
  }
}

export const isLive = (status: RunStatus): boolean =>
  status === 'running' || status === 'waiting' || status === 'parked'
