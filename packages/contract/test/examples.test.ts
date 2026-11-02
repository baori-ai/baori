import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { parse as parseYaml } from 'yaml'
import { checkPlan, checkManifest, checkEvent, explain, walkPlan, type Plan } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (name: string) => join(here, '..', 'examples', 'refund', name)

test('the hand-written refund plan is a valid plan', () => {
  const plan = JSON.parse(readFileSync(example('plan.json'), 'utf8'))
  const result = checkPlan(plan)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

test('the hand-written refund agent.yaml is a valid manifest', () => {
  const manifest = parseYaml(readFileSync(example('agent.yaml'), 'utf8'))
  const result = checkManifest(manifest)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

test('every line of the refund event log is a valid event', () => {
  const lines = readFileSync(example('events.jsonl'), 'utf8').trim().split('\n')
  assert.ok(lines.length > 40)
  let seq = 0
  for (const line of lines) {
    const event = JSON.parse(line)
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : `seq ${event.seq}: ${explain(result.problems)}`)
    assert.equal(event.seq, ++seq, 'events are numbered in order')
  }
})

test('the plan uses only what the manifest declares', () => {
  const plan = JSON.parse(readFileSync(example('plan.json'), 'utf8')) as Plan
  const manifest = parseYaml(readFileSync(example('agent.yaml'), 'utf8'))
  const tools = new Set(Object.keys(manifest.tools))
  const steps = new Set(Object.keys(manifest.steps))
  const agents = new Set((manifest.agents as string[]).map((a) => a.split('@')[0]))
  const approvals = new Set(Object.keys(manifest.approvals))
  walkPlan(plan, (step, path, depth) => {
    if (depth > 0 && path.startsWith('fraud.')) return // the sub-agent has its own manifest
    if (step.kind === 'tool') assert.ok(tools.has(step.tool), `tool ${step.tool} is not declared`)
    if (step.kind === 'ai') assert.ok(steps.has(step.step), `AI step ${step.step} is not declared`)
    if (step.kind === 'agent') assert.ok(agents.has(step.agent), `agent ${step.agent} is not declared`)
    if (step.kind === 'approval') assert.ok(approvals.has(step.id), `approval ${step.id} is not declared`)
  })
})

test('a plan with an undeclared field is refused with a readable problem', () => {
  const plan = JSON.parse(readFileSync(example('plan.json'), 'utf8'))
  plan.steps[0].modle = 'typo'
  const result = checkPlan(plan)
  assert.equal(result.ok, false)
  if (!result.ok) assert.match(explain(result.problems), /steps\/0/)
})
