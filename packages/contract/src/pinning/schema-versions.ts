import { createHash } from 'node:crypto'

/** The schemas Egret pins, each carrying its own semver contract version. */
export const versionedSchemas: readonly string[] = [
  'plan.json',
  'agent.json',
  'events.json',
  'entries.json',
  'keys.json',
]

/** The annotation key that holds a schema's contract version. */
export const VERSION_KEY = 'x-baori-contract-version'

/** One row of schema-versions.json: the version a schema carries and the sha256 of its bytes. */
export interface VersionRecord {
  version: string
  sha256: string
}

export type VersionRecords = Readonly<Record<string, VersionRecord>>

/** What the guard reads: each schema's bytes, the record as it stands, and the record on the base branch if known. */
export interface VersionInput {
  files: Readonly<Record<string, string | undefined>>
  record: VersionRecords
  baseline?: VersionRecords
}

const SEMVER = /^(\d+)\.(\d+)\.(\d+)$/

export const sha256Of = (text: string): string => createHash('sha256').update(text).digest('hex')

const parts = (version: string): number[] => (SEMVER.exec(version) ?? []).slice(1).map(Number)

/** Compares two semver versions: negative when a is older, zero when equal, positive when newer. */
export const compareVersions = (a: string, b: string): number => {
  const [left, right] = [parts(a), parts(b)]
  for (let at = 0; at < 3; at++) {
    const difference = (left[at] ?? 0) - (right[at] ?? 0)
    if (difference !== 0) return difference
  }
  return 0
}

const annotationOf = (text: string): unknown => {
  try {
    return (JSON.parse(text) as Record<string, unknown>)[VERSION_KEY]
  } catch {
    return undefined
  }
}

const againstBaseline = (name: string, now: VersionRecord, before?: VersionRecord): string[] => {
  if (before === undefined) return []
  if (now.version === before.version && now.sha256 !== before.sha256) {
    return [`${name} changed without a version bump: it is still ${now.version}`]
  }
  if (compareVersions(now.version, before.version) < 0) {
    return [`${name} went back from ${before.version} to ${now.version}`]
  }
  return []
}

const versionIn = (name: string, text: string | undefined): string | string[] => {
  if (text === undefined) return [`${name} is missing`]
  const version = annotationOf(text)
  return typeof version === 'string' && SEMVER.test(version)
    ? version
    : [`${name} carries no semver ${VERSION_KEY}`]
}

const hashProblem = (name: string, version: string, before?: VersionRecord): string => {
  const why =
    before !== undefined && before.version !== version
      ? `was bumped to ${version} with no new hash`
      : 'changed without a version bump'
  return `${name} ${why}: its sha256 differs from schema-versions.json`
}

const oneSchema = (name: string, input: VersionInput): string[] => {
  const text = input.files[name] ?? ''
  const version = versionIn(name, input.files[name])
  if (typeof version !== 'string') return version
  const recorded = input.record[name]
  if (recorded === undefined) return [`${name} has no row in schema-versions.json`]
  if (recorded.version !== version) {
    return [`${name} carries ${version} but schema-versions.json records ${recorded.version}`]
  }
  const before = input.baseline?.[name]
  if (recorded.sha256 !== sha256Of(text)) return [hashProblem(name, version, before)]
  return againstBaseline(name, recorded, before)
}

/** Every problem with the schema versions, each naming its schema; empty when every schema is versioned and pinned. */
export const versionProblems = (input: VersionInput): string[] =>
  versionedSchemas.flatMap((name) => oneSchema(name, input))
