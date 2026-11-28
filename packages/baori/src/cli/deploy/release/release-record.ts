import { deployStepFailed } from '../../../errors/deploy/deploy-errors.js'

/** The version of the kept-releases record this build reads and writes. */
export const recordVersion = 1

/** How many releases a record keeps, newest first. */
export const keptReleases = 10

const digestForm = /^sha256:[0-9a-f]{64}$/u
const imageForm = /^(.+)@(sha256:[0-9a-f]{64})$/u
const runtimeKey = 'baori.runtime-digest'
const targetForm = /^[A-Za-z0-9][A-Za-z0-9_-]*$/u

/** The release-signed runtime pin, in the shape of the Go deploy's pin: image, then payload and signature as base64. */
export interface PinBundle {
  readonly image: string
  readonly payload: string
  readonly signature: string
}

/** The run database schema level of a release's runtime, and whether reaching it was a non-additive migration. */
export interface Migration {
  readonly level: number
  readonly breaking: boolean
}

/** One kept release: what the Go deploy needs to put this image live again with no build, push or sign step. */
export interface Release {
  readonly image: string
  readonly digest: string
  readonly runtimeDigest: string
  readonly payload: string
  readonly signature: string
  readonly publicKey: string
  readonly pinBundle: PinBundle
  readonly migration?: Migration
  readonly at: string
}

/** The kept-releases record of one target and environment: newest first, at most ten. */
export interface ReleaseRecord {
  readonly version: number
  readonly target: string
  readonly environment: string
  readonly live: string
  readonly rollbackTo: string | null
  readonly releases: readonly Release[]
}

/** Refuses a record that cannot be trusted, naming the normal deploy that makes a fresh one. */
export function untrusted(why: string): Error {
  return deployStepFailed({
    step: 'read the kept releases',
    code: 'release-record-untrusted',
    said: why,
    recover:
      'Nothing was changed in the cloud. Run baori deploy again: a normal deploy builds, signs and records a fresh release.',
  })
}

/** Whether a name is safe to use inside the record's file name. */
export function safeName(name: string): boolean {
  return targetForm.test(name)
}

const text = (value: unknown): value is string => typeof value === 'string' && value !== ''

function pinBundleOf(value: unknown): PinBundle {
  const bundle = (value ?? {}) as Record<string, unknown>
  const { image, payload, signature } = bundle
  if (!text(image) || !imageForm.test(image) || !text(payload) || !text(signature))
    throw untrusted('a kept release has no readable runtime pin bundle')
  return { image, payload, signature }
}

function boundRuntime(payload: string): string | undefined {
  try {
    const parsed = JSON.parse(Buffer.from(payload, 'base64').toString('utf8')) as {
      optional?: Record<string, unknown> | null
    }
    const bound = parsed.optional?.[runtimeKey]
    return typeof bound === 'string' ? bound : undefined
  } catch {
    return undefined
  }
}

function migrationOf(value: unknown): Migration | undefined {
  if (value === undefined) return undefined
  const { level, breaking } = (value ?? {}) as Record<string, unknown>
  if (!Number.isInteger(level) || typeof breaking !== 'boolean')
    throw untrusted('a kept release names a schema level that is not readable')
  return { level: level as number, breaking }
}

function namesImage(one: Record<string, unknown>): boolean {
  const { image, digest, runtimeDigest } = one
  const at = text(image) ? imageForm.exec(image) : null
  return at !== null && at[2] === digest && text(runtimeDigest) && digestForm.test(runtimeDigest)
}

function signedFully(one: Record<string, unknown>): boolean {
  return [one.payload, one.signature, one.publicKey, one.at].every(text)
}

/** One release, checked for shape and for agreeing with itself: its payload binds the digest and the runtime it names. */
export function releaseOf(value: unknown): Release {
  const one = (value ?? {}) as Record<string, unknown>
  if (!namesImage(one))
    throw untrusted('a kept release does not name its image and runtime by digest')
  if (!signedFully(one))
    throw untrusted('a kept release lacks its signed payload, signature or key')
  const release = one as unknown as Release
  if (boundRuntime(release.payload) !== release.runtimeDigest)
    throw untrusted('a kept release signed payload does not bind the runtime digest it names')
  const migration = migrationOf(one.migration)
  return {
    image: release.image,
    digest: release.digest,
    runtimeDigest: release.runtimeDigest,
    payload: release.payload,
    signature: release.signature,
    publicKey: release.publicKey,
    pinBundle: pinBundleOf(one.pinBundle),
    ...(migration === undefined ? {} : { migration }),
    at: release.at,
  }
}

/** The record the file holds, checked for its version and the shape of every release; anything else is refused. */
export function recordOf(text_: string): ReleaseRecord {
  let value: Record<string, unknown>
  try {
    value = JSON.parse(text_) as Record<string, unknown>
  } catch {
    throw untrusted('the kept-releases file is not JSON')
  }
  const { version, target, environment, live, rollbackTo, releases } = value
  if (version !== recordVersion)
    throw untrusted(
      `the kept-releases file is version ${String(version)}, not ${String(recordVersion)}`,
    )
  if (!text(target) || !text(environment) || !text(live) || !Array.isArray(releases))
    throw untrusted('the kept-releases file lacks its target, environment, live digest or releases')
  if (releases.length > keptReleases)
    throw untrusted('the kept-releases file holds too many releases')
  const kept = (releases as unknown[]).map(releaseOf)
  const back = text(rollbackTo) ? rollbackTo : null
  return { version, target, environment, live, rollbackTo: back, releases: kept }
}
