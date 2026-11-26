/**
 * Writes the projection kit, conformance/projection/cases.json: compiled plans, entries and tools in (what an image
 * holds under /var/task), the C8 projection out. baori release derives the projection on the laptop and the connector
 * re-derives it from the built or pulled image; both run these cases, so they never disagree. The rules below are the
 * whole derivation. Run: npx tsx scripts/make-projection-kit.ts [output path].
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { format, resolveConfig } from 'prettier'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const kitFile = fileURLToPath(new URL('../conformance/projection/cases.json', import.meta.url))
const outFile = process.argv[2] ?? kitFile

const rules = [
  'One agent per compiled plan, sorted by plan.agent; name is plan.agent and module is plan.module or null.',
  'steps counts every step object, nested ones included: each object with id and kind inside any list of the plan steps.',
  'job is {text: manifest.job, by: person}; success is {text: manifest.success joined by one space, by: person} when the list is not empty, else absent; never is each manifest.never as {text, by: person}.',
  'tools are the tool steps as {name: <connection>/<tool>, access}, unique, sorted by name.',
  'hosts are the hosts of the tool steps, unique and sorted.',
  'data_classes are the classes public, internal, personal and secret, in that order, that occur as a dataClass or in a dataClasses list anywhere in the plan.',
  'budget.per_run is plan.budget.run.money in minor units (amount times 100, rounded); per_month is plan.budget.month.money the same way when present.',
  'approvals are the approval steps in plan order: {step: approval, who: approvers joined by a comma, channel: the keys of via that are set, sorted and joined by a comma, within_s: within in seconds, required_count: count}.',
  'connections are the names before the colon of plan.connections, unique and sorted, each with keys: the secrets of its tool steps, unique and sorted.',
  'entries.json and tools.json do not change the projection; they are inputs so a later rule that reads them changes this kit first.',
]

const stepsOf = (node: unknown): Json[] => {
  if (Array.isArray(node)) return node.flatMap(stepsOf)
  if (typeof node !== 'object' || node === null) return []
  const own = node as Json
  const nested = Object.values(own).flatMap(stepsOf)
  return typeof own.id === 'string' && typeof own.kind === 'string' ? [own, ...nested] : nested
}
const classesIn = (node: unknown, found: Set<string>): Set<string> => {
  if (Array.isArray(node)) node.forEach((item) => classesIn(item, found))
  else if (typeof node === 'object' && node !== null) {
    for (const [key, value] of Object.entries(node)) {
      if (key === 'dataClass' && typeof value === 'string') found.add(value)
      if (key === 'dataClasses' && Array.isArray(value))
        value.forEach((one) => found.add(String(one)))
      classesIn(value, found)
    }
  }
  return found
}
const sorted = (values: Iterable<string>): string[] => [...new Set(values)].sort()
const minor = (money: Json | undefined): Json | undefined =>
  money === undefined
    ? undefined
    : { amount_minor: Math.round(Number(money.amount) * 100), currency: money.currency }
const SECONDS: Record<string, number> = { s: 1, m: 60, h: 3600, d: 86400 }
const seconds = (within: unknown): number => {
  const match = /^(\d+)([smhd])$/u.exec(String(within))
  return Number(match?.[1]) * (SECONDS[match?.[2] ?? 's'] ?? 1)
}
const sentence = (text: unknown): Json => ({ text, by: 'person' })

const approvalOf = (step: Json): Json => ({
  step: step.approval,
  who: (step.approvers as string[]).join(','),
  channel: sorted(
    Object.entries((step.via ?? {}) as Json).flatMap(([key, value]) =>
      value === false ? [] : [key],
    ),
  ).join(','),
  within_s: seconds(step.within),
  required_count: step.count,
})

const grantOf = (step: Json): string => `${String(step.connection)}/${String(step.tool)}`
const toolsOf = (tools: Json[]): Json[] =>
  sorted(tools.map(grantOf)).map((name) => ({
    name,
    access: tools.find((step) => grantOf(step) === name)?.access,
  }))
const connectionsOf = (plan: Json, tools: Json[]): Json[] =>
  sorted((plan.connections as string[]).map((grant) => grant.split(':')[0] ?? grant)).map(
    (name) => ({
      name,
      keys: sorted(
        tools
          .filter((step) => step.connection === name)
          .flatMap((step) => (step.secrets ?? []) as string[]),
      ),
    }),
  )

const agentOf = (plan: Json): Json => {
  const steps = stepsOf(plan.steps)
  const tools = steps.filter((step) => step.kind === 'tool')
  const manifest = plan.manifest as { job: string; success?: string[]; never?: string[] }
  const budget = plan.budget as { run: { money: Json }; month?: { money: Json } }
  const success = manifest.success ?? []
  const perMonth = minor(budget.month?.money)
  return {
    name: plan.agent,
    module: plan.module ?? null,
    steps: steps.length,
    job: sentence(manifest.job),
    ...(success.length === 0 ? {} : { success: sentence(success.join(' ')) }),
    never: (manifest.never ?? []).map(sentence),
    tools: toolsOf(tools),
    hosts: sorted(tools.flatMap((step) => (step.hosts ?? []) as string[])),
    data_classes: ['public', 'internal', 'personal', 'secret'].filter((one) =>
      classesIn(plan, new Set()).has(one),
    ),
    budget: {
      per_run: minor(budget.run.money),
      ...(perMonth === undefined ? {} : { per_month: perMonth }),
    },
    approvals: steps.filter((step) => step.kind === 'approval').map(approvalOf),
    connections: connectionsOf(plan, tools),
  }
}

const refund = read('examples/refund/plan.json')
const lookup: Json = {
  plan: 1,
  agent: 'order-status',
  namespace: 'com.acme',
  module: null,
  manifest: { job: 'Answer where an order is.', never: [] },
  connections: ['shop:read'],
  budget: { run: { money: { amount: 0.01, currency: 'EUR' } } },
  input: { type: 'object', properties: { orderId: { type: 'string', dataClass: 'internal' } } },
  steps: [
    {
      id: 'order',
      kind: 'tool',
      tool: 'lookup-order',
      connection: 'shop',
      access: 'read',
      hosts: ['api.shop.example', 'api.shop.example'],
      secrets: ['SHOP_KEY'],
    },
    { id: 'reply', kind: 'ai', model: 'cheap' },
  ],
}
const entries = read('examples/entries/entries.json')
const tools = read('examples/connectors/tools.json')
const caseOf = (name: string, plans: Json[]): Json => ({
  name,
  plans,
  entries,
  tools,
  projection: {
    agents: [...plans].sort((a, b) => String(a.agent).localeCompare(String(b.agent))).map(agentOf),
  },
})
const kit = {
  description:
    'The projection kit, made by scripts/make-projection-kit.ts: compiled plans, entries and tools in, the C8 projection out. The TypeScript release and the Go connector both derive projection from the inputs of each case and compare it with the projection written here.',
  rules,
  cases: [caseOf('refund', [refund]), caseOf('two-agents-with-hosts', [refund, lookup])],
}
const options = (await resolveConfig(kitFile)) ?? {}
writeFileSync(
  outFile,
  await format(JSON.stringify(kit, null, 2), { ...options, filepath: kitFile }),
)
