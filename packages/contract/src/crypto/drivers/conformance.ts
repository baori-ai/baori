/**
 * What a Node crypto driver is (FR-46) and the shared harness every driver passes (AC-8): a round trip works, and a
 * wrong key, a tampered message and a key of another algorithm are refused. The test-only swap-drill driver runs the
 * same harness. Drivers wrap node:crypto only; keys are KeyObjects and never printed.
 */
import { createSecretKey, generateKeyPairSync, randomBytes, type KeyObject } from 'node:crypto'

/** What every keyed driver has: its algorithm name and whether a key is one of its own. */
interface Keyed {
  name: string
  fits: (key: KeyObject) => boolean
}

/** A signing driver. Keys are node:crypto KeyObjects; verify answers false rather than throwing. */
export interface SignDriver extends Keyed {
  kind: 'sign'
  newKey: () => { privateKey: KeyObject; publicKey: KeyObject }
  sign: (key: KeyObject, message: Uint8Array) => Uint8Array
  verify: (key: KeyObject, message: Uint8Array, signature: Uint8Array) => boolean
  /** The public key as it travels (FR-48), and back. */
  encode: (key: KeyObject) => Uint8Array
  decode: (raw: Uint8Array) => KeyObject
}

/** What a sealing driver seals or opens: data is the plaintext, or the ciphertext with its tag. */
export interface SealInput {
  key: KeyObject
  nonce: Uint8Array
  data: Uint8Array
  ad: Uint8Array
}

/** A sealing driver with its never-reused cipher id (crypto/sealed-format.md). open throws when it cannot. */
export interface SealDriver extends Keyed {
  kind: 'seal'
  cipherId: number
  keySize: number
  nonceSize: number
  seal: (input: SealInput) => Uint8Array
  open: (input: SealInput) => Uint8Array
}

/** A message stamp driver. */
export interface MacDriver extends Keyed {
  kind: 'mac'
  mac: (key: KeyObject, message: Uint8Array) => Uint8Array
}

/** What a key splitting driver derives from. */
export interface KdfInput {
  secret: KeyObject
  salt: Uint8Array
  info: string
  n: number
}

/** A key splitting driver. */
export interface KdfDriver extends Keyed {
  kind: 'kdf'
  derive: (input: KdfInput) => Uint8Array
}

/** A digest driver. */
export interface DigestDriver {
  kind: 'digest'
  name: string
  size: number
  digest: (message: Uint8Array) => Uint8Array
}

/** Any driver. */
export type Driver = SignDriver | SealDriver | MacDriver | KdfDriver | DigestDriver

/** The four cases of the harness. */
export type ConformanceCase = 'round trip' | 'wrong key' | 'tampered message' | 'other algorithm'

/** Each case passed or not; a case a driver has no key for (a digest) is absent. */
export type Conformance = Partial<Record<ConformanceCase, boolean>>

const message = new TextEncoder().encode('the shared driver conformance message')
const context = new TextEncoder().encode('tenant/memory/subject/field')

const tamper = (bytes: Uint8Array): Uint8Array =>
  new Uint8Array([...bytes.subarray(0, -1), (bytes.at(-1) ?? 0) ^ 1])

const equal = (a: Uint8Array, b: Uint8Array): boolean => Buffer.compare(a, b) === 0

/** True when the call throws or answers false. */
const refuses = (run: () => unknown): boolean => {
  try {
    return run() === false
  } catch {
    return true
  }
}

/**
 * True when every key of another algorithm is refused: signing key pairs and secrets of other sizes, kept to those the
 * driver does not fit. There is always at least one.
 */
function othersRefused(
  fits: (key: KeyObject) => boolean,
  ...runs: ((key: KeyObject) => unknown)[]
): boolean {
  const curves = ['P-256', 'P-384'].map((namedCurve) => generateKeyPairSync('ec', { namedCurve }))
  const pairs = [generateKeyPairSync('ed25519'), generateKeyPairSync('ml-dsa-65'), ...curves]
  const secrets = [16, 24, 32, 64].map((size) => createSecretKey(randomBytes(size)))
  const keys = [...pairs.flatMap((pair) => [pair.privateKey, pair.publicKey]), ...secrets]
  const foreign = keys.filter((key) => !fits(key))
  const ok = (key: KeyObject): boolean => runs.every((run) => refuses(() => run(key)))
  return foreign.length > 0 && foreign.every(ok)
}

function signCases(d: SignDriver): Conformance {
  const own = d.newKey()
  const other = d.newKey()
  const sig = d.sign(own.privateKey, message)
  const travelled = d.decode(d.encode(own.publicKey))
  return {
    'round trip': d.verify(own.publicKey, message, sig) && d.verify(travelled, message, sig),
    'wrong key': refuses(() => d.verify(other.publicKey, message, sig)),
    'tampered message':
      refuses(() => d.verify(own.publicKey, tamper(message), sig)) &&
      refuses(() => d.verify(own.publicKey, message, tamper(sig))),
    'other algorithm': othersRefused(
      d.fits,
      (key) => d.sign(key, message),
      (key) => d.verify(key, message, sig),
      (key) => d.decode(d.encode(key)),
    ),
  }
}

function sealCases(d: SealDriver): Conformance {
  const key = createSecretKey(randomBytes(d.keySize))
  const nonce = randomBytes(d.nonceSize)
  const data = d.seal({ key, nonce, data: message, ad: context })
  const open = (input: Partial<SealInput>): unknown =>
    d.open({ key, nonce, data, ad: context, ...input })
  return {
    'round trip': equal(open({}) as Uint8Array, message),
    'wrong key': refuses(() => open({ key: createSecretKey(randomBytes(d.keySize)) })),
    'tampered message':
      refuses(() => open({ data: tamper(data) })) && refuses(() => open({ ad: tamper(context) })),
    'other algorithm': othersRefused(
      d.fits,
      (k) => open({ key: k }),
      (k) => d.seal({ key: k, nonce, data: message, ad: context }),
    ),
  }
}

/** The keyed one-way drivers (mac, kdf): the same input gives the same bytes, any change gives others. */
function keyedCases(
  fits: (key: KeyObject) => boolean,
  run: (key: KeyObject, input: Uint8Array) => Uint8Array,
): Conformance {
  const key = createSecretKey(randomBytes(32))
  const stamp = run(key, message)
  return {
    'round trip': stamp.length > 0 && equal(run(key, message), stamp),
    'wrong key': !equal(run(createSecretKey(randomBytes(32)), message), stamp),
    'tampered message': !equal(run(key, tamper(message)), stamp),
    'other algorithm': othersRefused(fits, (k) => run(k, message)),
  }
}

function digestCases(d: DigestDriver): Conformance {
  const sum = d.digest(message)
  return {
    'round trip': sum.length === d.size && equal(d.digest(message), sum),
    'tampered message': !equal(d.digest(tamper(message)), sum),
  }
}

/** Runs the harness on one driver. */
export function conformance(d: Driver): Conformance {
  switch (d.kind) {
    case 'sign':
      return signCases(d)
    case 'seal':
      return sealCases(d)
    case 'mac':
      return keyedCases(d.fits, (key, input) => d.mac(key, input))
    case 'kdf':
      return keyedCases(d.fits, (key, salt) => d.derive({ secret: key, salt, info: 'ac', n: 32 }))
    case 'digest':
      return digestCases(d)
  }
}

/** The cases a driver failed, each as "<driver>: <case>"; empty when it conforms. */
export function conformanceProblems(d: Driver): string[] {
  return Object.entries(conformance(d))
    .filter(([, ok]) => !ok)
    .map(([name]) => `${d.name}: ${name}`)
}
