/**
 * The C8 projection of a built project: what each agent does, reaches and may spend, read from its compiled plan and
 * never from a sentence the AI wrote. The derivation is the one the projection kit of @baori/contract writes, so the
 * laptop and the connector derive the same projection from the same plans.
 */
import type { Plan, Release } from '@baori/contract'

import { releaseNoBudget } from './release-errors.js'

type Json = Readonly<Record<string, unknown>>
type Projected = Release['projection']['agents'][number]

const isJson = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const stepsOf = (node: unknown): Json[] => {
  if (Array.isArray(node)) return node.flatMap(stepsOf)
  if (!isJson(node)) return []
  const nested = Object.values(node).flatMap(stepsOf)
  return typeof node.id === 'string' && typeof node.kind === 'string' ? [node, ...nested] : nested
}

const classesIn = (node: unknown): string[] => {
  if (Array.isArray(node)) return node.flatMap(classesIn)
  if (!isJson(node)) return []
  return Object.entries(node).flatMap(([key, value]) => [
    ...(key === 'dataClass' && typeof value === 'string' ? [value] : []),
    ...(key === 'dataClasses' && Array.isArray(value) ? value.map(String) : []),
    ...classesIn(value),
  ])
}

const DATA_CLASSES = ['public', 'internal', 'personal', 'secret'] as const

const sorted = (values: Iterable<string>): string[] => [...new Set(values)].sort()
const strings = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : [])

/** The ISO 4217 currencies whose minor unit is not a hundredth: none at all, or a thousandth. */
const noMinorUnit = new Set(
  'BIF CLP DJF GNF ISK JPY KMF KRW PYG RWF UGX UYI VND VUV XAF XOF XPF'.split(' '),
)
const thousandths = new Set('BHD IQD JOD KWD LYD OMR TND'.split(' '))

/** How many minor units one unit of a currency holds: 1 for JPY, 1000 for KWD, 100 for the rest. */
const unitsOf = (currency: string): number => {
  if (noMinorUnit.has(currency)) return 1
  return thousandths.has(currency) ? 1000 : 100
}

const minor = (money: unknown): { amount_minor: number; currency: string } | undefined => {
  if (!isJson(money)) return undefined
  const currency = String(money.currency)
  return { amount_minor: Math.round(Number(money.amount) * unitsOf(currency)), currency }
}

const SECONDS: Readonly<Record<string, number>> = { s: 1, m: 60, h: 3600, d: 86400 }

const seconds = (within: unknown): number => {
  const match = /^(\d+)([smhd])$/u.exec(String(within))
  return Number(match?.[1]) * (SECONDS[match?.[2] ?? 's'] ?? 1)
}

const sentence = (text: unknown): { text: string; by: 'person' } => ({
  text: String(text),
  by: 'person',
})

const approvalOf = (step: Json): Projected['approvals'][number] => ({
  step: String(step.approval),
  who: strings(step.approvers).join(','),
  channel: sorted(
    Object.entries(isJson(step.via) ? step.via : {}).flatMap(([key, value]) =>
      value === false ? [] : [key],
    ),
  ).join(','),
  within_s: seconds(step.within),
  required_count: Number(step.count),
})

const grantOf = (step: Json): string => `${String(step.connection)}/${String(step.tool)}`

const toolsOf = (tools: readonly Json[]): Projected['tools'] =>
  sorted(tools.map(grantOf)).map((name) => ({
    name,
    access: tools.find((step) => grantOf(step) === name)?.access === 'write' ? 'write' : 'read',
  }))

const connectionsOf = (plan: Json, tools: readonly Json[]): Projected['connections'] =>
  sorted(strings(plan.connections).map((grant) => grant.split(':')[0] ?? grant)).map((name) => ({
    name,
    keys: sorted(
      tools.filter((step) => step.connection === name).flatMap((s) => strings(s.secrets)),
    ),
  }))

const budgetOf = (plan: Json): Projected['budget'] => {
  const budget = isJson(plan.budget) ? plan.budget : {}
  const run = isJson(budget.run) ? minor(budget.run.money) : undefined
  const month = isJson(budget.month) ? minor(budget.month.money) : undefined
  if (run === undefined) throw releaseNoBudget(String(plan.agent))
  return {
    per_run: run,
    ...(month === undefined ? {} : { per_month: month }),
  }
}

const manifestOf = (plan: Json): Pick<Projected, 'job' | 'success' | 'never'> => {
  const manifest = isJson(plan.manifest) ? plan.manifest : {}
  const success = strings(manifest.success)
  return {
    job: sentence(manifest.job),
    ...(success.length === 0 ? {} : { success: sentence(success.join(' ')) }),
    never: strings(manifest.never).map(sentence),
  }
}

const agentOf = (plan: Json): Projected => {
  const steps = stepsOf(plan.steps)
  const tools = steps.filter((step) => step.kind === 'tool')
  const classes = new Set(classesIn(plan))
  return {
    name: String(plan.agent),
    module: typeof plan.module === 'string' ? plan.module : null,
    steps: steps.length,
    ...manifestOf(plan),
    tools: toolsOf(tools),
    hosts: sorted(tools.flatMap((step) => strings(step.hosts))),
    data_classes: DATA_CLASSES.filter((one) => classes.has(one)),
    budget: budgetOf(plan),
    approvals: steps.filter((step) => step.kind === 'approval').map(approvalOf),
    connections: connectionsOf(plan, tools),
  }
}

/** The projection of compiled plans: one agent per plan, sorted by agent name. */
export function projectionOf(plans: readonly Plan[]): Release['projection'] {
  const agents = (plans as readonly unknown[]).filter(isJson)
  return {
    agents: [...agents].sort((a, b) => String(a.agent).localeCompare(String(b.agent))).map(agentOf),
  }
}
