import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { CryptoReport } from '@baori/contract/crypto'

import { cryptoCommand, cryptoFlagsOf, readCryptoReport } from '../src/cli/crypto/crypto-command.js'
import { connectionText, cryptoLines } from '../src/cli/crypto/crypto-text.js'
import { keep } from './cli-support.js'

const report = (over: Partial<CryptoReport> = {}): CryptoReport => ({
  suite: '2026.06',
  floor: '2026.06',
  effectiveFloor: '2026.06',
  jobs: [
    { job: 'signing.request', algorithm: 'ecdsa-p256' },
    { job: 'signing.longLived', algorithm: 'ed25519+ml-dsa-65' },
  ],
  stillAccepted: [{ job: 'sealing', algorithm: 'aes-128-gcm', endDate: '2027-06-30' }],
  vendorSchemes: [{ name: 'carrier', algorithm: 'hmac-sha256', kind: 'vendor', inUse: true }],
  spare: null,
  spareText: 'no spare yet',
  connections: [],
  keys: [
    {
      purpose: 'server-signing',
      keyId: 'k1:abc',
      algorithm: 'ed25519',
      generation: 'g1',
      validFrom: '2026-01-01T00:00:00Z',
      announceAt: null,
      validTo: null,
      nextChangeDue: '2027-01-01T00:00:00Z',
      overdue: false,
    },
  ],
  relock: { running: false, keyId: null, remaining: 0 },
  singleLockRecords: 3,
  keyStore: { backend: 'filestore', persistent: true },
  strict: { floor: null, requestLocks: 1 },
  generatedAt: '2026-12-08T00:00:00Z',
  ...over,
})

const run = async (r: CryptoReport, json = false) => {
  const lines: string[] = []
  const io = { cwd: '/x', out: (l: string) => lines.push(l), err: (l: string) => lines.push(l) }
  const code = await cryptoCommand({ json, url: 'http://g', read: () => Promise.resolve(r) }, io)
  return { code, text: lines.join('\n') }
}

const snapshot = (dir: string): string =>
  readdirSync(dir)
    .sort()
    .map(
      (n) =>
        `${n}:${String(statSync(join(dir, n)).mtimeMs)}:${createHash('sha256')
          .update(readFileSync(join(dir, n)))
          .digest('hex')}`,
    )
    .join('|')

// @obligation AC-50
void test('AC-50 baori crypto prints every field and leaves the folder unchanged', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'crypto-cli-'))
  writeFileSync(join(dir, 'a.txt'), 'x')
  const before = snapshot(dir)
  const { code, text } = await run(report())
  assert.equal(code, 0)
  for (const want of [
    '2026.06',
    'signing.request: ecdsa-p256',
    'ed25519+ml-dsa-65',
    'aes-128-gcm until 2027-06-30',
    'carrier',
    'no agreement yet',
    'k1:abc',
    'next change due 2027-01-01',
    'filestore, persistent',
    'single customer lock: 3',
    'floor none, 1 request',
  ]) {
    assert.ok(text.includes(want), want)
  }
  assert.equal(snapshot(dir), before)
  rmSync(dir, { recursive: true })
})

// @obligation AC-50
void test('AC-50 baori crypto only asks with one GET and sends nothing', async () => {
  const seen: { method: string | undefined; body: unknown }[] = []
  const original = globalThis.fetch
  globalThis.fetch = (_: unknown, init?: RequestInit) => {
    seen.push({ method: init?.method, body: init?.body })
    return Promise.resolve(new Response(JSON.stringify(report())))
  }
  try {
    const got = await readCryptoReport('http://g/')
    assert.equal(got.suite, '2026.06')
  } finally {
    globalThis.fetch = original
  }
  assert.deepEqual(seen, [{ method: 'GET', body: undefined }])
})

void test('AC-50 flags and an unreachable guard each say one sentence', async () => {
  assert.throws(() => cryptoFlagsOf(['--bogus'], {}), /takes only/)
  assert.throws(() => cryptoFlagsOf([], {}), /needs --url/)
  assert.deepEqual(cryptoFlagsOf(['--json'], { BAORI_GUARD_URL: 'http://e' }), {
    json: true,
    url: 'http://e',
  })
  const original = globalThis.fetch
  globalThis.fetch = () => Promise.reject(new Error('down'))
  try {
    await assert.rejects(readCryptoReport('http://g'), /did not give a crypto report/)
  } finally {
    globalThis.fetch = original
  }
})

