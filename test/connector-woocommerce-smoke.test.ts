import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const wanted = ['WOOCOMMERCE_SMOKE_STORE', 'WOOCOMMERCE_SMOKE_KEY', 'WOOCOMMERCE_SMOKE_SECRET']
const STORE = /^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z-]*[a-z]$/u

export function wooCommerceSmokeOff(env: Env): string | undefined {
  const absent = wanted.filter((name) => (env[name] ?? '') === '')
  if (absent.length === wanted.length)
    return `the WooCommerce smoke is off: set ${wanted.join(', ')}`
  if (absent.length > 0) return `the WooCommerce smoke did not run: set ${absent.join(', ')}`
  return STORE.test(env.WOOCOMMERCE_SMOKE_STORE ?? '')
    ? undefined
    : 'the WooCommerce smoke did not run: WOOCOMMERCE_SMOKE_STORE must be the store host alone, such as shop.example.com'
}

void test('AC-44: the WooCommerce smoke skips with no WOOCOMMERCE_SMOKE_ env, and says what to set', (t) => {
  const all = {
    WOOCOMMERCE_SMOKE_STORE: 'shop.example.com',
    WOOCOMMERCE_SMOKE_KEY: 'k',
    WOOCOMMERCE_SMOKE_SECRET: 's',
  }
  assert.match(wooCommerceSmokeOff({}) ?? '', /is off: set WOOCOMMERCE_SMOKE_STORE/u)
  assert.match(
    wooCommerceSmokeOff({ ...all, WOOCOMMERCE_SMOKE_SECRET: '' }) ?? '',
    /did not run: set WOOCOMMERCE_SMOKE_SECRET$/u,
  )
  assert.match(
    wooCommerceSmokeOff({ ...all, WOOCOMMERCE_SMOKE_STORE: 'https://shop.example.com' }) ?? '',
    /store host alone/u,
  )
  assert.equal(wooCommerceSmokeOff(all), undefined)
  const reason = wooCommerceSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (wooCommerceSmokeOff(process.env) === undefined)
  void test('AC-44: with a key and secret, one product page reads over basic auth and counts the total', async () => {
    const key = process.env.WOOCOMMERCE_SMOKE_KEY ?? ''
    const secret = process.env.WOOCOMMERCE_SMOKE_SECRET ?? ''
    const store = process.env.WOOCOMMERCE_SMOKE_STORE ?? ''
    const basic = Buffer.from(`${key}:${secret}`).toString('base64')
    const answer = await fetch(`https://${store}/wp-json/wc/v3/products?per_page=1`, {
      headers: { authorization: `Basic ${basic}` },
      redirect: 'error',
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `WooCommerce answered ${String(answer.status)}`)
    for (const value of [key, secret, basic]) {
      assert.equal(text.includes(value), false, 'the answer echoed the key')
    }
    assert.ok(Array.isArray(JSON.parse(text)))
    assert.match(answer.headers.get('x-wp-total') ?? '', /^[0-9]+$/u)
  })
