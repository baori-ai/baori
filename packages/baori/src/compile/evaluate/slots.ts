import type { FlowNode } from '../../flow/nodes.js'
import { Agent } from '../../steps/Agent.js'
import { Approval } from '../../steps/Approval.js'
import { Notification } from '../../steps/Notification.js'

/** One function to evaluate and where it sits. */
export interface Slot {
  readonly ref: string
  readonly fn: (c: unknown) => unknown
}

type Call = (c: unknown) => unknown

/** The reference of a line: 3, 3.2 for an entry, 4>2 inside a sub-agent. */
export function refOf(prefix: string, node: FlowNode, parent?: number): string {
  return parent === undefined
    ? `${prefix}${String(node.line)}`
    : `${prefix}${String(parent)}.${String(node.line)}`
}

function ownSlots(ref: string, node: FlowNode, instance: object | undefined): Slot[] {
  const slots: Slot[] = []
  if (node.map !== undefined) slots.push({ ref: `${ref}/with`, fn: node.map as Call })
  if (node.condition !== undefined)
    slots.push({ ref: `${ref}/when`, fn: node.condition.fn as Call })
  if (node.about !== undefined) slots.push({ ref: `${ref}/about`, fn: node.about as Call })
  if (node.question !== undefined) slots.push({ ref: `${ref}/for`, fn: node.question as Call })
  if (node.list !== undefined) slots.push({ ref: `${ref}/list`, fn: node.list as Call })
  if (instance instanceof Approval && instance.show !== undefined) {
    slots.push({ ref: `${ref}/show`, fn: (c) => instance.show?.(c as never) })
  }
  if (instance instanceof Notification && instance.message !== undefined) {
    slots.push({ ref: `${ref}/message`, fn: (c) => instance.message?.(c as never) })
  }
  return slots
}

function nodeSlots(prefix: string, node: FlowNode, parent?: number): Slot[] {
  const ref = refOf(prefix, node, parent)
  const instance = node.target === undefined ? undefined : new node.target()
  const inner = (node.entries ?? []).flatMap((entry) => nodeSlots(prefix, entry, node.line))
  const sub = instance instanceof Agent ? agentSlots(instance, `${ref}>`) : []
  return [...ownSlots(ref, node, instance), ...inner, ...sub]
}

/** Every function an agent's flow records, in a fixed order, sub-agents included. */
export function agentSlots(agent: Agent, prefix = ''): Slot[] {
  const record = agent.flow().record()
  const slots = record.nodes.flatMap((node) => nodeSlots(prefix, node))
  if (record.output === undefined) return slots
  return [...slots, { ref: `${prefix}output`, fn: record.output as Call }]
}
