/**
 * The stored CI signing key: a P-256 private key a CI keeps in its secret store (an environment variable), for a CI
 * that cannot sign keyless (Bitbucket, Azure DevOps, Jenkins, a self-managed server) or has no pinned identity. It
 * signs test releases only. The key id is the digest of the public key, the same id the trust policy lists. The private
 * key never leaves this file: no sentence, return value or log names its bytes or its base64, and a failed read or
 * a failed signing says the same fixed words whatever went wrong.
 * It signs through the signing job's ECDSA P-256 driver; Baori's two release locks go beside its signature
 * (release-locks.ts) when the CI holds the stored release lock generation.
 */
import { createPrivateKey, createPublicKey, type KeyObject } from 'node:crypto'

import { digestOf, lockSigningKey, type Signer } from '@baori/contract/signing'

import type { SignerChoice } from '../../seams/signer.js'
import { releaseSignFailed } from '../release-errors.js'
import { runRelease, type ReleaseRun } from '../run-release.js'
import type { CiOrigin } from './identity.js'
import type { CiReleased, CiSigner } from './release-ci.js'
import { lockRelease, releaseLocksOf, requireReleaseLocks } from './release-locks.js'

type Env = (name: string) => string | undefined

/** The environment variable that holds the stored key: a PKCS#8 PEM, or the base64 of that PEM or of its DER. */
const storedKeyVariable = 'BAORI_CI_SIGNING_KEY'

/** The stored key's signer and its public side, for the trust policy and the post-write check. */
export interface StoredKey {
  readonly signer: Signer
  /** SubjectPublicKeyInfo, DER, base64: what the trust policy lists as public_key. */
  readonly publicKey: string
}

const unreadable = (): Error =>
  releaseSignFailed(
    `the stored CI signing key in ${storedKeyVariable} is not a P-256 private key in PKCS#8 PEM form`,
  )

const pemOf = (value: string): string | Buffer => {
  const text = value.trim()
  if (text.includes('-----BEGIN')) return text.replace(/\\n/gu, '\n')
  const bytes = Buffer.from(text, 'base64')
  const decoded = bytes.toString('utf8')
  return decoded.includes('-----BEGIN') ? decoded : bytes
}

const parsed = (value: string): KeyObject => {
  try {
    const material = pemOf(value)
    const key =
      typeof material === 'string'
        ? createPrivateKey({ key: material, format: 'pem' })
        : createPrivateKey({ key: material, format: 'der', type: 'pkcs8' })
    if (key.asymmetricKeyDetails?.namedCurve === 'prime256v1') return key
  } catch {
    throw unreadable()
  }
  throw unreadable()
}

/** The stored key of the CI environment, or undefined when none is set. A key that cannot be read stops the release. */
export function storedKeyOf(env: Env): StoredKey | undefined {
  const value = env(storedKeyVariable)
  if (value === undefined || value.trim() === '') return undefined
  const key = parsed(value)
  const spki = createPublicKey(key).export({ type: 'spki', format: 'der' })
  const { sign: signedWithKey } = lockSigningKey('ecdsa-p256-sha256', key, 'stored-ci')
  const signer: Signer = {
    keyid: digestOf(spki),
    scheme: 'ecdsa-p256-sha256',
    presence: false,
    sign: async (bytes: Uint8Array) => {
      try {
        return await signedWithKey(bytes)
      } catch {
        throw releaseSignFailed(`the stored CI signing key in ${storedKeyVariable} could not sign`)
      }
    },
  }
  const publicKeyPem = createPublicKey(key).export({ type: 'spki', format: 'pem' })
  return {
    signer: Object.defineProperty(signer, 'publicKeyPem', {
      value: publicKeyPem,
      enumerable: false,
    }),
    publicKey: spki.toString('base64'),
  }
}

const flat = (text: string | undefined, fallback: string, max: number): string => {
  const kept = (text ?? '').replace(/[^\x21-\x7e]/gu, '').slice(0, max)
  return kept === '' ? fallback : kept
}

/** The environment variables a CI names its job by: the pipeline, the run and the run's address. */
const runNames = (
  env: Env,
): readonly [string, string, string, 'circleci' | 'buildkite' | 'other'] => {
  if (env('CIRCLECI') === 'true')
    return ['CIRCLE_JOB', 'CIRCLE_WORKFLOW_ID', 'CIRCLE_BUILD_URL', 'circleci']
  if (env('BUILDKITE') === 'true')
    return ['BUILDKITE_PIPELINE_SLUG', 'BUILDKITE_BUILD_NUMBER', 'BUILDKITE_BUILD_URL', 'buildkite']
  return ['CI_PIPELINE', 'BUILD_ID', 'BUILD_URL', 'other']
}

/** Where a stored-key release is from, as the CI's environment names it: there is no certificate to read it from. */
const originOf = (env: Env): CiOrigin => {
  const [pipeline, run, url, provider] = runNames(env)
  const runUrl = env(url) ?? ''
  return {
    ci: {
      provider,
      pipeline: flat(env(pipeline), 'ci', 256),
      run: flat(env(run) ?? env('BUILD_NUMBER'), 'unknown', 128),
      ...(/^https:\/\/[!-~]+$/u.test(runUrl) ? { run_url: runUrl.slice(0, 2048) } : {}),
    },
    repository: undefined,
    commit: undefined,
  }
}

const laptopWords = "This release is signed by this laptop's test key"

/**
 * Runs one CI release signed by the stored key, which also signs the desired state. The key is not this laptop's test
 * key, so that sentence of the release run is dropped. With the stored release lock generation set, Baori's two
 * release locks are written beside the release's signature.
 */
export async function storedKeyRelease(
  run: ReleaseRun & { readonly fromCi: true },
  env: Env,
  stored: StoredKey,
): Promise<CiReleased> {
  requireReleaseLocks(env)
  const locks = releaseLocksOf(env, run.clock())
  const origin = originOf(env)
  const desiredSigner: SignerChoice = () => Promise.resolve(stored.signer)
  const say = (line: string): void => {
    if (!line.startsWith(laptopWords)) run.say(line)
  }
  const released = await runRelease({
    ...run,
    ci: origin,
    signer: desiredSigner,
    say,
  } as ReleaseRun)
  if (locks !== undefined) await lockRelease(released.folder, locks)
  const signer: CiSigner = {
    kind: 'stored-key',
    keyid: stored.signer.keyid,
    reason: `signed with the stored key of this ${origin.ci.provider} job`,
  }
  return { released, signer, desiredSigner }
}
