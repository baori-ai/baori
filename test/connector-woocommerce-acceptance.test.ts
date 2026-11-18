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

const secrets = {
  WOOCOMMERCE_CONSUMER_KEY: 'ck_planted_woocommerce_key_41f7',
  WOOCOMMERCE_CONSUMER_SECRET: 'cs_planted_woocommerce_secret_8a2c',
  WOOCOMMERCE_WEBHOOK_SECRET: 'planted-woocommerce-webhook-3d5e',
}
const STORE = 'shop.example.com'
const basic = Buffer.from(
  `${secrets.WOOCOMMERCE_CONSUMER_KEY}:${secrets.WOOCOMMERCE_CONSUMER_SECRET}`,
).toString('base64')

interface Built {
  readonly root: string
  readonly said: string
}

let shop: Built = { root: '', said: '' }

function rewrite(path: string, [from, to]: readonly [string, string]): void {
  writeFileSync(path, readFileSync(path, 'utf8').replace(from, to))
}

function buildWithWooCommerce(): Built {
  const root = triageCopy()
  rewrite(join(root, 'package.json'), [
    '"dependencies": {',
    '"dependencies": {\n    "@baori/connector-woocommerce": "*",',
  ])
  rewrite(join(root, 'config/connections.ts'), [
    '  slack: {',
    `  woocommerce: { driver: 'woocommerce', site: '${STORE}', key: env('WOOCOMMERCE_CONSUMER_KEY'), secret: env('WOOCOMMERCE_CONSUMER_SECRET') },\n  slack: {`,
  ])
  rewrite(join(root, 'entries/agents.ts'), [
    "entry.webhook('zendesk', Triage).signedWith('zendesk')",
    "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('woocommerce-orders', Triage).signedWith('woocommerce').on('order.created')",
  ])
  rewrite(join(root, 'app/support/agents/triage/agent.yaml'), [
    "entry: [http, 'webhook:zendesk']",
    "entry: [http, 'webhook:zendesk', webhook:woocommerce-orders]",
  ])
  const run = spawnSync(process.execPath, [bin, 'build'], {
    cwd: root,
    encoding: 'utf8',
    env: { ...process.env, ...secrets },
  })
  assert.equal(run.status, 0, run.stdout + run.stderr)
  return { root, said: run.stdout + run.stderr }
}

const readBuilt = (name: string): unknown =>
  JSON.parse(readFileSync(join(shop.root, '.baori', name), 'utf8'))

before(() => {
  shop = buildWithWooCommerce()
})

after(() => {
  rmSync(shop.root, { recursive: true, force: true })
})

void test('AC-27: a woocommerce connection compiles to the store host alone, signed in with basic auth', () => {
  const { connections } = readBuilt('connections.json') as {
    connections: Record<
      string,
      { driver: string; hosts: string[]; server: string; env: object[]; signIn: object }
    >
  }
  const store = connections.woocommerce
  assert.equal(store?.driver, 'woocommerce')
  assert.deepEqual(store.hosts, [STORE])
  assert.equal(store.server, `https://${STORE}/wp-json/wc/v3`)
  assert.deepEqual(store.signIn, { kind: 'key', basic: true })
  assert.deepEqual(store.env, [
    { setting: 'key', key: 'WOOCOMMERCE_CONSUMER_KEY', fallback: false },
    { setting: 'secret', key: 'WOOCOMMERCE_CONSUMER_SECRET', fallback: false },
  ])
})

void test('AC-20: the orders route checks a base64 HMAC in X-WC-Webhook-Signature and reads the topic header', () => {
  const { routes } = readBuilt('entries.json') as {
    routes: {
      source?: string
      signing?: Record<string, unknown>
      events?: { on: object; type: object }
    }[]
  }
  const route = routes.find(({ source }) => source === 'woocommerce-orders')
  assert.ok(route?.signing)
  assert.equal(route.signing.scheme, 'hmac-sha256')
  assert.equal(route.signing.signatureHeader, 'X-WC-Webhook-Signature')
  assert.equal(route.signing.encoding, 'base64')
  assert.equal(route.signing.timestamp, false)
  assert.deepEqual(route.signing.deliveryId, {
    field: 'id',
    header: 'X-WC-Webhook-Topic',
    with: 'date_modified_gmt',
  })
  assert.deepEqual(route.events?.type, { header: 'X-WC-Webhook-Topic' })
  assert.deepEqual(Object.keys(route.events.on), ['order.created'])
})

void test('AC-24: no planted WooCommerce key, secret or their basic auth appears in compiled output or doctor output', () => {
  const text = builtText(shop.root) + shop.said
  const doctor = doctorOf(
    shop.root,
    `WOOCOMMERCE_CONSUMER_KEY=${secrets.WOOCOMMERCE_CONSUMER_KEY}\nWOOCOMMERCE_CONSUMER_SECRET=${secrets.WOOCOMMERCE_CONSUMER_SECRET}\n`,
  )
  assert.match(doctor.text, /woocommerce/u)
  for (const value of [...Object.values(secrets), basic]) {
    assert.equal(text.includes(value), false, 'a planted value reached the compiled output')
    assert.equal(doctor.text.includes(value), false, 'a planted value reached the doctor output')
  }
})

void test('AC-40: Play answers every WooCommerce tool from the fake with no key', async () => {
  const asks: Record<string, object> = {
    'get-order': { id: 727 },
    'search-orders': { search: 'door', per_page: 5 },
    'get-customer': { id: 25 },
    'get-product': { id: 794 },
    'add-order-note': { id: 727, note: 'Called the customer.' },
  }
  setToolTable(compiledTools(shop.root))
  useAnswers(shop.root)
  try {
    for (const [tool, input] of Object.entries(asks)) {
      const answer = await connectorAnswer(`woocommerce/${tool}`, input)
      assert.equal(answer.source, 'fake', tool)
      assert.equal(JSON.stringify(answer.output).includes(secrets.WOOCOMMERCE_CONSUMER_KEY), false)
    }
  } finally {
    setToolTable(undefined)
  }
  const named = Object.keys(compiledTools(shop.root)?.tools ?? {})
    .filter((name) => name.startsWith('woocommerce/'))
    .sort()
  assert.deepEqual(
    named,
    Object.keys(asks)
      .map((tool) => `woocommerce/${tool}`)
      .sort(),
  )
})
