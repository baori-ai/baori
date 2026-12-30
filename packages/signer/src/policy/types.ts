/** The inputs and outputs of the policy builder (FR-17). */
import type { EnvironmentsDoc, SignerHelperKeyStore, TrustPolicy } from '@baori/contract'

/** The plan limits the customer signs; absent means unlimited. */
export interface PolicyLimits {
  readonly maxEnvironments: number
  readonly maxRunsPerDay?: number
}

/** Which entries an agent of one environment may call in another. */
export interface PolicyCall {
  readonly callerEnvironment: string
  readonly calleeEnvironment: string
  /** The calling environment's guard public key: SubjectPublicKeyInfo, DER, base64. */
  readonly callerKey: string
  readonly entries: readonly string[]
}

/** One environment: its name, whom it may reach (single addresses; whole domains; system hosts) and its run ceiling. */
export interface EnvironmentInput {
  readonly name: string
  readonly reach: {
    readonly people: readonly string[]
    readonly domains: readonly string[]
    readonly systems: readonly string[]
  }
  readonly maxRunsPerDay?: number
}

/** One key of the new policy. samePersonAs names a key id of the previous policy: the new key joins that person. */
export interface KeyInput {
  readonly keyId: string
  readonly publicKey: string
  readonly scopes: readonly string[]
  /** Where its private key sits, as the presence helper says. A strict key needs it, and software is not one. */
  readonly store?: SignerHelperKeyStore
  readonly samePersonAs?: string
}

/**
 * One CI identity the policy trusts to sign test releases. keyless: a Sigstore certificate whose OIDC issuer and
 * claims match exactly. key: a stored test key in the CI secret store, named by its public key; its key id is the
 * digest of that key's bytes, never given.
 */
export interface CiIdentityInput {
  readonly provider:
    'github' | 'gitlab' | 'bitbucket' | 'circleci' | 'buildkite' | 'azure-devops' | 'other'
  readonly issuer: string
  readonly signing: 'keyless' | 'key'
  /** Exact claims; for GitHub and GitLab they include the stable ids, for CircleCI the project and organization ids. */
  readonly claims: Readonly<Record<string, string | readonly string[]>>
  /** Only with signing key: SubjectPublicKeyInfo, DER, base64. */
  readonly publicKey?: string
  readonly label: string
  /** When the identity joined; an identity kept from the previous policy keeps its own time. */
  readonly addedAt?: Date
}

/** Everything the builder needs. */
export interface PolicyInput {
  readonly project: string
  readonly previous?: TrustPolicy
  readonly environments: readonly EnvironmentInput[]
  /**
   * The environments file (I23), a wish the policy turns into law: each test environment it lists joins the policy with
   * its reach and limits. An environment also named in environments keeps that entry's reach and people. Production
   * entries stay in the production block.
   */
  readonly environmentsFile?: EnvironmentsDoc
  readonly keys: readonly KeyInput[]
  readonly limits?: PolicyLimits
  readonly calls?: readonly PolicyCall[]
  /**
   * The CI identities of the new policy, exactly. Absent: the previous policy's identities carry over. Given: this
   * list is the whole set, so leaving an identity out revokes it.
   */
  readonly ciIdentities?: readonly CiIdentityInput[]
  readonly issuedAt: Date
  readonly expiresAt: Date
}

/** The exact bytes of one environment's people document and their sha256 digest, as the policy names it. */
export interface BuiltPeopleDocument {
  readonly environment: string
  readonly digest: string
  readonly bytes: Uint8Array
}

/** The unsigned policy and its people documents. */
export interface BuiltPolicy {
  readonly policy: TrustPolicy
  readonly peopleDocuments: readonly BuiltPeopleDocument[]
}

export type RandomBytes = (size: number) => Uint8Array
