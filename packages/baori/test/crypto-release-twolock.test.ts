/**
 * Baori's two release locks (C3, FR-15, AC-69): the CI stored-key release and the keyless release path add an ECDSA
 * P-256 and an ML-DSA-65 lock beside the release's own signature, and runtime-pin.ts, the twin of
 * runtime/cmd/deploy/pin.go, refuses a release root carrying only a cosign or Sigstore signature, or one Baori lock.
 */
import assert from 'node:assert/strict'
import { generateKeyPairSync, type KeyObject } from 'node:crypto'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { keyId, signLongLived, type KeyRecord, type Signature } from '@baori/contract/crypto'
import {
  keyRecordOf,
  loadTrustedRoot,
  lockSigningKey,
  newLockKey,
  pae,
  verifyKeyless,
  type PayloadType,
} from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { checkedRuntime, lockedBy, releaseLockPayloadType } from '../src/deploy/runtime-pin.js'
import type { CiCommand } from '../src/release/ci/oidc.js'
import * as releaseLocks from '../src/release/ci/release-locks.js'
import { storedKeyOf } from '../src/release/ci/stored-key.js'
import { settingOf } from '../src/release/keyless/endpoints.js'
import { startKeyless } from '../src/release/keyless/signer.js'
import { keep } from './cli-support.js'
import { der, fakeSigstore, jwt, pkcs8, recorded } from './release/keyless-fakes.js'
import { commandSeams, shopProject } from './release/release-projects.js'
import { fixedClock, testKey } from './release/release-support.js'

const { checkReleaseLocks, lockRelease, releaseLocksFile, releaseLocksOf } = releaseLocks
const releaseType = 'application/vnd.baori.release.v1+json' as PayloadType
const now = new Date('2026-11-26T10:00:00.000Z')
const announced = '2026-11-01T00:00:00Z'
const generationId = 'release-2026-11'
const envOf = (values: Record<string, string>) => (name: string) => values[name]
const lockEnv = (secret: string) => envOf({ BAORI_RELEASE_LOCK_KEYS: secret })

const ec = { namedCurve: 'prime256v1' }
const pairOf = (alg: string): KeyObject =>
  (alg === 'ml-dsa-65' ? generateKeyPairSync('ml-dsa-65') : generateKeyPairSync('ec', ec))
    .privateKey

const pkcs8Text = (key: KeyObject): string =>
  key.export({ type: 'pkcs8', format: 'der' }).toString('base64')

/** A stored CI release lock generation as the protected secret holds it. */
function lockSecret(options: { validFrom?: string; algs?: string[] } = {}) {
  const keys = (options.algs ?? ['ecdsa-p256-sha256', 'ml-dsa-65']).map(pairOf)
  const validFrom = options.validFrom ?? announced
  return {
    secret: JSON.stringify({ generation: generationId, validFrom, keys: keys.map(pkcs8Text) }),
    keys,
  }
}

const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-locks-'))

/** A written release folder: release.json and a stand-in Sigstore bundle. */
function writtenRelease(bundle = '{"mediaType":"sigstore"}'): string {
  const folder = scratch()
  writeFileSync(join(folder, 'release.json'), '{"sequence":1}')
  writeFileSync(join(folder, 'release.sigstore.json'), bundle)
  return folder
}

const lockedOrRefused = (folder: string, records: readonly KeyRecord[]): string =>
  checkReleaseLocks(folder, [...records], now)

