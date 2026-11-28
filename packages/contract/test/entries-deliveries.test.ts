// @obligation AC-38
// @obligation LW-16
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkEntries, explain, type Entries } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (): Entries =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'entries', 'entries.json'), 'utf8'),
  ) as Entries

const withDeliveries = (deliveries: unknown): unknown => ({ ...example(), deliveries })

void test('AC-38: a valid https deliveries block with a secret name passes checkEntries', () => {
  const doc = withDeliveries({
    billing: { url: 'https://hooks.example.com/baori/runs', secret: 'BILLING_HOOK_SECRET' },
    ops: { url: 'https://ops.example.com:8443/in?team=a', secret: 'OPS_SECRET' },
  })
  const result = checkEntries(doc)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-38: entries without a deliveries block stay valid, so the format is unchanged', () => {
  const { deliveries, ...without } = example()
  assert.ok(deliveries !== undefined, 'the contract example declares a deliveries block')
  const result = checkEntries(without)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const declared = checkEntries(example())
  assert.ok(declared.ok, declared.ok ? '' : explain(declared.problems))
})

void test('AC-38: an http url is refused', () => {
  const doc = withDeliveries({ billing: { url: 'http://hooks.example.com/in', secret: 'HOOK' } })
  assert.equal(checkEntries(doc).ok, false)
})

void test('AC-38: an extra key on an address is refused', () => {
  const doc = withDeliveries({
    billing: { url: 'https://hooks.example.com/in', secret: 'HOOK', method: 'PUT' },
  })
  assert.equal(checkEntries(doc).ok, false)
})

void test('AC-38: a secret value in place of a secret name is refused', () => {
  const doc = withDeliveries({
    billing: { url: 'https://hooks.example.com/in', secret: 'whsec_synthetic-value+/=' },
  })
  assert.equal(checkEntries(doc).ok, false)
})

void test('AC-38: a bad address name or a missing field is refused', () => {
  assert.equal(
    checkEntries(withDeliveries({ Billing: { url: 'https://a.example.com', secret: 'S' } })).ok,
    false,
  )
  assert.equal(
    checkEntries(withDeliveries({ billing: { url: 'https://a.example.com' } })).ok,
    false,
  )
  assert.equal(checkEntries(withDeliveries({ billing: 'https://a.example.com' })).ok, false)
})
