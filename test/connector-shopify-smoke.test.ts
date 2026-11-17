import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const wanted = ['SHOPIFY_SMOKE_SHOP', 'SHOPIFY_SMOKE_TOKEN']
const SHOP = /^[a-z0-9][a-z0-9-]*\.myshopify\.com$/u

export function shopifySmokeOff(env: Env): string | undefined {
  const absent = wanted.filter((name) => (env[name] ?? '') === '')
  if (absent.length === wanted.length) return `the Shopify smoke is off: set ${wanted.join(', ')}`
  if (absent.length > 0) return `the Shopify smoke did not run: set ${absent.join(', ')}`
  return SHOP.test(env.SHOPIFY_SMOKE_SHOP ?? '')
    ? undefined
    : 'the Shopify smoke did not run: SHOPIFY_SMOKE_SHOP must be a store host on myshopify.com'
}

void test('AC-44: the Shopify smoke skips with no SHOPIFY_SMOKE_ env, and says what to set', (t) => {
  assert.match(shopifySmokeOff({}) ?? '', /is off: set SHOPIFY_SMOKE_SHOP, SHOPIFY_SMOKE_TOKEN/u)
  assert.match(
    shopifySmokeOff({ SHOPIFY_SMOKE_SHOP: 'x.myshopify.com' }) ?? '',
    /did not run: set SHOPIFY_SMOKE_TOKEN/u,
  )
  assert.match(
    shopifySmokeOff({ SHOPIFY_SMOKE_SHOP: 'shop.example.com', SHOPIFY_SMOKE_TOKEN: 't' }) ?? '',
    /myshopify\.com/u,
  )
  assert.equal(
    shopifySmokeOff({ SHOPIFY_SMOKE_SHOP: 'x.myshopify.com', SHOPIFY_SMOKE_TOKEN: 't' }),
    undefined,
  )
  const reason = shopifySmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (shopifySmokeOff(process.env) === undefined)
  void test('AC-44: with a key, one product reads on the pinned version and the answer names its cost', async () => {
    const token = process.env.SHOPIFY_SMOKE_TOKEN ?? ''
    const store = process.env.SHOPIFY_SMOKE_SHOP ?? ''
    const answer = await fetch(`https://${store}/admin/api/2026-10/graphql.json`, {
      method: 'POST',
      headers: { 'x-shopify-access-token': token, 'content-type': 'application/json' },
      body: JSON.stringify({ query: '{ products(first: 1) { nodes { id title } } }' }),
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `Shopify answered ${String(answer.status)}`)
    assert.equal(text.includes(token), false, 'the answer echoed the key')
    const read = JSON.parse(text) as {
      data?: { products?: { nodes?: unknown[] } }
      extensions?: { cost?: { throttleStatus?: object } }
    }
    assert.ok(Array.isArray(read.data?.products?.nodes))
    assert.equal(typeof read.extensions?.cost?.throttleStatus, 'object')
    assert.equal(answer.headers.get('x-shopify-api-version'), '2026-10')
  })
