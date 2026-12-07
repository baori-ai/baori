/** The trust policy builder (FR-17): unsigned C10 policy plus its people documents, checked with @baori/contract. */
import { randomBytes as systemRandomBytes } from 'node:crypto'

import { checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { ciIdentitiesOf } from './ci-identity.ts'
import { environmentInputsOf } from './from-file.ts'
import { keysOf } from './keys.ts'
import { peopleDocumentsOf } from './people.ts'
import { mismatch, utc } from './text.ts'
import type { BuiltPeopleDocument, BuiltPolicy, PolicyInput, RandomBytes } from './types.ts'

export { newPersonId } from './person.ts'
export type {
  BuiltPeopleDocument,
  CiIdentityInput,
  BuiltPolicy,
  EnvironmentInput,
  KeyInput,
  PolicyCall,
  PolicyInput,
  PolicyLimits,
} from './types.ts'

type Digest = TrustPolicy['previous'] & string

const defaultRuns = 1000

function environmentsOf(
  input: PolicyInput,
  documents: readonly BuiltPeopleDocument[],
): TrustPolicy['environments'] {
  const before = input.previous?.environments ?? {}
  return Object.fromEntries(
    input.environments.map((environment, at) => {
      const kept = before[environment.name]
      const runs =
        environment.maxRunsPerDay ??
        kept?.max_runs_per_day ??
        input.limits?.maxRunsPerDay ??
        defaultRuns
      return [
        environment.name,
        {
          rules: kept?.rules ?? 'test',
          reach: {
            people_document: documents[at]?.digest ?? '',
            domains: [...environment.reach.domains],
            systems: environment.reach.systems.map((host) => ({ host, data: 'test' as const })),
          },
          max_runs_per_day: runs,
        },
      ]
    }),
  )
}

/** The limits and calls blocks, present only when given. */
function optionalBlocks(input: PolicyInput): Partial<TrustPolicy> {
  const { limits, calls } = input
  return {
    ...(limits === undefined
      ? {}
      : {
          limits: {
            max_environments: limits.maxEnvironments,
            ...(limits.maxRunsPerDay === undefined
              ? {}
              : { max_runs_per_day: limits.maxRunsPerDay }),
          },
        }),
    ...(calls === undefined
      ? {}
      : {
          calls: calls.map((call) => ({
            caller_environment: call.callerEnvironment,
            callee_environment: call.calleeEnvironment,
            caller_key: call.callerKey,
            entries: [...call.entries],
          })),
        }),
  }
}

/** What a new policy keeps from the previous one, or the first policy's defaults. */
const carriedFrom = (
  previous: TrustPolicy | undefined,
): Pick<TrustPolicy, 'signers_required' | 'releases_from' | 'production' | 'ci_identities'> => ({
  signers_required: previous?.signers_required ?? 1,
  releases_from: previous?.releases_from ?? 'laptop',
  production: previous?.production ?? {
    min_presence_keys: 2,
    two_person_rule: false,
    approval_expires_after_days: 7,
  },
  ci_identities: previous?.ci_identities ?? [],
})

const digestOfPrevious = (previous: TrustPolicy | undefined): Digest | null =>
  previous === undefined ? null : digestOf(new TextEncoder().encode(JSON.stringify(previous)))

/**
 * Builds the unsigned trust policy and the people documents it names. A key keeps the person it had in the previous
 * policy; a key with samePersonAs takes that key's person; any other key gets a new random person id. limits and calls
 * appear only when given. The environments file, when given, adds its test environments with their reach and limits
 * (I23). Throws a sentence that says the fix when the result would not validate.
 */
export function buildPolicy(
  given: PolicyInput,
  randomBytes: RandomBytes = systemRandomBytes,
  now: () => Date = () => new Date(),
): BuiltPolicy {
  const input: PolicyInput = { ...given, environments: environmentInputsOf(given) }
  const peopleDocuments = peopleDocumentsOf(input)
  const { previous } = input
  const policy: TrustPolicy = {
    schema_version: '1.0.0',
    doc_type: 'baori.trust-policy',
    project: input.project,
    sequence: (previous?.sequence ?? 0) + 1,
    previous: digestOfPrevious(previous),
    created_at: utc(input.issuedAt),
    expires_at: utc(input.expiresAt),
    ...carriedFrom(previous),
    environments: environmentsOf(input, peopleDocuments),
    keys: keysOf(input, randomBytes, now),
    ...ciIdentitiesOf(input),
    ...optionalBlocks(input),
  }
  const checked = checkTrustPolicy(policy)
  if (!checked.ok) throw mismatch('the trust policy', checked.problems)
  return { policy, peopleDocuments }
}
