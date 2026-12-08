// @obligation AC-53
import assert from 'node:assert/strict'
import { test } from 'node:test'
import * as React from 'react'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import { ConnectionTable } from '../src/components/crypto/ConnectionTable.js'
import { CryptoPage } from '../src/components/crypto/CryptoPage.js'
import { JobTable } from '../src/components/crypto/JobTable.js'
import {
  CRYPTO_WORDS,
  NOT_CRYPTO,
  agreedOf,
  createCryptoApi,
  dayOf,
  guardCrypto,
  relockOf,
  rotationOf,
  type CryptoReport,
} from '../src/data/crypto/crypto-api.js'

// Run from the repository root, tsx reads no jsx setting and compiles with React.createElement.
;(globalThis as { React?: unknown }).React = React

// The same fixture `baori crypto` prints from: the crypto-report shape.
const report: CryptoReport = {
  suite: '2026.12',
  floor: '2026.10',
  effectiveFloor: '2026.11',
  jobs: [
    { job: 'transit', algorithm: 'tls13-x25519mlkem768' },
    { job: 'signing.longLived', algorithm: 'ecdsa-p256+ml-dsa-65' },
    { job: 'sealing', algorithm: 'aes-256-gcm' },
  ],
  stillAccepted: [{ job: 'sealing', algorithm: 'aes-128-gcm', endDate: '2027-06-30' }],
  vendorSchemes: [
    { name: 'stripe', algorithm: 'hmac-sha256', kind: 'vendor', inUse: true },
    { name: 'slack', algorithm: 'hmac-sha256', kind: 'vendor', inUse: false },
  ],
  spare: null,
  spareText: 'no spare yet',
  connections: [
    {
      destination: 'peer.internal:8443',
      class: 'baori',
      tlsVersion: '1.3',
      keyExchange: 'X25519MLKEM768',
      postQuantum: true,
      observedAt: '2026-12-01T10:00:00Z',
    },
    {
      destination: 'api.vendor.example:443',
      class: 'vendor',
      tlsVersion: '1.2',
      keyExchange: 'not-recorded',
      postQuantum: false,
      observedAt: '2026-12-02T10:00:00Z',
    },
  ],
  keys: [
    {
      purpose: 'server-signing',
      keyId: 'k1:0123456789abcdef0123456789abcdef',
      algorithm: 'ecdsa-p256',
      generation: '3',
      validFrom: '2026-10-01T00:00:00Z',
      announceAt: null,
      validTo: null,
      nextChangeDue: '2027-01-01T00:00:00Z',
      overdue: false,
    },
    {
      purpose: 'memory-seal',
      keyId: 'm1:abc',
      algorithm: 'aes-256-gcm',
      generation: '2',
      validFrom: '2026-01-01T00:00:00Z',
      announceAt: null,
      validTo: null,
      nextChangeDue: '2026-11-01T00:00:00Z',
      overdue: true,
    },
    {
      purpose: 'link-seal',
      keyId: 'l1:abc',
      algorithm: 'aes-256-gcm',
      generation: '1',
      validFrom: '2026-01-01T00:00:00Z',
      announceAt: null,
      validTo: null,
      nextChangeDue: null,
      overdue: false,
    },
  ],
  relock: { running: true, keyId: 'm1:abc', remaining: 12 },
  singleLockRecords: 4,
  keyStore: { backend: 'filestore', persistent: true },
  strict: { floor: '2026.11', requestLocks: 2 },
  generatedAt: '2026-12-08T09:00:00Z',
}

const draw = (value: CryptoReport): string =>
  renderToStaticMarkup(createElement(JobTable, { report: value })) +
  renderToStaticMarkup(createElement(ConnectionTable, { report: value }))

const text = (html: string): string => html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

void test('AC-53 the page shows every field the report gives', () => {
  const shown = text(draw(report))
  const expected = [
    report.suite,
    report.floor,
    report.effectiveFloor,
    report.spareText,
    'filestore, persistent',
    '4',
    ...report.jobs.flatMap((j) => [j.job, j.algorithm]),
    ...report.stillAccepted.flatMap((s) => [s.job, s.algorithm, s.endDate]),
    ...report.vendorSchemes.flatMap((v) => [v.name, v.algorithm]),
    ...report.connections.map((c) => c.destination),
    ...report.keys.flatMap((k) => [k.purpose, k.keyId, k.algorithm]),
    'TLS 1.3, X25519MLKEM768, post-quantum',
    'TLS 1.2, no post-quantum',
    'overdue, was due 2026-11-01',
    'next change due 2027-01-01',
    'no change scheduled',
    're-lock running onto m1:abc, 12 left',
  ]
  for (const word of expected) assert.ok(shown.includes(word), `page lacks "${word}"`)
})

