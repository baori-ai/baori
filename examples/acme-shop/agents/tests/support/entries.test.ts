import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import { CountRefunds } from '../../app/support/steps/CountRefunds.js'
import { compileShop } from './fixtures/project.js'

const entriesFile = fileURLToPath(new URL('../../entries/agents.ts', import.meta.url))

void test('AC-11: order-status reads the order and nightly-report has one code step', async () => {
  const status = await compileShop('order-status')
  assert.deepEqual(
    status.steps.map(({ id, kind }) => `${kind} ${id}`),
    ['tool order'],
  )
  const report = await compileShop('nightly-report')
  assert.deepEqual(
    report.steps.map(({ id, kind }) => `${kind} ${id}`),
    ['code returned'],
  )
})

void test('AC-11: the nightly report counts on fakes with no network', async () => {
  assert.deepEqual(await new CountRefunds().run(), { count: 0 })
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
