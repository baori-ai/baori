import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { connectorAnswer, useAnswers } from '../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../packages/baori/src/connectors/tools-file.js'
import { bin, triageCopy } from './cli-harness.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'

const planted = { MOLLIE_API_KEY: 'test_plantedmolliekey3e9b0000000000' }

let root = ''
let printed = ''

const edit = (file: string, change: (text: string) => string): void => {
  writeFileSync(join(root, file), change(readFileSync(join(root, file), 'utf8')))
}

const compiled = (name: string): unknown =>
  JSON.parse(readFileSync(join(root, '.baori', name), 'utf8'))

before(() => {
  root = triageCopy()
  edit('package.json', (text) =>
    text.replace('"dependencies": {', '"dependencies": {\n    "@baori/connector-mollie": "*",'),
  )
  edit('config/connections.ts', (text) =>
    text.replace(
      '  slack: {',
      "  mollie: { driver: 'mollie', key: env('MOLLIE_API_KEY') },\n  slack: {",
    ),
  )
  edit('entries/agents.ts', (text) =>
    text.replace(
      "entry.webhook('zendesk', Triage).signedWith('zendesk')",
      "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('mollie-payments', Triage).signedWith('mollie')",
    ),
  )
  edit('app/support/agents/triage/agent.yaml', (text) =>
    text.replace(
      "entry: [http, 'webhook:zendesk']",
      "entry: [http, 'webhook:zendesk', webhook:mollie-payments]",
    ),
  )
  const env = { ...process.env, ...planted }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8', env })
  printed = run.stdout + run.stderr
  assert.equal(run.status, 0, printed)
})

after(() => {
  rmSync(root, { recursive: true, force: true })
})

void test('AC-48: a connection named mollie compiles and resolves to its package on its one host', () => {
  const { connections } = compiled('connections.json') as {
    connections: Record<string, { driver: string; hosts: string[]; signIn?: object; env: object[] }>
  }
  const connection = connections.mollie
  assert.equal(connection?.driver, 'mollie')
  assert.deepEqual(connection.hosts, ['api.mollie.com'])
  assert.deepEqual(connection.signIn, { kind: 'key' })
  assert.deepEqual(connection.env, [{ setting: 'key', key: 'MOLLIE_API_KEY', fallback: false }])
})

void test('AC-20: the route is an unsigned hint fetched with get-payment by id, with no secret or events', () => {
  const { routes } = compiled('entries.json') as {
    routes: { source?: string; signing?: Record<string, unknown>; events?: object }[]
  }
  const route = routes.find(({ source }) => source === 'mollie-payments')
  assert.deepEqual(route?.signing, {
    scheme: 'hint',
    connection: 'mollie',
    tolerance: 300,
    deliveryId: { field: 'id' },
    fetch: 'get-payment',
    state: ['status', 'amountRefunded.value', 'amountChargedBack.value'],
  })
  assert.equal(route.events, undefined)
})

void test('AC-24: no planted Mollie key appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(root) + printed
  assert.match(text, /"key": ?"MOLLIE_API_KEY"/u)
  const doctor = doctorOf(root, `MOLLIE_API_KEY=${planted.MOLLIE_API_KEY}\n`)
  assert.match(doctor.text, /green {2}mollie \(mollie, granted\): ready/u)
  assert.ok(!text.includes(planted.MOLLIE_API_KEY), 'the planted key reached the compiled output')
  assert.ok(!doctor.text.includes(planted.MOLLIE_API_KEY), 'the planted key reached doctor')
})

void test('AC-40: Play answers every Mollie tool from the fake with no key, the refund included', async () => {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const payment = await connectorAnswer('mollie/get-payment', { id: 'tr_7UhSN1zuXS' })
    assert.equal(payment.source, 'fake')
    const refund = await connectorAnswer('mollie/create-refund', {
      paymentId: 'tr_7UhSN1zuXS',
      amount: { currency: 'EUR', value: '10.00' },
    })
    assert.equal(refund.source, 'fake')
    assert.ok(!JSON.stringify([payment, refund]).includes(planted.MOLLIE_API_KEY))
  } finally {
    setToolTable(undefined)
  }
  const built = Object.keys(compiledTools(root)?.tools ?? {}).filter((name) =>
    name.startsWith('mollie/'),
  )
  assert.deepEqual(built.sort(), [
    'mollie/create-refund',
    'mollie/get-customer',
    'mollie/get-payment',
    'mollie/list-payments',
    'mollie/list-refunds',
  ])
})