void test('AC-53 a connection with no agreement says not yet seen, and a spare says no spare yet', () => {
  const shown = text(draw({ ...report, connections: [] }))
  assert.ok(shown.includes(CRYPTO_WORDS.noAgreement))
  assert.ok(shown.includes('no spare yet'))
})

void test('AC-53 the page names key ids and no key material, and never uses the forbidden words', () => {
  const html = draw(report)
  assert.ok(html.includes('k1:0123456789abcdef0123456789abcdef'))
  for (const word of ['quantum-proof', 'unbreakable', 'most secure'])
    assert.equal(html.toLowerCase().includes(word), false)
})

void test('AC-53 tables have captions and column and row headers for assistive tools', () => {
  const html = draw(report)
  assert.equal((html.match(/<table/g) ?? []).length, (html.match(/<caption>/g) ?? []).length)
  assert.ok(html.includes('scope="col"') && html.includes('scope="row"'))
})

void test('AC-53 the page reads GET /api/crypto and starts in a loading state', async () => {
  const asked: string[] = []
  const api = createCryptoApi((url) => {
    asked.push(url)
    return Promise.resolve(Response.json(report))
  })
  assert.deepEqual(await api.report(), report)
  assert.deepEqual(asked, ['/api/crypto'])
  const html = renderToStaticMarkup(createElement(CryptoPage, { api }))
  assert.ok(html.includes('data-crypto-status="loading"'))
})

void test('AC-53 an answer that is not a report is refused in one sentence', async () => {
  const api = createCryptoApi(() => Promise.resolve(Response.json({ hello: 1 })))
  await assert.rejects(api.report(), { message: NOT_CRYPTO })
  const down = createCryptoApi(() => Promise.reject(new Error('no')))
  await assert.rejects(down.report())
})

const at = <T>(list: readonly T[], index: number): T => {
  const found = list[index]
  assert.ok(found !== undefined)
  return found
}

void test('AC-53 the words for agreement, rotation and re-lock', () => {
  const peer = at(report.connections, 0)
  const vendor = at(report.connections, 1)
  assert.equal(agreedOf(peer), 'TLS 1.3, X25519MLKEM768, post-quantum')
  assert.equal(agreedOf(vendor), 'TLS 1.2, no post-quantum')
  assert.equal(
    agreedOf({ ...vendor, tlsVersion: '1.3', keyExchange: 'X25519' }),
    'TLS 1.3, X25519, no post-quantum',
  )
  assert.equal(rotationOf(at(report.keys, 2)), 'no change scheduled')
  assert.equal(relockOf({ running: false, keyId: null, remaining: 0 }), 'no re-lock running')
  assert.equal(
    relockOf({ running: true, keyId: null, remaining: 2 }),
    're-lock running onto the newest key, 2 left',
  )
})

void test('AC-53 the guard crypto API reads GET /api/crypto through fetch', async () => {
  const real = globalThis.fetch
  const seen: string[] = []
  globalThis.fetch = ((url: string) => {
    seen.push(url)
    return Promise.resolve(Response.json(report))
  }) as typeof fetch
  try {
    assert.equal((await guardCrypto().report()).suite, report.suite)
    assert.deepEqual(seen, ['/api/crypto'])
  } finally {
    globalThis.fetch = real
  }
})

void test('AC-53 every answer short of a whole report is refused', async () => {
  const lists = ['jobs', 'stillAccepted', 'vendorSchemes', 'connections', 'keys'] as const
  const broken: unknown[] = [
    null,
    'a report',
    { ...report, suite: 1 },
    { ...report, effectiveFloor: null },
    { ...report, keyStore: 'filestore' },
    { ...report, strict: 1 },
    ...lists.map((list) => ({ ...report, [list]: {} })),
  ]
  for (const answer of broken) {
    const api = createCryptoApi(() => Promise.resolve(Response.json(answer)))
    await assert.rejects(api.report(), { message: NOT_CRYPTO })
  }
})

void test('AC-53 the words for days, due and overdue keys and a named re-lock key', () => {
  assert.equal(dayOf(null), 'none')
  assert.equal(dayOf('2026-12-01T10:00:00Z'), '2026-12-01')
  assert.equal(rotationOf(at(report.keys, 0)), 'next change due 2027-01-01')
  assert.equal(rotationOf(at(report.keys, 1)), 'overdue, was due 2026-11-01')
  assert.equal(
    relockOf({ running: true, keyId: 'k1:abc', remaining: 1 }),
    're-lock running onto k1:abc, 1 left',
  )
})
