import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { runConfig } from '../src/compile/config/run-config.js'
import { packageSettings } from '../src/connectors/package/package-connection.js'
import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'
import { installedFiles } from './connectors/package-support.js'

const DOCS = '@baori/connector-docs'
const example = join(import.meta.dirname, '..', '..', 'contract', 'examples', 'connectors')
const block = {
  ...(JSON.parse(readFileSync(join(example, 'connector-source.json'), 'utf8')) as object),
  hosts: [],
  siteHost: '.',
  signIn: { kind: 'key', basic: true },
}
const fields = `key: env('DOCS_KEY'), secret: env('DOCS_SECRET')`
const files = (site: string): Record<string, string> => ({
  ...installedFiles({ [DOCS]: block }),
  'config/connections.ts': connectionsFile(
    `{ docs: { driver: 'docs', ${fields}${site === '' ? '' : `, site: '${site}'`} } }`,
  ),
})

void test('AC-27: a package with no fixed ending reaches only the whole host its connection names', () =>
  within(files('Shop.Example.com'), async (root) => {
    const docs = (await runConfig(root)).connections.connections.docs
    assert.ok(docs)
    assert.deepEqual(docs.hosts, ['shop.example.com'])
    assert.deepEqual(docs.signIn, { kind: 'key', basic: true })
    assert.deepEqual(
      docs.env.map((one) => one.setting),
      ['key', 'secret'],
    )
  }))

void test('AC-27: a host by number, a local name, a port, a path or a scheme is refused as the site', async () => {
  const refused = [
    '',
    '10.0.0.5',
    '127.0.0.1',
    'localhost',
    'shop.local',
    'shop.internal',
    'router.home.arpa',
    'shop.example.com:8443',
    'shop.example.com/wp',
    'https://shop.example.com',
    'shop',
    'user@shop.example.com',
  ]
  for (const site of refused) {
    await within(files(site), (root) => refuses(runConfig(root), 'connection-bad-setting'))
  }
})

void test('AC-24: a basic key sign-in reads a secret setting beside the key, and a plain key does not', () => {
  assert.deepEqual(packageSettings({ ...block } as never).accepts, ['key', 'secret', 'site'])
  const plain = { ...block, signIn: { kind: 'key' } }
  assert.deepEqual(packageSettings(plain as never).accepts, ['key', 'site'])
})
