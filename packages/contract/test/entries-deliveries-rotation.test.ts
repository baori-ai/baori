import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkEntries, type Entries } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (): Entries =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'entries', 'entries.json'), 'utf8'),
  ) as Entries

const base = { url: 'https://hooks.example.com/baori', secret: 'HOOKS_SECRET' }
const withAddress = (address: unknown): unknown => ({
  ...example(),
  deliveries: { hooks: address },
})

// @obligation SV-3C
void test('AC-4: an address with previousSecret and previousUntil together passes', () => {
  const doc = withAddress({
    ...base,
    previousSecret: 'OLD_HOOKS_SECRET',
    previousUntil: '2026-12-20T00:00:00Z',
  })
  assert.ok(checkEntries(doc).ok)
})

// @obligation SV-3C
void test('AC-4: an address without the rotation pair still passes', () => {
  assert.ok(checkEntries(withAddress(base)).ok)
})

// @obligation SV-3C
void test('AC-4: previousUntil alone is refused', () => {
  assert.equal(
    checkEntries(withAddress({ ...base, previousUntil: '2026-12-20T00:00:00Z' })).ok,
    false,
  )
})

// @obligation SV-3C
void test('AC-4: previousSecret alone is refused', () => {
  assert.equal(checkEntries(withAddress({ ...base, previousSecret: 'OLD_SECRET' })).ok, false)
})

// @obligation SV-3C
void test('AC-4: a value-shaped previousSecret is refused', () => {
  const doc = withAddress({
    ...base,
    previousSecret: 'not a name, a value 123',
    previousUntil: '2026-12-20T00:00:00Z',
  })
  assert.equal(checkEntries(doc).ok, false)
})

// @obligation SV-3C
void test('AC-4: an extra key beside the rotation pair is refused', () => {
  const doc = withAddress({
    ...base,
    previousSecret: 'OLD_SECRET',
    previousUntil: '2026-12-20T00:00:00Z',
    extra: 1,
  })
  assert.equal(checkEntries(doc).ok, false)
})

// @obligation SV-3C
void test('AC-4: a previousUntil that is not a date-time is refused', () => {
  const doc = withAddress({ ...base, previousSecret: 'OLD_SECRET', previousUntil: 'soon' })
  assert.equal(checkEntries(doc).ok, false)
})

// @obligation SV-3C
void test('AC-4: the shipped example declares a rotating address and passes', () => {
  const doc = example()
  assert.deepEqual(doc.deliveries?.billing, {
    url: 'https://billing.example.com/baori',
    secret: 'BILLING_HOOKS_SECRET',
    previousSecret: 'BILLING_HOOKS_SECRET_OLD',
    previousUntil: '2026-12-01T00:00:00Z',
  })
  assert.ok(checkEntries(doc).ok)
})
