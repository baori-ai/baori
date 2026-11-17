import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkModels, explain } from '@baori/contract'

import { BuildError } from '../src/errors/BuildError.js'
import { connectionHosts } from '../src/connections/hosts.js'
import { asDriver } from '../src/models/registry.js'
import { compatibleConnections, compatibleDriver, compileWith } from './model-support.js'

type Dated = ReturnType<typeof compatibleDriver> & {
  prices: { source: string; checked: string; embeddingsSource: string; embeddingsChecked: string }
}

const usd = { in: 0.5, out: 1.5, currency: 'USD' }

void test('AC-7: the manifest pins Mistral chat and embedding ids with prices naming source and date', () => {
  const driver = compatibleDriver() as Dated
  const ids = Object.keys(driver.models)
  assert.ok(ids.length > 0 && ids.every((id) => /^mistral-[a-z]+-(?:\d{4}|\d)$/u.test(id)))
  assert.ok(ids.every((id) => !id.endsWith('-latest')))
  assert.equal(driver.embeddings?.['mistral-embed']?.dimensions, 1024)
  assert.match(driver.prices.source, /^https:\/\/(?:docs\.)?mistral\.ai\//u)
  assert.match(driver.prices.checked, /^\d{4}-\d{2}-\d{2}$/u)
  assert.match(driver.prices.embeddingsChecked, /^\d{4}-\d{2}-\d{2}$/u)
  assert.equal(driver.open?.price, undefined)
})

void test('AC-7: a pinned Mistral model compiles with its price, another model only with one stated', () => {
  const models = compileWith({
    drivers: [compatibleDriver()],
    connections: compatibleConnections,
    agents: [],
    specs: {
      cheap: ['compatible:mistral-small-2603', { model: 'compatible:llama-3.3-70b', price: usd }],
      free: [{ model: 'compatible:qwen3-8b', price: { in: 0, out: 0, currency: 'USD' } }],
    },
  })
  const checked = checkModels(models)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const [pinned, stated] = models.models.cheap ?? []
  assert.deepEqual(pinned?.price, { in: 0.15, out: 0.6, currency: 'USD' })
  assert.deepEqual(stated?.price, usd)
  assert.equal(models.models.free?.[0]?.price.in, 0)
  assert.throws(
    () =>
      compileWith({
        drivers: [compatibleDriver()],
        connections: compatibleConnections,
        specs: { cheap: ['compatible:llama-3.3-70b'] },
      }),
    (error: unknown) => error instanceof BuildError && error.code === 'model-unpriced',
  )
})

void test('AC-2: a hosted driver joins its base address host to the hosts and keeps only the key secret', () => {
  const driver = asDriver(compatibleDriver())
  assert.deepEqual([driver.hosts, driver.address, driver.needs], [true, 'url', ['url']])
  assert.deepEqual([driver.secret('key'), driver.secret('url')], [true, false])
  const owner = { file: 'config/connections.ts', connection: 'mistral' }
  const hosts = connectionHosts(owner, driver, {
    hosts: undefined,
    settings: { url: 'https://api.mistral.ai/v1' },
  })
  assert.deepEqual(hosts, ['api.mistral.ai'])
  assert.throws(() =>
    connectionHosts(owner, driver, { hosts: undefined, settings: { url: 'http://10.0.0.5/v1' } }),
  )
})
