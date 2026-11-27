import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorPackages } from '../src/connectors/package/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { installedFiles, paymentsBlock } from './connectors/package-support.js'

const PAYMENTS = '@baori/connector-payments'
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)

const HELP = 'Get a test key from the payments dashboard under Developers.'

/** The payments block with its test_key_help set to a value of any shape. */
const withHelp = (value: unknown): Record<string, unknown> => ({
  ...paymentsBlock(),
  test_key_help: value,
})

void test('AC-26 EF-18: a connector package carries its plain test_key_help through the loader', () =>
  within(installedFiles({ [PAYMENTS]: withHelp(HELP) }), async (root) => {
    await Promise.resolve()
    const [pack] = connectorPackages(root)
    assert.equal(pack?.block.test_key_help, HELP)
  }))

void test('AC-26 EF-18: a connector package without test_key_help loads and has none', () =>
  within(installedFiles({ [PAYMENTS]: paymentsBlock() }), async (root) => {
    await Promise.resolve()
    const [pack] = connectorPackages(root)
    assert.ok(pack !== undefined)
    assert.equal(pack.block.test_key_help, undefined)
  }))

void test('AC-26 EF-18: test_key_help of exactly 500 characters is accepted', () =>
  within(installedFiles({ [PAYMENTS]: withHelp('a'.repeat(500)) }), async (root) => {
    await Promise.resolve()
    assert.equal(connectorPackages(root)[0]?.block.test_key_help?.length, 500)
  }))

void test('AC-26 EF-18: test_key_help longer than 500 characters stops the build', async () => {
  const message = await within(installedFiles({ [PAYMENTS]: withHelp('a'.repeat(501)) }), (root) =>
    refuses(
      later(() => connectorPackages(root)),
      'connector-package-bad',
    ),
  )
  assert.match(message, /^The connector package @baori\/connector-payments cannot be used/u)
  assert.match(message, /test_key_help/u)
})

void test('AC-26 EF-18: a non-string test_key_help stops the build', async () => {
  for (const value of [42, true, ['Get a key'], { text: HELP }]) {
    const message = await within(installedFiles({ [PAYMENTS]: withHelp(value) }), (root) =>
      refuses(
        later(() => connectorPackages(root)),
        'connector-package-bad',
      ),
    )
    assert.match(message, /test_key_help/u)
  }
})

void test('AC-26 EF-18: an empty test_key_help stops the build', async () => {
  const message = await within(installedFiles({ [PAYMENTS]: withHelp('') }), (root) =>
    refuses(
      later(() => connectorPackages(root)),
      'connector-package-bad',
    ),
  )
  assert.match(message, /test_key_help/u)
})

void test('AC-26 EF-18: test_key_help with markup or links stops the build, it is outside text only', async () => {
  for (const value of [
    'See <a href="https://x.example">the dashboard</a>',
    'Use [the docs](https://x.example)',
  ]) {
    const message = await within(installedFiles({ [PAYMENTS]: withHelp(value) }), (root) =>
      refuses(
        later(() => connectorPackages(root)),
        'connector-package-bad',
      ),
    )
    assert.match(message, /test_key_help/u)
  }
})
