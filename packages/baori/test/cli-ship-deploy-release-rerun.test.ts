import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRelease } from '@baori/contract'
import { digestOf, keySigner } from '@baori/contract/signing'

import { runRelease } from '../src/release/run-release.js'
import { git } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

// @obligation AC-44
void test('AC-44: a second release with identical inputs names the existing folder and writes no folder n+1', async () => {
  const scratch = scratchProject()
  try {
    const said: string[] = []
    const first = await runRelease(runIn(scratch))
    const later = () => new Date('2026-11-27T08:00:00.000Z')
    const again = await runRelease(runIn(scratch, { clock: later, say: (line) => said.push(line) }))
    assert.equal(again.written, false)
    assert.equal(again.folder, first.folder)
    assert.equal(again.digest, first.digest)
    assert.equal(again.digest, digestOf(readFileSync(join(first.folder, 'release.json'))))
    assert.deepEqual(said, [`Release 1 already holds these inputs: ${first.folder}`])
    assert.deepEqual(readdirSync(join(scratch.root, '.baori/ship')), ['1'])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-44
void test('AC-44: a release with changed inputs takes the next number and names the one before it', async () => {
  const scratch = scratchProject()
  try {
    const first = await runRelease(runIn(scratch))
    writeFileSync(join(scratch.root, 'notes.md'), 'made-up change\n')
    git(scratch.root, 'add', '-A')
    git(scratch.root, 'commit', '-q', '-m', 'made-up change')
    const second = await runRelease(runIn(scratch))
    assert.equal(second.sequence, 2)
    const release = checkRelease(
      JSON.parse(readFileSync(join(second.folder, 'release.json'), 'utf8')),
    )
    assert.ok(release.ok)
    assert.equal(release.value.previous, first.digest)
    assert.deepEqual(release.value.source.authors, { persons: [], unmatched: 1 })
  } finally {
    scratch.drop()
  }
})

const coded = (code: string) => (error: { code?: string }) => error.code === code

// @obligation AC-20
void test('AC-20: the committed last-release record carries the chain to a clone with no .baori/ship, and a fork is refused', async () => {
  const scratch = scratchProject()
  try {
    const first = await runRelease(runIn(scratch))
    const record = join(scratch.root, '.baori/last-release.json')
    assert.deepEqual(JSON.parse(readFileSync(record, 'utf8')), {
      sequence: 1,
      digest: first.digest,
    })
    rmSync(join(scratch.root, '.baori/ship'), { recursive: true })
    writeFileSync(join(scratch.root, 'notes.md'), 'made-up change\n')
    git(scratch.root, 'add', '-A')
    git(scratch.root, 'commit', '-q', '-m', 'made-up change')
    const second = await runRelease(runIn(scratch))
    assert.equal(second.sequence, 2)
    const read = checkRelease(JSON.parse(readFileSync(join(second.folder, 'release.json'), 'utf8')))
    assert.ok(read.ok)
    assert.equal(read.value.previous, first.digest)
    writeFileSync(record, JSON.stringify({ sequence: 2, digest: `sha256:${'1'.repeat(64)}` }))
    await assert.rejects(runRelease(runIn(scratch)), coded('release-input-broken'))
    writeFileSync(record, '{"sequence":"two"}')
    await assert.rejects(runRelease(runIn(scratch)), coded('release-input-broken'))
  } finally {
    scratch.drop()
  }
})

// @obligation AC-44
void test('AC-44: a previous folder whose signed bundle is changed or gone is refused, never reused or chained', async () => {
  const scratch = scratchProject()
  try {
    const first = await runRelease(runIn(scratch))
    const bundle = join(first.folder, 'release.sigstore.json')
    const text = readFileSync(bundle, 'utf8')
    writeFileSync(bundle, text.replace(/"sig":\s*"[A-Za-z0-9+/]{4}/u, '"sig":"AAAA'))
    await assert.rejects(runRelease(runIn(scratch)), coded('release-input-broken'))
    rmSync(bundle)
    await assert.rejects(runRelease(runIn(scratch)), coded('release-input-broken'))
  } finally {
    scratch.drop()
  }
})

const outsideSigner = () => {
  const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const der = pair.publicKey.export({ type: 'spki', format: 'der' })
  const signer = keySigner({
    keyid: digestOf(der),
    scheme: 'ecdsa-p256-sha256',
    privateKey: pair.privateKey,
  })
  const publicKeyPem = pair.publicKey.export({ type: 'spki', format: 'pem' })
  return Object.assign(Object.create(signer) as typeof signer, { publicKeyPem })
}

// @obligation AC-20
void test('AC-20: a test release signed by a key outside the trust policy says so, and a strict one is refused', async () => {
  const scratch = scratchProject()
  try {
    const said: string[] = []
    const signer = outsideSigner()
    const run = runIn(scratch, {
      signer: () => Promise.resolve(signer),
      say: (line) => said.push(line),
    })
    assert.equal((await runRelease(run)).written, true)
    assert.ok(
      said.some((line) => line.includes('does not list, so it is checked against that key alone')),
    )
    rmSync(join(scratch.root, '.baori/ship'), { recursive: true })
    rmSync(join(scratch.root, '.baori/last-release.json'))
    await assert.rejects(runRelease({ ...run, scope: 'strict' }), (error: { message?: string }) =>
      (error.message ?? '').includes('not in .baori/trust'),
    )
  } finally {
    scratch.drop()
  }
})