// @obligation AC-69
void test('AC-69: the stored CI release lock generation adds both Baori locks beside the release signature', async () => {
  const locks = releaseLocksOf(lockEnv(lockSecret().secret), now)
  assert.ok(locks !== undefined)
  const algs = locks.records.map((one) => one.alg)
  assert.deepEqual(algs, ['ecdsa-p256-sha256', 'ml-dsa-65'])
  const folder = writtenRelease()
  try {
    const bundleBefore = readFileSync(join(folder, 'release.sigstore.json'))
    const path = await lockRelease(folder, locks)
    assert.equal(path, join(folder, releaseLocksFile))
    const envelope = JSON.parse(readFileSync(path, 'utf8')) as { signatures: Signature[] }
    assert.deepEqual(readFileSync(join(folder, 'release.sigstore.json')), bundleBefore)
    assert.equal(lockedOrRefused(folder, locks.records), generationId)
    const refused = (said: RegExp): void => {
      assert.throws(() => lockedOrRefused(folder, locks.records), said)
    }
    const oneLock = { ...envelope, signatures: envelope.signatures.slice(0, 1) }
    writeFileSync(path, JSON.stringify(oneLock))
    refused(/both of Baori's release locks/u)
    await lockRelease(folder, locks)
    writeFileSync(join(folder, 'release.json'), '{"sequence":2}')
    refused(/other bytes/u)
    rmSync(path)
    refused(/Sigstore alone is refused/u)
    writeFileSync(path, 'not json')
    refused(/not a DSSE envelope/u)
    writeFileSync(path, '{"payloadType":"other","signatures":[]}')
    refused(/not a release envelope/u)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

// @obligation AC-69
void test('AC-69: a stored lock generation missing a lock, unreadable, not yet announced or past 90 days is refused', () => {
  assert.equal(releaseLocksOf(envOf({}), now), undefined)
  assert.equal(releaseLocksOf(lockEnv('  '), now), undefined)
  const refused = (secret: string, said: RegExp): void => {
    assert.throws(() => releaseLocksOf(lockEnv(secret), now), said)
  }
  const whole = /exactly one key of each release lock/u
  refused(lockSecret({ algs: ['ecdsa-p256-sha256'] }).secret, whole)
  refused(lockSecret({ algs: ['ml-dsa-65', 'ml-dsa-65'] }).secret, whole)
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 }).privateKey
  const pem = (key: KeyObject) => key.export({ type: 'pkcs8', format: 'pem' })
  const keys = [pem(rsa), pem(pairOf('ml-dsa-65'))]
  refused(JSON.stringify({ generation: 'g', validFrom: announced, keys }), whole)
  const old = lockSecret({ validFrom: '2026-08-01T00:00:00Z' })
  refused(old.secret, /older than 90 days/u)
  refused(lockSecret({ validFrom: '2026-12-01T00:00:00Z' }).secret, /only after it is announced/u)
  for (const bad of [
    '{not json',
    '{"generation":"","validFrom":"2026-11-01","keys":[]}',
    '{"generation":"g","validFrom":"never","keys":[]}',
    '{"generation":"g","validFrom":"2026-11-01","keys":"none"}',
    '{"generation":"g","validFrom":"2026-11-01","keys":[7]}',
    '{"generation":"g","validFrom":"2026-11-01","keys":["bm90IGEga2V5"]}',
  ])
    refused(bad, /is not a JSON object/u)
  const encoded = Buffer.from(lockSecret().secret).toString('base64')
  assert.ok(releaseLocksOf(lockEnv(encoded), now) !== undefined)
  const yesterday = new Date(Date.now() - 86_400_000).toISOString()
  assert.ok(releaseLocksOf(lockEnv(lockSecret({ validFrom: yesterday }).secret)) !== undefined)
  let said = ''
  try {
    releaseLocksOf(lockEnv(Buffer.from(old.secret).toString('base64')), now)
  } catch (error) {
    said = error instanceof Error ? error.message : ''
  }
  assert.match(said, /older than 90 days/u)
  for (const key of old.keys) assert.equal(said.includes(pkcs8Text(key)), false)
})

// @obligation AC-69
void test('AC-69: a lock generation or stored key that cannot sign stops the release with fixed words', async () => {
  const locks = releaseLocksOf(lockEnv(lockSecret().secret), now)
  assert.ok(locks !== undefined)
  await assert.rejects(locks.lock(undefined as unknown as Uint8Array), /could not sign/u)
  const ciKey = pairOf('ecdsa-p256-sha256').export({ type: 'pkcs8', format: 'pem' })
  const stored = storedKeyOf(envOf({ BAORI_CI_SIGNING_KEY: ciKey }))
  assert.ok(stored !== undefined)
  await assert.rejects(
    stored.signer.sign(undefined as unknown as Uint8Array),
    /BAORI_CI_SIGNING_KEY could not sign/u,
  )
})

const noFetch: typeof fetch = () => Promise.reject(new Error('no fetch was expected'))
const noCommand: CiCommand = () => Promise.reject(new Error('no command was expected'))

// @obligation AC-69
void test('AC-69: a CI release signed by the stored key carries both Baori locks beside its signature', async () => {
  const project = shopProject(testKey('ec'))
  const ciKey = pairOf('ecdsa-p256-sha256').export({ type: 'pkcs8', format: 'pem' })
  const { secret } = lockSecret()
  const env = { CIRCLECI: 'true', BAORI_CI_SIGNING_KEY: ciKey, BAORI_RELEASE_LOCK_KEYS: secret }
  const io = keep(project.root)
  try {
    const code = await releaseCommand(releaseFlagsOf(['--ci']), io, {
      ...commandSeams(project),
      env: envOf(env),
      fetch: noFetch,
      keyless: { command: noCommand },
    })
    assert.equal(code, 0, io.lines.join('\n'))
    const folder = join(project.root, '.baori/ship/1')
    assert.ok(existsSync(join(folder, 'release.sigstore.json')))
    const locks = releaseLocksOf(envOf(env), fixedClock())
    assert.ok(locks !== undefined)
    assert.equal(checkReleaseLocks(folder, [...locks.records], fixedClock()), generationId)
    assert.equal(io.lines.join('\n').includes(secret), false)
  } finally {
    project.drop()
  }
})

const github = {
  issuer: 'https://token.actions.githubusercontent.com',
  subjectUri: 'https://github.com/acme/refund-helper/.github/workflows/release.yml@refs/heads/main',
  claims: { '1.3.6.1.4.1.57264.1.15': '495574555', '1.3.6.1.4.1.57264.1.17': '71096353' },
}

/** A keyless session over the recorded fake Sigstore, with or without the stored lock generation. */
async function keylessSession(withLocks: boolean) {
  const loaded = loadTrustedRoot(der(recorded.root))
  assert.ok(loaded.ok)
  const net = {
    fetch: fakeSigstore({ leaf: 'github' }).fetch,
    now: () => 0,
    sleep: () => Promise.resolve(),
  }
  const locks = releaseLocksOf(lockEnv(lockSecret().secret), now)
  const session = await startKeyless({
    net,
    setting: settingOf(loaded.root, fixedClock()),
    token: jwt({ sub: 'repo:acme/refund-helper', aud: 'sigstore' }),
    pins: [github],
    now: fixedClock,
    key: pkcs8(recorded.fakeSignerPkcs8),
    ...(withLocks ? { locks } : {}),
  })
  return { session, locks }
}

// @obligation AC-69
void test('AC-69: the keyless release path keeps the Sigstore bundle as it is and adds both Baori locks beside it', async () => {
  const { session, locks } = await keylessSession(true)
  assert.ok(locks !== undefined)
  const bundle = await session.signer.keyless.bundle(releaseType, Buffer.from('{"sequence":1}'))
  const folder = writtenRelease(Buffer.from(bundle).toString('utf8'))
  try {
    await session.lock(folder)
    const keyless = { identity: github, trustedRoot: der(recorded.root) }
    const written = readFileSync(join(folder, 'release.sigstore.json'))
    assert.deepEqual(written, Buffer.from(bundle))
    const options = { payloadType: releaseType, keyless, now: fixedClock() }
    assert.ok((await verifyKeyless(written, options)).ok)
    assert.equal(lockedOrRefused(folder, locks.records), generationId)
    rmSync(join(folder, releaseLocksFile))
    assert.throws(() => lockedOrRefused(folder, locks.records), /Sigstore alone is refused/u)
    const bare = await keylessSession(false)
    await assert.rejects(
      bare.session.lock(join(tmpdir(), 'no-release')),
      /Sigstore alone does not carry/u,
    )
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})

/** A release key generation as release-key.pub carries it, and the keys that sign with it. */
function releaseGeneration(generation = 'release-1') {
  const dates = { generation, validFrom: '2026-01-01T00:00:00Z' }
  const keys = ['ecdsa-p256-sha256', 'ml-dsa-65'].map((alg) => ({ alg, key: newLockKey(alg) }))
  const records = keys.map(({ alg, key }) => keyRecordOf(alg, key, dates))
  return { records, signing: keys.map(({ alg, key }) => lockSigningKey(alg, key, generation)) }
}

type Generation = ReturnType<typeof releaseGeneration>

const digest = `sha256:${'a'.repeat(64)}`
const image = `registry.example/baori/runtime@${digest}`
const simpleSigning = 'cosign container image signature'

/** A filled pin as pin.go reads it: the payload, its cosign signature and the release locks. */
async function pinOf(
  gen: Generation,
  options: { locks?: unknown; cosignBy?: Generation; noLocks?: boolean } = {},
): Promise<string> {
  const identity = { 'docker-reference': 'registry.example/baori/runtime' }
  const critical = { identity, image: { 'docker-manifest-digest': digest }, type: simpleSigning }
  const payload = Buffer.from(JSON.stringify({ critical, optional: null }))
  const cosigner = (options.cosignBy ?? gen).signing[0]
  assert.ok(cosigner !== undefined)
  const signature = Buffer.from(await cosigner.sign(payload)).toString('base64')
  const locks =
    options.locks ?? (await signLongLived(gen.signing, pae(releaseLockPayloadType, payload)))
  const signed = { image, payload: payload.toString('base64'), signature }
  const runtime = options.noLocks === true ? signed : { ...signed, locks }
  return JSON.stringify({ runtime, connector: { image: '', payload: null, signature: null } })
}

const refusedPin = (run: () => unknown, said: RegExp): void => {
  assert.throws(run, (error: unknown) => {
    assert.match(error instanceof Error ? error.message : '', said)
    assert.equal((error as { code?: unknown }).code, 'deploy-pin-mismatch')
    return true
  })
}

// @obligation AC-69
void test('AC-69: runtime-pin.ts passes a pin with both release locks and refuses cosign or Sigstore alone or one lock', async () => {
  const gen = releaseGeneration()
  const key = JSON.stringify(gen.records)
  assert.equal(checkedRuntime({ pin: await pinOf(gen), key }, now), image)
  assert.equal(checkedRuntime({ pin: await pinOf(gen), key }), image)
  const both = (JSON.parse(await pinOf(gen)) as { runtime: { locks: Signature[] } }).runtime.locks
  const missing = /does not carry both of Baori's release locks/u
  const x = Buffer.from('x')
  for (const locks of [undefined, [], both.slice(0, 1), both.slice(1), [{ keyid: 1 }], [null]])
    refusedPin(() => lockedBy({ records: gen.records, payload: x, locks, now }), missing)
  const nine = Array.from({ length: 9 }, () => both[0])
  refusedPin(() => lockedBy({ records: gen.records, payload: x, locks: nine }), missing)
  refusedPin(() => lockedBy({ records: gen.records, payload: x, locks: both, now }), missing)
  const cosignOnly = await pinOf(gen, { noLocks: true })
  refusedPin(() => checkedRuntime({ pin: cosignOnly, key }, now), missing)
  const oneLock = await pinOf(gen, { locks: both.slice(0, 1) })
  refusedPin(() => checkedRuntime({ pin: oneLock, key }, now), missing)
  const other = releaseGeneration('release-2')
  const otherLocks = (JSON.parse(await pinOf(other)) as { runtime: { locks: Signature[] } }).runtime
  const foreign = await pinOf(gen, { locks: otherLocks.locks })
  refusedPin(() => checkedRuntime({ pin: foreign, key }, now), missing)
  const forged = await pinOf(gen, { cosignBy: other })
  refusedPin(() => checkedRuntime({ pin: forged, key }, now), /does not verify with Baori's/u)
})

// @obligation AC-69
void test('AC-69: release-key.pub must be one whole generation of key records, as pin.go reads it', async () => {
  const gen = releaseGeneration()
  const pin = await pinOf(gen)
  const [ecdsa, mldsa] = gen.records
  assert.ok(ecdsa !== undefined && mldsa !== undefined)
  const keyOf = (value: unknown): string => JSON.stringify(value)
  const checked = (key: string) => () => checkedRuntime({ pin, key }, now)
  const notRecords = /is not a list of key records/u
  for (const key of ['not json', '{}', '[]', keyOf([{ ...ecdsa, kid: 7 }])])
    refusedPin(checked(key), notRecords)
  refusedPin(checked(keyOf([{ ...ecdsa, validTo: 7 }])), notRecords)
  refusedPin(checked(keyOf([{ ...ecdsa, kid: 'k1:00' }, mldsa])), notRecords)
  refusedPin(checked(keyOf([ecdsa, ecdsa, mldsa])), notRecords)
  const twoGenerations = /more than one generation/u
  refusedPin(checked(keyOf([ecdsa, { ...mldsa, generation: 'other' }])), twoGenerations)
  refusedPin(checked(keyOf([ecdsa, releaseGeneration().records[0], mldsa])), twoGenerations)
  refusedPin(checked(keyOf([ecdsa])), /has no ml-dsa-65 key/u)
  refusedPin(checked(keyOf([mldsa])), /has no ecdsa-p256-sha256 key/u)
  const unknown = {
    ...mldsa,
    alg: 'slh-dsa',
    kid: keyId('slh-dsa', Buffer.from(mldsa.pub, 'base64url')),
  }
  refusedPin(checked(keyOf([ecdsa, mldsa, unknown])), /algorithm the suite does not sign with/u)
  assert.equal(checkedRuntime({ pin: '{"runtime":{"image":""}}', key: '' }, now), undefined)
  refusedPin(checked(''), /carries no release key/u)
})
