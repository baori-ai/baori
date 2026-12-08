import { spawnSync } from 'node:child_process'
import { createHash, generateKeyPairSync, sign, type KeyObject } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after } from 'node:test'

import { encodePublicKey, keyId } from '@baori/contract/crypto'
import { lockSigningKey, signLongLivedEnvelope } from '@baori/contract/signing'

export const repo = join(import.meta.dirname, '..', '..')
const tool = join(repo, 'scripts', 'deploy-pin.mjs')
export const PIN = 'runtime/cmd/deploy/runtime-pin.json'

export const KEY = 'runtime/cmd/deploy/release-key.pub'
const scratch: string[] = []
after(() => {
  for (const dir of scratch) rmSync(dir, { recursive: true, force: true })
})

export const tempDir = (name: string): string => {
  const dir = mkdtempSync(join(tmpdir(), `baori-deploy-pin-${name}-`))
  scratch.push(dir)
  return dir
}

const GENERATION = 'release-test'
const LOCK_TYPE = 'application/vnd.baori.release.v1+json'

/**
 * A fresh release key generation for one test: an ECDSA P-256 key that signs the cosign payload, and with an ML-DSA-65
 * key the two locks. The private halves are written only outside every repository; releaseKey is what release-key.pub holds.
 */
const record = (alg: string, key: KeyObject): Record<string, string> => {
  const pub = encodePublicKey(alg, key)
  return {
    kid: keyId(alg, Buffer.from(pub, 'base64url')),
    alg,
    pub,
    generation: GENERATION,
    validFrom: '2026-01-01T00:00:00Z',
  }
}

const der = (key: KeyObject): string =>
  key.export({ type: 'pkcs8', format: 'der' }).toString('base64')

export interface Release {
  /** What release-key.pub holds: the list of public key records. */
  publicPem: string
  privatePath: string
  privatePem: string
  /** The file holding the stored lock generation, as the CI secret does. */
  locksPath: string
  lockKeys: ReturnType<typeof lockSigningKey>[]
}

export const keyPair = (): Release => {
  const ec = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const ml = generateKeyPairSync('ml-dsa-65')
  const privatePem = ec.privateKey.export({ type: 'pkcs8', format: 'pem' })
  const privatePath = join(tempDir('key'), 'release.key')
  writeFileSync(privatePath, privatePem, { mode: 0o600 })
  const locksPath = join(tempDir('locks'), 'release-locks.json')
  const stored = { generation: GENERATION, validFrom: '2026-01-01T00:00:00Z' }
  writeFileSync(
    locksPath,
    JSON.stringify({ ...stored, keys: [der(ec.privateKey), der(ml.privateKey)] }),
    {
      mode: 0o600,
    },
  )
  return {
    publicPem: JSON.stringify([
      record('ecdsa-p256-sha256', ec.publicKey),
      record('ml-dsa-65', ml.publicKey),
    ]),
    privatePath,
    privatePem,
    locksPath,
    lockKeys: [
      lockSigningKey('ecdsa-p256-sha256', ec.privateKey, GENERATION),
      lockSigningKey('ml-dsa-65', ml.privateKey, GENERATION),
    ],
  }
}

/** A scratch project root holding the committed release public key and the given key files. */
export const projectRoot = (releasePem: string, extra: Record<string, string> = {}): string => {
  const root = tempDir('root')
  for (const [path, text] of Object.entries({ [KEY]: releasePem, [PIN]: '{}', ...extra })) {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  return root
}

export const digestOf = (text: string): string =>
  `sha256:${createHash('sha256').update(text).digest('hex')}`
export const runtimeRef = `registry.example.test/baori/runtime@${digestOf('runtime 1')}`
export const connectorRef = `registry.example.test/baori/connector@${digestOf('connector 1')}`

export const run = (...args: string[]): { status: number | null; stdout: string; stderr: string } =>
  spawnSync(process.execPath, [tool, ...args], {
    encoding: 'utf8',
    env: { PATH: process.env.PATH ?? '' },
  })

/** A signature file as the signed release carries it: base64 ASN.1 DER over the simple-signing payload. */
export const payloadOf = (ref: string): string => {
  const [repository, digest] = ref.split('@')
  return JSON.stringify({
    critical: {
      identity: { 'docker-reference': repository },
      image: { 'docker-manifest-digest': digest },
      type: 'cosign container image signature',
    },
    optional: null,
  })
}

export const signatureFile = (privatePem: string, ref: string): string => {
  const payload = payloadOf(ref)
  const path = join(tempDir('sig'), 'image.sig')
  writeFileSync(path, sign('sha256', Buffer.from(payload), privatePem).toString('base64'))
  return path
}

/** The two locks of one image as the signed release carries them, from the given release's lock keys. */
export const locksFile = async (release: Release, ref: string): Promise<string> => {
  const envelope = await signLongLivedEnvelope(
    LOCK_TYPE,
    Buffer.from(payloadOf(ref)),
    release.lockKeys,
  )
  const path = join(tempDir('locks'), 'image.locks.json')
  writeFileSync(path, JSON.stringify(envelope.signatures))
  return path
}
