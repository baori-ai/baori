/** The ready-made "add an environment" change: the next trust policy with one more environment and its people. */
import type { TrustPolicy } from '@baori/contract'

import { nextPolicy } from './key-change.ts'
import { peopleDocumentsOf } from './people.ts'
import type { BuiltPeopleDocument, EnvironmentInput } from './types.ts'

/** The default run ceiling of an environment that names none, as buildPolicy gives it. */
const defaultRuns = 1000

/** What adding an environment needs besides the current policy. */
export interface AddEnvironmentOptions {
  readonly project: string
  /** The new environment: its name, whom it may reach and its run ceiling. */
  readonly environment: EnvironmentInput
  /** The law of the new environment; test when absent. */
  readonly rules?: 'test' | 'strict'
  readonly issuedAt: Date
  /** The exact payload bytes of the current policy, as signed. When absent they are JSON.stringify of it. */
  readonly previousBytes?: Uint8Array
}

/** The unsigned next policy and the people document the new environment names. */
export interface AddedEnvironment {
  readonly policy: TrustPolicy
  readonly peopleDocument: BuiltPeopleDocument
}

/**
 * Gives the next policy with one more environment, plus that environment's own people document. Every other
 * environment entry, and the people document digest it names, stays exactly as it was. Throws a sentence when the
 * name is already in the policy or the policy's plan limit on environments is full. Builds only, never signs.
 */
export function addPolicyEnvironment(
  current: TrustPolicy,
  options: AddEnvironmentOptions,
): AddedEnvironment {
  const { environment } = options
  if (Object.hasOwn(current.environments, environment.name))
    throw new Error(
      `The environment ${environment.name} is already in this trust policy, so there is nothing to add. Pick another name.`,
    )
  const cap = current.limits?.max_environments
  const count = Object.keys(current.environments).length
  if (cap !== undefined && count >= cap)
    throw new Error(
      `This trust policy allows ${String(cap)} environments and already has ${String(count)}, so ${environment.name} cannot be added. Raise the plan limit first.`,
    )
  const [peopleDocument] = peopleDocumentsOf({
    project: options.project,
    environments: [environment],
    keys: [],
    issuedAt: options.issuedAt,
    expiresAt: options.issuedAt,
  })
  if (peopleDocument === undefined) throw new Error('The people document was not built.')
  const policy = nextPolicy(current, options, (next) => ({
    ...next,
    environments: {
      ...next.environments,
      [environment.name]: {
        rules: options.rules ?? 'test',
        reach: {
          people_document: peopleDocument.digest,
          domains: [...environment.reach.domains],
          systems: environment.reach.systems.map((host) => ({ host, data: 'test' as const })),
        },
        max_runs_per_day: environment.maxRunsPerDay ?? defaultRuns,
      },
    },
  }))
  return { policy, peopleDocument }
}
