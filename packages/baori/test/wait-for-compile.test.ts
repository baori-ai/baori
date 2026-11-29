import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkPlan, type Plan } from '@baori/contract'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { BuildError } from '../src/index.js'
import { connectionsFile, within } from './config-support.js'
import { kindOf } from './__fixtures__/compile.js'

const flowOf = (options: string): string =>
  [
    `import { z } from 'zod'`,
    `import { Agent, Event, type AgentFlow } from 'BAORI'`,
    'class CustomerReplied extends Event {',
    `  override readonly source = 'zendesk'`,
    '}',
    'export default class Desk extends Agent {',
    '  override readonly input = z.strictObject({})',
    '  override readonly output = z.object({})',
    '  override flow(): AgentFlow {',
    `    return this.waitFor(CustomerReplied, ${options})`,
    '  }',
    '}',
    '',
  ].join('\n')

const manifest = 'name: desk\nversion: 1.0.0\njob: Answer the desk.\nrisk: low\n'

const compiled = (options: string, config?: string): Promise<Plan> =>
  within(
    {
      'app/agents/desk/agent.yaml': manifest,
      'app/agents/desk/Desk.ts': flowOf(options),
      'config/connections.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
      ...(config === undefined ? {} : { 'baori.config.ts': `export const config = ${config}\n` }),
    },
    async (root) => (await compileWithWarnings({ root, agent: 'desk' })).plan,
  )

const waitOf = (plan: Plan): Record<string, unknown> =>
  kindOf(plan, 'customerReplied', 'waitFor') as unknown as Record<string, unknown>

async function refusedWith(options: string, code: string, config?: string): Promise<string> {
  try {
    await compiled(options, config)
  } catch (error) {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, code, error.message)
    return error.message
  }
  return assert.fail('compiling did not refuse')
}

// @obligation AC-34 SV-60
void test('AC-34 SV-60: waitFor compiles to a waitForStep the contract schema accepts', async () => {
  const plan = await compiled(`{ within: '2h', otherwise: 'fail' }`)
  assert.ok(checkPlan(plan).ok)
  assert.deepEqual(waitOf(plan), {
    id: 'customerReplied',
    kind: 'waitFor',
    title: 'Wait for customer replied',
    event: 'customer-replied',
    source: 'zendesk',
    within: '2h',
    otherwise: { action: 'stop' },
  })
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: an unstated within is deadlines.webhook, 24h by default', async () => {
  const plan = await compiled(`{ otherwise: 'continue' }`)
  assert.ok(checkPlan(plan).ok)
  assert.equal(waitOf(plan).within, '24h')
  assert.deepEqual(waitOf(plan).otherwise, { action: 'continue' })
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: an unstated within follows a deadlines.webhook the project sets', async () => {
  const plan = await compiled(`{ otherwise: 'fail' }`, `{ deadlines: { webhook: '3d' } }`)
  assert.equal(waitOf(plan).within, '3d')
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a hand-over otherwise carries its team and is schema valid', async () => {
  const plan = await compiled(`{ within: '1h', otherwise: { action: 'handover', to: 'support' } }`)
  assert.ok(checkPlan(plan).ok)
  assert.deepEqual(waitOf(plan).otherwise, { action: 'handover', to: 'support' })
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within equal to the park threshold compiles', async () => {
  const plan = await compiled(`{ within: '30s', otherwise: 'fail' }`)
  assert.equal(waitOf(plan).within, '30s')
  assert.ok(checkPlan(plan).ok)
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within one second below the park threshold is refused with the fix', async () => {
  const message = await refusedWith(`{ within: '29s', otherwise: 'fail' }`, 'wait-for-within-short')
  assert.match(message, /at least 30s/u)
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within one second above the park threshold compiles', async () => {
  const plan = await compiled(`{ within: '31s', otherwise: 'fail' }`)
  assert.equal(waitOf(plan).within, '31s')
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: the park threshold a project sets moves the lower bound', async () => {
  const config = `{ parkThresholdSeconds: 60 }`
  await refusedWith(`{ within: '59s', otherwise: 'fail' }`, 'wait-for-within-short', config)
  const plan = await compiled(`{ within: '60s', otherwise: 'fail' }`, config)
  assert.equal(waitOf(plan).within, '60s')
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within of exactly 365 days compiles', async () => {
  const plan = await compiled(`{ within: '365d', otherwise: 'fail' }`)
  assert.equal(waitOf(plan).within, '365d')
  assert.ok(checkPlan(plan).ok)
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within one second below 365 days compiles', async () => {
  const plan = await compiled(`{ within: '31535999s', otherwise: 'fail' }`)
  assert.equal(waitOf(plan).within, '31535999s')
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within one second above 365 days is refused with the fix', async () => {
  const message = await refusedWith(
    `{ within: '31536001s', otherwise: 'fail' }`,
    'wait-for-within-long',
  )
  assert.match(message, /365d/u)
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a within that is no duration is refused with the fix', async () => {
  const message = await refusedWith(`{ within: 'soon', otherwise: 'fail' }`, 'wait-for-bad-within')
  assert.match(message, /such as '30s'/u)
})

// @obligation AC-34 SV-60
void test('AC-34 SV-60: a deadlines.webhook outside the bounds is refused when the within is left out', async () => {
  await refusedWith(
    `{ otherwise: 'fail' }`,
    'wait-for-within-long',
    `{ deadlines: { webhook: '400d' } }`,
  )
})
