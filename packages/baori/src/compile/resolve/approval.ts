import type { AgentManifest } from '@baori/contract'

import { noApprovers } from '../../errors/declarations.js'
import { listed } from '../../errors/where.js'
import { spokenDuration } from '../../flow/durations.js'
import type { FlowNode } from '../../flow/nodes.js'
import { capital, kebabCase, sentenceCase, spoken } from '../../names.js'
import type { Approval } from '../../steps/Approval.js'
import { conditionCheck } from '../condition/check.js'
import { checkReads } from '../reads.js'
import { compact, schemaAt, type Fields, type JsonSchema } from '../scope.js'
import { slotOf } from '../unit.js'
import { conditionOf, declared, wordsOf, type Request, type Resolved } from './request.js'

const settings = ['approvers', 'count', 'canChange', 'remindAfter', 'escalateAfter', 'escalateTo']
const notChannels = new Set([...settings, 'within'])

/** An approval's entry in agent.yaml, or nothing set when it has none. */
type Entry = Partial<NonNullable<AgentManifest['approvals']>[string]>

/** Who is asked, once resolved from the class and then agent.yaml. */
interface People {
  readonly approvers: readonly string[]
  readonly count: number
  readonly via: Fields
}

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

function withinWords(node: FlowNode, within: unknown): string | undefined {
  if (typeof within !== 'string') return undefined
  return node.within?.words ?? spokenDuration(within)
}

function stopOf(node: FlowNode, within: unknown): Fields | undefined {
  const words = withinWords(node, within)
  return words === undefined ? undefined : { action: 'stop', reason: `no approval within ${words}` }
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

function peopleOf(request: Request, approval: Approval, entry: Entry): People {
  const approvers = approval.approvers.length > 0 ? approval.approvers : entry.approvers
  if (approvers === undefined) {
    throw noApprovers(declared(request, approval.constructor.name), request.line.where.key)
  }
  return { approvers, count: approval.count ?? entry.count ?? 1, via: viaOf(approval, entry) }
}

const approverName = (name: string): string => (name.includes('@') ? name : spoken(name))

/** Who must approve, from the resolved approvers and count: a and b approve, a or b approves. */
function whoOf({ approvers, count }: People): string {
  const names = approvers.map(approverName)
  if (count >= names.length) {
    return `${listed(names)} ${names.length === 1 ? 'approves' : 'approve'}`
  }
  if (count === 1) return `${listed(names, 'or')} approves`
  return `${String(count)} of ${listed(names)} approve`
}

/** An approval's plan title: .title, a title the class wrote, else who approves and by when. */
function titleOf(request: Request, approval: Approval, people: People & Fields): string {
  const { node, where } = request.line
  if (node.title !== undefined) return where.title
  const words = node.condition === undefined ? undefined : wordsOf(request)
  if (where.title !== sentenceCase(approval.constructor.name)) {
    return words === undefined ? where.title : `${where.title} when ${words}`
  }
  const deadline = withinWords(node, people.within)
  const sentence = whoOf(people) + (deadline === undefined ? '' : ` within ${deadline}`)
  if (words !== undefined) return `When ${words}, ${sentence}`
  return /^\S*@/.test(sentence) ? sentence : capital(sentence)
}

/** The line's condition with its check, which only an approval carries: only its false has a reader. */
function checkedCondition(request: Request): Fields | undefined {
  const condition = conditionOf(request, 'when')
  if (condition === undefined) return undefined
  const { source } = slotOf(request.unit, request.line, 'when')
  const check = conditionCheck(source, request.scope)
  return check === undefined ? condition : { ...condition, check }
}

/** Resolves an approval line: approvers and channels from the class, then agent.yaml. */
export function resolveApproval(request: Request, approval: Approval): Resolved {
  const { unit, line } = request
  const key = line.where.key
  const entry: Entry = unit.manifest.approvals?.[key] ?? {}
  const shown = shownOf(request, approval)
  const condition = checkedCondition(request)
  const people = peopleOf(request, approval, entry)
  const timing = timingOf(line.node, entry)
  const step = compact({
    id: key,
    kind: 'approval',
    title: titleOf(request, approval, { ...people, ...timing }),
    approval: kebabCase(approval.constructor.name),
    condition,
    after: line.node.after?.code,
    ...people,
    shows: shown.shows,
    canChange: approval.canChange ?? entry.canChange,
    ...timing,
  })
  return { step, keys: [[key, shown.schema]] }
}
