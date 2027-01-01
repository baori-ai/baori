import type { Event } from '@baori/contract'

import {
  answered,
  answerRefused,
  bound,
  expired,
  noted,
  refused,
  requested,
  skipped,
  stepEvent,
  stringOf,
  type Value,
} from './reduce-approval.js'
import {
  agentFinished,
  blocked,
  fallbackUsed,
  gateStopped,
  notified,
  waited,
  written,
} from './events/step-events.js'
import { controlApplied } from './controls/control-applied.js'
import {
  answered as budgetAnswered,
  answerOf,
  finishOf,
  parkOf,
  stopAfter,
  stopWaits,
} from './budget/park.js'
import { memoryLine, searched, synced } from './notebook/reduce-memory.js'
import { firstLine, type RunState } from './run-state.js'
import { attemptEnded, modelMode, textArrived } from './stream/text.js'

type CustomName = (Event & { readonly type: 'CUSTOM' })['name']

const stated = (value: Value): string => firstLine(stringOf(value, 'reason') ?? '')

const parked = (run: RunState, value: Value): RunState => {
  const said = stringOf(value, 'sentence')
  if (value.reason === 'budget')
    return { ...run, status: 'waiting', sentence: firstLine(said ?? ''), budget: parkOf(value) }
  const held =
    value.reason === 'version-unavailable'
      ? run
      : stopWaits(written(run, { ...value, outcome: 'unknown' }), true)
  return { ...held, status: 'parked', sentence: firstLine(said ?? stated(value)) }
}

const budgetFinishAllowed = (run: RunState, value: Value): RunState => ({
  ...budgetAnswered(run, finishOf(value)),
  status: 'running',
  sentence: `${stringOf(value, 'by') ?? 'someone'} let the parked step finish, and the run ends after it`,
})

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
  ...budgetAnswered(run, stopAfter(run.budget?.answer, answerOf(value, true))),
  sentence: stated(value),
})

const same = (run: RunState): RunState => run

type Handlers = Readonly<Record<CustomName, (run: RunState, value: Value) => RunState>>
export const customHandlers: Handlers = {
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
  'budget.finish_allowed': budgetFinishAllowed,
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
  'loop.checkpoint': same,
  'work.near_ceiling': same,
  'loop.restarted': same,
  'research.round': same,
  'lesson.proposed': same,
  'lesson.answered': same,
  'lesson.applied': same,
  'lesson.rewrite_failed': same,
  'lesson.ticketed': same,
  'entry.undone': same,
  'picture.filed': same,
  'thing.stuck': same,
  'happening.unhandled': same,
}
