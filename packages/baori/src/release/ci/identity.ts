/**
 * Who a CI release is from. The pins: each keyless CI identity of the local trust policy for the provider, matched on
 * the stable ids the git host gives out once, the way the server's gate pins them (GitHub: repository and owner ids
 * as Fulcio 1.15 and 1.17, the workflow as the subject; GitLab: project and namespace ids, the CI config as the
 * subject). The C8 source.ci and the repository and commit are copied from the verified certificate's claims, never
 * from the environment.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readTrustPolicy, type Release, type TrustPolicy } from '@baori/contract'
import type { KeylessIdentity } from '@baori/contract/signing'

import { releaseInputBroken, releaseSignFailed } from '../release-errors.js'
import type { CiProvider } from './oidc.js'

const trustPolicyPath = '.baori/trust/trust-policy.json'
const repositoryId = '1.3.6.1.4.1.57264.1.15'
const ownerId = '1.3.6.1.4.1.57264.1.17'

/** The Fulcio claims source.ci is read from. */
const ciClaims = {
  issuer: '1.3.6.1.4.1.57264.1.8',
  repository: '1.3.6.1.4.1.57264.1.12',
  commit: '1.3.6.1.4.1.57264.1.13',
  buildConfig: '1.3.6.1.4.1.57264.1.18',
  runInvocation: '1.3.6.1.4.1.57264.1.21',
} as const

const pinNames = {
  github: ['repository_id', 'repository_owner_id', 'job_workflow_ref'],
  gitlab: ['project_id', 'namespace_id', 'ci_config_ref_uri'],
} as const

/** The issuers of the CI providers whose certificates are pinned by issuer and subject: Buildkite's, and one CircleCI organisation's. */
const buildkiteIssuer = 'https://agent.buildkite.com'
const circleciIssuer =
  /^https:\/\/oidc\.circleci\.com\/org\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/u
const exact = (value: unknown): value is string =>
  typeof value === 'string' && value !== '' && !/[*/?#]/u.test(value)

/** The keyless pin of a CircleCI or Buildkite identity: the exact issuer and the subject Fulcio writes from the stable ids. */
const hostedPinOf = (
  identity: CiIdentity,
  provider: 'circleci' | 'buildkite',
): KeylessIdentity | undefined => {
  const claims = identity.claims as Record<string, unknown>
  const issuer = identity.issuer as string
  if (provider === 'buildkite') {
    const [organization, pipeline] = [claims.organization_slug, claims.pipeline_slug]
    if (issuer !== buildkiteIssuer || !exact(organization) || !exact(pipeline)) return undefined
    return { issuer, subjectUri: `https://buildkite.com/${organization}/${pipeline}`, claims: {} }
  }
  const [project, definition] = [
    claims['oidc.circleci.com/project-id'],
    claims['oidc.circleci.com/pipeline-definition-id'],
  ]
  if (!circleciIssuer.test(issuer) || !exact(project) || !exact(definition)) return undefined
  return {
    issuer,
    subjectUri: `https://circleci.com/api/v2/projects/${project}/pipeline-definitions/${definition}`,
    claims: {},
  }
}

type CiIdentity = TrustPolicy['ci_identities'][number]

const readPolicy = (root: string): TrustPolicy => {
  let raw: unknown
  try {
    raw = JSON.parse(readFileSync(join(root, trustPolicyPath), 'utf8'))
  } catch {
    throw releaseInputBroken(trustPolicyPath, 'it is missing or not JSON')
  }
  const read = readTrustPolicy(raw)
  if (!read.ok)
    throw releaseInputBroken(trustPolicyPath, 'it does not match the trust policy schema')
  return read.value
}

const pinOf = (identity: CiIdentity, provider: CiProvider): KeylessIdentity | undefined => {
  if (provider === 'circleci' || provider === 'buildkite') return hostedPinOf(identity, provider)
  const claims = identity.claims as Record<string, unknown>
  const values = pinNames[provider].map((name) => claims[name])
  if (!values.every((value) => typeof value === 'string' && value !== '')) return undefined
  const [repository, owner, subject] = values as [string, string, string]
  return {
    issuer: identity.issuer as string,
    subjectUri: provider === 'github' ? `https://github.com/${subject}` : `https://${subject}`,
    claims: { [repositoryId]: repository, [ownerId]: owner },
  }
}

/** The keyless pins of the local trust policy for the provider. */
export function ciPins(root: string, provider: CiProvider): KeylessIdentity[] {
  return readPolicy(root)
    .ci_identities.filter((one) => one.provider === provider && one.signing === 'keyless')
    .flatMap((one) => pinOf(one, provider) ?? [])
}

/** Where a CI release is from, as the verified certificate says it. */
export interface CiOrigin {
  readonly ci: NonNullable<Release['source']['ci']>
  readonly repository: string | undefined
  readonly commit: string | undefined
}

const hostedRunOf = (invocation: string): { run: string; url: string } | undefined => {
  const found = /^(https:\/\/[!-~]+?)\/?$/u.exec(invocation)
  const run = found?.[1]?.split('/').at(-1)
  return found?.[1] === undefined || run === undefined || run === ''
    ? undefined
    : { run: run.slice(0, 128), url: found[1] }
}

const runOf = (provider: CiProvider, invocation: string): { run: string; url: string } => {
  if (provider === 'circleci' || provider === 'buildkite') {
    const hosted = hostedRunOf(invocation)
    if (hosted === undefined)
      throw releaseSignFailed(`the ${provider} certificate names no run it was made in`)
    return hosted
  }
  const found = /^(https:\/\/[!-~]+?\/(?:actions\/runs|-\/jobs|-\/pipelines)\/(\d+))(?:\/|$)/u.exec(
    invocation,
  )
  if (found?.[1] === undefined || found[2] === undefined)
    throw releaseSignFailed(`the ${provider} certificate names no run it was made in`)
  return { run: found[2], url: found[1] }
}

const pipelineOf = (config: string): string => {
  const path = config.split('@')[0] ?? ''
  return (path.split('/').at(-1) ?? '').slice(0, 256)
}

/** source.ci, the repository and the commit from the claims of a verified certificate. */
export function ciOriginOf(
  provider: CiProvider,
  claims: ReadonlyMap<string, string>,
  subject = '',
): CiOrigin {
  const invocation = claims.get(ciClaims.runInvocation) ?? ''
  const { run, url } = runOf(provider, invocation)
  const hosted = provider === 'circleci' || provider === 'buildkite'
  const config = claims.get(ciClaims.buildConfig) ?? (hosted ? subject : '')
  const pipeline = pipelineOf(config)
  if (pipeline === '') throw releaseSignFailed(`the ${provider} certificate names no pipeline`)
  return {
    ci: { provider, pipeline, run, run_url: url },
    repository: claims.get(ciClaims.repository),
    commit: claims.get(ciClaims.commit),
  }
}
