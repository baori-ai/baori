import type { Step } from '@baori/contract'

import { numberedSteps } from './parts/plan-parts.js'
import { grouped, joined } from './plan-lookup.js'
import { firstLine, type ApprovalState, type RunState } from './run-state.js'

export interface Deadline {
  readonly open: boolean
  readonly leftMs: number
}

export const deadlineOf = (approval: ApprovalState, nowMs: number): Deadline | undefined =>
  approval.expiresAt === undefined
    ? undefined
    : {
        open: nowMs < approval.expiresAt,
        leftMs: Math.max(0, approval.expiresAt - nowMs),
      }

const SECOND = 1000
const MINUTE = 60 * SECOND
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const pad = (value: number): string => String(value).padStart(2, '0')

export const clockText = (ms: number): string => {
  const whole = Math.max(0, Math.floor(ms / SECOND))
  return `${pad(Math.floor(whole / 60))}:${pad(whole % 60)}`
}

export const deadlineText = (leftMs: number): string => {
  if (leftMs >= DAY) {
    return `${String(Math.floor(leftMs / DAY))}d ${String(Math.floor((leftMs % DAY) / HOUR))}h left`
  }
  if (leftMs >= HOUR) {
    return `${String(Math.floor(leftMs / HOUR))}h ${String(Math.floor((leftMs % HOUR) / MINUTE))}m left`
  }
  return `${clockText(leftMs)} left`
}

const SETTLED = new Set(['done', 'failed', 'skipped', 'stopped', 'unknown', 'parked'])

export interface StepCount {
  readonly settled: number
  readonly total: number
}

/**
 * Where the run settles each numbered step of the plan: at the step's own path, or, for a step inside a loop, at the
 * loop's, since the loop runs it once for each item.
 */
const settlingPaths = (steps: readonly Step[], prefix = ''): readonly string[] =>
  steps.flatMap((step) => {
    const path = joined(prefix, step.id)
    const inner = grouped(step)
    if (inner === undefined) return [path]
    if (step.kind === 'parallel') return settlingPaths(inner, path)
    return numberedSteps(inner).map(() => path)
  })

/**
 * How many of the plan's numbered steps are settled, out of all of them. Both numbers come from the plan, so a small
 * agent's own steps and a loop's items never make the count pass the total; with no plan both are 0.
 */
export const stepCount = (run: RunState, steps: readonly Step[] = []): StepCount => {
  const paths = settlingPaths(steps)
  const settled = paths.filter((path) => SETTLED.has(run.steps[path]?.status ?? ''))
  return { settled: settled.length, total: paths.length }
}

export const runClockMs = (run: RunState, nowMs: number): number => {
  if (run.startedAt === undefined) return 0
  const end = run.finishedAt ?? nowMs
  return Math.max(0, end - run.startedAt)
}

export const pendingApproval = (run: RunState): ApprovalState | undefined =>
  Object.values(run.approvals).find((approval) => approval.status === 'pending')

const stepSentence = (run: RunState): string | undefined =>
  run.order
    .map((path) => run.steps[path])
    .flatMap((step) =>
      step?.status === 'failed' || step?.status === 'stopped' || step?.status === 'parked'
        ? [step.error ?? step.sentence ?? '']
        : [],
    )
    .find((sentence) => sentence !== '')

export const stoppedSentence = (run: RunState): string | undefined => {
  const sentence = run.sentence ?? stepSentence(run)
  return sentence === undefined ? undefined : firstLine(sentence)
}

export const moneyText = (spend: number | null | undefined, currency?: string): string =>
  spend === null || spend === undefined
    ? 'no spend'
    : `${spend.toFixed(4)} ${currency ?? ''}`.trim()

export const durationText = (ms: number): string =>
  ms < SECOND ? `${String(Math.round(ms))} ms` : clockText(ms)

export const valueText = (value: unknown): string =>
  typeof value === 'string' ? value : JSON.stringify(value, null, 2)

const ANNOUNCED: Readonly<Partial<Record<RunState['status'], string>>> = {
  running: 'The run is going.',
  waiting: 'The run is holding at the approval.',
  parked: 'The run is parked: a person must say whether a write happened.',
  completed: 'The run finished.',
  stopped: 'The run stopped.',
  failed: 'The run failed.',
}

export const announcement = (run: RunState): string => {
  const answered = Object.values(run.approvals).some(
    ({ status }) => status === 'approved' || status === 'declined',
  )
  const base = ANNOUNCED[run.status] ?? ''
  return run.status === 'running' && answered
    ? 'The approval was answered, and the run goes on.'
    : base
}

export const holdPath = (event: {
  readonly type: string
  readonly name?: string
  readonly value?: { readonly step?: { readonly path?: string } }
}): string | undefined =>
  event.type === 'CUSTOM' && (event.name === 'approval.requested' || event.name === 'run.parked')
    ? event.value?.step?.path
    : undefined

export const activePath = (run: RunState): string | undefined =>
  pendingApproval(run)?.path ??
  [...run.order].reverse().find((path) => run.steps[path]?.status === 'running')
