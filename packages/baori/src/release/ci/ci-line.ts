/**
 * The one JSON line baori release --ci prints on stdout: ok, the environment, the release, and who signed it (keyless
 * with the certificate's subject, the CI's stored key with its keyid and reason, or the test key with the reason, that it has
 * no locks and, on a Sigstore outage, fallback test-key); or,
 * when refused, ok false with the code and the sentence.
 */
import type { RoadAnswer } from '../../seams/road.js'
import type { Released } from '../run-release.js'
import type { CiSigner } from './release-ci.js'

/** What a CI release came to, as the line reads it. */
export interface CiOutcome {
  readonly answer?: RoadAnswer
  readonly released?: Released
  readonly signer?: CiSigner
}

/** What a release signed with a test key says of its locks: it has none. */
const noReleaseLocks =
  'This release is signed with a test key, so it has no locks and no release.locks.json.'

const signerLine = (signer: CiSigner | undefined): Record<string, unknown> => {
  if (signer?.kind === 'keyless') return { signer: 'keyless', identity: signer.identity }
  if (signer?.kind === 'stored-key') {
    return { signer: 'stored-key', keyid: signer.keyid, reason: signer.reason }
  }
  return {
    signer: 'test-key',
    keyid: signer?.keyid,
    reason: signer?.reason,
    ...(signer?.kind === 'test-key' && signer.fallback ? { fallback: 'test-key' } : {}),
    locks: 'none',
    locks_note: noReleaseLocks,
  }
}

/** The one JSON line of a CI release that went through. */
export function ciLine(flags: { readonly environment: string }, outcome: CiOutcome): string {
  const { released, answer } = outcome
  return JSON.stringify({
    ok: true,
    environment: flags.environment,
    release: released?.sequence,
    digest: released?.digest,
    written: released?.written,
    ...signerLine(outcome.signer),
    ...(answer === undefined ? {} : { status: answer.status, code: answer.code }),
  })
}

/** What an error says of itself: a string code, and a next step when it has one. */
const fieldOf = (error: unknown, name: 'code' | 'next_step'): string | undefined => {
  const value: unknown =
    typeof error === 'object' && error !== null ? Reflect.get(error, name) : undefined
  return typeof value === 'string' ? value : undefined
}

/** The one JSON line of a refused CI release: its code, its sentence and, when the error gives one, the next step. */
export function ciRefusalLine(error: unknown): string {
  const code = fieldOf(error, 'code') ?? 'release-sign-failed'
  const message = error instanceof Error ? error.message : String(error)
  const nextStep = fieldOf(error, 'next_step')
  return JSON.stringify({
    ok: false,
    code,
    message,
    ...(nextStep === undefined ? {} : { next_step: nextStep }),
  })
}
