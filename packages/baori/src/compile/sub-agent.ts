import { walkPlan, type AgentManifest, type Envelope, type Plan, type Step } from '@baori/contract'

import { subAgentWider, undeclared, type Declared } from '../errors/declarations.js'
import { kebabCase } from '../names.js'
import type { Agent } from '../steps/Agent.js'
import type { Request, Resolved } from './resolve/request.js'
import { common, conditionOf, wiringOf } from './resolve/request.js'
import { compact } from './scope.js'
import type { Unit } from './unit.js'

const ranks = { low: 0, medium: 1, high: 2 } as const

type ToolStep = Extract<Step, { kind: 'tool' }>

/**
 * The hosts the parent lets a sub-agent's tool step reach: what agent.yaml narrows that tool to,
 * or else the hosts of the step's connection when the parent grants it.
 */
function parentReach(unit: Unit, step: ToolStep): readonly string[] {
  const entry = unit.manifest.tools?.[step.tool]
  if (entry !== undefined && typeof entry !== 'string' && entry.hosts !== undefined)
    return entry.hosts
  const connection = step.connection
  if (connection === undefined) return []
  const granted = (unit.manifest.connections ?? []).some((grant) =>
    grant.startsWith(`${connection}:`),
  )
  return granted ? (unit.project.connections.connections[connection]?.hosts ?? []) : []
}

const measures: readonly ((envelope: Envelope) => number | undefined)[] = [
  (envelope) => envelope.money?.amount,
  (envelope) => envelope.steps,
  (envelope) => envelope.tokens,
]

function envelopeExcess(child: Envelope | undefined, parent: Envelope | undefined): boolean {
  if (child === undefined || parent === undefined) return false
  return measures.some((measure) => (measure(child) ?? 0) > (measure(parent) ?? Infinity))
}

function excessOf(unit: Unit, plan: Plan, child: AgentManifest): string | undefined {
  let outside: string | undefined
  walkPlan(plan, (step) => {
    if (step.kind !== 'tool' || outside !== undefined) return
    const reach = parentReach(unit, step)
    outside = (step.hosts ?? []).find((host) => !reach.includes(host))
  })
  if (outside !== undefined) return `it reaches ${outside}, which ${unit.cls} does not`
  if (ranks[child.risk] > ranks[unit.manifest.risk]) {
    return `its risk ${child.risk} is above ${unit.manifest.risk}`
  }
  const budget = unit.manifest.budget
  const wider = ['run', 'month'] as const
  const period = wider.find((name) => envelopeExcess(child.budget?.[name], budget?.[name]))
  return period === undefined ? undefined : `its ${period} budget is above ${unit.cls}'s`
}

/** Resolves a sub-agent line: its plan inline, its permissions within the parent's. */
export function resolveAgentStep(request: Request, agent: Agent): Resolved {
  const { unit, line } = request
  const cls = agent.constructor.name
  const name = kebabCase(cls)
  const manifestFile = unit.project.manifestFile
  const who: Declared = { cls, agent: unit.name, manifest: manifestFile(unit.name) }
  const declaredAgents = (unit.manifest.agents ?? []).map((entry) => entry.split('@')[0])
  if (!declaredAgents.includes(name)) throw undeclared(who, { name, section: 'agents' })
  const plan = request.inline(agent, line) as unknown as Plan
  const excess = excessOf(unit, plan, unit.project.manifest(name))
  if (excess !== undefined) {
    throw subAgentWider({ cls, agent: name, manifest: manifestFile(name) }, unit.cls, excess)
  }
  const wiring = wiringOf(request, plan.input)
  const step = compact({
    ...common(line),
    kind: 'agent',
    agent: name,
    condition: conditionOf(request, 'when'),
    reads: wiring.reads,
    plan,
  })
  return { step, keys: [[line.where.key, plan.output]], wiring }
}
