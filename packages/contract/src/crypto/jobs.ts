/**
 * The jobs of a suite (FR-50), each resolved through the driver registry: signing and verifying for a job, the FR-47
 * sealed value format, the stamps, key splitting and the digest. index.ts serves the jobs of the shipped suite; the
 * two-lock rule, the tests and the swap drill build theirs with jobsFor.
 */
import { randomBytes, type KeyObject } from 'node:crypto'

import type { SealDriver } from './drivers/conformance.js'
import {
  decodePublicKey,
  driverOf,
  sealDriverById,
  signDriver,
  type CryptoJobs,
} from './registry.js'
import { CryptoRefusal, algorithmsOf } from './suite.js'
import type {
  CryptoSuite,
  Job,
  KeyRecord,
  Opened,
  SecretKeyRef,
  Signature,
  SigningKey,
} from './types.js'

const KID = /^[A-Za-z0-9:._-]{1,32}$/u
const MAGIC = [0xb5, 0x53, 0x01]
const today = (): string => new Date().toISOString().slice(0, 10)

const refuse = (job: Job, sentence: string, kid?: string): never => {
  throw new CryptoRefusal(job, sentence, kid)
}

/** True when an algorithm is the job's suite algorithm or an in-date stillAccepted entry. */
const accepts = (suite: Readonly<CryptoSuite>, job: Job, alg: string): boolean =>
  algorithmsOf(suite, job).includes(alg) ||
  suite.stillAccepted.some((o) => o.job === job && o.algorithm === alg && o.endDate >= today())

/** The keyed driver of a job, refusing a key it does not fit. */
function keyed<D extends { name: string; fits: (key: KeyObject) => boolean }>(
  driver: D,
  job: Job,
  ref: SecretKeyRef,
): D {
  if (!driver.fits(ref.key)) refuse(job, `The key ${ref.kid} is not a ${driver.name} key.`, ref.kid)
  return driver
}

/** Seals into the FR-47 format: header (magic, version, cipher id, key id length, key id), nonce, ciphertext. */
function sealIn(
  suite: Readonly<CryptoSuite>,
  ref: SecretKeyRef,
  input: { plaintext: Uint8Array; context: Uint8Array },
) {
  const driver = keyed(driverOf('sealing', suite.sealing.cipher, 'seal'), 'sealing', ref)
  if (!KID.test(ref.kid))
    refuse('sealing', 'A sealing key id must be 1 to 32 of A-Z a-z 0-9 : . _ -.')
  const head = Buffer.from([
    ...MAGIC,
    driver.cipherId,
    ref.kid.length,
    ...Buffer.from(ref.kid, 'ascii'),
  ])
  const nonce = randomBytes(driver.nonceSize)
  const ad = Buffer.concat([head, input.context])
  return new Uint8Array(
    Buffer.concat([head, nonce, driver.seal({ key: ref.key, nonce, data: input.plaintext, ad })]),
  )
}

/** Opens an FR-47 value. Node holds no untagged values, so a value without the header is refused. */
/** Reads the FR-47 header; a value without it is refused, since Node holds no untagged values. */
function readHeader(sealed: Uint8Array): { cipherId: number; kid: string; end: number } {
  const end = 5 + (sealed[4] ?? 0)
  if (!MAGIC.every((b, at) => sealed[at] === b) || end < 6 || end > 37 || sealed.length < end) {
    refuse('sealing', 'The sealed value has no format 1 header; seal it again.')
  }
  return {
    cipherId: sealed[3] ?? 0,
    kid: Buffer.from(sealed.subarray(5, end)).toString('ascii'),
    end,
  }
}

