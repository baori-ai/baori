import type { Event } from '@baori/contract'

import { stopWaits } from './budget/park.js'
import { customHandlers } from './custom-events.js'
import { folding } from './fold/fold.js'
import { isLiveOnly } from './stream/text.js'
import { emptyRun, firstLine, touchStep, type RunState, type StepState } from './run-state.js'

type EventOf<T extends Event['type']> = Event & { readonly type: T }
type HandlerTable = {
  readonly [T in Event['type']]: (run: RunState, event: EventOf<T>) => RunState
}

const asHeld = (run: RunState): RunState['status'] =>
  Object.values(run.approvals).some((approval) => approval.status === 'pending')
    ? 'waiting'
    : 'running'

const started = (step: StepState, event: EventOf<'STEP_STARTED'>): StepState => ({
  ...step,
  status: 'running',
  starts: step.starts + 1,
  tries: Math.max(step.tries, event.step.attempt ?? 1),
  reads: event.reads ?? step.reads,
  readsPartial: event.readsPartial ?? step.readsPartial,
  ...('input' in event ? { input: event.input, hasInput: true } : {}),
})

const finished = (step: StepState, event: EventOf<'STEP_FINISHED'>): StepState => ({
  ...step,
  status: event.status,
  moving: false,
  tries: Math.max(step.tries, event.step.attempt ?? 1),
  untrusted: event.untrusted ?? step.untrusted,
  ...('output' in event ? { output: event.output, hasOutput: true } : {}),
  ...(event.error === undefined ? {} : { error: firstLine(event.error) }),
  ...(event.durationMs === undefined ? {} : { durationMs: event.durationMs }),
  ...(event.cost === undefined ? {} : { cost: event.cost }),
})

const setMoving = (run: RunState, path: string | undefined, moving: boolean): RunState => {
  const step = path === undefined ? undefined : run.steps[path]
  return step === undefined ? run : touchStep(run, step, (known) => ({ ...known, moving }))
}

const pathOfCall = (toolCallId: string): string => toolCallId.split('#')[0] ?? toolCallId

const outcomeStatus = (outcome: EventOf<'RUN_FINISHED'>['outcome']): RunState['status'] => outcome

const handlers: HandlerTable = {
  RUN_STARTED: (run, event) => ({
    ...run,
    runId: event.runId,
    agent: event.agent,
    version: event.version,
    mode: event.mode,
    ...('actor' in event ? { actor: event.actor } : {}),
    status: 'running',
    startedAt: event.timestamp,
    ...('input' in event ? { input: event.input } : {}),
    ...(event.disclosure === undefined ? {} : { disclosure: event.disclosure }),
  }),
  RUN_FINISHED: (run, event) => ({
    ...stopWaits(run, false),
    status: outcomeStatus(event.outcome),
    finishedAt: event.timestamp,
    ...('result' in event ? { output: event.result, hasOutput: true } : {}),
    ...(event.cost === undefined ? {} : { cost: event.cost }),
    ...(event.durationMs === undefined ? {} : { durationMs: event.durationMs }),
    ...(event.stoppedBy === undefined ? {} : { stoppedBy: event.stoppedBy.path }),
  }),
  RUN_ERROR: (run, event) => ({
    ...run,
    status: 'failed',
    finishedAt: event.timestamp,
    sentence: firstLine(event.message),
  }),
  STEP_STARTED: (run, event) => ({
    ...touchStep(run, event.step, (step) => started(step, event)),
    status: asHeld(run),
  }),
  STEP_FINISHED: (run, event) => touchStep(run, event.step, (step) => finished(step, event)),
  TOOL_CALL_START: (run, event) => setMoving(run, event.step?.path, true),
  TOOL_CALL_ARGS: (run) => run,
  TOOL_CALL_END: (run) => run,
  TOOL_CALL_RESULT: (run, event) => setMoving(run, pathOfCall(event.toolCallId), false),
  TEXT_MESSAGE_START: (run) => run,
  TEXT_MESSAGE_CONTENT: (run) => ({ ...run, messages: run.messages + 1 }),
  TEXT_MESSAGE_END: (run) => run,
  STATE_SNAPSHOT: (run, event) => ({ ...run, snapshot: event.snapshot }),
  CUSTOM: (run, event) => {
    const handler = customHandlers[event.name]
    return (
      (handler as typeof handler | undefined)?.(run, event.value) ?? markUnknown(run, event.name)
    )
  },
}

const markUnknown = (run: RunState, name: string): RunState => ({
  ...run,
  unknown: [...run.unknown, name],
})

const seqOf = (event: Event, run: RunState): number => event.seq ?? run.lastSeq + 1

export function reduceRun(run: RunState, event: Event): RunState {
  if (isLiveOnly(event)) return handlers.CUSTOM(run, event)
  const seq = seqOf(event, run)
  if (seq <= run.lastSeq) return run
  const handler = handlers[event.type] as ((held: RunState, seen: Event) => RunState) | undefined
  const next = handler?.(run, event) ?? markUnknown(run, event.type)
  return { ...next, lastSeq: seq, lastAt: event.timestamp }
}

export const reduceAll = (events: readonly Event[], from: RunState = emptyRun): RunState =>
  folding(() => events.reduce(reduceRun, from))
