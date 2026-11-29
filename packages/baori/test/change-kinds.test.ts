// @obligation AC-9
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { connectionsFile, within } from './config-support.js'
import { kindOf } from './__fixtures__/compile.js'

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

const agent = (body: string): string =>
  [
    `import { z } from 'zod'`,
    `import { Agent, Approval, type AgentFlow } from 'BAORI'`,
    `import { FindOrder } from '../../tools/FindOrder.js'`,
    `import { PayBack } from '../../tools/PayBack.js'`,
    `class Ask extends Approval {`,
    body,
    '}',
    'export default class Desk extends Agent {',
    '  override readonly input = z.strictObject({ orderId: z.string() })',
    '  override readonly output = z.object({})',
    `  override flow(): AgentFlow {`,
    `    return this.step(FindOrder).approval(Ask).step(PayBack).as('pay')`,
    '  }',
    '}',
    '',
  ].join('\n')

const manifest = (entry: string): string =>
  [
    ...['name: desk', 'version: 1.0.0', 'job: Answer the desk.', 'risk: low'],
    ...['tools:', '  find-order: read', '  pay-back: write', 'approvals:'],
    `  ask: { approvers: [lead], email: true${entry} }`,
    '',
  ].join('\n')

const compiled = (body: string, entry = '') =>
  within(
    {
      'app/agents/desk/agent.yaml': manifest(entry),
      'app/agents/desk/Desk.ts': agent(body),
      'app/tools/FindOrder.ts': tool('FindOrder', 'read'),
      'app/tools/PayBack.ts': tool('PayBack', 'write'),
      'config/connections.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
    },
    (root) => compileWithWarnings({ root, agent: 'desk' }),
  )

const stepOf = async (body: string, entry = ''): Promise<Record<string, unknown>> => {
  const { plan } = await compiled(body, entry)
  return kindOf(plan, 'ask', 'approval') as unknown as Record<string, unknown>
}

const changeable = (names: string, kinds: string): string =>
  `  override readonly canChange = ${names}\n  override readonly changeKinds = ${kinds}`

const refused = (body: string, entry: string, includes: string) =>
  assert.rejects(compiled(body, entry), (error: Error) => {
    assert.match(error.message, new RegExp(includes))
    return true
  })

void test('AC-9: an approval without changeKinds compiles with no changeKinds key', async () => {
  const step = await stepOf(`  override readonly canChange = ['subject']`)
  assert.equal('changeKinds' in step, false)
})

void test('AC-9: changeKinds from the class land in the plan right after canChange', async () => {
  const kinds = `{ subject: 'text', 'meeting.start': 'start', 'meeting.end': 'end' }`
  const step = await stepOf(changeable(`['subject', 'meeting.start', 'meeting.end']`, kinds))
  assert.deepEqual(step.changeKinds, {
    subject: 'text',
    'meeting.start': 'start',
    'meeting.end': 'end',
  })
  const keys = Object.keys(step)
  assert.equal(keys.indexOf('changeKinds'), keys.indexOf('canChange') + 1)
})

void test('AC-9: changeKinds from agent.yaml are emitted and are not taken for a channel', async () => {
  const entry = `, canChange: [subject], changeKinds: { subject: text }`
  const step = await stepOf('', entry)
  assert.deepEqual(step.changeKinds, { subject: 'text' })
  assert.deepEqual(step.via, { email: true })
})

void test('AC-9: a changeKinds key outside canChange is refused, naming the key', async () => {
  const body = changeable(`['subject']`, `{ body: 'text' }`)
  await refused(body, '', 'body, which is not in canChange')
})

void test('AC-9: an unknown kind is refused, naming the key and the kind', async () => {
  await refused(
    changeable(`['subject']`, `{ subject: 'date' }`),
    '',
    'subject the unknown kind date',
  )
})

void test('AC-9: an end without a start and a start without an end are refused', async () => {
  const names = `['a', 'b']`
  await refused(changeable(names, `{ b: 'end' }`), '', 'b as an end with no start')
  await refused(changeable(names, `{ a: 'start' }`), '', 'a as a start with no end')
})

void test('AC-9: more than one start or end in one approval is refused', async () => {
  const names = `['a', 'b', 'c']`
  await refused(changeable(names, `{ a: 'start', b: 'start', c: 'end' }`), '', 'start to more than')
  await refused(changeable(names, `{ a: 'start', b: 'end', c: 'end' }`), '', 'end to more than')
})

void test('AC-9: a bad kind map in agent.yaml is refused the same way', async () => {
  await refused('', `, canChange: [a], changeKinds: { b: text }`, 'b, which is not in canChange')
})

// @obligation AC-5
void test('AC-5: canChange names where one is inside the other are refused, naming both, from the class or agent.yaml', async () => {
  const both = 'message and message.subject, and message.subject is inside message'
  await refused(`  override readonly canChange = ['message.subject', 'message']`, '', both)
  await refused('', `, canChange: [message, message.subject]`, both)
  const step = await stepOf(`  override readonly canChange = ['message', 'messages.subject']`)
  assert.deepEqual(step.canChange, ['message', 'messages.subject'])
})
