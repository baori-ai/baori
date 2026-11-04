import { noApprovers } from '../../errors/declarations.js'
import { spokenDuration } from '../../flow/durations.js'
import type { FlowNode } from '../../flow/nodes.js'
import { kebabCase } from '../../names.js'
import type { Approval } from '../../steps/Approval.js'
import { conditionWords } from '../condition-label.js'
import { checkReads } from '../reads.js'
import { compact, schemaAt, type Fields, type JsonSchema } from '../scope.js'
import { slotOf } from '../unit.js'
import { conditionOf, declared, type Request, type Resolved } from './request.js'

const settings = ['approvers', 'count', 'canChange', 'remindAfter', 'escalateAfter', 'escalateTo']
const notChannels = new Set([...settings, 'within'])

interface Shown {
  readonly shows: readonly string[]
  readonly schema: JsonSchema
}

function shownOf(request: Request, approval: Approval): Shown {
  const { unit, line, scope } = request
  if (approval.show === undefined) return { shows: [], schema: { type: 'object', properties: {} } }
  const { reads, fields } = slotOf(unit, line, 'show')
  checkReads(line.where, reads, scope)
  const properties = Object.entries(fields).map(([field, path]) => [field, schemaAt(scope, path)])
  return { shows: reads, schema: { type: 'object', properties: Object.fromEntries(properties) } }
}

function viaOf(approval: Approval, entry: Fields): Fields {
  if (approval.via !== undefined) return approval.via
  return Object.fromEntries(Object.entries(entry).filter(([key]) => !notChannels.has(key)))
}

function stopOf(node: FlowNode, within: unknown): Fields | undefined {
  if (typeof within !== 'string') return undefined
  const words = node.within?.words ?? spokenDuration(within)
  return { action: 'stop', reason: `no approval within ${words}` }
}

function timingOf(node: FlowNode, entry: Fields): Fields {
  const within = node.within?.code ?? entry.within
  return {
    remindAfter: node.remindAfter?.code ?? entry.remindAfter,
    escalateAfter: node.escalateAfter?.code ?? entry.escalateAfter,
    escalateTo: entry.escalateTo,
    within,
    otherwise: node.otherwise ?? stopOf(node, within),
  }
}

function peopleOf(request: Request, approval: Approval, entry: Fields): Fields {
  const approvers = approval.approvers.length > 0 ? approval.approvers : entry.approvers
  if (approvers === undefined) {
    throw noApprovers(declared(request, approval.constructor.name), request.line.where.key)
  }
  return { approvers, count: approval.count ?? entry.count ?? 1, via: viaOf(approval, entry) }
}

/** An approval's title once its condition has passed: .title, else class title and condition. */
function titleOf(request: Request): string {
  const { unit, line } = request
  const { node, where } = line
  if (node.title !== undefined || node.condition === undefined) return where.title
  const { source, reads } = slotOf(unit, line, 'when')
  const words = node.condition.label ?? conditionWords(source, reads)
  return words.trim() === '' ? where.title : `${where.title} when ${words}`
}

/** Resolves an approval line: approvers and channels from the class, then agent.yaml. */
export function resolveApproval(request: Request, approval: Approval): Resolved {
  const { unit, line } = request
  const key = line.where.key
  const entry: Fields = unit.manifest.approvals?.[key] ?? {}
  const shown = shownOf(request, approval)
  const condition = conditionOf(request, 'when')
  const step = compact({
    id: key,
    kind: 'approval',
    title: titleOf(request),
    approval: kebabCase(approval.constructor.name),
    condition,
    after: line.node.after?.code,
    ...peopleOf(request, approval, entry),
    shows: shown.shows,
    canChange: approval.canChange ?? entry.canChange,
    ...timingOf(line.node, entry),
  })
  return { step, keys: [[key, shown.schema]] }
}