/** Opens an FR-47 value with the key its header names, under a cipher the suite accepts. */
function openIn(
  suite: Readonly<CryptoSuite>,
  keys: (kid: string) => SecretKeyRef | undefined,
  input: { sealed: Uint8Array; context: Uint8Array },
): Opened {
  const { sealed } = input
  const { cipherId, kid, end } = readHeader(sealed)
  const found = sealDriverById(cipherId)
  const driver: SealDriver =
    found !== undefined && accepts(suite, 'sealing', found.name)
      ? found
      : refuse(
          'sealing',
          `The sealed value names cipher ${String(cipherId)}, which is not accepted.`,
          kid,
        )
  const ref = keys(kid) ?? refuse('sealing', `No key ${kid} is held to open the sealed value.`, kid)
  const nonce = sealed.subarray(end, end + driver.nonceSize)
  const data = sealed.subarray(end + driver.nonceSize)
  const ad = Buffer.concat([sealed.subarray(0, end), input.context])
  try {
    const plaintext = driver.open({ key: ref.key, nonce, data, ad })
    return { plaintext, legacy: false, cipherId, kid, stale: driver.name !== suite.sealing.cipher }
  } catch {
    return refuse('sealing', `The sealed value does not open with key ${kid}.`, kid)
  }
}

/** Verifies one signature for a job: the record's algorithm is accepted, the key ids match, the bytes verify. */
function verifyIn(
  suite: Readonly<CryptoSuite>,
  job: Job,
  signed: { record: KeyRecord; payload: Uint8Array; sig: Signature },
): void {
  const { record } = signed
  if (!accepts(suite, job, record.alg))
    refuse(job, `The ${job} job does not accept ${record.alg} keys.`, record.kid)
  const sig = Buffer.from(signed.sig.sig, 'base64')
  const ok =
    signed.sig.keyid === record.kid &&
    sig.toString('base64') === signed.sig.sig &&
    signDriver(record.alg).verify(decodePublicKey(record), signed.payload, sig)
  if (!ok) refuse(job, `The ${job} signature does not verify with key ${record.kid}.`, record.kid)
}

/** Signs for a job with a key of one of the job's suite algorithms. */
async function signIn(
  suite: Readonly<CryptoSuite>,
  job: Job,
  { key, payload }: { key: SigningKey; payload: Uint8Array },
): Promise<Signature> {
  if (!algorithmsOf(suite, job).includes(key.alg))
    refuse(job, `The ${job} job does not sign with ${key.alg}.`, key.kid)
  return { keyid: key.kid, sig: Buffer.from(await key.sign(payload)).toString('base64') }
}

/** The jobs of one suite, each resolved through the registry. index.ts serves the shipped suite's. */
export function jobsFor(suite: Readonly<CryptoSuite>): CryptoJobs {
  const stamp = (job: 'mac' | 'keyedDigest') => (ref: SecretKeyRef, message: Uint8Array) =>
    keyed(driverOf(job, suite[job], 'mac'), job, ref).mac(ref.key, message)
  return {
    signWith: (job, key, payload) => signIn(suite, job, { key, payload }),
    verifyWith: (job, record, signed) => {
      verifyIn(suite, job, { record, ...signed })
    },
    signRequest: (key, payload) => signIn(suite, 'signing.request', { key, payload }),
    verifyRequest: (record, payload, sig) => {
      verifyIn(suite, 'signing.request', { record, payload, sig })
    },
    seal: (ref, plaintext, context) => sealIn(suite, ref, { plaintext, context }),
    open: (keys, sealed, context) => openIn(suite, keys, { sealed, context }),
    mac: stamp('mac'),
    keyedDigest: stamp('keyedDigest'),
    // eslint-disable-next-line max-params -- deriveKey keeps the four arguments FR-50 freezes.
    deriveKey(secret, salt, info, n) {
      const driver = keyed(driverOf('kdf', suite.kdf, 'kdf'), 'kdf', secret)
      try {
        return driver.derive({ secret: secret.key, salt, info, n })
      } catch {
        return refuse(
          'kdf',
          `The kdf job cannot derive ${String(n)} bytes from key ${secret.kid}.`,
          secret.kid,
        )
      }
    },
    digest: (message) => driverOf('digest', suite.digest, 'digest').digest(message),
  }
}
