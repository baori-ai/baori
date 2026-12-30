// @obligation AC-1 AC-12
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { parse as parseYaml } from 'yaml'
import { checkPlan, checkManifest, checkEvent, explain, walkPlan, type Plan } from '../src/index.js'
import { fitOf } from '../src/settings/fit.js'
import type { CodeSettings, ConfigVersion } from '../src/types.js'
import { newAjv } from '../src/validate.js'

interface RefundManifest {
  tools: Record<string, unknown>
  steps: Record<string, unknown>
  agents: string[]
  approvals: Record<string, unknown>
}

interface EventLine {
  seq: number
}

const here = dirname(fileURLToPath(import.meta.url))
const example = (name: string): string =>
  readFileSync(join(here, '..', 'examples', 'refund', name), 'utf8')
const readJson = (name: string): unknown => JSON.parse(example(name))
const readManifest = (): unknown => parseYaml(example('agent.yaml'))

void test('the hand-written refund plan is a valid plan', () => {
  const result = checkPlan(readJson('plan.json'))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('the hand-written refund agent.yaml is a valid manifest', () => {
  const result = checkManifest(readManifest())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('every line of the refund event log is a valid event', () => {
  const lines = example('events.jsonl').trim().split('\n')
  assert.ok(lines.length > 40)
  let seq = 0
  for (const line of lines) {
    const event = JSON.parse(line) as EventLine
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : `seq ${String(event.seq)}: ${explain(result.problems)}`)
    assert.equal(event.seq, ++seq, 'events are numbered in order')
  }
})

void test('every line of the expired refund event log is a valid event, ending stopped', () => {
  const lines = example('events-expired.jsonl').trim().split('\n')
  const events = lines.map(
    (line) => JSON.parse(line) as EventLine & { name?: string; outcome?: string },
  )
  events.forEach((event, index) => {
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : `seq ${String(event.seq)}: ${explain(result.problems)}`)
    assert.equal(event.seq, index + 1)
  })
  assert.equal(events.filter((event) => event.name === 'approval.expired').length, 1)
  assert.equal(events.at(-1)?.outcome, 'stopped')
})

void test('the plan uses only what the manifest declares', () => {
  const plan = readJson('plan.json') as Plan
  const manifest = readManifest() as RefundManifest
  const tools = new Set(Object.keys(manifest.tools))
  const steps = new Set(Object.keys(manifest.steps))
  const agents = new Set(manifest.agents.map((a) => a.split('@')[0]))
  const approvals = new Set(Object.keys(manifest.approvals))
  walkPlan(plan, (step, path, depth) => {
    if (depth > 0 && path.startsWith('fraud.')) return
    if (step.kind === 'tool') assert.ok(tools.has(step.tool), `tool ${step.tool} is not declared`)
    if (step.kind === 'ai') assert.ok(steps.has(step.step), `AI step ${step.step} is not declared`)
    if (step.kind === 'agent')
      assert.ok(agents.has(step.agent), `agent ${step.agent} is not declared`)
    if (step.kind === 'approval')
      assert.ok(approvals.has(step.id), `approval ${step.id} is not declared`)
  })
})

void test('every title in the refund event log is its step title in the plan', () => {
  const titles = new Map<string, string>()
  walkPlan(readJson('plan.json') as Plan, (step, path) => titles.set(path, step.title ?? ''))
  for (const line of example('events.jsonl').trim().split('\n')) {
    const { step } = JSON.parse(line) as { step?: { path: string; title?: string } }
    if (step?.title !== undefined) assert.equal(step.title, titles.get(step.path), step.path)
  }
})

void test('a plan with an undeclared field is refused with a readable problem', () => {
  const plan = readJson('plan.json') as { steps: Record<string, unknown>[] }
  const first = plan.steps[0]
  assert.ok(first)
  first.modle = 'typo'
  const result = checkPlan(plan)
  assert.equal(result.ok, false)
  assert.match(explain(result.problems), /steps\/0/)
})

void test('AC-9: the refund plan carries the agent.yaml promise at the top only, right after risk', () => {
  const plan = readJson('plan.json') as Plan
  const manifest = readManifest() as Plan['manifest'] & { owner: Record<string, unknown> }
  assert.deepEqual(plan.manifest, {
    job: manifest.job,
    owner: { team: manifest.owner.team, person: manifest.owner.person },
    success: manifest.success,
    never: manifest.never,
    riskDrivers: manifest.riskDrivers,
    disclosure: { on: true, sentence: 'This is an AI agent, not a person.' },
  })
  const keys = Object.keys(plan)
  assert.equal(keys[keys.indexOf('risk') + 1], 'manifest')
  walkPlan(plan, (step) => {
    if (step.kind === 'agent') assert.equal(step.plan.manifest, undefined, step.id)
  })
})

const contractJson = (path: string): Record<string, unknown> =>
  JSON.parse(readFileSync(join(here, '..', path), 'utf8')) as Record<string, unknown>

void test('AC-1: the code settings and config version examples are valid writer and reader documents', () => {
  const examples = {
    'code-settings': 'refund-agent.json',
    'config-version': 'first-version.json',
  }
  for (const [contract, file] of Object.entries(examples)) {
    const document = contractJson(`examples/${contract}/${file}`)
    for (const dir of ['schema', 'reader']) {
      const ajv = newAjv()
      ajv.addSchema(contractJson(`${dir}/common.json`))
      const check = ajv.compile(contractJson(`${dir}/${contract}.json`))
      assert.equal(check(document), true, `${dir}/${contract}: ${JSON.stringify(check.errors)}`)
    }
  }
})

void test('AC-12: the example config version fits the example code settings it was made for', () => {
  const code = contractJson('examples/code-settings/refund-agent.json') as unknown as CodeSettings
  const config = contractJson(
    'examples/config-version/first-version.json',
  ) as unknown as ConfigVersion
  assert.equal(config.made_for, code.code_version)
  const fit = fitOf(code, config)
  assert.ok(fit.ok, JSON.stringify(fit))
  assert.equal(fit.values.length, code.settings.length)
})
