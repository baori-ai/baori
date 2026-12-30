/**
 * baori release --ci, headless: production and strict are refused first, and nothing prompts. Keyless in a CI with a
 * Sigstore token and a pinned identity; a CI with no such identity but a stored key (BAORI_CI_SIGNING_KEY) signs the
 * release and the desired state with it, for test only. Only a Sigstore outage (connect error, timeout, 5xx after two
 * retries, within 30 s) falls back to the stored test key; a 4xx or a bundle that does not verify stops the release.
 * To a connected server the desired state is signed by the keyless session or the CI's own stored key and
 * never by the stored test key: with neither identity the release stops with ci_identity_missing. The keyless and
 * stored-key roads write Baori's two locks, so they need the protected secret BAORI_RELEASE_LOCK_KEYS; the test key
 * road writes none and asks for none.
 */
import type { KeyObject } from 'node:crypto'

import type { KeylessIdentity, LoadedRoot } from '@baori/contract/signing'

import { readEnvironment } from '../../config.js'
import type { SignerChoice } from '../../seams/signer.js'
import { rootFor, settingOf } from '../keyless/endpoints.js'
import { realNet, SigstoreUnreachable, type SigstoreNet } from '../keyless/net.js'
import { startKeyless, type KeylessSession } from '../keyless/signer.js'
import { releaseCiProduction, releaseCiPrompt, releaseSignFailed } from '../release-errors.js'
import { runRelease, type Released, type ReleaseRun } from '../run-release.js'
import { CiIdentityMissing } from './ci-identity-missing.js'
import { once } from './ci-signers.js'
import { ciOriginOf, ciPins } from './identity.js'
import { ciTokenSource, type CiCommand, type CiProvider, type CiTokenSource } from './oidc.js'
import { releaseLocksOf, requireReleaseLocks } from './release-locks.js'
import { storedKeyOf, storedKeyRelease } from './stored-key.js'

/** What a CI release reads beyond the release run: the environment, fetch, the shipped root, and a test's own net and key. */
export interface CiReleasing {
  readonly env: (name: string) => string | undefined
  readonly fetch: typeof fetch
  readonly shippedRoot: () => LoadedRoot
  readonly net?: SigstoreNet | undefined
  readonly key?: KeyObject | undefined
  /** A test's stand-in for the CI's own command line (circleci, buildkite-agent). */
  readonly command?: CiCommand | undefined
}

/** The seams a CI release takes from the command: the environment, fetch and a test's net, key and root. */
export interface CiSeams {
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly fetch?: typeof fetch
  readonly keyless?: Partial<Pick<CiReleasing, 'net' | 'key' | 'shippedRoot' | 'command'>>
}

/** What a CI release reads, from the command's seams: the process environment and global fetch by default. */
export function ciReleasingOf(seams: CiSeams, shipped: () => LoadedRoot): CiReleasing {
  const own = seams.keyless ?? {}
  return {
    env: seams.env ?? readEnvironment,
    fetch: seams.fetch ?? fetch,
    shippedRoot: own.shippedRoot ?? shipped,
    net: own.net,
    key: own.key,
    command: own.command,
  }
}

/** Who signed a CI release: a keyless CI identity, the CI's own stored key, or a test key (the fallback) and why. */
export type CiSigner =
  | { readonly kind: 'keyless'; readonly identity: string }
  | {
      readonly kind: 'test-key'
      readonly keyid: string
      readonly reason: string
      readonly fallback: boolean
    }
  | { readonly kind: 'stored-key'; readonly keyid: string; readonly reason: string }

/** A CI release, who signed it and, when keyless or stored-key, the signer choice of its desired state: the same signer. */
export interface CiReleased {
  readonly released: Released
  readonly signer: CiSigner
  readonly desiredSigner?: SignerChoice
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
  provider: CiProvider,
  session: KeylessSession,
): Promise<CiReleased> => {
  const ci = ciOriginOf(provider, session.claims, session.subject)
  const desiredSigner: SignerChoice = () => Promise.resolve(session.signer)
  const released = await runRelease({ ...run, ci, signer: desiredSigner } as CiRun)
  await session.lock(released.folder)
  return { released, signer: { kind: 'keyless', identity: session.subject }, desiredSigner }
}

const fallingBack = async (
  run: CiRun,
  connected: boolean,
  signing: () => Promise<CiReleased>,
): Promise<CiReleased> => {
  try {
    return await signing()
  } catch (error) {
    if (!(error instanceof SigstoreUnreachable)) throw error
    if (connected)
      throw releaseSignFailed(
        `${error.reason}, and a release to a connected server never falls back to the stored test key`,
      )
    return testKeyRelease(run, error.reason, true)
  }
}

interface Keyless {
  readonly ci: CiReleasing
  readonly connected: boolean
  readonly source: CiTokenSource | undefined
  readonly pins: readonly KeylessIdentity[]
}

const keylessCiRelease = async (
  run: CiRun,
  { ci, connected, source, pins }: Keyless,
): Promise<CiReleased> => {
  const noToken = 'this job hands out no OIDC token for Sigstore'
  if (source === undefined && connected) throw new CiIdentityMissing(noToken)
  if (source === undefined) return testKeyRelease(run, noToken, false)
  const unpinned = `the trust policy names no keyless ${source.provider} identity`
  if (pins.length === 0 && connected) throw new CiIdentityMissing(unpinned)
  if (pins.length === 0) throw releaseSignFailed(unpinned)
  requireReleaseLocks(ci.env)
  const setting = settingOf(rootFor(ci.env, run.root, ci.shippedRoot), run.clock())
  const token = await source.token()
  return fallingBack(run, connected, async () => {
    const locks = releaseLocksOf(ci.env, run.clock())
    const start = { net: ci.net ?? realNet(ci.fetch), setting, token, pins, now: run.clock, locks }
    const session = await startKeyless(ci.key === undefined ? start : { ...start, key: ci.key })
    return keylessRelease(run, source.provider, session)
  })
}

/**
 * Runs one CI release over the release run. connected says a server is connected: then only a keyless identity or a
 * stored key signs, and neither present stops the release with ci_identity_missing before anything is built or signed.
 */
export async function runCiRelease(
  run: ReleaseRun,
  ci: CiReleasing,
  connected = false,
): Promise<CiReleased> {
  const base: CiRun = {
    ...run,
    gate: once(run.gate),
    signer: withoutPrompt(run.signer),
    fromCi: true,
  }
  const source = ciTokenSource(ci.env, ci.fetch, ci.command)
  const pins = source === undefined ? [] : ciPins(run.root, source.provider)
  const stored = pins.length > 0 ? undefined : storedKeyOf(ci.env)
  if (stored !== undefined) return storedKeyRelease(base, ci.env, stored)
  return keylessCiRelease(base, { ci, connected, source, pins })
}
