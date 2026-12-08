import { execFileSync } from 'node:child_process'
import { createHash, generateKeyPairSync } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { zstdDecompressSync } from 'node:zlib'

import type { Plan } from '@baori/contract'
import { digestOf, keySigner, type Signer } from '@baori/contract/signing'

import type { GateResult } from '../../src/seams/release.js'
import type { ScanResult } from '../../src/seams/scrub.js'

const contract = createRequire(import.meta.url)

/** Reads a JSON file the contract package ships. */
export const contractJson = (path: string): unknown =>
  JSON.parse(readFileSync(contract.resolve(`@baori/contract/${path}`), 'utf8')) as unknown

/** One case of the projection kit. */
export interface KitCase {
  readonly name: string
  readonly plans: Plan[]
  readonly projection: unknown
}

export const kitCases = (): KitCase[] =>
  (contractJson('conformance/projection/cases.json') as { cases: KitCase[] }).cases

/** A Signer whose scheme is P-256 or RSA, so its key reference fits a single-lock DSSE check. */
export type SingleLockSigner = Signer & {
  readonly scheme: 'ecdsa-p256-sha256' | 'rsa-pkcs1v15-sha256'
}

/** A test signer over a key held in memory: RSA signatures are deterministic, P-256 ones are not. */
export interface TestKey {
  readonly signer: SingleLockSigner
  readonly publicDer: string
  readonly algorithm: string
}

export function testKey(kind: 'ec' | 'rsa' = 'ec'): TestKey {
  const pair =
    kind === 'ec'
      ? generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
      : generateKeyPairSync('rsa', { modulusLength: 2048 })
  const der = pair.publicKey.export({ type: 'spki', format: 'der' })
  const keyid = digestOf(der)
  const scheme = kind === 'ec' ? 'ecdsa-p256-sha256' : 'rsa-pkcs1v15-sha256'
  return {
    signer: { ...keySigner({ keyid, scheme, privateKey: pair.privateKey }), scheme },
    publicDer: der.toString('base64'),
    algorithm: kind === 'ec' ? 'ecdsa-p256-sha256' : 'rsa-2048-pkcs1-sha256',
  }
}

/** A local trust policy that lists the key, written to .baori/trust/trust-policy.json. */
export function writePolicy(root: string, key: TestKey): string {
  const policy = contractJson('conformance/trust-policy/pass/first-policy.json') as {
    keys: Record<string, unknown>[]
  }
  const first = { ...policy.keys[0], key_id: key.signer.keyid, algorithm: key.algorithm }
  const keys = [{ ...first, public_key: key.publicDer, scope: ['test', 'strict'] }]
  const bytes = `${JSON.stringify({ ...policy, keys }, null, 2)}\n`
  const file = join(root, '.baori/trust/trust-policy.json')
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, bytes)
  return digestOf(Buffer.from(bytes))
}

const EMAIL = /[^\s@]+@[^\s@]+\.[a-z]+/giu

/** A scanner that finds email addresses only, standing in for the personal-data scanner. */
export function emailScanner(text: string): ScanResult {
  const spans = [...text.matchAll(EMAIL)].map((match) => ({
    kind: 'email' as const,
    start: match.index,
    end: match.index + match[0].length,
  }))
  return { kinds: spans.length === 0 ? [] : [{ kind: 'email', count: spans.length }], spans }
}

export const passing: GateResult = {
  checks: { passed: 3, failed: 0 },
  case_tests: { passed: 0, failed: 0 },
  attack_fixtures: { passed: 0, failed: 0 },
}

export const fixedClock = (): Date => new Date('2026-11-26T10:00:00.000Z')

/** Bytes that are the same in every run, so ids are reproducible. */
export const sameBytes = (size: number): Uint8Array =>
  new Uint8Array(createHash('sha256').update(String(size)).digest()).subarray(0, size)

/** Runs git in a folder as a made-up author, with no signing and no hooks. */
export function git(root: string, ...args: string[]): string {
  return execFileSync(
    'git',
    [
      '-C',
      root,
      '-c',
      'user.name=Made Up',
      '-c',
      'user.email=made.up@example.test',
      '-c',
      'commit.gpgsign=false',
      '-c',
      'core.hooksPath=/dev/null',
      ...args,
    ],
    { encoding: 'utf8' },
  )
}

/** Makes the folder a git repository with every file committed. */
export function commitAll(root: string): void {
  git(root, 'init', '-q')
  git(root, 'add', '-A')
  git(root, 'commit', '-q', '-m', 'made-up commit')
}

/** The paths inside a source.tar.zst, read back from its ustar headers. */
export function archivePaths(bytes: Uint8Array): string[] {
  const tar = zstdDecompressSync(bytes)
  const paths: string[] = []
  for (let at = 0; at + 512 <= tar.length;) {
    const header = tar.subarray(at, at + 512)
    if (header.every((byte) => byte === 0)) break
    const field = (from: number, size: number): string =>
      header
        .subarray(from, from + size)
        .toString('utf8')
        .replace(/\0.*$/su, '')
    const prefix = field(345, 155)
    paths.push(prefix === '' ? field(0, 100) : `${prefix}/${field(0, 100)}`)
    const size = Number.parseInt(field(124, 12), 8)
    at += 512 + Math.ceil(size / 512) * 512
  }
  return paths
}

const lockPair = (alg: 'ec' | 'ml-dsa-65') =>
  (alg === 'ec'
    ? generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
    : generateKeyPairSync('ml-dsa-65')
  ).privateKey
    .export({ type: 'pkcs8', format: 'der' })
    .toString('base64')

/** The protected CI secret BAORI_RELEASE_LOCK_KEYS: one stored lock generation, an ECDSA key and an ML-DSA-65 key. */
export const releaseLockSecret = (): string =>
  JSON.stringify({
    generation: 'release-test',
    validFrom: '2026-11-01T00:00:00Z',
    keys: [lockPair('ec'), lockPair('ml-dsa-65')],
  })

/** An environment reader with the lock secret added to the given values, as a CI release now needs. */
export const withReleaseLocks =
  (read: (name: string) => string | undefined) =>
  (name: string): string | undefined =>
    name === 'BAORI_RELEASE_LOCK_KEYS' ? (lockSecretOnce ??= releaseLockSecret()) : read(name)

let lockSecretOnce: string | undefined