// @obligation AC-51
void test('AC-51 a vendor on TLS 1.2 shows no post-quantum, and a PQ link shows it', async () => {
  const connections: CryptoReport['connections'] = [
    {
      destination: 'api.carrier.example',
      class: 'vendor',
      tlsVersion: '1.2',
      keyExchange: 'not-recorded',
      postQuantum: false,
      observedAt: '2026-12-01T00:00:00Z',
    },
    {
      destination: 'peer:8443',
      class: 'baori',
      tlsVersion: '1.3',
      keyExchange: 'X25519MLKEM768',
      postQuantum: true,
      observedAt: '2026-12-01T00:00:00Z',
    },
  ]
  const [vendorOnly] = connections
  assert.ok(vendorOnly)
  const { text } = await run(report({ connections }))
  assert.match(text, /api\.carrier\.example \(vendor\): TLS 1\.2, no post-quantum, seen/)
  assert.match(text, /peer:8443 \(baori\): TLS 1\.3, X25519MLKEM768, post-quantum key exchange/)
  assert.ok(!text.includes('no agreement yet'))
  assert.equal(
    connectionText({
      ...vendorOnly,
      tlsVersion: '1.3',
      keyExchange: 'X25519',
    }),
    'TLS 1.3, X25519, no post-quantum',
  )
})

// @obligation AC-52
void test('AC-52 a connection with no agreement says not yet seen', async () => {
  assert.match((await run(report())).text, /not yet seen/)
})

// @obligation AC-61
void test('AC-61 spare null prints no spare yet', async () => {
  const { text } = await run(report())
  assert.match(text, /Spare long-lived algorithm: no spare yet/)
  assert.equal((JSON.parse((await run(report(), true)).text) as CryptoReport).spare, null)
})

// @obligation AC-54
void test('AC-54 no output holds key material, even from a server that sent extra fields', async () => {
  const secret = 'PRIVATE-KEY-MATERIAL-9f8e7d'
  const dirty = report() as unknown as Record<string, unknown>
  dirty.privateKey = secret
  Object.assign((dirty.keys as Record<string, unknown>[])[0] ?? {}, { secret })
  const plain = (await run(dirty as unknown as CryptoReport)).text
  const json = (await run(dirty as unknown as CryptoReport, true)).text
  for (const text of [plain, json, cryptoLines(report()).join('\n')]) {
    assert.ok(!text.includes(secret))
    assert.ok(!/BEGIN [A-Z ]*PRIVATE KEY/.test(text))
    assert.ok(!/quantum-proof|unbreakable|most secure/i.test(text))
  }
})

// @obligation AC-50
void test('AC-50 baori crypto --key sends the operator key, and no key sends the dev key', async () => {
  assert.deepEqual(cryptoFlagsOf(['--url', 'http://g', '--key', 'op-key'], {}), {
    json: false,
    url: 'http://g',
    key: 'op-key',
  })
  const auth: (string | null)[] = []
  const original = globalThis.fetch
  globalThis.fetch = (_: unknown, init?: RequestInit) => {
    auth.push(new Headers(init?.headers).get('authorization'))
    return Promise.resolve(new Response(JSON.stringify(report())))
  }
  try {
    await readCryptoReport('http://g', 'op-key')
    await readCryptoReport('http://g')
  } finally {
    globalThis.fetch = original
  }
  assert.equal(auth[0], 'Bearer op-key')
  assert.ok(auth[1] !== null && auth[1] !== 'Bearer op-key', 'no --key sends the dev key')
  const keys: (string | undefined)[] = []
  await cryptoCommand(
    {
      json: true,
      url: 'http://g',
      key: 'op-key',
      read: (_url, key) => {
        keys.push(key)
        return Promise.resolve(report())
      },
    },
    keep('.'),
  )
  assert.deepEqual(keys, ['op-key'])
})
