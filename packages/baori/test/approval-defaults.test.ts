import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { main } from '../src/cli/main.js'
import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { keep } from './cli-support.js'
import { connectionsFile, within } from './config-support.js'
import { kindOf } from './__fixtures__/compile.js'

/** One approval line of the desk: its class, the verbs after it, and its agent.yaml entry. */
interface Asked {
  readonly cls: string
  readonly verbs?: string
  readonly entry?: string
}

interface Desk {
  readonly asked: readonly Asked[]
  readonly owner?: boolean
  readonly config?: string
}

const tool = (name: string, access: string): string =>
  [
    `import { z } from 'zod'`,
    `import { Tool } from 'BAORI'`,
    `export class ${name} extends Tool {`,
    access === 'write' ? `  override readonly access = 'write'` : '',
    `  override readonly key = '${name.toLowerCase()}'`,
    `  override readonly input = z.strictObject({ orderId: z.string() })`,
    `  override readonly output = z.object({ ok: z.boolean() })`,
    `  run(): { ok: boolean } {`,
    `    return { ok: true }`,
    '  }',
    '}',
    '',
  ].join('\n')

function agentFile(asked: readonly Asked[]): string {
  const classes = asked.map(({ cls }) => `class ${cls} extends Approval {}`)
  const lines = asked.map(
    ({ cls, verbs }, i) => `.approval(${cls})${verbs ?? ''}.step(PayBack).as('pay${String(i)}')`,
  )
  return [
    `import { z } from 'zod'`,
    `import { Agent, Approval, type AgentFlow } from 'BAORI'`,
    `import { FindOrder } from '../../tools/FindOrder.js'`,
    `import { PayBack } from '../../tools/PayBack.js'`,
    ...classes,
    'export default class Desk extends Agent {',
    '  override readonly input = z.strictObject({ orderId: z.string() })',
    '  override readonly output = z.object({})',
    `  override flow(): AgentFlow {`,
    `    return this.step(FindOrder)${lines.join('')}`,
    '  }',
    '}',
    '',
  ].join('\n')
}

function manifest(desk: Desk): string {
  const entries = desk.asked.map(
    ({ cls, entry }) =>
      `  ${cls.toLowerCase()}: { approvers: [lead], email: true${entry === undefined ? '' : `, ${entry}`} }`,
  )
  return [
    'name: desk',
    'version: 1.0.0',
    'job: Answer the desk.',
    'risk: low',
    ...(desk.owner === false ? [] : ['owner:', '  team: support', '  person: owner@acme.example']),
    'tools:',
    '  find-order: read',
    '  pay-back: write',
    'approvals:',
    ...entries,
    '',
  ].join('\n')
}

function deskFiles(desk: Desk): Record<string, string> {
  return {
    'app/agents/desk/agent.yaml': manifest(desk),
    'app/agents/desk/Desk.ts': agentFile(desk.asked),
    'app/tools/FindOrder.ts': tool('FindOrder', 'read'),
    'app/tools/PayBack.ts': tool('PayBack', 'write'),
    'config/connections.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
    ...(desk.config === undefined
      ? {}
      : { 'baori.config.ts': `export const config = { deadlines: ${desk.config} }\n` }),
  }
}

const compiled = (desk: Desk) =>
  within(deskFiles(desk), async (root) => {
    const built = await compileWithWarnings({ root, agent: 'desk' })
    return { ...built, notices: built.notices.filter((line) => line.includes('no timing')) }
  })

const approvalOf = (plan: Plan, cls: string) => kindOf(plan, cls.toLowerCase(), 'approval')

const timingKeys = [
  ...['within', 'remindAfter', 'remindAgainAfter', 'escalateAfter', 'escalateTo'],
  'otherwise',
] as const

const timingOf = (plan: Plan, cls: string): Record<string, unknown> => {
  const step = approvalOf(plan, cls) as unknown as Record<string, unknown>
  return Object.fromEntries(timingKeys.filter((key) => key in step).map((key) => [key, step[key]]))
}

void test('AC-4: an approval declaring any one of within, remindAfter or escalateAfter keeps exactly its declared timing', async () => {
  const declared: readonly Asked[] = [
    { cls: 'Lined', verbs: '.within(2, "days")' },
    { cls: 'Reminded', verbs: '.remindAfter(4, "hours")' },
    { cls: 'Escalating', entry: 'escalateAfter: 2d' },
  ]
  const { plan, notices } = await compiled({ asked: declared })
  assert.deepEqual(timingOf(plan, 'Lined'), {
    within: '2d',
    otherwise: { action: 'stop', reason: 'no approval within 2 days' },
  })
  assert.deepEqual(timingOf(plan, 'Reminded'), { remindAfter: '4h' })
  assert.deepEqual(timingOf(plan, 'Escalating'), { escalateAfter: '2d' })
  assert.equal(approvalOf(plan, 'Lined').title, 'Lead approves within 2 days')
  assert.equal(approvalOf(plan, 'Reminded').title, 'Lead approves')
  assert.deepEqual(notices, [])
})

