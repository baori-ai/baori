/**
 * The test key signer (ruling Q1): an ECDSA P-256 key made silently on first use, kept outside the project at
 * mode 0600 in a 0700 folder, and used only for test environments. Beside it sits the test key's ML-DSA-65 key, so a
 * long-lived record signed with the test keys carries both locks (test-key-locks.ts, FR-48). Keys are made and used through
 * the crypto jobs of @baori/contract. The key paths and key bytes never leave this file: no sentence, return value or
 * log names them; only the public keys and their key ids do.
 */
import { createHash, createPrivateKey, createPublicKey, randomBytes } from 'node:crypto'
import type { KeyObject } from 'node:crypto'
import { constants, type Stats } from 'node:fs'
import { link, lstat, mkdir, open, rm } from 'node:fs/promises'
import { dirname } from 'node:path'

import { lockSigningKey, newLockKey } from '@baori/contract/signing'

import { signerKeyInProject, signerKeyPermissions, signerKeySymlink } from './errors.ts'
import type { ProjectRef, Signer } from './types.ts'
import { insideProject, testKeyPath, thisLaptop, type Laptop } from './places.ts'

/**
 * The test key's Signer, with its public key (SubjectPublicKeyInfo DER, base64) for the trust policy and as PEM, so a
 * release signed by a fresh test key not yet in the policy still passes its post-write signature check. The PEM is
 * not enumerable, so no printed or JSON form of the signer carries it.
 */
export interface TestKeySigner extends Signer {
  readonly scheme: 'ecdsa-p256-sha256'
  readonly publicKey: string
  readonly publicKeyPem: string
}

export const ECDSA = 'ecdsa-p256-sha256'
export const MLDSA = 'ml-dsa-65'

export const unreadable = (): Error =>
  new Error(
    'The test key file cannot be read as a P-256 key. Remove test-key.pem from the folder of this project under ~/.config/baori/keys (or XDG_CONFIG_HOME/baori/keys) so Baori makes a new test key, then sign again.',
  )

const errorCode = (error: unknown): unknown => (error as { code?: unknown }).code

const loose = (stats: Stats, laptop: Laptop): boolean =>
  laptop.platform !== 'win32' && (stats.mode & 0o077) !== 0

async function lstatOf(path: string): Promise<Stats | undefined> {
  try {
    return await lstat(path)
  } catch (error) {
    if (errorCode(error) === 'ENOENT') return undefined
    throw unreadable()
  }
}

async function makeFolder(folder: string): Promise<void> {
  try {
    await mkdir(folder, { recursive: true, mode: 0o700 })
  } catch {
    throw unreadable()
  }
}

const checkFolder = (stats: Stats, laptop: Laptop): void => {
  if (stats.isSymbolicLink()) throw signerKeySymlink()
  if (!stats.isDirectory() || loose(stats, laptop)) throw signerKeyPermissions()
}

const fits = (key: KeyObject, alg: string): boolean =>
  alg === MLDSA
    ? key.asymmetricKeyType === MLDSA
    : key.asymmetricKeyDetails?.namedCurve === 'prime256v1'

function parsedKey(pem: string, alg: string): KeyObject {
  try {
    const key = createPrivateKey({ key: pem, format: 'pem' })
    if (fits(key, alg)) return key
  } catch {
    throw unreadable()
  }
  throw unreadable()
}

async function readKey(path: string, laptop: Laptop, alg: string): Promise<KeyObject> {
  const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW).catch(() => {
    throw unreadable()
  })
  try {
    const stats = await file.stat()
    if (!stats.isFile() || loose(stats, laptop)) throw signerKeyPermissions()
    return parsedKey(await file.readFile('utf8'), alg)
  } finally {
    await file.close()
  }
}

/**
 * Creates the test key crash-safe: the key is written whole into a 0600 temporary file in the same 0700 folder, then
 * hard-linked into place, which fails when another process got there first. A crash leaves no empty key file, and a
 * second process never reads a half-written one.
 */
