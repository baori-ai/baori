import { createHash } from 'node:crypto'
import { readdirSync } from 'node:fs'
import { sep } from 'node:path'

/** Every schema file under schema/, protocol/ included, by path from schema/. Each carries its own semver contract version. */
export const versionedSchemas: readonly string[] = readdirSync(
  new URL('../../schema/', import.meta.url),
  { recursive: true, encoding: 'utf8' },
)
  .filter((name) => name.endsWith('.json'))
  .map((name) => name.split(sep).join('/'))
  .sort()

/** The two marks a schema row carries: published schemas are pinned outside the repository, internal ones are not. */
export const schemaMarks = ['published', 'internal'] as const

export type SchemaMark = (typeof schemaMarks)[number]

/** The annotation key that holds a schema's contract version. */
export const VERSION_KEY = 'x-baori-contract-version'

/** One row of schema-versions.json: the version a schema carries, the sha256 of its bytes and its mark. */
export interface VersionRecord {
  version: string
  sha256: string
  mark: SchemaMark
}

export type VersionRecords = Readonly<Record<string, VersionRecord>>

/** What the guard reads: each schema's bytes, the record as it stands, and the record on the base branch if known. */
export interface VersionInput {
  files: Readonly<Record<string, string | undefined>>
  record: VersionRecords
  baseline?: VersionRecords
  /** Overrides PRE_LAUNCH, so the launch rules can be checked before launch. */
  preLaunch?: boolean
}

/**
 * Pre-launch mode (AF-D164). Baori is not live, so every contract changes in place at 1.0.0: every version must be
 * exactly 1.0.0 and every file's bytes must match the recorded sha256; the "went back", "bump without new hash" and
 * "published rows only grow" rules are off. Turn it off when the final contract-v1.0.0 is cut at launch.
 */
export const PRE_LAUNCH = true as boolean

/** The only version a schema may carry before launch. */
export const PRE_LAUNCH_VERSION = '1.0.0'

/** The git tag that records the launch: the final contract-v1.0.0, cut at launch from the last candidate. */
export const LAUNCH_TAG = 'contract-v1.0.0'

/** Fails when the launch record exists while pre-launch mode is still on. */
export const launchProblems = (launched: boolean, preLaunch: boolean = PRE_LAUNCH): string[] =>
  launched && preLaunch
    ? [`${LAUNCH_TAG} exists, so Baori has launched, but PRE_LAUNCH is still on. Turn it off.`]
    : []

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

const fieldOf = (text: string, key: string): unknown => {
  try {
    return (JSON.parse(text) as Record<string, unknown>)[key]
  } catch {
    return undefined
  }
}

const annotationOf = (text: string): unknown => fieldOf(text, VERSION_KEY)

const SCHEMA_BASE = 'https://baori.ai/schema/'

/** A schema's $id must name its major version as <name>/v<major>.json; major 1 (or 0) may keep the legacy <name>.json id. */
const idProblem = (name: string, text: string, version: string): string[] => {
  const id = fieldOf(text, '$id')
  const major = parts(version)[0] ?? 0
  const wanted = `${SCHEMA_BASE}${name.replace(/\.json$/, '')}/v${String(major)}.json`
  if (id === wanted || (major <= 1 && id === `${SCHEMA_BASE}${name}`)) return []
  return [
    `${name} is at major ${String(major)} but its $id is ${String(id)}: a major version needs its own id. Set $id to ${wanted}.`,
  ]
}

const againstBaseline = (name: string, now: VersionRecord, before?: VersionRecord): string[] => {
  if (before === undefined) return []
  if (now.version === before.version && now.sha256 !== before.sha256) {
    return [
      `${name} changed without a version bump: it is still ${now.version}. Raise its version.`,
    ]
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
  return `${name} ${why}: its sha256 differs from schema-versions.json. Raise its version and record the new sha256.`
}

const preLaunchOf = (input: VersionInput): boolean => input.preLaunch ?? PRE_LAUNCH

/** Before launch a schema stays at 1.0.0 and changes in place, so only the recorded sha256 must follow its bytes. */
const preLaunchSchema = (name: string, text: string, row: VersionRecord): string[] => {
  const version = row.version
  if (version !== PRE_LAUNCH_VERSION) {
    return [
      `${name} carries ${version}, but before launch every schema stays at ${PRE_LAUNCH_VERSION}.`,
    ]
  }
  if (row.sha256 !== sha256Of(text)) {
    return [
      `${name} changed, but schema-versions.json records its old sha256. Record the new sha256.`,
    ]
  }
  return idProblem(name, text, version)
}

const oneSchema = (name: string, input: VersionInput): string[] => {
  const text = input.files[name] ?? ''
  const version = versionIn(name, input.files[name])
  if (typeof version !== 'string') return version
  const recorded = input.record[name]
  if (recorded === undefined) return [`${name} has no row in schema-versions.json`]
  if (!schemaMarks.includes(recorded.mark)) {
    return [`${name} has no published or internal mark in schema-versions.json`]
  }
  if (recorded.version !== version) {
    return [`${name} carries ${version} but schema-versions.json records ${recorded.version}`]
  }
  if (preLaunchOf(input)) return preLaunchSchema(name, text, recorded)
  const before = input.baseline?.[name]
  if (recorded.sha256 !== sha256Of(text)) return [hashProblem(name, version, before)]
  return [...idProblem(name, text, version), ...againstBaseline(name, recorded, before)]
}

const removedPublished = (input: VersionInput): string[] =>
  preLaunchOf(input)
    ? []
    : Object.entries(input.baseline ?? {})
        .filter(([name, row]) => row.mark === 'published' && input.record[name] === undefined)
        .map(
          ([name]) =>
            `${name} was published and its row is gone from schema-versions.json: published rows only grow. Restore its row and schema file.`,
        )

/** Every problem with the schema versions, each naming its schema; empty when every schema is versioned and pinned. */
export const versionProblems = (input: VersionInput): string[] => {
  const names = Object.keys(input.files)
  const stale = Object.keys(input.record).filter((name) => !names.includes(name))
  return [
    ...names.flatMap((name) => oneSchema(name, input)),
    ...stale.map((name) => `${name} has a row in schema-versions.json but no schema file`),
    ...removedPublished(input),
  ]
}
