import type { Event } from '@baori/contract'

import {
  answered,
  bound,
  expired,
  noted,
  refOf,
  refused,
  requested,
  skipped,
  stepEvent,
  stringOf,
  type Value,
} from './reduce-approval.js'
import { controlApplied } from './controls/control-applied.js'
import { answered as budgetAnswered, answerOf, parkOf } from './budget/park.js'
import { memoryLine, searched, synced } from './notebook/reduce-memory.js'
import { firstLine, type RunState } from './run-state.js'
import { attemptEnded, modelMode, textArrived } from './stream/text.js'

export type CustomName = (Event & { readonly type: 'CUSTOM' })['name']

const stated = (value: Value): string => firstLine(stringOf(value, 'reason') ?? '')

const gateStopped = stepEvent((value) => (step) => {
  const action = (value.action ?? {}) as Value
  return {
    ...step,
    sentence: firstLine(stringOf(action, 'reason') ?? stringOf(action, 'to') ?? ''),
  }
})

const fallbackUsed = stepEvent((value) => (step) => {
  const fallback = refOf(value, 'fallback')
  const error = stringOf(value, 'error')
  return fallback === undefined
    ? step
    : {
        ...step,
        fallback: {
          path: fallback.path,
          ...(error === undefined ? {} : { error: firstLine(error) }),
        },
      }
})

const blocked = stepEvent((value) => (step) => ({ ...step, sentence: stated(value) }))

const written = stepEvent((value) => (step) => {
  const operationId = stringOf(value, 'operationId')
  const outcome = stringOf(value, 'outcome')
  return {
    ...step,
    write: {
      ...(operationId === undefined ? {} : { operationId }),
      ...(outcome === undefined ? {} : { outcome }),
    },
  }
})

const notified = stepEvent((value) => (step) => {
  const channel = stringOf(value, 'channel')
  const to = stringOf(value, 'to')
  const preview = stringOf(value, 'preview')
  return {
    ...step,
    notify: {
      ...(channel === undefined ? {} : { channel }),
      ...(to === undefined ? {} : { to }),
      ...(preview === undefined ? {} : { preview }),
    },
  }
})

const waited = (ended: boolean) =>
  stepEvent((value) => (step) => {
    const span = stringOf(value, 'for')
    return { ...step, wait: { ...(span === undefined ? {} : { for: span }), ended } }
  })

const agentFinished = stepEvent((value) => (step) => {
  const outcome = stringOf(value, 'outcome')
  return outcome === undefined ? step : { ...step, agentOutcome: outcome }
})

const parked = (run: RunState, value: Value): RunState =>
  value.reason === 'budget'
    ? {
        ...run,
        status: 'waiting',
        sentence: firstLine(stringOf(value, 'sentence') ?? ''),
        budget: parkOf(value),
      }
    : {
        ...written(run, { ...value, outcome: 'unknown' }),
        status: 'parked',
        sentence: stated(value),
      }

const budgetRaised = (run: RunState, value: Value): RunState => ({
  ...budgetAnswered(run, answerOf(value, false)),
  status: 'running',
  sentence: `${stringOf(value, 'by') ?? 'someone'} raised the ${stringOf(value, 'envelope') ?? 'run'} ${
    stringOf(value, 'field') ?? 'money'
  } limit from ${String(value.old)} to ${String(value.new)}`,
})

const dataFlow = (run: RunState, value: Value): RunState => {
  const classes = Array.isArray(value.dataClasses) ? (value.dataClasses as string[]) : []
  return stepEvent(() => (step) => ({ ...step, dataClasses: classes }))(run, {
    step: value.to,
  })
}

const costUpdated = (run: RunState, value: Value): RunState => ({ ...run, cost: value.runTotal })

const budgetStopped = (run: RunState, value: Value): RunState => ({
  ...budgetAnswered(run, answerOf(value, true)),
  sentence: stated(value),
})

const same = (run: RunState): RunState => run

const answerRefused = (run: RunState, value: Value): RunState =>
  noted(
    `a ${stringOf(value, 'via') ?? 'channel'} answer was refused: ${stringOf(value, 'reason') ?? ''}`,
  )(run, value)

export const customHandlers: Readonly<
  Record<CustomName, (run: RunState, value: Value) => RunState>
> = {
  'approval.requested': requested,
  'approval.reminded': noted('reminded'),
  'approval.escalated': noted('escalated'),
  'approval.answered': answered,
  'approval.bound': bound,
  'approval.refused': refused,
  'approval.expired': expired,
  'approval.skipped': skipped,
  'gate.stopped': gateStopped,
  'cost.updated': costUpdated,
  'budget.stopped': budgetStopped,
  'budget.raised': budgetRaised,
  'model.attempt': stepEvent(attemptEnded),
  'model.text': stepEvent(textArrived),
  'data.flow': dataFlow,
  'guard.blocked': blocked,
  'notify.sent': notified,
  'agent.started': same,
  'agent.finished': agentFinished,
  'wait.started': waited(false),
  'wait.ended': waited(true),
  'fallback.used': fallbackUsed,
  'write.sent': written,
  'write.reconciled': written,
  'run.parked': parked,
  'connector.called': same,
  'approval.answer_refused': answerRefused,
  'memory.recalled': memoryLine('recall'),
  'memory.remembered': memoryLine('remember'),
  'memory.forgotten': memoryLine('forget'),
  'knowledge.searched': searched,
  'knowledge.synced': synced,
  'eval.scored': same,
  'control.applied': controlApplied,
  'model.mode': modelMode,
}