async function createKey(path: string, laptop: Laptop, alg: string): Promise<KeyObject> {
  const privateKey = newLockKey(alg)
  const pem = privateKey.export({ type: 'pkcs8', format: 'pem' })
  const temp = `${path}.${randomBytes(8).toString('hex')}.tmp`
  try {
    const file = await open(temp, 'wx', 0o600)
    try {
      await file.chmod(0o600)
      await file.writeFile(pem)
      await file.sync()
    } finally {
      await file.close()
    }
    await link(temp, path)
  } catch (error) {
    if (errorCode(error) === 'EEXIST') return await readKey(path, laptop, alg)
    throw unreadable()
  } finally {
    await rm(temp, { force: true })
  }
  return privateKey
}

interface KeyWant {
  readonly make: boolean
  readonly alg: string
}

async function keyAt(path: string, laptop: Laptop, want: KeyWant): Promise<KeyObject | undefined> {
  const stats = await lstatOf(path)
  if (stats === undefined) return want.make ? createKey(path, laptop, want.alg) : undefined
  if (stats.isSymbolicLink()) throw signerKeySymlink()
  return readKey(path, laptop, want.alg)
}

/** The test key path of an algorithm: test-key.pem for ECDSA, test-key-ml-dsa.pem beside it for ML-DSA-65. */
const pathOf = (path: string, alg: string): string =>
  alg === MLDSA ? path.replace(/\.pem$/u, '-ml-dsa.pem') : path

/** The project's test key of one algorithm, made when wanted, with every path and mode check. */
export async function projectKey(
  project: ProjectRef,
  laptop: Laptop,
  want: KeyWant,
): Promise<KeyObject | undefined> {
  const path = pathOf(testKeyPath(project.id, laptop), want.alg)
  if (await insideProject(path, project.root)) throw signerKeyInProject()
  if (want.make) await makeFolder(dirname(path))
  const folder = await lstatOf(dirname(path))
  if (folder === undefined) return undefined
  checkFolder(folder, laptop)
  return keyAt(path, laptop, want)
}

const publicDer = (key: KeyObject): Buffer =>
  createPublicKey(key).export({ type: 'spki', format: 'der' })

/** The key id of a public key: sha256 of its SubjectPublicKeyInfo DER bytes, as the trust policy names keys. */
export const keyIdOf = (spki: Uint8Array): string =>
  `sha256:${createHash('sha256').update(spki).digest('hex')}`

const signerOver = (key: KeyObject): TestKeySigner => {
  const spki = publicDer(key)
  const lock = lockSigningKey(ECDSA, key, 'test')
  const signer = {
    keyid: keyIdOf(spki),
    scheme: ECDSA,
    presence: false,
    publicKey: spki.toString('base64'),
    sign: (bytes: Uint8Array) => lock.sign(bytes),
  }
  const pem = createPublicKey(key).export({ type: 'spki', format: 'pem' })
  return Object.defineProperty(signer, 'publicKeyPem', {
    value: pem,
    enumerable: false,
  }) as TestKeySigner
}

/**
 * The test key signer of a project, making its key silently on first use. Refuses a key path inside the project
 * (signer-key-in-project), a key file or folder open to others (signer-key-permissions) and a key file or folder that
 * is a symbolic link (signer-key-symlink).
 */
export async function testKeySigner(
  project: ProjectRef,
  laptop: Laptop = thisLaptop(),
): Promise<TestKeySigner> {
  const key = await projectKey(project, laptop, { make: true, alg: ECDSA })
  if (key === undefined) throw unreadable()
  return signerOver(key)
}

/** The key id of the project's test key when one exists, without making one; the same checks as testKeySigner. */
export async function testKeyId(
  project: ProjectRef,
  laptop: Laptop = thisLaptop(),
): Promise<string | undefined> {
  const key = await projectKey(project, laptop, { make: false, alg: ECDSA })
  return key === undefined ? undefined : keyIdOf(publicDer(key))
}
