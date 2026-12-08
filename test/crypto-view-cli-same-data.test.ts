import assert from 'node:assert/strict'
import { test } from 'node:test'
import * as React from 'react'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import type { CryptoReport } from '@baori/contract/crypto'

import { cryptoLines } from '../packages/baori/src/cli/crypto/crypto-text.js'
import { ConnectionTable } from '../packages/view/src/components/crypto/ConnectionTable.js'
import { JobTable } from '../packages/view/src/components/crypto/JobTable.js'

// Run from the repository root, tsx reads no jsx setting and compiles with React.createElement.
;(globalThis as { React?: unknown }).React = React

const report: CryptoReport = {
  suite: '2026.12',
  floor: '2026.10',
  effectiveFloor: '2026.11',
  jobs: [
    { job: 'transit', algorithm: 'tls13-x25519mlkem768' },
    { job: 'sealing', algorithm: 'aes-256-gcm' },
  ],
  stillAccepted: [{ job: 'sealing', algorithm: 'aes-128-gcm', endDate: '2027-06-30' }],
  vendorSchemes: [{ name: 'stripe', algorithm: 'hmac-sha256', kind: 'vendor', inUse: true }],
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
  ],
  relock: { running: false, keyId: null, remaining: 0 },
  singleLockRecords: 4,
  keyStore: { backend: 'filestore', persistent: true },
  strict: { floor: null, requestLocks: 1 },
  generatedAt: '2026-12-08T09:00:00Z',
}

const words = (value: string): string => value.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

// @obligation AC-53
void test('AC-53 the crypto page and baori crypto show the same facts from one report', () => {
  const page = words(
    renderToStaticMarkup(createElement(JobTable, { report })) +
      renderToStaticMarkup(createElement(ConnectionTable, { report })),
  )
  const cli = cryptoLines(report).join('\n')
  const facts = [
    report.suite,
    report.floor,
    report.effectiveFloor,
    report.spareText,
    ...report.jobs.flatMap((j) => [j.job, j.algorithm]),
    ...report.stillAccepted.flatMap((s) => [s.algorithm, s.endDate]),
    ...report.vendorSchemes.flatMap((v) => [v.name, v.algorithm]),
    ...report.connections.map((c) => c.destination),
    ...report.keys.flatMap((k) => [k.purpose, k.keyId, k.algorithm]),
  ]
  for (const fact of facts) {
    assert.ok(page.includes(fact), `the page lacks "${fact}"`)
    assert.ok(cli.includes(fact), `the command lacks "${fact}"`)
  }
})