void test('AC-4: an approval declaring no timing gets 7d, a reminder at 1d and escalation to owner.person at 5d', async () => {
  const { plan, notices } = await compiled({ asked: [{ cls: 'Plain' }] })
  assert.deepEqual(timingOf(plan, 'Plain'), {
    within: '7d',
    remindAfter: '1d',
    remindAgainAfter: '3d',
    escalateAfter: '5d',
    escalateTo: ['owner@acme.example'],
    otherwise: { action: 'stop', reason: 'no approval within 7 days' },
  })
  assert.equal(approvalOf(plan, 'Plain').title, 'Lead approves within 7 days')
  assert.equal(notices.length, 1)
})

void test('AC-4: with no owner.person the defaults leave escalateAfter and escalateTo out', async () => {
  const { plan } = await compiled({ asked: [{ cls: 'Plain' }], owner: false })
  assert.deepEqual(timingOf(plan, 'Plain'), {
    within: '7d',
    remindAfter: '1d',
    remindAgainAfter: '3d',
    otherwise: { action: 'stop', reason: 'no approval within 7 days' },
  })
})

void test('AC-4: the entry escalateTo wins over the owner, and the config approval defaults apply', async () => {
  const { plan } = await compiled({
    asked: [{ cls: 'Plain', entry: 'escalateTo: [boss]' }],
    config: `{ approval: { within: '3d', escalateAfter: '2d' } }`,
  })
  assert.deepEqual(timingOf(plan, 'Plain'), {
    within: '3d',
    remindAfter: '1d',
    remindAgainAfter: '3d',
    escalateAfter: '2d',
    escalateTo: ['boss'],
    otherwise: { action: 'stop', reason: 'no approval within 3 days' },
  })
})

void test('AC-5: remindAgainAfter in agent.yaml and deadlines.approval.within in config each change only their value', async () => {
  const { plan } = await compiled({
    asked: [{ cls: 'Plain', entry: 'remindAgainAfter: 2d' }],
    config: `{ approval: { within: '3d' } }`,
  })
  assert.deepEqual(timingOf(plan, 'Plain'), {
    within: '3d',
    remindAfter: '1d',
    remindAgainAfter: '2d',
    escalateAfter: '5d',
    escalateTo: ['owner@acme.example'],
    otherwise: { action: 'stop', reason: 'no approval within 3 days' },
  })
  const step = approvalOf(plan, 'Plain') as unknown as Record<string, unknown>
  assert.deepEqual(step.via, { email: true })
  const keys = Object.keys(step)
  assert.equal(keys.indexOf('remindAgainAfter'), keys.indexOf('remindAfter') + 1)
})

void test('AC-5: a second reminder in agent.yaml goes with a declared first one and is dropped without one', async () => {
  const { plan } = await compiled({
    asked: [
      { cls: 'Reminded', verbs: '.remindAfter(4, "hours")', entry: 'remindAgainAfter: 1d' },
      { cls: 'Lined', verbs: '.within(2, "days")', entry: 'remindAgainAfter: 1d' },
    ],
  })
  assert.deepEqual(timingOf(plan, 'Reminded'), { remindAfter: '4h', remindAgainAfter: '1d' })
  assert.equal('remindAgainAfter' in timingOf(plan, 'Lined'), false)
})

void test('AC-6: the build prints one notice naming the approval that took the default timing, and exits 0', async () => {
  const run = async (desk: Desk): Promise<{ code: number; err: string[] }> =>
    within(deskFiles(desk), async (root) => {
      const io = keep(root)
      const code = await main(['build'], io)
      return { code, err: io.errors.filter((line) => /^notice: .*timing/u.test(line)) }
    })
  const asked = [{ cls: 'Plain' }, { cls: 'Timed', verbs: '.within(1, "days")' }]
  const owned = await run({ asked })
  assert.equal(owned.code, 0)
  assert.equal(owned.err.length, 1)
  assert.match(
    owned.err[0] ?? '',
    /^notice: desk: the approval plain declares no timing, so it takes within 7d, reminders after 1d and 3d, escalation after 5d\.$/u,
  )
  const ownerless = await run({ asked, owner: false })
  assert.equal(ownerless.code, 0)
  assert.equal(ownerless.err.length, 1)
  assert.match(
    ownerless.err[0] ?? '',
    /the escalation after 5d is skipped, because agent\.yaml names no owner\.person\.$/u,
  )
})
