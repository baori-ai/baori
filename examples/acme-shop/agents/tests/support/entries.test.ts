import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import NightlyReport from '../../app/support/agents/nightly-report/NightlyReport.js'
import { shop } from '../../app/fakes/shop.js'
import { CheckReturned } from '../../app/support/steps/CheckReturned.js'
import { ListOrders } from '../../app/support/steps/ListOrders.js'
import { compileShop } from './fixtures/project.js'

const entriesFile = fileURLToPath(new URL('../../entries/agents.ts', import.meta.url))

void test('AC-11: order-status reads the order', async () => {
  const status = await compileShop('order-status')
  assert.deepEqual(
    status.steps.map(({ id, kind }) => `${kind} ${id}`),
    ['tool order'],
  )
})

void test('AC-27: the nightly report lists five orders, then one code step runs for each, kept by the order id', async () => {
  const report = await compileShop('nightly-report')
  assert.deepEqual(
    report.steps.map(({ id, kind }) => `${kind} ${id}`),
    ['code orders', 'each checked'],
  )
  const loop = report.steps[1]
  assert.ok(loop?.kind === 'each')
  assert.deepEqual(loop.reads, ['orders'])
  assert.equal(loop.itemKey, 'id')
  assert.deepEqual(
    loop.steps.map(({ id, kind }) => `${kind} ${id}`),
    ['code returned'],
  )
  assert.deepEqual(
    new ListOrders().run().orders.map(({ id }) => id),
    ['A-1001', 'A-1002', 'A-1003', 'A-1004', 'A-1005'],
  )
  assert.deepEqual(report.output?.properties, { returned: { type: 'number' } })
})

void test('AC-27: no step of the nightly report goes through the orders itself', () => {
  for (const name of ['ListOrders', 'CheckReturned']) {
    const file = new URL(`../../app/support/steps/${name}.ts`, import.meta.url)
    const text = readFileSync(fileURLToPath(file), 'utf8')
    assert.doesNotMatch(
      text,
      /\bfor\b.*\(|\bwhile\b|\.(?:map|filter|reduce|forEach)\(|Promise\.all/u,
    )
  }
})

/** Each item step's answer for the listed orders, and what the report's own output makes of them. */
async function reportOf(): Promise<{ answers: Record<string, boolean>; output: unknown }> {
  const check = new CheckReturned()
  const { orders } = new ListOrders().run()
  const checked = await Promise.all(orders.map((order) => check.run(order)))
  const answers = Object.fromEntries(
    orders.map(({ id }, at) => [id, checked[at]?.returned === true]),
  )
  const { output } = new NightlyReport().flow().record()
  const report = output as ((c: { checked: typeof checked }) => object) | undefined
  return { answers, output: report?.({ checked }) }
}

void test('AC-11: the nightly report counts on fakes with no network', async () => {
  assert.deepEqual((await reportOf()).output, { returned: 0 })
})

void test('AC-29: with one of the five orders returned, its step alone answers true and the count is 1', async (t) => {
  const order = shop.order.bind(shop)
  t.mock.method(shop, 'order', async (id: string) => {
    const found = await order(id)
    return id === 'A-1003' && found !== undefined
      ? { ...found, status: 'returned' as const }
      : found
  })
  const { answers, output } = await reportOf()
  assert.deepEqual(answers, {
    'A-1001': false,
    'A-1002': false,
    'A-1003': true,
    'A-1004': false,
    'A-1005': false,
  })
  assert.deepEqual(output, { returned: 1 })
})

void test('FR-80, AC-11: refund is routed on http, mcp and a signed Zendesk webhook, order-status public, the report daily', () => {
  const text = readFileSync(entriesFile, 'utf8')
  assert.match(
    text,
    /entry\.group\(\{ prefix: 'support', by: 'api-key:support', rateLimit: '60\/min', burst: 120 \}/,
  )
  assert.match(text, /entry\.webhook\('zendesk', Refund\)\.signedWith\('zendesk'\)/)
  assert.match(text, /entry\(\['http:\/refunds', 'mcp'\], Refund\)/)
  assert.match(text, /entry\.http\('\/order-status', OrderStatus\)\.public\(\)/)
  assert.match(
    text,
    /entry\.schedule\(NightlyReport\)\.daily\(\)\.at\(6\)\.in\('Europe\/Amsterdam'\)/,
  )
})
