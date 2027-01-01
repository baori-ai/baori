import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { generateKeyPairSync } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  DOCS_KEY_FILE,
  DocsRefusal,
  docsKey,
  loadBundle,
  type DocsBundle,
  type SerialStore,
} from '../src/docs/bundle.ts'
import { docsSearch, fileSerials, realDocsSource, type DocsSource } from '../src/docs/search.ts'
import { docsLocks } from './tools/docs-locks.ts'

const repo = join(import.meta.dirname, '../../..')

const pages = Array.from({ length: 7 }, (_, i) => ({
  id: `guide-${String(i)}`,
  title: `Release guide ${String(i)}`,
  text: `How to release an agent to staging, part ${String(i)}.`,
}))

function body(serial: number, expiresAt = '2027-01-01T00:00:00.000Z'): DocsBundle {
  return { serial, updated_at: '2026-11-20T09:00:00.000Z', expires_at: expiresAt, pages }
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
  const keys = docsLocks()
  const serials = memorySerials(5)
  const run = source({ key: keys.keyText, bundle: keys.signed(body(4)), serials })
  assert.throws(() => docsSearch(run, { query: 'release' }), refusedWith('docs_bundle_refused'))
  assert.equal(serials.value(), 5)
})

// @obligation AC-54
void test('AC-54 (PI-11): a higher serial is accepted and becomes the installed serial', () => {
  const keys = docsLocks()
  const serials = memorySerials(5)
  const run = source({ key: keys.keyText, bundle: keys.signed(body(6)), serials })
  assert.equal(docsSearch(run, { query: 'release' }).answers.length, 5)
  assert.equal(serials.value(), 6)
})

// @obligation AC-54
void test('AC-54 (PI-11): a bundle signed by another key or in the wrong shape is refused', () => {
  const keys = docsLocks()
  const other = docsLocks()
  for (const bundle of [
    other.signed(body(1)),
    keys.signed({ serial: 0, pages: [] }),
    'not json',
    JSON.stringify({ payloadType: 'text/plain', payload: '', signatures: [] }),
  ])
    assert.throws(
      () => docsSearch(source({ key: keys.keyText, bundle }), { query: 'release' }),
      refusedWith('docs_bundle_refused'),
    )
})

// @obligation AC-55
void test('AC-55 (PI-11): past expiry each answer is marked old with its last updated date', () => {
  const keys = docsLocks()
  const bundle = keys.signed(body(1, '2026-11-25T00:00:00.000Z'))
  const answers = docsSearch(source({ key: keys.keyText, bundle }), { query: 'release' }).answers
  assert.ok(answers.length > 0)
  for (const answer of answers) {
    assert.equal(answer.old, true)
    assert.equal(answer.last_updated, '2026-11-20')
  }
})

// @obligation AC-55
void test('AC-55 (PI-11): before expiry answers are not marked old', () => {
  const keys = docsLocks()
  const bundle = keys.signed(body(1))
  const answers = docsSearch(source({ key: keys.keyText, bundle }), { query: 'staging' }).answers
  assert.ok(answers.every((answer) => !answer.old))
})

// @obligation AC-56
void test('AC-56 (PI-11): the committed docs-key.pub holds the docs key records and a bundle signed by another key is refused', () => {
  const shipped = JSON.parse(readFileSync(DOCS_KEY_FILE, 'utf8')) as readonly {
    alg: string
    generation: string
  }[]
  assert.deepEqual(shipped.map((one) => one.alg).sort(), ['ecdsa-p256-sha256', 'ml-dsa-65'])
  assert.equal(new Set(shipped.map((one) => one.generation)).size, 1)
  const real = realDocsSource()
  assert.ok(real.now() instanceof Date)
  assert.equal(typeof real.readBundle(), 'string')
  const keys = docsLocks()
  const run = { ...real, readBundle: () => keys.signed(body(1)) }
  assert.throws(
    () => docsSearch({ ...run, serials: memorySerials() }, { query: 'release' }),
    (error: unknown) =>
      refusedWith('docs_bundle_refused')(error) &&
      (error as DocsRefusal).nextStep.includes('released baori'),
  )
})

// @obligation AC-56
void test('AC-56 (PI-11): a docs key file that is not a list of key records fails closed as unset', () => {
  assert.throws(() => docsKey(''), refusedWith('docs_key_unset'))
  assert.throws(() => docsKey('not a key'), refusedWith('docs_key_unset'))
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 })
  const pem = rsa.publicKey.export({ type: 'spki', format: 'pem' })
  assert.throws(() => docsKey(pem), refusedWith('docs_key_unset'))
  assert.throws(() => docsKey('[]'), refusedWith('docs_key_unset'))
  const [record] = docsLocks().records
  assert.throws(
    () => docsKey(JSON.stringify([{ ...record, pub: 'bm90IGEga2V5' }])),
    refusedWith('docs_key_unset'),
  )
})

