import type { ApprovalState, RunState, StepState } from './run-state.js'
import { firstLine, touchStep } from './run-state.js'

export type Value = Readonly<Record<string, unknown>>

export interface Ref {
  readonly path: string
  readonly id: string
  readonly kind: string
  readonly title?: string
}

const asRecord = (value: unknown): Value =>
  typeof value === 'object' && value !== null ? (value as Value) : {}

export const stringOf = (value: Value, key: string): string | undefined => {
  const found = value[key]
  return typeof found === 'string' ? found : undefined
}

const stringsOf = (value: Value, key: string): readonly string[] => {
  const found = value[key]
  return Array.isArray(found) ? found.filter((item) => typeof item === 'string') : []
}

export const numberOf = (value: Value, key: string): number | undefined => {
  const found = value[key]
  return typeof found === 'number' ? found : undefined
}

export const refOf = (value: Value, key = 'step'): Ref | undefined => {
  const found = asRecord(value[key])
  const path = stringOf(found, 'path')
  if (path === undefined) return undefined
  const title = stringOf(found, 'title')
  return {
    path,
    id: stringOf(found, 'id') ?? path,
    kind: stringOf(found, 'kind') ?? 'unknown',
    ...(title === undefined ? {} : { title }),
  }
}

const blank = (path: string): ApprovalState => ({
  path,
  status: 'pending',
  approvers: [],
  count: 1,
  shows: {},
  proposed: {},
  canChange: [],
  bound: false,
  notes: [],
})

const setApproval = (
  run: RunState,
  path: string,
  change: (approval: ApprovalState) => ApprovalState,
): RunState => ({
  ...run,
  approvals: { ...run.approvals, [path]: change(run.approvals[path] ?? blank(path)) },
})

const onRef = (run: RunState, value: Value, change: (step: StepState) => StepState): RunState => {
  const ref = refOf(value)
  return ref === undefined ? run : touchStep(run, ref, change)
}

export const stepEvent =
  (change: (value: Value) => (step: StepState) => StepState) =>
  (run: RunState, value: Value): RunState =>
    onRef(run, value, change(value))

const byId = (run: RunState, value: Value): ApprovalState | undefined =>
  Object.values(run.approvals).find((approval) => approval.id === stringOf(value, 'approvalId'))

const pathOf = (run: RunState, value: Value): string | undefined =>
  refOf(value)?.path ?? byId(run, value)?.path

export const requested = (run: RunState, value: Value): RunState => {
  const path = pathOf(run, value)
  if (path === undefined) return run
  const expiresAt = numberOf(value, 'expiresAt')
  const id = stringOf(value, 'approvalId')
  const binds = refOf(value, 'binds')
  return {
    ...setApproval(run, path, (approval) => ({
      ...approval,
      ...(id === undefined ? {} : { id }),
      ...(binds === undefined ? {} : { binds }),
      status: 'pending',
      approvers: stringsOf(value, 'approvers'),
      count: numberOf(value, 'count') ?? 1,
      shows: asRecord(value.shows),
      proposed: asRecord(value.proposed),
      canChange: stringsOf(value, 'canChange'),
      ...(expiresAt === undefined ? {} : { expiresAt }),
    })),
    status: 'waiting',
  }
}

const answerStatus = (value: Value): ApprovalState['status'] =>
  stringOf(value, 'decision') === 'declined' ? 'declined' : 'approved'

export const answered = (run: RunState, value: Value): RunState => {
  const path = pathOf(run, value)
  if (path === undefined) return run
  const by = stringOf(value, 'by')
  const via = stringOf(value, 'via')
  const comment = stringOf(value, 'comment')
  const person = stringOf(value, 'person')
  const answeredAt = typeof value.answeredAt === 'number' ? value.answeredAt : undefined
  return setApproval(run, path, (approval) => ({
    ...approval,
    status: answerStatus(value),
    approved: { ...approval.proposed, ...asRecord(value.change) },
    ...(by === undefined ? {} : { by }),
    ...(via === undefined ? {} : { via }),
    ...(comment === undefined ? {} : { comment }),
    ...(person === undefined ? {} : { person }),
    ...(answeredAt === undefined ? {} : { answeredAt }),
  }))
}

const closed =
  (status: ApprovalState['status']) =>
  (run: RunState, value: Value): RunState => {
    const path = pathOf(run, value)
    if (path === undefined) return run
    const sentence = firstLine(stringOf(value, 'reason') ?? '')
    return setApproval(run, path, (approval) => ({ ...approval, status, sentence }))
  }

export const expired = closed('expired')
export const skipped = closed('skipped')
export const refused = closed('refused')

export const bound = (run: RunState, value: Value): RunState => {
  const path = pathOf(run, value)
  return path === undefined
    ? run
    : setApproval(run, path, (approval) => ({ ...approval, bound: true }))
}

export const noted =
  (note: string) =>
  (run: RunState, value: Value): RunState => {
    const path = pathOf(run, value)
    return path === undefined
      ? run
      : setApproval(run, path, (approval) => ({ ...approval, notes: [...approval.notes, note] }))
  }

/** A channel answer the guard refused, noted against its approval with the channel and the reason. */
export const answerRefused = (run: RunState, value: Value): RunState =>
  noted(
    `a ${stringOf(value, 'via') ?? 'channel'} answer was refused: ${stringOf(value, 'reason') ?? ''}`,
  )(run, value)
