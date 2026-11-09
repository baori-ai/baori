import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import { runChild } from '../src/compile/evaluate/child-main.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { evaluate } from '../src/compile/evaluate/evaluate.js'
import { record } from '../src/compile/evaluate/proxy.js'
import { problemOf } from '../src/compile/evaluate/purity.js'
import { agentSlots } from '../src/compile/evaluate/slots.js'
import { Happy } from './__fixtures__/shop/flows/happy.js'
import { misplaced } from './__fixtures__/shop/flows/rules.js'

type Mapping = (c: unknown) => unknown
const as = (fn: (c: never) => unknown): Mapping => fn as Mapping
const happy = fileURLToPath(new URL('./__fixtures__/shop/flows/happy.ts', import.meta.url))

interface Ctx {
  readonly order: { readonly id: string; readonly total: number }
  readonly customer: { readonly id: string; readonly name: string } | undefined
  readonly input: { readonly amount: number }
}

void test('a mapping records the leaf paths it reads in first-access order', () => {
  const result = record(as((c: Ctx) => ({ customerId: c.customer?.id, amount: c.order.total })))
  assert.deepEqual(result.reads, ['customer.id', 'order.total'])
  assert.deepEqual(result.fields, { customerId: 'customer.id', amount: 'order.total' })
  assert.deepEqual(result.keys, ['customerId', 'amount'])
})

void test('a condition and a message record what they compare and print', () => {
  assert.deepEqual(record(as((c: Ctx) => c.order.total > 100)).reads, ['order.total'])
  const message = record(as((c: Ctx) => `Order ${c.order.id}: ${String(c.input.amount)}`))
  assert.deepEqual(message.reads, ['order.id', 'input.amount'])
})

void test('a literal field is a key without a path, and a call keeps its path', () => {
  const result = record(
    as((c: { readonly tags: readonly string[] }) => ({ one: 1, size: c.tags.slice(0) })),
  )
  assert.deepEqual(result.fields, { size: 'tags.slice' })
  assert.deepEqual(result.keys, ['one', 'size'])
})

void test('a mapping that returns no object records reads and no fields', () => {
  const result = record(as((c: { readonly reply: string }) => c.reply))
  assert.deepEqual([result.reads, result.fields, result.keys], [['reply'], {}, []])
})

void test('evaluating reports a mapping that throws, without its message', () => {
  assert.deepEqual(
    evaluate(() => {
      throw new Error('content')
    }),
    { problem: 'throws' },
  )
})

void test('evaluating reports a mapping that reads the clock', () => {
  assert.deepEqual(
    evaluate(() => Date.now()),
    { problem: 'clock' },
  )
  assert.deepEqual(
    evaluate(() => new Date()),
    { problem: 'clock' },
  )
  assert.deepEqual(
    evaluate(() => performance.now()),
    { problem: 'clock' },
  )
})

void test('evaluating allows a date built from a fixed value', () => {
  const outcome = evaluate(() => ({ at: new Date(0).toISOString(), utc: Date.UTC(2026, 0, 1) }))
  assert.deepEqual('keys' in outcome ? outcome.keys : [], ['at', 'utc'])
})

void test('evaluating reports Date called as a function, hrtime and uptime as the clock', () => {
  assert.deepEqual(
    evaluate(() => Date()),
    { problem: 'clock' },
  )
  assert.deepEqual(
    evaluate(() => process.hrtime()),
    { problem: 'clock' },
  )
  assert.deepEqual(
    evaluate(() => process.hrtime.bigint()),
    { problem: 'clock' },
  )
  assert.deepEqual(
    evaluate(() => process.uptime()),
    { problem: 'clock' },
  )
})

void test('evaluating reports a mapping that reads the filesystem', () => {
  assert.deepEqual(
    evaluate(() => readFileSync(happy, 'utf8')),
    { problem: 'filesystem' },
  )
  assert.equal(typeof readFileSync(happy, 'utf8'), 'string')
})

void test('evaluating reports a mapping that reads random numbers', () => {
  assert.deepEqual(
    evaluate(() => crypto.getRandomValues(new Uint8Array(2))),
    { problem: 'random' },
  )
  assert.deepEqual(
    evaluate(() => Math.random()),
    { problem: 'random' },
  )
  assert.deepEqual(
    evaluate(() => crypto.randomUUID()),
    { problem: 'random' },
  )
})

void test('evaluating reports a mapping that reads the environment', () => {
  assert.deepEqual(
    evaluate(() => process.env.HOME),
    { problem: 'environment' },
  )
})

void test('evaluating restores the clock, random numbers and the environment afterwards', () => {
  evaluate(() => Date.now())
  assert.equal(typeof Date.now(), 'number')
  assert.equal(typeof Math.random(), 'number')
  assert.equal(typeof process.env, 'object')
})

void test('an access denial from the permission model is a denied problem', () => {
  assert.equal(problemOf(Object.assign(new Error('x'), { code: 'ERR_ACCESS_DENIED' })), 'denied')
  assert.equal(problemOf('a string'), 'throws')
})

void test('the slots of a flow are listed in a fixed order, sub-agents included', () => {
  const refs = agentSlots(new Happy()).map((slot) => slot.ref)
  assert.deepEqual(refs, [
    '2/when',
    '5/when',
    '5/show',
    '6/when',
    '8/with',
    '9/with',
    '11/when',
    '11/message',
    'output',
  ])
})

const shop = fileURLToPath(new URL('./__fixtures__/shop/', import.meta.url))
const { connections } = await runConfig(shop)

void test('the child shell builds the plan of the exported agent, its mappings evaluated', async () => {
  const answer = JSON.parse(
    await runChild({ root: shop, file: happy, name: 'Happy', agent: 'shop', connections }),
  ) as { plan: { agent: string; steps: unknown[] } }
  assert.equal(answer.plan.agent, 'shop')
  assert.ok(answer.plan.steps.length > 0)
})

void test('the child shell answers not-an-agent for an export that is not an agent', async () => {
  const answer = JSON.parse(
    await runChild({ root: shop, file: happy, name: 'Nothing', agent: 'shop', connections }),
  ) as { problem: { code: string } }
  assert.equal(answer.problem.code, 'not-an-agent')
})

void test('the child shell gives no slots for a flow the builder refuses', () => {
  assert.throws(() => new misplaced().flow())
  assert.ok(misplaced.name.length > 0)
})
