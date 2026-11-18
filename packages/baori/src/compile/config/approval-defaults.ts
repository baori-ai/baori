import { spokenDuration } from '../../flow/durations.js'
import type { FlowNode } from '../../flow/nodes.js'
import type { Fields } from '../scope.js'
import type { Line, Unit } from '../unit.js'
import { deadlinesOf } from './deadlines.js'
import { notice } from './notices.js'

/** The words of an approval's within, from its line or else from the duration code. */
export function withinWords(node: FlowNode, within: unknown): string | undefined {
  if (typeof within !== 'string') return undefined
  return node.within?.words ?? spokenDuration(within)
}

function stopOf(node: FlowNode, within: unknown): Fields | undefined {
  const words = withinWords(node, within)
  return words === undefined ? undefined : { action: 'stop', reason: `no approval within ${words}` }
}

/** Whether the line or the agent.yaml entry says any of within, remindAfter or escalateAfter. */
function declaresTiming(node: FlowNode, entry: Fields): boolean {
  const declared = [node.within, node.remindAfter, node.escalateAfter]
  return (
    declared.some((one) => one !== undefined) ||
    ['within', 'remindAfter', 'escalateAfter'].some((key) => entry[key] !== undefined)
  )
}

/** The timing deadlines.approval gives, escalating to the entry's escalateTo or else the owner. */
function defaultTiming(unit: Unit, key: string, entry: Fields): Fields {
  const { approval } = deadlinesOf(unit.project.config)
  const owner = unit.manifest.owner?.person
  const escalateTo = entry.escalateTo ?? (owner === undefined ? undefined : [owner])
  const again =
    typeof entry.remindAgainAfter === 'string' ? entry.remindAgainAfter : approval.remindAgainAfter
  const timing = `within ${approval.within}, reminders after ${approval.remindAfter} and ${again}`
  const escalation =
    escalateTo === undefined
      ? `; the escalation after ${approval.escalateAfter} is skipped, because agent.yaml names no owner.person`
      : `, escalation after ${approval.escalateAfter}`
  notice(
    `${unit.name}: the approval ${key} declares no timing, so it takes ${timing}${escalation}.`,
  )
  return {
    remindAfter: approval.remindAfter,
    remindAgainAfter: again,
    escalateAfter: escalateTo === undefined ? undefined : approval.escalateAfter,
    escalateTo,
    within: approval.within,
  }
}

/** The declared reminders: the second one from agent.yaml, only beside a first one. */
function remindersOf(node: FlowNode, entry: Fields): Fields {
  const remindAfter = node.remindAfter?.code ?? entry.remindAfter
  return {
    remindAfter,
    remindAgainAfter: remindAfter === undefined ? undefined : entry.remindAgainAfter,
  }
}

/** An approval's timing: the line, then its agent.yaml entry, and the deadlines config when both say none. */
export function timingOf(unit: Unit, line: Line, entry: Fields): Fields {
  const { node } = line
  const declared = declaresTiming(node, entry)
  const given = declared
    ? {
        ...remindersOf(node, entry),
        escalateAfter: node.escalateAfter?.code ?? entry.escalateAfter,
        escalateTo: entry.escalateTo,
        within: node.within?.code ?? entry.within,
      }
    : defaultTiming(unit, line.where.key, entry)
  return { ...given, otherwise: node.otherwise ?? stopOf(node, given.within) }
}
