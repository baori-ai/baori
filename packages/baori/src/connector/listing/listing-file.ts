import {
  verifiedFormat,
  type VerifiedEntry,
  type VerifiedPackages,
  type VerifiedSource,
} from '@baori/contract'

import { connectorDriverOf } from '../../connectors/package/registry.js'

const OURS = '@baori/'

const parts = (version: string): number[] =>
  version
    .split('-')[0]
    ?.split('.')
    .map((part) => Number(part)) ?? []

/** Whether one version is older than another, by major, minor and patch. */
export function olderThan(version: string, than: string): boolean {
  const [a, b] = [parts(version), parts(than)]
  const at = [0, 1, 2].find((index) => a[index] !== b[index])
  return at !== undefined && (a[at] ?? 0) < (b[at] ?? 0)
}

/**
 * Why a submission may not be listed before any suite runs, or nothing: a name outside the
 * community naming rules, the @baori scope from outside this repository, or a driver id another
 * listed package of another name already holds.
 */
export function submissionProblem(
  name: string,
  source: VerifiedSource,
  listed: VerifiedPackages,
): string | undefined {
  const driver = connectorDriverOf(name)
  if (driver === undefined) {
    return (
      `${name} breaks the naming rules of community packages: name it ` +
      '@<scope>/baori-connector-<name>, the name in lowercase letters, digits and hyphens.'
    )
  }
  if (source.kind === 'npm' && name.startsWith(OURS)) {
    return `${name} is in the @baori scope, which only this repository's own packages use. Publish it in your own scope.`
  }
  const clash = listed.packages.find(
    (entry) => entry.name !== name && connectorDriverOf(entry.name) === driver,
  )
  if (clash === undefined) return undefined
  return `${name} clashes with the listed package ${clash.name}: both are the ${driver} driver, and a driver id is unique. Choose another name.`
}

/**
 * Why an entry may not replace what is listed under its name, or nothing: only a version as new as
 * the listed one or newer replaces it.
 */
export function staleProblem(entry: VerifiedEntry, listed: VerifiedPackages): string | undefined {
  const held = listed.packages.find(({ name }) => name === entry.name)
  if (held === undefined || !olderThan(entry.version, held.version)) return undefined
  return `${entry.name}@${entry.version} is older than the listed ${held.version}. Only the newest passing version is listed.`
}

/** The listing with one entry put in: it replaces the entry of its name, and stays sorted by name. */
export function withEntry(listed: VerifiedPackages, entry: VerifiedEntry): VerifiedPackages {
  const kept = listed.packages.filter(({ name }) => name !== entry.name)
  const packages = [...kept, entry].sort((a, b) => (a.name < b.name ? -1 : 1))
  return { format: verifiedFormat, packages }
}

/** The bytes of the verified-packages file: the same listing always gives the same text. */
export function listingText(listed: VerifiedPackages): string {
  return `${JSON.stringify(listed, null, 2)}\n`
}
