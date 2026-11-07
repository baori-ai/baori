import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { BuildError, entry, type CatalogCode } from '../src/index.js'
import { accessOf } from '../src/entries/group.js'
import { takeRecorded } from '../src/entries/recorder.js'
import { parseRateLimit } from '../src/entries/rate-limit.js'
import { Base } from './__fixtures__/shop/base.js'

afterEach(() => {
  takeRecorded()
})

const refusedWith = (code: CatalogCode, body: () => unknown): void => {
  assert.throws(body, (error: unknown) => error instanceof BuildError && error.code === code)
}

const accessAll = () => takeRecorded().map((route) => accessOf(route, 'the route'))

void test('AC-3: a group shares its prefix, by and rate limit, and by is api-key by default', () => {
  entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min' }, () => {
    entry(['http:/refunds', 'mcp'], Base)
  })
  entry.mcp(Base)
  const routes = takeRecorded()
  assert.deepEqual(
    routes.map((route) => route.group),
    [
      { prefix: 'support', by: 'api-key:support', rateLimit: '60/min' },
      { prefix: 'support', by: 'api-key:support', rateLimit: '60/min' },
      undefined,
    ],
  )
  assert.deepEqual(
    routes.map((route) => accessOf(route, 'r')),
    [
      {
        auth: { kind: 'api-key', scope: 'support' },
        public: false,
        rateLimit: { count: 60, per: 'min' },
      },
      {
        auth: { kind: 'api-key', scope: 'support' },
        public: false,
        rateLimit: { count: 60, per: 'min' },
      },
      { auth: { kind: 'api-key' }, public: false },
    ],
  )
})

void test('AC-23: .public() on a group or a route opens it with auth none', () => {
  entry
    .group({ by: 'none' }, () => {
      entry.http('/status', Base)
    })
    .public()
  entry.http('/open', Base).public()
  assert.deepEqual(accessAll(), [
    { auth: { kind: 'none' }, public: true },
    { auth: { kind: 'none' }, public: true },
  ])
})

void test('FR-11: by none without .public() stops the build', () => {
  entry.group({ by: 'none' }, () => {
    entry.http('/status', Base)
  })
  refusedWith('entry-open-without-public', accessAll)
})

void test('FR-12: a rate limit on a public route stops the build', () => {
  entry
    .group({ rateLimit: '5/sec' }, () => {
      entry.mcp(Base)
    })
    .public()
  refusedWith('entry-public-rate-limit', accessAll)
})

void test('FR-12: a rate limit reads a whole count per sec, min, hour or day', () => {
  assert.deepEqual(parseRateLimit('1/sec'), { count: 1, per: 'sec' })
  assert.deepEqual(parseRateLimit('100/day'), { count: 100, per: 'day' })
  for (const text of ['0/min', '60/week', '60', 'x/min', '1.5/min']) {
    refusedWith('entry-bad-rate-limit', () => parseRateLimit(text))
  }
  refusedWith('entry-bad-rate-limit', () =>
    entry.group({ rateLimit: '60 per min' }, () => undefined),
  )
})

void test('FR-10: a bad prefix, a bad by and a nested group stop the build', () => {
  refusedWith('entry-bad-group', () => entry.group({ prefix: 'Support' }, () => undefined))
  refusedWith('entry-bad-group', () => entry.group({ by: 'oauth' }, () => undefined))
  refusedWith('entry-bad-group', () => entry.group({ by: 'api-key:' }, () => undefined))
  refusedWith('entry-bad-group', () =>
    entry.group({}, () => {
      entry.group({}, () => undefined)
    }),
  )
  entry.mcp(Base)
  assert.equal(takeRecorded()[0]?.group, undefined)
})
