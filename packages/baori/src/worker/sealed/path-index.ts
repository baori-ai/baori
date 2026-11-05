import type { Plan } from '@baori/contract'

import { workerPlanMismatch } from '../../errors/worker.js'
import type { FlowNode, Fn } from '../../flow/nodes.js'
import { Agent } from '../../steps/Agent.js'
import { AiStep } from '../../steps/AiStep.js'
import { Approval } from '../../steps/Approval.js'
import { CodeStep } from '../../steps/CodeStep.js'
import { Notification } from '../../steps/Notification.js'
import { Tool } from '../../steps/Tool.js'

/** A step of the plan, as far as the worker reads it. */
interface PlanStep {
  readonly id: string
  readonly kind: string
  readonly reads?: readonly string[]
  readonly input?: unknown
  readonly steps?: readonly PlanStep[]
  readonly orUse?: PlanStep
  readonly plan?: AgentPlan
}

/** A plan or inlined sub-agent plan, as far as the worker reads it. */
interface AgentPlan {
  readonly agent: string
  readonly input?: unknown
  readonly steps: readonly PlanStep[]
  readonly output?: unknown
  readonly outputReads?: readonly string[]
}

/** One step path joined to the flow line it came from. */
export interface StepSlot {
  readonly path: string
  readonly step: PlanStep
  readonly node: FlowNode
  readonly instance: object | undefined
  readonly mapping: Fn | undefined
  /** The class of the sub-agent this step sits in, if it does. */
  readonly inside: string | undefined
}

/** One agent of the plan joined to its class. */
export interface AgentSlot {
  readonly plan: AgentPlan
  readonly agent: Agent
  readonly output: Fn | undefined
}

/** Every path of a plan, and the agent at each sub-agent path, the top one under ''. */
export interface PathIndex {
  readonly agent: string
  readonly steps: ReadonlyMap<string, StepSlot>
  readonly agents: ReadonlyMap<string, AgentSlot>
}

type Pair = readonly [FlowNode, PlanStep]

interface Where {
  readonly prefix: string
  readonly inside?: string
}

interface Zipping {
  readonly top: string
  readonly steps: Map<string, StepSlot>
  readonly agents: Map<string, AgentSlot>
}

const kindsOf: readonly [new () => object, string][] = [
  [Tool, 'tool'],
  [AiStep, 'ai'],
  [CodeStep, 'code'],
  [Agent, 'agent'],
  [Approval, 'approval'],
  [Notification, 'notify'],
]

const expectedKind = (node: FlowNode, instance: object | undefined): string | undefined =>
  instance === undefined ? node.kind : kindsOf.find(([cls]) => instance instanceof cls)?.[1]

const join = (prefix: string, id: string): string => (prefix === '' ? id : `${prefix}.${id}`)

function expectedId(node: FlowNode, instance: object | undefined): string | undefined {
  const key: unknown = instance === undefined ? undefined : Reflect.get(instance, 'key')
  return node.id ?? (typeof key === 'string' ? key : undefined)
}

function lineName(node: FlowNode | undefined): string {
  if (node === undefined) return 'its last line'
  const instance = node.target === undefined ? undefined : new node.target()
  return expectedId(node, instance) ?? node.kind
}

function checkLine(z: Zipping, [node, step]: Pair, at: string): object | undefined {
  const instance = node.target === undefined ? undefined : new node.target()
  const kind = expectedKind(node, instance)
  if (kind !== step.kind) {
    throw workerPlanMismatch(
      z.top,
      at,
      `the plan has a ${step.kind} step, the flow a ${String(kind)} line`,
    )
  }
  const id = expectedId(node, instance)
  if (id !== undefined && id !== step.id) {
    throw workerPlanMismatch(z.top, at, `the flow names this line ${id}`)
  }
  if ((node.fallback === undefined) !== (step.orUse === undefined)) {
    throw workerPlanMismatch(z.top, at, 'the plan and the flow differ on its fallback')
  }
  return instance
}

function zipFallback(z: Zipping, slot: StepSlot): void {
  const { node, step, path, mapping, inside } = slot
  if (node.fallback === undefined || step.orUse === undefined) return
  const fallback = {
    ...slot,
    step: step.orUse,
    node: { kind: 'step' as const, line: node.line, target: node.fallback },
  }
  const at = join(path, step.orUse.id)
  z.steps.set(at, { ...fallback, path: at, instance: new node.fallback(), mapping, inside })
}

function zipLine(z: Zipping, pair: Pair, where: Where): void {
  const [node, step] = pair
  const path = join(where.prefix, step.id)
  const instance = checkLine(z, pair, path)
  const slot = { path, step, node, instance, mapping: node.map, inside: where.inside }
  z.steps.set(path, slot)
  zipFallback(z, slot)
  zipLines(z, [node.entries ?? [], step.steps ?? []], { ...where, prefix: path })
  if (instance instanceof Agent && step.plan !== undefined) {
    zipAgent(z, instance, { path, plan: step.plan })
  }
}

function zipLines(
  z: Zipping,
  [nodes, steps]: [readonly FlowNode[], readonly PlanStep[]],
  where: Where,
): void {
  if (nodes.length !== steps.length) {
    const named = steps[nodes.length]?.id ?? lineName(nodes[steps.length])
    throw workerPlanMismatch(
      z.top,
      join(where.prefix, named),
      `the plan has ${String(steps.length)} steps here, the flow ${String(nodes.length)} lines`,
    )
  }
  steps.forEach((step, line) => {
    const node = nodes[line]
    if (node !== undefined) zipLine(z, [node, step], where)
  })
}

function zipAgent(
  z: Zipping,
  agent: Agent,
  { path, plan }: { path: string; plan: AgentPlan },
): void {
  const record = agent.flow().record()
  z.agents.set(path, { plan, agent, output: record.output })
  const inside = path === '' ? {} : { inside: agent.constructor.name }
  zipLines(z, [record.nodes, plan.steps], { prefix: path, ...inside })
}

/** Joins a compiled plan to its agent's flow, or stops naming the step that does not fit. */
export function buildIndex(plan: Plan, agent: Agent): PathIndex {
  const shaped = plan as unknown as AgentPlan
  const z: Zipping = { top: agent.constructor.name, steps: new Map(), agents: new Map() }
  zipAgent(z, agent, { path: '', plan: shaped })
  return { agent: shaped.agent, steps: z.steps, agents: z.agents }
}
