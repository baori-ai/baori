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
  const before = input.baseline?.[name]
  if (recorded.sha256 !== sha256Of(text)) return [hashProblem(name, version, before)]
  return [...idProblem(name, text, version), ...againstBaseline(name, recorded, before)]
}

const removedPublished = (input: VersionInput): string[] =>
  Object.entries(input.baseline ?? {})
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
