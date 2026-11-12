import type { FlowNode } from '../../flow/nodes.js'
import { Knowledge } from '../../knowledge/Knowledge.js'
import { Memory } from '../../memory/Memory.js'
import { storeKey } from '../../memory/store-key.js'
import { Agent } from '../../steps/Agent.js'
import { AiStep } from '../../steps/AiStep.js'
import { Approval } from '../../steps/Approval.js'
import { CodeStep } from '../../steps/CodeStep.js'
import { Notification } from '../../steps/Notification.js'
import { Tool } from '../../steps/Tool.js'

const kindsOf: readonly [new () => object, string][] = [
  [Tool, 'tool'],
  [AiStep, 'ai'],
  [CodeStep, 'code'],
  [Agent, 'agent'],
  [Approval, 'approval'],
  [Notification, 'notify'],
  [Memory, 'memory'],
  [Knowledge, 'knowledge'],
]

/** The plan step kind a flow line compiles to. */
export const expectedKind = (node: FlowNode, instance: object | undefined): string | undefined =>
  instance === undefined ? node.kind : kindsOf.find(([cls]) => instance instanceof cls)?.[1]

/** The step id a flow line compiles to, when the line names one. */
export function expectedId(node: FlowNode, instance: object | undefined): string | undefined {
  const key: unknown = instance === undefined ? undefined : Reflect.get(instance, 'key')
  const own = typeof key === 'string' ? key : undefined
  if (own !== undefined && (node.kind === 'memory' || node.kind === 'knowledge')) {
    return storeKey(node, own)
  }
  return node.id ?? own
}
