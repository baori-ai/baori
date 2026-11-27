/**
 * baori release --ci, headless. Production and a strict signature are refused before anything is read or signed, and
 * every signer that would ask the person is refused with release-ci-prompt. In a CI that hands out a token for
 * Sigstore the release is signed keyless; when Sigstore is unreachable (a connect error, a timeout or a 5xx after two
 * retries, all within 30 seconds) and only then, the release falls back to the stored test key, which signs test
 * only. Fulcio or Rekor answering 4xx, or a bundle that does not verify, stops the release with no fallback.
 */
import type { KeyObject } from 'node:crypto'

import type { LoadedRoot } from '@baori/contract/signing'

import type { LocalGate } from '../../seams/release.js'
import type { SignerChoice } from '../../seams/signer.js'
import { rootFor, settingOf } from '../keyless/endpoints.js'
import { realNet, SigstoreUnreachable, type SigstoreNet } from '../keyless/net.js'
import { startKeyless, type KeylessSession } from '../keyless/signer.js'
import { releaseCiProduction, releaseCiPrompt, releaseSignFailed } from '../release-errors.js'
import { runRelease, type Released, type ReleaseRun } from '../run-release.js'
import { ciOriginOf, ciPins } from './identity.js'
import { ciTokenSource } from './oidc.js'

/** What a CI release reads beyond the release run: the environment, fetch, the shipped root, and a test's own net and key. */
export interface CiReleasing {
  readonly env: (name: string) => string | undefined
  readonly fetch: typeof fetch
  readonly shippedRoot: () => LoadedRoot
  readonly net?: SigstoreNet
  readonly key?: KeyObject
}

/** The seams a CI release takes from the command: the environment, fetch and a test's net, key and root. */
export interface CiSeams {
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly fetch?: typeof fetch
  readonly keyless?: Partial<Pick<CiReleasing, 'net' | 'key' | 'shippedRoot'>>
}

/** What a CI release reads, from the command's seams: the process environment and global fetch by default. */
export function ciReleasingOf(seams: CiSeams, shipped: () => LoadedRoot): CiReleasing {
  return {
    env: seams.env ?? ((name) => process.env[name]),
    fetch: seams.fetch ?? fetch,
    shippedRoot: seams.keyless?.shippedRoot ?? shipped,
    ...(seams.keyless?.net === undefined ? {} : { net: seams.keyless.net }),
    ...(seams.keyless?.key === undefined ? {} : { key: seams.keyless.key }),
  }
}

/** Who signed a CI release: a keyless CI identity, or the stored test key and why. */
export type CiSigner =
  | { readonly kind: 'keyless'; readonly identity: string }
  | {
      readonly kind: 'test-key'
      readonly keyid: string
      readonly reason: string
      readonly fallback: boolean
    }

/** A CI release and who signed it. */
export interface CiReleased {
  readonly released: Released
  readonly signer: CiSigner
}

/** Refuses what CI never does, before anything is signed: production, and a strict signature, which asks a person. */
export function refuseFromCi(flags: { readonly environment: string; readonly sign: string }): void {
  if (flags.environment === 'production') throw releaseCiProduction()
  if (flags.sign !== 'test') throw releaseCiPrompt()
}

/** A signer choice that never asks the person: strict scope or a signer with presence is release-ci-prompt. */
export function withoutPrompt(choice: SignerChoice): SignerChoice {
  return async (scope, project) => {
    if (scope !== 'test') throw releaseCiPrompt()
    const signer = await choice(scope, project)
    if (signer.presence) throw releaseCiPrompt()
    return signer
  }
}

const once = (gate: LocalGate): LocalGate => {
  const results = new Map<string, ReturnType<LocalGate>>()
  return (root) => {
    const result = results.get(root) ?? gate(root)
    results.set(root, result)
    return result
  }
}

type CiRun = ReleaseRun & { readonly fromCi: true }

const testKeyRelease = async (
  run: CiRun,
  reason: string,
  fallback: boolean,
): Promise<CiReleased> => {
  let keyid = ''
  const signer: SignerChoice = async (scope, project) => {
    const chosen = await run.signer(scope, project)
    keyid = chosen.keyid
    return chosen
  }
  const released = await runRelease({ ...run, signer })
  return { released, signer: { kind: 'test-key', keyid, reason, fallback } }
}

const keylessRelease = async (
  run: CiRun,
  provider: 'github' | 'gitlab',
  session: KeylessSession,
): Promise<CiReleased> => {
  // The origin is read from the certificate the keyless check verifies before the release is kept.
  const ci = ciOriginOf(provider, session.claims)
  const released = await runRelease({
    ...run,
    ci,
    signer: () => Promise.resolve(session.signer),
  } as CiRun)
  return { released, signer: { kind: 'keyless', identity: session.subject } }
}

const fallingBack = async (run: CiRun, signing: () => Promise<CiReleased>): Promise<CiReleased> => {
  try {
    return await signing()
  } catch (error) {
    if (!(error instanceof SigstoreUnreachable)) throw error
    return testKeyRelease(run, error.reason, true)
  }
}

/** Runs one CI release over the release run. */
export async function runCiRelease(run: ReleaseRun, ci: CiReleasing): Promise<CiReleased> {
  const base: CiRun = {
    ...run,
    gate: once(run.gate),
    signer: withoutPrompt(run.signer),
    fromCi: true,
  }
  const source = ciTokenSource(ci.env, ci.fetch)
  if (source === undefined)
    return testKeyRelease(base, 'this job hands out no OIDC token for Sigstore', false)
  const pins = ciPins(run.root, source.provider)
  if (pins.length === 0)
    throw releaseSignFailed(`the trust policy names no keyless ${source.provider} identity`)
  const setting = settingOf(rootFor(ci.env, run.root, ci.shippedRoot), run.clock())
  const token = await source.token()
  const net = ci.net ?? realNet(ci.fetch)
  return fallingBack(base, async () => {
    const start = { net, setting, token, pins, now: run.clock }
    const session = await startKeyless(ci.key === undefined ? start : { ...start, key: ci.key })
    return keylessRelease(base, source.provider, session)
  })
}