// @obligation AC-28
void test('AC-28 FR-11: a docs bundle with only one lock, or locks of two generations, is refused', () => {
  const keys = docsLocks()
  const other = docsLocks('docs-other')
  for (const bundle of [
    keys.signed(body(1), ['ecdsa-p256-sha256']),
    keys.signed(body(1), ['ml-dsa-65']),
  ])
    assert.throws(
      () => loadBundle(bundle, keys.keyText, memorySerials()),
      refusedWith('docs_bundle_refused'),
    )
  const ecdsaOnly = JSON.parse(keys.signed(body(1), ['ecdsa-p256-sha256'])) as {
    signatures: unknown[]
  }
  const mldsaOnly = JSON.parse(other.signed(body(1), ['ml-dsa-65'])) as { signatures: unknown[] }
  const mixed = JSON.stringify({
    ...ecdsaOnly,
    signatures: [...ecdsaOnly.signatures, ...mldsaOnly.signatures],
  })
  const bothKeys = JSON.stringify([...keys.records, ...other.records])
  assert.throws(
    () => loadBundle(mixed, bothKeys, memorySerials()),
    refusedWith('docs_bundle_refused'),
  )
  assert.equal(loadBundle(keys.signed(body(1)), bothKeys, memorySerials()).serial, 1)
})

// @obligation AC-54
void test('AC-54 (PI-11): docs search pages its answers and refuses a made-up cursor', () => {
  const keys = docsLocks()
  const run = source({ key: keys.keyText, bundle: keys.signed(body(1)) })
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
// @obligation AC-28
void test('AC-28 AC-56 (PI-11): the build script signs a bundle with both locks from keys outside the repository and refuses one inside', () => {
  const folder = mkdtempSync(join(tmpdir(), 'docs-bundle-'))
  try {
    const keys = docsLocks()
    mkdirSync(join(folder, 'pages'))
    writeFileSync(
      join(folder, 'pages', 'start.md'),
      '# Start here\n\nRelease an agent to staging.\n',
    )
    writeFileSync(join(folder, 'ecdsa.key'), keys.privatePems['ecdsa-p256-sha256'])
    writeFileSync(join(folder, 'mldsa.key'), keys.privatePems['ml-dsa-65'])
    const out = join(folder, 'bundle.json')
    const records = join(folder, 'docs-key.pub')
    const script = join(repo, 'scripts/docs-bundle.mjs')
    const args = ['--pages', join(folder, 'pages'), '--serial', '3', '--days', '30']
    const locks = [
      '--ecdsa-key',
      join(folder, 'ecdsa.key'),
      '--mldsa-key',
      join(folder, 'mldsa.key'),
    ]
    execFileSync('node', [script, ...args, ...locks, '--out', out, '--records', records])
    const envelope = JSON.parse(readFileSync(out, 'utf8')) as { signatures: { keyid: string }[] }
    const written = JSON.parse(readFileSync(records, 'utf8')) as { kid: string; alg: string }[]
    assert.deepEqual(
      written.map((record) => record.alg),
      ['ecdsa-p256-sha256', 'ml-dsa-65'],
    )
    assert.deepEqual(
      envelope.signatures.map((sig) => sig.keyid),
      keys.records.map((record) => record.kid),
    )
    assert.deepEqual(
      written.map((record) => record.kid),
      keys.records.map((record) => record.kid),
    )
    const run = source({ key: keys.keyText, bundle: readFileSync(out, 'utf8') })
    assert.equal(docsSearch(run, { query: 'staging' }).answers[0]?.title, 'Start here')
    const inside = [
      '--ecdsa-key',
      join(repo, 'package.json'),
      '--mldsa-key',
      join(folder, 'mldsa.key'),
    ]
    assert.throws(
      () => execFileSync('node', [script, ...args, ...inside], { stdio: 'pipe' }),
      /inside the repository/,
    )
    const swapped = [
      '--ecdsa-key',
      join(folder, 'mldsa.key'),
      '--mldsa-key',
      join(folder, 'ecdsa.key'),
    ]
    assert.throws(
      () => execFileSync('node', [script, ...args, ...swapped, '--out', out], { stdio: 'pipe' }),
      /must be a ecdsa-p256-sha256 private key/,
    )
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

// @obligation AC-12
void test('AC-12: with no docs bundle on disk the search says the bundle is missing, not that it is broken or found nothing', () => {
  const keys = docsLocks()
  for (const bundle of ['', ' \n'])
    assert.throws(
      () => docsSearch(source({ bundle, key: keys.keyText }), { query: 'release' }),
      (error: unknown) =>
        refusedWith('docs_bundle_refused')(error) &&
        (error as DocsRefusal).message ===
          'This build of Baori has no docs bundle, so nothing was searched.',
    )
})
