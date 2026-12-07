/** The environments file (I23) as policy builder input: its test environments, merged with the named ones. */
import type { EnvironmentsDoc } from '@baori/contract'

import type { EnvironmentInput, PolicyInput } from './types.ts'

type EnvironmentEntry = EnvironmentsDoc['environments'][string]

const inputOf = (name: string, entry: EnvironmentEntry): EnvironmentInput => ({
  name,
  reach: {
    people: [],
    domains: [...(entry.reach?.domains ?? [])],
    systems: [...(entry.reach?.systems ?? [])],
  },
  ...(entry.limits?.max_runs_per_day === undefined
    ? {}
    : { maxRunsPerDay: entry.limits.max_runs_per_day }),
})

const testEntries = (doc: EnvironmentsDoc): [string, EnvironmentEntry][] =>
  Object.entries(doc.environments).filter(([, entry]) => entry.rules === 'test')

/**
 * The environments the policy holds: the named ones first, each taking the file's run limit when it sets none, then
 * every other test environment of the file.
 */
export function environmentInputsOf(input: PolicyInput): readonly EnvironmentInput[] {
  const file = input.environmentsFile
  if (file === undefined) return input.environments
  const named = new Set(input.environments.map((one) => one.name))
  const merged = input.environments.map((one) => {
    const limit = file.environments[one.name]?.limits?.max_runs_per_day
    return one.maxRunsPerDay !== undefined || limit === undefined
      ? one
      : { ...one, maxRunsPerDay: limit }
  })
  const added = testEntries(file)
    .filter(([name]) => !named.has(name))
    .map(([name, entry]) => inputOf(name, entry))
  return [...merged, ...added]
}
