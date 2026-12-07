import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { generateKeyPairSync, sign } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  DOCS_KEY_FILE,
  DOCS_PAYLOAD_TYPE,
  DocsRefusal,
  docsKey,
  pae,
  type DocsBundle,
  type SerialStore,
} from '../src/docs/bundle.ts'
import { docsSearch, fileSerials, realDocsSource, type DocsSource } from '../src/docs/search.ts'

const repo = join(import.meta.dirname, '../../..')

/** A fresh Ed25519 key pair for one test: the test-only override of the committed docs key. */
function keyPair(): { publicPem: string; privatePem: string } {
  const pair = generateKeyPairSync('ed25519')
  return {
    publicPem: pair.publicKey.export({ type: 'spki', format: 'pem' }),
    privatePem: pair.privateKey.export({ type: 'pkcs8', format: 'pem' }),
  }
}

const pages = Array.from({ length: 7 }, (_, i) => ({
  id: `guide-${String(i)}`,
  title: `Release guide ${String(i)}`,
  text: `How to release an agent to staging, part ${String(i)}.`,
}))

function body(serial: number, expiresAt = '2027-01-01T00:00:00.000Z'): DocsBundle {
  return { serial, updated_at: '2026-11-20T09:00:00.000Z', expires_at: expiresAt, pages }
}

function signed(privatePem: string, content: unknown): string {
  const bytes = Buffer.from(JSON.stringify(content))
  const signature = sign(null, pae(DOCS_PAYLOAD_TYPE, bytes), privatePem)
  return JSON.stringify({
    payloadType: DOCS_PAYLOAD_TYPE,
    payload: bytes.toString('base64'),
    signature: signature.toString('base64'),
  })
}

function memorySerials(start = 0): SerialStore & { value: () => number } {
  let installed = start
  return {
    read: () => installed,
    write: (serial) => {
      installed = serial
    },
    value: () => installed,
  }
}

function source(over: Partial<DocsSource> & { bundle: string; key: string }): DocsSource {
  return {
    readKey: () => over.key,
    readBundle: () => over.bundle,
    serials: over.serials ?? memorySerials(),
    now: over.now ?? (() => new Date('2026-12-01T00:00:00.000Z')),
  }
}

const refusedWith = (code: string) => (error: unknown) =>
  error instanceof DocsRefusal && error.code === code && error.nextStep !== ''

// @obligation AC-54
void test('AC-54 (PI-11): a docs bundle with a lower serial than the installed one is refused', () => {
  const keys = keyPair()
  const serials = memorySerials(5)
  const run = source({ key: keys.publicPem, bundle: signed(keys.privatePem, body(4)), serials })
  assert.throws(() => docsSearch(run, { query: 'release' }), refusedWith('docs_bundle_refused'))
  assert.equal(serials.value(), 5)
})

// @obligation AC-54
void test('AC-54 (PI-11): a higher serial is accepted and becomes the installed serial', () => {
  const keys = keyPair()
  const serials = memorySerials(5)
  const run = source({ key: keys.publicPem, bundle: signed(keys.privatePem, body(6)), serials })
  assert.equal(docsSearch(run, { query: 'release' }).answers.length, 5)
  assert.equal(serials.value(), 6)
})

// @obligation AC-54
void test('AC-54 (PI-11): a bundle signed by another key or in the wrong shape is refused', () => {
  const keys = keyPair()
  const other = keyPair()
  for (const bundle of [
    signed(other.privatePem, body(1)),
    signed(keys.privatePem, { serial: 0, pages: [] }),
    'not json',
    JSON.stringify({ payloadType: 'text/plain', payload: '', signature: '' }),
  ])
    assert.throws(
      () => docsSearch(source({ key: keys.publicPem, bundle }), { query: 'release' }),
      refusedWith('docs_bundle_refused'),
    )
})

// @obligation AC-55
void test('AC-55 (PI-11): past expiry each answer is marked old with its last updated date', () => {
  const keys = keyPair()
  const bundle = signed(keys.privatePem, body(1, '2026-11-25T00:00:00.000Z'))
  const answers = docsSearch(source({ key: keys.publicPem, bundle }), { query: 'release' }).answers
  assert.ok(answers.length > 0)
  for (const answer of answers) {
    assert.equal(answer.old, true)
    assert.equal(answer.last_updated, '2026-11-20')
  }
})

