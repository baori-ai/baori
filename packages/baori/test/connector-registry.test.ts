import assert from 'node:assert/strict'
import { realpathSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { runConfig } from '../src/compile/config/run-config.js'
import { registerDrivers } from '../src/connections/drivers.js'
import { connectionHealth } from '../src/connections/health.js'
import { dependencyNames, installed, manifestAt } from '../src/connectors/package/package-reader.js'
import {
  asPackageDriver,
  connectorDriverOf,
  connectorPackages,
  withPackageHosts,
} from '../src/connectors/package/registry.js'
import { modelDrivers } from '../src/models/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'
import { chatBlock, installedFiles, paymentsBlock } from './connectors/package-support.js'

const PAYMENTS = '@baori/connector-payments'
const CHAT = '@acme/baori-connector-chat'
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)

void test('a connector package is found by its name and read from its package.json only', () =>
  within(
    installedFiles({
      [PAYMENTS]: paymentsBlock(),
      [CHAT]: chatBlock(),
      '@baori/model-anthropic': { kind: 'model', driver: 'anthropic' },
      '@baori/connector-bare': undefined,
      'left-pad': { kind: 'connector' },
    }),
    async (root) => {
      await Promise.resolve()
      const found = connectorPackages(root)
      assert.deepEqual(
        found.map(({ name, block }) => [name, block.driver]),
        [
          [CHAT, 'chat'],
          [PAYMENTS, 'payments'],
        ],
      )
      assert.equal(found[1]?.folder, join(realpathSync(root), 'node_modules', PAYMENTS))
      assert.deepEqual(modelDrivers(root).length, 1)
    },
  ))

void test('only a package named like a connector gives a driver id', () => {
  assert.equal(connectorDriverOf('@baori/connector-stripe'), 'stripe')
  assert.equal(connectorDriverOf('@acme/baori-connector-help-desk'), 'help-desk')
  for (const name of [
    'baori-connector-x',
    '@baori/model-x',
    '@baori/connector-',
    '@acme/connector-x',
  ]) {
    assert.equal(connectorDriverOf(name), undefined)
  }
})

void test('a dependency that is not installed, or whose package.json is broken, is passed over', () =>
  within(
    {
      'package.json': '{"dependencies":{"@baori/connector-gone":"*"},"devDependencies":{"a":"*"}}',
      'node_modules/a/package.json': '[',
      'node_modules/b/package.json': 'null',
    },
    async (root) => {
      await Promise.resolve()
      assert.deepEqual(dependencyNames(root), ['@baori/connector-gone', 'a'])
      assert.deepEqual(connectorPackages(root), [])
      assert.equal(installed(root, '@baori/connector-gone'), undefined)
      assert.equal(installed(root, 'a'), undefined)
      assert.deepEqual(manifestAt(join(root, 'node_modules/b/package.json')), {})
      assert.deepEqual(dependencyNames(join(root, 'nowhere')), [])
    },
  ))

void test('a block the contract refuses, or one of another driver than its package name, stops the build', async () => {
  const cases = [
    [
      { ...paymentsBlock(), hosts: [] },
      /the baori block of its package\.json is not what a connector declares: \/hosts/u,
    ],
    [{ ...paymentsBlock(), driver: 'stripe' }, /its driver is stripe, not payments/u],
  ] as const
  for (const [block, said] of cases) {
    const message = await within(installedFiles({ [PAYMENTS]: block }), (root) =>
      refuses(
        later(() => connectorPackages(root)),
        'connector-package-bad',
      ),
    )
    assert.match(message, /^The connector package @baori\/connector-payments cannot be used/u)
    assert.match(message, said)
  }
})

void test('a connection can name a connector package: it takes a key, its hosts are the ones the package declares, and its signing names the key of its secret (AC-19)', () =>
  within(
    {
      ...installedFiles({ [PAYMENTS]: paymentsBlock() }),
      'config/connections.ts': connectionsFile(
        `{ payments: { driver: 'payments', key: env('PAYMENTS_API_KEY') } }`,
      ),
    },
    async (root) => {
      const { connections } = await runConfig(root)
      assert.deepEqual(connections.connections.payments, {
        driver: 'payments',
        settings: {},
        env: [{ setting: 'key', key: 'PAYMENTS_API_KEY', fallback: false }],
        hosts: ['api.payments.example'],
        signing: {
          scheme: 'hmac-sha256',
          secret: 'PAYMENTS_WEBHOOK_SECRET',
          deliveryId: { header: 'X-Payments-Delivery' },
        },
      })
    },
  ))

void test('a connection of a connector package cannot widen its hosts or give its key as plain text', async () => {
  for (const settings of [`hosts: ['evil.example']`, `key: 'fake-key'`]) {
    const files = {
      ...installedFiles({ [PAYMENTS]: paymentsBlock() }),
      'config/connections.ts': connectionsFile(`{ payments: { driver: 'payments', ${settings} } }`),
    }
    await within(files, (root) => refuses(runConfig(root), 'connection-bad-setting'))
  }
})

void test('AC-49: doctor says of a connector package connection that live HTTP calls are not built yet', () => {
  registerDrivers([asPackageDriver('payments')])
  const connections = {
    payments: { driver: 'payments', settings: {}, env: [], hosts: ['api.payments.example'] },
    shop: { driver: 'fakes', settings: {}, env: [] },
  }
  const filled = withPackageHosts({ format: 1, connections }, [])
  const inputs = { granted: new Set<string>(), present: new Set<string>() }
  const [payments, shop] = connectionHealth(filled, inputs)
  assert.deepEqual(
    [payments?.state, payments?.missing, payments?.fix],
    [
      'grey',
      ['live HTTP calls are not built yet'],
      'Play payments on fakes with baori dev. Live HTTP calls come in a later version.',
    ],
  )
  assert.deepEqual([shop?.state, shop?.note], ['green', undefined])
})
