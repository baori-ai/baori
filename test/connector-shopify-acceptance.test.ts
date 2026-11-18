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
  SHOPIFY_ACCESS_TOKEN: 'shpat_planted_shopify_token_6b1c',
  SHOPIFY_WEBHOOK_SECRET: 'planted-shopify-client-secret-2e9d',
}
const STORE = 'example-shop.myshopify.com'
const ORDER = 'gid://shopify/Order/5101'

interface Built {
  readonly root: string
  readonly said: string
}

let shop: Built = { root: '', said: '' }

function rewrite(path: string, [from, to]: readonly [string, string]): void {
  writeFileSync(path, readFileSync(path, 'utf8').replace(from, to))
}

function buildWithShopify(): Built {
  const root = triageCopy()
  rewrite(join(root, 'package.json'), [
    '"dependencies": {',
    '"dependencies": {\n    "@baori/connector-shopify": "*",',
  ])
  rewrite(join(root, 'config/connections.ts'), [
    '  slack: {',
    `  shopify: { driver: 'shopify', site: '${STORE}', key: env('SHOPIFY_ACCESS_TOKEN') },\n  slack: {`,
  ])
  rewrite(join(root, 'entries/agents.ts'), [
    "entry.webhook('zendesk', Triage).signedWith('zendesk')",
    "entry.webhook('zendesk', Triage).signedWith('zendesk')\nentry.webhook('shopify-orders', Triage).signedWith('shopify').on('orders/create')",
  ])
  rewrite(join(root, 'app/support/agents/triage/agent.yaml'), [
    "entry: [http, 'webhook:zendesk']",
    "entry: [http, 'webhook:zendesk', webhook:shopify-orders]",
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
  shop = buildWithShopify()
})

after(() => {
  rmSync(shop.root, { recursive: true, force: true })
})

void test('AC-48: a shopify connection compiles to the store host alone, on the pinned version', () => {
  const { connections } = readBuilt('connections.json') as {
    connections: Record<string, { driver: string; hosts: string[]; server: string; env: object[] }>
  }
  const store = connections.shopify
  assert.equal(store?.driver, 'shopify')
  assert.deepEqual(store.hosts, [STORE])
  assert.equal(store.server, `https://${STORE}/admin/api/2026-10`)
  assert.deepEqual(store.env, [{ setting: 'key', key: 'SHOPIFY_ACCESS_TOKEN', fallback: false }])
})

void test('AC-20: the orders route checks a base64 HMAC in X-Shopify-Hmac-Sha256 and reads the topic header', () => {
  const { routes } = readBuilt('entries.json') as {
    routes: {
      source?: string
      signing?: Record<string, unknown>
      events?: { on: object; type: object }
    }[]
  }
  const route = routes.find(({ source }) => source === 'shopify-orders')
  assert.ok(route?.signing)
  assert.equal(route.signing.scheme, 'hmac-sha256')
  assert.equal(route.signing.signatureHeader, 'X-Shopify-Hmac-Sha256')
  assert.equal(route.signing.encoding, 'base64')
  assert.equal(route.signing.timestamp, false)
  assert.deepEqual(route.signing.deliveryId, { header: 'X-Shopify-Webhook-Id' })
  assert.deepEqual(route.events?.type, { header: 'X-Shopify-Topic' })
  assert.deepEqual(Object.keys(route.events.on), ['orders/create'])
})

void test('AC-24: no planted Shopify key or secret appears in compiled output, .baori files or doctor output', () => {
  const text = builtText(shop.root) + shop.said
  const doctor = doctorOf(shop.root, `SHOPIFY_ACCESS_TOKEN=${secrets.SHOPIFY_ACCESS_TOKEN}\n`)
  assert.match(doctor.text, /shopify/u)
  for (const value of Object.values(secrets)) {
    assert.equal(text.includes(value), false, 'a planted value reached the compiled output')
    assert.equal(doctor.text.includes(value), false, 'a planted value reached the doctor output')
  }
})

void test('AC-40: Play answers every Shopify tool from the fake with no key', async () => {
  const asks: Record<string, object> = {
    'get-order': { id: ORDER },
    'search-orders': { search: 'gift', first: 5 },
    'get-customer': { id: 'gid://shopify/Customer/7201' },
    'get-product': { id: 'gid://shopify/Product/9301' },
    'add-order-tags': { id: ORDER, tags: ['vip'] },
  }
  setToolTable(compiledTools(shop.root))
  useAnswers(shop.root)
  try {
    for (const [tool, variables] of Object.entries(asks)) {
      const answer = await connectorAnswer(`shopify/${tool}`, { variables })
      assert.equal(answer.source, 'fake', tool)
      assert.equal(JSON.stringify(answer.output).includes(secrets.SHOPIFY_ACCESS_TOKEN), false)
    }
  } finally {
    setToolTable(undefined)
  }
  const named = Object.keys(compiledTools(shop.root)?.tools ?? {})
    .filter((name) => name.startsWith('shopify/'))
    .sort()
  assert.deepEqual(
    named,
    Object.keys(asks)
      .map((tool) => `shopify/${tool}`)
      .sort(),
  )
})
