// @obligation AC-12
// @obligation AC-13
// @obligation AC-904
// @obligation LW-05
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { compileEntries, entriesText } from '../src/compile/entries/compile-entries.js'
import { deliveriesOf } from '../src/compile/entries/deliveries.js'
import { catalogCodes } from '../src/errors/codes.js'
import { deliveryCodes } from '../src/errors/config/deliveries.js'
import { defineConfig, type BaoriConfig } from '../src/index.js'
import { loadProject } from '../src/project/load-project.js'
import { rootOf } from './__fixtures__/compile.js'

const catalog = readFileSync(
  join(import.meta.dirname, '../../../docs/modules/framework/error-catalog.md'),
  'utf8',
)

const hook = { url: 'https://hooks.example.com/baori', secret: 'CRM_HOOK_SECRET' }
const other = { url: 'https://erp.example.com/in', secret: 'ERP_HOOK_SECRET' }

const entriesOf = async (config: BaoriConfig): Promise<string> => {
  const project = await loadProject(rootOf('entries-shop'), undefined, config)
  return entriesText(compileEntries(project, []))
}

const refused = (deliveries: unknown, code: string): void => {
  assert.throws(
    () => deliveriesOf({ deliveries } as BaoriConfig),
    (error: unknown) => (error as { code?: string }).code === code,
    code,
  )
}

void test('AC-12: valid deliveries compile into entries.json in stable key order', async () => {
  const forward = await entriesOf({ deliveries: { 'erp-hook': other, 'crm-hook': hook } })
  const backward = await entriesOf({ deliveries: { 'crm-hook': hook, 'erp-hook': other } })
  assert.equal(forward, backward)
  const parsed = JSON.parse(forward) as { deliveries: Record<string, unknown> }
  assert.deepEqual(Object.keys(parsed.deliveries), ['crm-hook', 'erp-hook'])
  assert.deepEqual(parsed.deliveries['crm-hook'], hook)
  assert.equal(
    defineConfig({ deliveries: { 'crm-hook': hook } }).deliveries?.['crm-hook']?.secret,
    'CRM_HOOK_SECRET',
  )
})

void test('AC-12: a project with no deliveries compiles entries.json byte-identical to today', async () => {
  const plain = await entriesOf({})
  assert.equal(plain.includes('deliveries'), false)
  assert.equal(deliveriesOf(undefined), undefined)
})

void test('AC-13: an http url is refused with delivery-bad-url', () => {
  refused({ a: { ...hook, url: 'http://hooks.example.com/x' } }, 'delivery-bad-url')
  refused({ a: { ...hook, url: 'not a url' } }, 'delivery-bad-url')
})

void test('AC-13: a url with credentials is refused with delivery-url-credentials', () => {
  refused(
    { a: { ...hook, url: 'https://user:pw@hooks.example.com/x' } },
    'delivery-url-credentials',
  )
})

void test('AC-13: a bad name is refused with delivery-bad-name', () => {
  refused({ 'Bad Name': hook }, 'delivery-bad-name')
  refused({ '1st': hook }, 'delivery-bad-name')
})

void test('AC-13: a secret value in place of a name is refused with delivery-secret-value', () => {
  refused({ a: { ...hook, secret: 'whsec_abc123' } }, 'delivery-secret-value')
})

void test('AC-13: one url under two names is refused with delivery-duplicate', () => {
  refused({ a: hook, b: { ...hook, secret: 'OTHER_SECRET' } }, 'delivery-duplicate')
})

void test('AC-13: a BAORI_ secret name is refused with delivery-secret-reserved', () => {
  refused({ a: { ...hook, secret: 'BAORI_STORE_KEY' } }, 'delivery-secret-reserved')
})

void test('AC-13: a secret name shared by two addresses is refused with delivery-secret-shared', () => {
  refused({ a: hook, b: { ...other, secret: hook.secret } }, 'delivery-secret-shared')
})

void test('AC-13: a block that is not an object or an address with other keys is refused', () => {
  refused('x', 'delivery-bad-block')
  refused({ a: { ...hook, extra: 1 } }, 'delivery-bad-block')
})

void test('AC-13: every delivery code is in the codes list and the error catalog', () => {
  for (const code of deliveryCodes) {
    assert.ok(catalogCodes.includes(code), `${code} is not in the codes list`)
    assert.ok(catalog.includes(`\`${code}\``), `${code} has no catalog row`)
  }
})

void test('AC-904: a url naming this machine or a private network is refused with delivery-bad-url', () => {
  const hosts = [
    'localhost',
    'x.localhost',
    '0.0.0.0',
    '127.0.0.1',
    '10.1.2.3',
    '172.16.0.1',
    '192.168.1.1',
    '172.31.255.255',
    '169.254.169.254',
    '100.64.0.1',
    '2130706433',
    '0177.0.0.1',
    '0x7f.0.0.1',
    '[::1]',
  ]
  for (const host of hosts)
    refused({ a: { ...hook, url: `https://${host}/baori` } }, 'delivery-bad-url')
})

void test('AC-904: 172.32.0.1 and a public hostname pass the build', () => {
  assert.ok(deliveriesOf({ deliveries: { a: { ...hook, url: 'https://172.32.0.1/x' } } }))
  assert.ok(deliveriesOf({ deliveries: { a: hook } }))
})