// @obligation AC-55
void test('AC-55 (PI-11): before expiry answers are not marked old', () => {
  const keys = keyPair()
  const bundle = signed(keys.privatePem, body(1))
  const answers = docsSearch(source({ key: keys.publicPem, bundle }), { query: 'staging' }).answers
  assert.ok(answers.every((answer) => !answer.old))
})

// @obligation AC-56
void test('AC-56 (PI-11): the committed docs-key.pub ships empty and docs search fails closed with docs_key_unset', () => {
  assert.equal(readFileSync(DOCS_KEY_FILE, 'utf8').trim(), '')
  const real = realDocsSource()
  assert.ok(real.now() instanceof Date)
  assert.equal(typeof real.readBundle(), 'string')
  const keys = keyPair()
  const run = { ...real, readBundle: () => signed(keys.privatePem, body(1)) }
  assert.throws(
    () => docsSearch({ ...run, serials: memorySerials() }, { query: 'release' }),
    (error: unknown) =>
      refusedWith('docs_key_unset')(error) &&
      (error as DocsRefusal).nextStep.includes('released baori'),
  )
})

// @obligation AC-56
void test('AC-56 (PI-11): a key that is not an Ed25519 public key fails closed as unset', () => {
  assert.throws(() => docsKey('not a key'), refusedWith('docs_key_unset'))
  const rsa = generateKeyPairSync('rsa', { modulusLength: 1024 })
  const pem = rsa.publicKey.export({ type: 'spki', format: 'pem' })
  assert.throws(() => docsKey(pem), refusedWith('docs_key_unset'))
})

// @obligation AC-54
void test('AC-54 (PI-11): docs search pages its answers and refuses a made-up cursor', () => {
  const keys = keyPair()
  const run = source({ key: keys.publicPem, bundle: signed(keys.privatePem, body(1)) })
  const first = docsSearch(run, { query: 'release guide' })
  assert.equal(first.answers.length, 5)
  assert.ok(first.next_cursor !== undefined)
  const rest = docsSearch(run, { query: 'release guide', cursor: first.next_cursor })
  assert.equal(rest.answers.length, 2)
  assert.equal(rest.next_cursor, undefined)
  for (const cursor of ['made-up', first.next_cursor])
    assert.throws(() => docsSearch(run, { query: 'other', cursor }), refusedWith('cursor_invalid'))
})

void test('the file serial store starts at zero and keeps the highest serial', () => {
  const folder = mkdtempSync(join(tmpdir(), 'docs-serial-'))
  try {
    const store = fileSerials(join(folder, 'nested', 'docs-serial'))
    assert.equal(store.read(), 0)
    store.write(9)
    assert.equal(store.read(), 9)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

// @obligation AC-56
void test('AC-56 (PI-11): the build script signs a bundle with a key from outside the repository and refuses one inside', () => {
  const folder = mkdtempSync(join(tmpdir(), 'docs-bundle-'))
  try {
    const keys = keyPair()
    mkdirSync(join(folder, 'pages'))
    writeFileSync(
      join(folder, 'pages', 'start.md'),
      '# Start here\n\nRelease an agent to staging.\n',
    )
    writeFileSync(join(folder, 'docs.key'), keys.privatePem)
    const out = join(folder, 'bundle.json')
    const script = join(repo, 'scripts/docs-bundle.mjs')
    const args = ['--pages', join(folder, 'pages'), '--serial', '3', '--days', '30']
    execFileSync('node', [script, ...args, '--key', join(folder, 'docs.key'), '--out', out])
    const run = source({ key: keys.publicPem, bundle: readFileSync(out, 'utf8') })
    assert.equal(docsSearch(run, { query: 'staging' }).answers[0]?.title, 'Start here')
    assert.throws(
      () =>
        execFileSync('node', [script, ...args, '--key', join(repo, 'package.json')], {
          stdio: 'pipe',
        }),
      /inside the repository/,
    )
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})
